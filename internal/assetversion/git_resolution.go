package assetversion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type GitResolutionOptions struct {
	Method, PlanID, MergeTool, Scratch string
}

type GitResolutionResult struct {
	Path            string        `json:"path"`
	Method          string        `json:"method"`
	Status          string        `json:"status"`
	PlanID          string        `json:"planId,omitempty"`
	CandidateSHA256 string        `json:"candidateSha256,omitempty"`
	Sides           ConflictSides `json:"sides"`
	RecoveryPath    string        `json:"recoveryPath,omitempty"`
}

type gitIndexEntry struct{ object, mode string }

type resolutionState struct {
	project, root, name, index, indexName string
	entries                               [3]gitIndexEntry
	original                              []byte
	permissions                           os.FileMode
	fingerprint                           string
}

func ResolveGitConflict(ctx context.Context, project, name string, opts GitResolutionOptions) (GitResolutionResult, error) {
	report := GitResolutionResult{Path: name, Method: opts.Method, Status: "refused"}
	if !ValidUnityPath(name) {
		return report, fmt.Errorf("expected a project-relative Prefab or Scene")
	}
	if opts.Method != "merge" && opts.Method != "ours" && opts.Method != "theirs" {
		return report, fmt.Errorf("expected merge, ours or theirs")
	}
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY"} {
		if os.Getenv(key) != "" {
			return report, fmt.Errorf("unset %s to resolve a conflict in the selected Unity project", key)
		}
	}
	state, err := loadResolutionState(ctx, project, name)
	if err != nil {
		return report, err
	}
	report.Sides = ConflictSides{state.entries[0].object, state.entries[1].object, state.entries[2].object}
	candidate, mode, err := state.candidate(ctx, opts)
	if err != nil {
		return report, err
	}
	report.CandidateSHA256 = shaString(candidate)
	report.PlanID = shaString([]byte(state.fingerprint + "\x00" + opts.Method + "\x00" + mode + "\x00" + report.CandidateSHA256))
	if opts.PlanID == "" {
		report.Status = "ready"
		return report, nil
	}
	if opts.PlanID != report.PlanID {
		return report, fmt.Errorf("resolution plan has changed; run the preview again")
	}
	if _, err := os.Lstat(filepath.Join(state.project, "Temp", "UnityLockfile")); !errors.Is(err, os.ErrNotExist) {
		return report, fmt.Errorf("Unity holds the project lock or its status cannot be read; close the Editor before applying")
	}
	report.Status, report.RecoveryPath, err = state.apply(ctx, candidate, mode)
	return report, err
}

func loadResolutionState(ctx context.Context, project, name string) (resolutionState, error) {
	var state resolutionState
	project, err := filepath.EvalSymlinks(project)
	if err != nil {
		return state, err
	}
	state.project, state.name = project, name
	root, err := gitText(ctx, project, "rev-parse", "--show-toplevel")
	if err != nil {
		return state, err
	}
	state.root = filepath.Clean(root)
	prefix, err := gitText(ctx, project, "rev-parse", "--show-prefix")
	if err != nil {
		return state, err
	}
	state.indexName = prefix + name
	if !safeProjectPath(state.indexName) || !sameWorkPath(project, filepath.Join(root, filepath.FromSlash(prefix))) {
		return state, fmt.Errorf("could not match the selected Unity project to its Git worktree")
	}
	state.index, err = gitText(ctx, project, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return state, err
	}
	if !filepath.IsAbs(state.index) {
		return state, fmt.Errorf("could not locate the Git worktree index")
	}
	if info, err := os.Lstat(state.index); err != nil || !info.Mode().IsRegular() {
		return state, fmt.Errorf("the Git worktree index is missing or is not a regular file")
	}

	entries, err := run(ctx, project, "git", "--literal-pathspecs", "ls-files", "--stage", "-z", "--", name, name+".meta")
	if err != nil {
		return state, err
	}
	var metaTracked bool
	for _, line := range bytes.Split(entries, []byte{0}) {
		if len(line) == 0 {
			continue
		}
		fields, fileName, err := gitIndexFields(line)
		if err != nil {
			return state, err
		}
		switch fileName {
		case name:
			if fields[2] == "0" || !regularGitFile(fields[0]) {
				return state, fmt.Errorf("the asset is not an unresolved regular Git file")
			}
			state.entries[fields[2][0]-'1'] = gitIndexEntry{fields[1], fields[0]}
		case name + ".meta":
			if fields[2] != "0" || !regularGitFile(fields[0]) {
				return state, fmt.Errorf("resolve the asset's .meta conflict before applying this asset")
			}
			metaTracked = true
		}
	}
	if state.entries == [3]gitIndexEntry{} {
		return state, fmt.Errorf("no unresolved Git index entries for %s", name)
	}
	if !metaTracked {
		return state, fmt.Errorf("the asset requires a tracked, unconflicted .meta file")
	}
	state.original, state.permissions, err = readWorktreeFile(project, name)
	if err != nil {
		return state, err
	}
	meta, _, err := readWorktreeFile(project, name+".meta")
	if err != nil {
		return state, err
	}
	head, err := gitText(ctx, project, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return state, err
	}
	attr, err := run(ctx, state.root, "git", "--literal-pathspecs", "check-attr", "-z", "filter", "working-tree-encoding", "ident", "text", "eol", "--", state.indexName)
	if err != nil {
		return state, err
	}
	fields := bytes.Split(bytes.TrimSuffix(attr, []byte{0}), []byte{0})
	if len(fields) != 15 {
		return state, fmt.Errorf("could not verify Git attributes for the asset")
	}
	for i := 2; i < 9; i += 3 {
		if string(fields[i]) != "unspecified" && string(fields[i]) != "unset" {
			return state, fmt.Errorf("custom Git filter, encoding or ident attributes require manual resolution")
		}
	}
	state.fingerprint = shaString([]byte(strings.Join([]string{state.project, state.index, state.indexName, head,
		string(entries), string(attr), shaString(state.original), shaString(meta), fmt.Sprint(state.permissions)}, "\x00")))
	return state, nil
}

