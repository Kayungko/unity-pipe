package assetversion

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	editorSettingsPath = "ProjectSettings/EditorSettings.asset"
	manifestPath       = "Packages/manifest.json"
	lockPath           = "Packages/packages-lock.json"
)

type RepoIssue struct {
	Rule       string   `json:"rule"`
	Path       string   `json:"path"`
	Severity   string   `json:"severity"`
	Message    string   `json:"message"`
	Package    string   `json:"package,omitempty"`
	Candidates []string `json:"candidates,omitempty"`

	guid    string
	detail  string
	members []string
}

type RepoCheckResult struct {
	Version    Identity             `json:"version"`
	Checks     []RepoCheck          `json:"checks"`
	Issues     []RepoIssue          `json:"issues"`
	FailOn     string               `json:"failOn"`
	Blocked    bool                 `json:"blocked"`
	Comparison *RepoCheckComparison `json:"comparison,omitempty"`
	Shelf      *P4ShelfIdentity     `json:"shelf,omitempty"`
}

type RepoCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Note   string `json:"note,omitempty"`
}

func (v *Version) CheckRepository(ctx context.Context, project string, lfsMinBytes int64) (RepoCheckResult, error) {
	report := RepoCheckResult{Version: v.Identity, Issues: []RepoIssue{}, Checks: []RepoCheck{}}
	var inventory assetInventory
	common := []struct {
		name string
		run  func(context.Context, *RepoCheckResult) error
	}{
		{"serialization", v.checkSerialization},
		{"meta", func(ctx context.Context, result *RepoCheckResult) error {
			var err error
			inventory, err = v.checkRepositoryMetadata(ctx, result)
			return err
		}},
		{"package_lock", v.checkPackageLock},
	}
	for _, check := range common {
		if err := report.check(ctx, check.name, check.run); err != nil {
			return report, err
		}
	}
	if v.Backend == "git" {
		if err := report.check(ctx, "git_lfs", func(ctx context.Context, result *RepoCheckResult) error {
			return v.checkLFS(ctx, project, lfsMinBytes, result)
		}); err != nil {
			return report, err
		}
	} else {
		report.Checks = append(report.Checks, RepoCheck{"git_lfs", "not_applicable", "Git LFS applies to the Git backend only"})
	}
	for i := range report.Issues {
		issue := &report.Issues[i]
		if strings.HasPrefix(issue.Rule, "git_lfs_") {
			guid := inventory.guidByPath[issue.Path]
			if len(inventory.index[guid]) == 1 {
				issue.guid = guid
			}
		}
	}
	return report, ctx.Err()
}

func (r *RepoCheckResult) add(rule, path, severity, message string) *RepoIssue {
	r.Issues = append(r.Issues, RepoIssue{Rule: rule, Path: path, Severity: severity, Message: message})
	return &r.Issues[len(r.Issues)-1]
}

func (r *RepoCheckResult) check(ctx context.Context, name string, run func(context.Context, *RepoCheckResult) error) error {
	start := len(r.Issues)
	if err := run(ctx, r); err != nil {
		return err
	}
	status := "passed"
	if len(r.Issues) > start {
		status = "findings"
	}
	r.Checks = append(r.Checks, RepoCheck{Name: name, Status: status})
	return nil
}

var serializationMode = regexp.MustCompile(`(?m)^  m_SerializationMode:[ \t]*([0-9]+)[ \t]*\r?$`)

func (v *Version) checkSerialization(ctx context.Context, r *RepoCheckResult) error {
	data, exists, err := v.readFile(ctx, editorSettingsPath)
	if err != nil {
		return err
	}
	mode := serializationMode.FindAllSubmatch(data, -1)
	switch {
	case !exists:
		r.add("editor_settings_missing", editorSettingsPath, "error", "Commit the Unity Editor settings file.")
	case !bytes.HasPrefix(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), []byte("%YAML")) && bytes.ContainsRune(data, 0):
		r.add("serialization_not_force_text", editorSettingsPath, "error", "Unity wrote binary Editor settings. Set Asset Serialization Mode to Force Text.")
	case len(mode) != 1:
		r.add("serialization_mode_unknown", editorSettingsPath, "error", "Could not read a single Unity asset serialization mode.")
	case string(mode[0][1]) != "2":
		r.add("serialization_not_force_text", editorSettingsPath, "error", "Set Asset Serialization Mode to Force Text in Unity.")
	}
	return nil
}

func (v *Version) checkRepositoryMetadata(ctx context.Context, r *RepoCheckResult) (assetInventory, error) {
	issues, inventory, err := v.checkMetadata(ctx, "")
	if err != nil {
		return inventory, err
	}
	for _, issue := range issues {
		path := issue.Path
		if path == "" && len(issue.Candidates) > 0 {
			path = issue.Candidates[0] + ".meta"
		}
		messages := map[string]string{
			"missing_meta":   "Commit the asset together with its Unity .meta file.",
			"orphan_meta":    "The .meta file has no corresponding asset in this revision.",
			"invalid_meta":   "The .meta file does not contain a valid Unity GUID.",
			"duplicate_guid": "More than one Unity asset uses this GUID.",
		}
		finding := RepoIssue{Rule: issue.Kind, Path: path, Severity: "error",
			Message: messages[issue.Kind], Candidates: issue.Candidates}
		if issue.Kind == "duplicate_guid" || len(inventory.index[issue.GUID]) == 1 {
			finding.guid = issue.GUID
		}
		if issue.Kind == "duplicate_guid" {
			finding.members = issue.Candidates
		}
		r.Issues = append(r.Issues, finding)
	}
	return inventory, nil
}

