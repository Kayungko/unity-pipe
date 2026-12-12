package commands

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Kayungko/unity-pipe/harness"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

type installCheck struct {
	Component string `json:"component"`
	Status    string `json:"status"`
	Path      string `json:"path"`
	Version   string `json:"version,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	Hint      string `json:"hint,omitempty"`
}

type installDiagnosis struct {
	CLIVersion         string         `json:"cliVersion"`
	Commit             string         `json:"commit"`
	ExpectedPackage    string         `json:"expectedPackage"`
	BundledSkillSHA256 string         `json:"bundledSkillSHA256"`
	Checks             []installCheck `json:"checks"`
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func (c *installCheck) fail(status, hint string) {
	c.Status, c.Hint = status, hint
}

func (c *installCheck) checkFile(hint string) {
	digest, err := fileDigest(c.Path)
	switch {
	case os.IsNotExist(err):
		c.fail("missing", hint)
	case err != nil:
		c.fail("unreadable", hint)
	default:
		c.SHA256 = digest
	}
}

// DoctorCommand compares the exact selected installation offline. It never
// starts Unity, registers a project, installs dependencies or edits a profile.
func DoctorCommand() SubCommand {
	return SubCommand{Name: "doctor", NoRuntime: true,
		Synopsis: "check a Unity project, embedded Pipeline and installed Skill offline [--source package.tgz]",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe doctor")
			target := flags.String("target-dir", "", "skills directory containing unity-pipeline")
			source := flags.String("source", "", "also check installed package files against this UPM archive")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil || len(rest) > 0 || rt.Opts.ProjectPath == "" || *target == "" {
				return nil, usageErr("doctor: --project-path DIR --target-dir SKILLS [--source package.tgz]")
			}
			exe, err := os.Executable()
			if err != nil {
				return nil, err
			}
			return diagnoseInstall(exe, rt.Opts.ProjectPath, *target, *source)
		},
	}
}

func diagnoseInstall(exe, project, target, source string) (any, error) {
	const skill = "unity-pipeline"
	const pkg = "com.unity.pipeline"
	bundle := harness.Skills()
	content, err := fsReadSkill(bundle, skill)
	if err != nil {
		return nil, err
	}
	report := installDiagnosis{CLIVersion: Version, Commit: Commit, ExpectedPackage: VendoredPkgRef, BundledSkillSHA256: fmt.Sprintf("%x", sha256.Sum256(content))}
	cli := installCheck{Component: "cli", Status: "ok", Path: exe, Version: Version}
	cli.checkFile("Check access to the running executable.")
	unity := installCheck{Component: "project", Status: "ok", Path: filepath.Join(project, "ProjectSettings", "ProjectVersion.txt")}
	if data, err := os.ReadFile(unity.Path); err != nil {
		status := "unreadable"
		if os.IsNotExist(err) {
			status = "missing"
		}
		unity.fail(status, "Select a Unity project with ProjectSettings/ProjectVersion.txt.")
	} else {
		for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
			if value, ok := strings.CutPrefix(line, "m_EditorVersion:"); ok {
				unity.Version = strings.TrimSpace(value)
				break
			}
		}
		if unity.Version == "" {
			unity.fail("invalid", "Check m_EditorVersion in ProjectVersion.txt.")
		}
	}
	root := filepath.Join(project, "Packages", pkg)
	upm := installCheck{Component: "upm", Status: "ok", Path: filepath.Join(root, "package.json")}
	const repair = "Review pkg-install --dry-run with the matching release archive."
	upm.checkFile(repair)
	if upm.Status == "ok" {
		var meta struct{ Name, Version string }
		raw, err := os.ReadFile(upm.Path)
		if err != nil || json.Unmarshal(raw, &meta) != nil || meta.Name != pkg || meta.Version == "" {
			upm.fail("invalid", repair)
		} else {
			upm.Version = meta.Version
			if meta.Version != VendoredPkgRef {
				upm.fail("version_mismatch", repair)
			}
		}
	}
	installed := installCheck{Component: "skill", Status: "ok", Path: filepath.Join(target, skill, "SKILL.md")}
	const reinstall = "Review plugin install --bundled --skill unity-pipeline --target-dir DIR --dry-run."
	installed.checkFile(reinstall)
	if installed.Status == "ok" {
		if same, err := skillMatches(bundle, skill, target); err != nil {
			installed.fail("unreadable", reinstall)
		} else if !same {
			installed.fail("content_mismatch", reinstall)
		}
	}
	report.Checks = []installCheck{cli, unity}
	if source != "" {
		archive := installCheck{Component: "archive", Status: "ok", Path: source}
		const verify = "Check the UPM archive against the release SHA256SUMS."
		archive.checkFile(verify)
		if archive.Status == "ok" {
			plan, err := extractPlan(source, root)
			var meta struct{ Name, Version string }
			switch {
			case err != nil || json.Unmarshal(plan.entries["package.json"], &meta) != nil || meta.Name != pkg:
				archive.fail("invalid", verify)
			case meta.Version != VendoredPkgRef:
				archive.fail("version_mismatch", verify)
			case upm.Status == "ok" && (len(plan.Added) > 0 || len(plan.Updated) > 0 || len(plan.Removed) > 0):
				upm.fail("content_mismatch", repair)
			}
			archive.Version = meta.Version
		}
		report.Checks = append(report.Checks, archive)
	}
	report.Checks = append(report.Checks, upm, installed)
	for _, check := range report.Checks {
		if check.Status != "ok" {
			return nil, &protocol.UpipeError{Code: protocol.ExitCommandFailed, Kind: "CommandFailed", Message: "installation checks failed", Data: report}
		}
	}
	return report, nil
}