func gitIndexFields(line []byte) ([]string, string, error) {
	header, name, ok := strings.Cut(string(line), "\t")
	fields := strings.Fields(header)
	if !ok || len(fields) != 3 || name == "" {
		return nil, "", fmt.Errorf("invalid Git index entry")
	}
	hash, err := hex.DecodeString(fields[1])
	if err != nil || (len(hash) != 20 && len(hash) != 32) ||
		len(fields[2]) != 1 || fields[2][0] < '0' || fields[2][0] > '3' {
		return nil, "", fmt.Errorf("invalid object or stage in Git index entry for %s", name)
	}
	return fields, name, nil
}

func regularGitFile(mode string) bool {
	return mode == "100644" || mode == "100755"
}

func gitText(ctx context.Context, dir string, args ...string) (string, error) {
	output, err := run(ctx, dir, "git", args...)
	return strings.TrimRight(string(output), "\r\n"), err
}

func shaString(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func readWorktreeFile(project, name string) ([]byte, os.FileMode, error) {
	// The caller has resolved the project root. Check each descendant without
	// following a junction or symlink, including the final file below.
	dir := project
	parts := strings.Split(name, "/")
	for _, part := range parts[:len(parts)-1] {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if err != nil || info.Mode().Type() != os.ModeDir {
			return nil, 0, fmt.Errorf("missing or redirected worktree directory for %s", name)
		}
	}
	file := filepath.Join(dir, parts[len(parts)-1])
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return nil, 0, fmt.Errorf("worktree file must be regular and within the size limit: %s", name)
	}
	data, err := readMergeOutput(file, maxFileBytes)
	if err != nil || len(data) > maxFileBytes {
		return nil, 0, fmt.Errorf("could not read worktree file: %s", name)
	}
	return data, info.Mode().Perm(), nil
}

func (state resolutionState) candidate(ctx context.Context, opts GitResolutionOptions) ([]byte, string, error) {
	read := func(ctx context.Context, files []file, consume func(file, []byte) error) error {
		return readGitBlobs(ctx, state.project, files, consume)
	}
	if opts.Method == "ours" || opts.Method == "theirs" {
		side := state.entries[1]
		if opts.Method == "theirs" {
			side = state.entries[2]
		}
		if side.object == "" {
			return nil, "", fmt.Errorf("choosing an absent side would delete the asset; choose an existing side")
		}
		version := pendingVersion("git", state.name, side.object, read)
		tree, err := readConflictTree(ctx, version, state.name)
		return tree.data, side.mode, err
	}
	if opts.MergeTool == "" {
		return nil, "", fmt.Errorf("automatic merging requires UnityYAMLMerge")
	}
	var versions [3]*Version
	for i, stage := range state.entries {
		if stage.object == "" || stage.mode != state.entries[1].mode {
			return nil, "", fmt.Errorf("automatic merging requires three present sides with matching file modes")
		}
		versions[i] = pendingVersion("git", state.name, stage.object, read)
	}
	dir, err := os.MkdirTemp(opts.Scratch, "upipe-resolve-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)
	result, err := PreviewMerge(ctx, versions, state.name, opts.MergeTool, dir)
	if err != nil {
		return nil, "", err
	}
	if result.Candidate == nil {
		return nil, "", fmt.Errorf("UnityYAMLMerge did not produce a clean candidate")
	}
	data, err := readMergeOutput(result.Candidate.Path, maxFileBytes)
	if err != nil || len(data) > maxFileBytes {
		return nil, "", fmt.Errorf("could not read the merge candidate")
	}
	return data, state.entries[1].mode, nil
}
