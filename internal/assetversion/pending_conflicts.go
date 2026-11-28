package assetversion

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

type ConflictSides struct {
	Base   string `json:"base,omitempty"`
	Ours   string `json:"ours,omitempty"`
	Theirs string `json:"theirs,omitempty"`
}

type PendingConflict struct {
	Path           string               `json:"path"`
	Mergeability   string               `json:"mergeability"`
	Reason         string               `json:"reason,omitempty"`
	Sides          ConflictSides        `json:"sides"`
	P4ResolveTypes []string             `json:"p4ResolveTypes,omitempty"`
	P4Change       string               `json:"p4Change,omitempty"`
	P4Action       string               `json:"p4Action,omitempty"`
	Analysis       *AssetConflictResult `json:"analysis,omitempty"`
}

type PendingConflicts struct {
	Backend          string            `json:"backend"`
	ReferenceContext string            `json:"referenceContext"`
	Conflicts        []PendingConflict `json:"conflicts"`
}

type ConflictInspection struct {
	MergeTool string
	Scratch   string
	Explain   bool
}

func pendingReport(backend string) PendingConflicts {
	return PendingConflicts{backend, "asset_only", []PendingConflict{}}
}

func ListGitConflicts(ctx context.Context, dir string, inspection ConflictInspection) (PendingConflicts, error) {
	report := pendingReport("git")
	output, err := run(ctx, dir, "git", "ls-files", "--unmerged", "-z", "--", "Assets", "Packages")
	if err != nil {
		return report, err
	}
	type indexEntry struct{ object, mode string }
	paths := make(map[string][3]indexEntry)
	for _, line := range bytes.Split(output, []byte{0}) {
		if len(line) == 0 {
			continue
		}
		header, name, ok := strings.Cut(string(line), "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 {
			return report, fmt.Errorf("invalid Git unmerged index entry")
		}
		if !ValidDiffPath(name) {
			continue
		}
		hash, err := hex.DecodeString(fields[1])
		if err != nil || (len(hash) != 20 && len(hash) != 32) ||
			len(fields[2]) != 1 || fields[2][0] < '1' || fields[2][0] > '3' {
			return report, fmt.Errorf("invalid Git unmerged object or stage for %s", name)
		}
		stages := paths[name]
		i := fields[2][0] - '1'
		if stages[i].object != "" {
			return report, fmt.Errorf("duplicate Git unmerged stage for %s", name)
		}
		stages[i] = indexEntry{fields[1], fields[0]}
		paths[name] = stages
	}
	read := func(ctx context.Context, files []file, consume func(file, []byte) error) error {
		return readGitBlobs(ctx, dir, files, consume)
	}
	for _, name := range unionKeys(paths) {
		stages := paths[name]
		item := PendingConflict{Path: name, Sides: ConflictSides{stages[0].object, stages[1].object, stages[2].object}}
		var versions [3]*Version
		for i, stage := range stages {
			if stage.object != "" && stage.mode != "100644" && stage.mode != "100755" {
				item.Mergeability, item.Reason = "unsupported", "the Git index contains a non-regular file"
				break
			}
			versions[i] = pendingVersion("git", name, stage.object, read)
		}
		if item.Mergeability == "" {
			if err := inspection.inspect(ctx, &item, versions); err != nil {
				return report, err
			}
		}
		report.Conflicts = append(report.Conflicts, item)
	}
	return report, ctx.Err()
}

func pendingVersion(backend, name, revision string, read func(context.Context, []file, func(file, []byte) error) error) *Version {
	if revision == "" {
		return emptyVersion(backend, read)
	}
	return &Version{Identity: Identity{backend, revision}, files: map[string]file{name: {name, revision}}, read: read}
}

func (options ConflictInspection) inspect(ctx context.Context, item *PendingConflict, versions [3]*Version) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var trees [3]conflictTree
	for i, version := range versions {
		side, err := readConflictTree(ctx, version, item.Path)
		if errors.Is(err, errNonTextUnity) {
			item.Mergeability, item.Reason = "unsupported", "non-text Unity asset or Git LFS pointer"
			return nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			item.Mergeability, item.Reason = "unknown", err.Error()
			return nil
		}
		trees[i] = side
	}
	if !ValidUnityPath(item.Path) {
		item.Mergeability, item.Reason = "unsupported", "automatic merge analysis currently supports Prefab and Scene"
		return nil
	}

	analysis, err := explainConflictTrees(ctx, trees, item.Path)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		item.Mergeability, item.Reason = "unknown", err.Error()
		return nil
	}
	if options.Explain {
		item.Analysis = &analysis
	}
	switch {
	case !analysis.Base.Exists || !analysis.Ours.Exists || !analysis.Theirs.Exists:
		item.Mergeability, item.Reason = "needs_review", "a three-way merge side is absent"
	case analysis.HasConflicts:
		item.Mergeability, item.Reason = "needs_review", "overlapping serialized changes"
	case options.MergeTool == "":
		item.Mergeability, item.Reason = "unknown", "no UnityYAMLMerge verification requested"
	default:
		scratch, err := os.MkdirTemp(options.Scratch, "upipe-conflicts-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(scratch)
		result, err := previewMergeTrees(ctx, trees, analysis, item.Path, options.MergeTool, scratch)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		switch {
		case err != nil:
			item.Mergeability, item.Reason = "unknown", err.Error()
		case result.Status == "merged":
			item.Mergeability = "mergeable"
		default:
			item.Mergeability, item.Reason = "needs_review", "UnityYAMLMerge reported unresolved changes"
		}
	}
	return nil
}

func sortPendingConflicts(report *PendingConflicts) {
	slices.SortFunc(report.Conflicts, func(a, b PendingConflict) int { return strings.Compare(a.Path, b.Path) })
}