type lockedPackage struct {
	Source       string            `json:"source"`
	Version      string            `json:"version"`
	Depth        *int              `json:"depth"`
	Hash         string            `json:"hash"`
	Dependencies map[string]string `json:"dependencies"`
}

var packageName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
var plainPackageVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.+-]+)?$`)

func (v *Version) checkPackageLock(ctx context.Context, r *RepoCheckResult) error {
	var manifest struct {
		EnableLockFile *bool             `json:"enableLockFile"`
		Dependencies   map[string]string `json:"dependencies"`
	}
	if ok, err := v.readRepoJSON(ctx, r, manifestPath, &manifest); !ok || err != nil {
		return err
	}
	if manifest.Dependencies == nil {
		r.add("package_manifest_invalid", manifestPath, "error", "The project manifest must have a dependencies object.")
		return nil
	}
	if manifest.EnableLockFile != nil && !*manifest.EnableLockFile {
		r.add("package_lock_disabled", manifestPath, "warning", "UPM lock file generation is disabled.")
		return nil
	}
	var lock struct {
		Dependencies map[string]lockedPackage `json:"dependencies"`
	}
	if ok, err := v.readRepoJSON(ctx, r, lockPath, &lock); !ok || err != nil {
		return err
	}
	if lock.Dependencies == nil {
		r.add("package_lock_invalid", lockPath, "error", "The UPM lock file must have a dependencies object.")
		return nil
	}
	issue := func(rule, severity, pkg, message string) *RepoIssue {
		finding := r.add(rule, lockPath, severity, message)
		finding.Package = pkg
		return finding
	}
	for _, name := range sortedKeys(manifest.Dependencies) {
		if !packageName.MatchString(name) || strings.TrimSpace(manifest.Dependencies[name]) == "" {
			r.add("package_manifest_invalid", manifestPath, "error", "The project manifest contains an invalid dependency entry.").detail = name
			continue
		}
		pkg, exists := lock.Dependencies[name]
		if !exists {
			issue("package_not_locked", "error", name, "A direct manifest dependency is absent from the lock file.")
			continue
		}
		if pkg.Depth != nil && *pkg.Depth > 0 {
			issue("package_direct_depth", "error", name, "A direct manifest dependency is only locked transitively.")
		}
		request := manifest.Dependencies[name]
		// Unity allows an embedded package to override its manifest request.
		if (pkg.Source == "registry" || pkg.Source == "builtin") && plainPackageVersion.MatchString(request) && pkg.Version != request {
			issue("package_version_drift", "warning", name, "The resolved package version differs from the direct manifest request.")
		} else if pkg.Source == "git" && pkg.Version != request {
			issue("package_git_source_drift", "error", name, "The locked Git package source differs from the direct manifest request.")
		}
	}
	for _, name := range sortedKeys(lock.Dependencies) {
		pkg := lock.Dependencies[name]
		if !packageName.MatchString(name) || pkg.Depth == nil || *pkg.Depth < 0 || pkg.Source == "" || pkg.Version == "" {
			r.add("package_lock_invalid", lockPath, "error", "The UPM lock file contains a malformed package entry.").detail = name
			continue
		}
		_, requested := manifest.Dependencies[name]
		if pkg.Source == "embedded" {
			if _, exists := v.files["Packages/"+name+"/package.json"]; !exists {
				issue("package_embedded_missing", "error", name, "The locked embedded package manifest is absent.")
			}
		} else if *pkg.Depth == 0 && !requested {
			issue("package_lock_stale_direct", "error", name, "A locked direct dependency is absent from the project manifest.")
		}
		if pkg.Source == "git" && !validGitOID(pkg.Hash) {
			issue("package_git_unpinned", "error", name, "The locked Git package lacks a resolved commit hash.")
		}
		var missing []string
		for dependency := range pkg.Dependencies {
			if _, exists := lock.Dependencies[dependency]; !exists && packageName.MatchString(dependency) {
				missing = append(missing, dependency)
			}
		}
		if len(missing) > 0 {
			slices.Sort(missing)
			issue("package_lock_missing_transitive", "error", name, "Locked transitive dependencies are missing: "+strings.Join(missing, ", ")+".").members = missing
		}
	}
	return nil
}

func (v *Version) readRepoJSON(ctx context.Context, r *RepoCheckResult, path string, out any) (bool, error) {
	data, exists, err := v.readFile(ctx, path)
	if err != nil {
		return false, err
	}
	if !exists {
		r.add("required_file_missing", path, "error", "Commit the required UPM file.")
		return false, nil
	}
	// Decode errors can include source text, so the report only identifies the file.
	if data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}); json.Unmarshal(data, out) != nil {
		r.add("invalid_json", path, "error", "The UPM file does not contain valid JSON for this configuration.")
		return false, nil
	}
	return true, nil
}

func (r *RepoCheckResult) ApplyThreshold(failOn string) {
	r.FailOn = failOn
	r.Blocked = false
	issues := r.Issues
	if r.Comparison != nil {
		issues = r.Comparison.New
	}
	for _, issue := range issues {
		if failOn == "warning" || (failOn == "error" && issue.Severity == "error") {
			r.Blocked = true
			return
		}
	}
}

func validGitOID(oid string) bool {
	return (len(oid) == 40 || len(oid) == 64) && strings.IndexFunc(oid, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f')
	}) < 0
}

func invalidGitReport(msg string) error {
	return fmt.Errorf("could not inspect Git LFS status: %s", msg)
}
