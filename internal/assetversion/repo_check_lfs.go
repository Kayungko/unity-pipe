package assetversion

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func (v *Version) checkLFS(ctx context.Context, project string, minBytes int64, r *RepoCheckResult) error {
	var refs []file
	for name, ref := range v.files {
		if strings.HasPrefix(name, "Assets/") && !strings.HasSuffix(name, ".meta") && !ignoredUnityPath(name) {
			refs = append(refs, ref)
		}
	}
	if len(refs) == 0 {
		return nil
	}
	slices.SortFunc(refs, func(a, b file) int { return strings.Compare(a.name, b.name) })

	// Local info/attributes override snapshot attributes even with --source.
	info, err := gitText(ctx, project, "rev-parse", "--path-format=absolute", "--git-path", "info/attributes")
	if err != nil {
		return err
	}
	override, err := readMergeOutput(filepath.Clean(info), 1<<20)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(override) > 1<<20 {
		return invalidGitReport("Git info/attributes exceeds the inspection limit")
	}
	for _, line := range bytes.Split(override, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) > 0 && line[0] != '#' {
			return invalidGitReport("Git info/attributes contains local rules; run in a clean CI checkout")
		}
	}

	var paths, objects strings.Builder
	for _, ref := range refs {
		paths.WriteString(ref.name + "\x00")
		objects.WriteString(ref.object + "\n")
	}
	attr := exec.CommandContext(ctx, "git", "-c", "core.attributesFile="+os.DevNull,
		"check-attr", "--source="+v.Revision, "--stdin", "-z", "filter")
	attr.Dir, attr.Stdin = project, strings.NewReader(paths.String())
	attr.Env = append(attr.Environ(), "GIT_ATTR_NOSYSTEM=1")
	values, err := attr.Output()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return invalidGitReport("git check-attr --source failed; use Git 2.40 or newer in a valid checkout")
	}
	attrFields := bytes.Split(bytes.TrimSuffix(values, []byte{0}), []byte{0})
	if len(attrFields) != len(refs)*3 {
		return invalidGitReport("unexpected attribute count")
	}

	sizes := exec.CommandContext(ctx, "git", "cat-file", "--batch-check=%(objectname) %(objectsize)")
	sizes.Dir, sizes.Stdin = project, strings.NewReader(objects.String())
	output, err := sizes.Output()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return invalidGitReport("git cat-file could not read blob sizes")
	}
	sizeLines := bytes.Split(bytes.TrimSuffix(output, []byte{'\n'}), []byte{'\n'})
	if len(sizeLines) != len(refs) {
		return invalidGitReport("unexpected Git blob count")
	}

	var small []file
	filters := make(map[string]bool, len(refs))
	blobSizes := make(map[string]int64, len(refs))
	for i, ref := range refs {
		if err := ctx.Err(); err != nil {
			return err
		}
		start := i * 3
		if string(attrFields[start]) != ref.name || string(attrFields[start+1]) != "filter" {
			return invalidGitReport("Git returned attributes out of order")
		}
		filter := string(attrFields[start+2]) == "lfs"
		filters[ref.name] = filter
		oid, size, ok := bytes.Cut(sizeLines[i], []byte{' '})
		count, err := strconv.ParseInt(string(size), 10, 64)
		if !ok || err != nil || count < 0 || string(oid) != ref.object {
			return invalidGitReport("could not read a Git blob size")
		}
		blobSizes[ref.name] = count
		switch {
		case count > 0 && count <= 1024 && (filter || count >= 100):
			small = append(small, ref)
		case filter && count > 1024:
			r.add("git_lfs_raw_blob", ref.name, "error", "The committed file has an LFS filter but is stored as a regular Git blob.")
		case !filter && count >= minBytes:
			r.add("git_lfs_missing_rule", ref.name, "warning", fmt.Sprintf("This %d-byte asset has no filter=lfs rule.", count))
		}
	}

	return v.read(ctx, small, func(ref file, data []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		size, pointer := lfsPointerSize(data)
		switch {
		case filters[ref.name] && !pointer:
			r.add("git_lfs_raw_blob", ref.name, "error", "The committed file has an LFS filter but is stored as a regular Git blob.")
		case pointer && size < 0:
			r.add("git_lfs_pointer_invalid", ref.name, "error", "The LFS pointer has an invalid object ID or size.")
		case !filters[ref.name] && pointer:
			r.add("git_lfs_pointer_without_rule", ref.name, "error", "The committed LFS pointer has no filter=lfs rule.")
		case !filters[ref.name] && blobSizes[ref.name] >= minBytes:
			r.add("git_lfs_missing_rule", ref.name, "warning", fmt.Sprintf("This %d-byte asset has no filter=lfs rule.", blobSizes[ref.name]))
		}
		return nil
	})
}

// A recognized header with invalid fields reports a malformed pointer.
func lfsPointerSize(data []byte) (int64, bool) {
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n")
	switch lines[0] {
	case "version https://git-lfs.github.com/spec/v1", "version https://hawser.github.com/spec/v1":
	default:
		return 0, false
	}
	if len(lines) < 3 {
		return -1, true
	}
	oid, ok := strings.CutPrefix(lines[len(lines)-2], "oid sha256:")
	size, hasSize := strings.CutPrefix(lines[len(lines)-1], "size ")
	count, err := strconv.ParseInt(size, 10, 64)
	if !ok || len(oid) != 64 || !validGitOID(oid) || !hasSize || err != nil || count < 0 {
		return -1, true
	}
	for _, extension := range lines[1 : len(lines)-2] {
		if !strings.HasPrefix(extension, "ext-") {
			return -1, true
		}
	}
	return count, true
}
