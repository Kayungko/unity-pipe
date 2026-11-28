package assetversion

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type pendingResolve struct {
	kind, base, incoming string
}

type p4PendingFile struct {
	depot, local, change, action, fileType string
	resolves                               []pendingResolve
}

func ListP4Conflicts(ctx context.Context, project string, options P4Options, inspection ConflictInspection) (PendingConflicts, error) {
	report := pendingReport("p4")
	where, err := options.records(ctx, "where", options.Root+"/...")
	if err != nil {
		return report, err
	}
	if len(where) != 1 || where[0].DepotFile != options.Root+"/..." ||
		!sameWorkPath(project, strings.TrimSuffix(filepath.ToSlash(where[0].Path), "/...")) {
		return report, fmt.Errorf("the selected P4 depot root does not map to --project-path")
	}
	for _, dir := range []string{"Assets", "Packages"} {
		files, err := options.pendingFiles(ctx, options.Root+"/"+dir+"/...")
		if err != nil {
			return report, err
		}
		for _, file := range files {
			if err := ctx.Err(); err != nil {
				return report, err
			}
			relative, within := strings.CutPrefix(file.depot, options.Root+"/")
			name, decodeErr := url.PathUnescape(relative)
			if !within || decodeErr != nil || !safeProjectPath(name) || strings.ContainsRune(name, '�') {
				return report, fmt.Errorf("unexpected P4 unresolved asset path")
			}
			if !ValidDiffPath(name) {
				continue
			}
			item := PendingConflict{Path: name, P4Change: file.change, P4Action: file.action}
			for _, resolve := range file.resolves {
				item.P4ResolveTypes = append(item.P4ResolveTypes, resolve.kind)
			}
			if err := inspectP4Pending(ctx, project, options, inspection, &item, file); err != nil {
				return report, err
			}
			report.Conflicts = append(report.Conflicts, item)
		}
	}
	sortPendingConflicts(&report)
	return report, ctx.Err()
}

func sameWorkPath(expected, actual string) bool {
	if !filepath.IsAbs(actual) {
		return false
	}
	rel, err := filepath.Rel(expected, actual)
	return err == nil && rel == "."
}

func (p P4Options) pendingFiles(ctx context.Context, scope string) ([]p4PendingFile, error) {
	output, err := p.raw(ctx, "-Mj", "-ztag", "fstat", "-Ru", "-Or", scope)
	if err != nil {
		return nil, err
	}
	return parseP4PendingFiles(output)
}

func parseP4PendingFiles(output string) ([]p4PendingFile, error) {
	decoder := json.NewDecoder(strings.NewReader(output))
	var files []p4PendingFile
	for {
		var fields map[string]json.RawMessage
		if err := decoder.Decode(&fields); errors.Is(err, io.EOF) {
			return files, nil
		} else if err != nil {
			return nil, fmt.Errorf("invalid P4 unresolved fstat response: %w", err)
		}
		if raw, present := fields["severity"]; present {
			var severity, generic int
			if json.Unmarshal(raw, &severity) != nil || json.Unmarshal(fields["generic"], &generic) != nil ||
				severity != 2 || generic != 17 {
				return nil, fmt.Errorf("P4 unresolved fstat returned diagnostic %d/%d", severity, generic)
			}
			continue
		}
		tag := func(name string) string {
			var value string
			_ = json.Unmarshal(fields[name], &value)
			return value
		}
		if _, ok := fields["unresolved"]; tag("depotFile") == "" || !ok {
			return nil, fmt.Errorf("P4 fstat did not identify an unresolved client file")
		}
		file := p4PendingFile{
			depot: tag("depotFile"), local: tag("clientFile"), change: tag("change"),
			action: tag("action"), fileType: tag("type"),
		}
		var indexes []int
		for key := range fields {
			suffix, ok := strings.CutPrefix(key, "resolveAction")
			if !ok || tag(key) != "unresolved" {
				continue
			}
			index, err := strconv.Atoi(suffix)
			if err != nil || index < 0 {
				return nil, fmt.Errorf("invalid P4 resolve index")
			}
			indexes = append(indexes, index)
		}
		slices.Sort(indexes)
		for _, index := range indexes {
			i := strconv.Itoa(index)
			file.resolves = append(file.resolves, pendingResolve{
				kind:     tag("resolveType" + i),
				base:     p4ResolveRevision(tag("resolveBaseFile"+i), tag("resolveBaseRev"+i)),
				incoming: p4ResolveRevision(tag("resolveFromFile"+i), tag("resolveEndFromRev"+i)),
			})
		}
		files = append(files, file)
	}
}

func p4ResolveRevision(name, revision string) string {
	if !ValidP4Root(name) || !ValidChangelist(revision) {
		return ""
	}
	return name + "#" + revision
}

func inspectP4Pending(ctx context.Context, project string, options P4Options, inspection ConflictInspection, item *PendingConflict, pending p4PendingFile) error {
	item.Mergeability = "unknown"
	expected := filepath.Join(project, filepath.FromSlash(item.Path))
	if !sameWorkPath(expected, pending.local) {
		item.Reason = "the P4 client file does not map to the asset in this project"
		return nil
	}
	if strings.HasPrefix(pending.fileType, "binary") || strings.HasPrefix(pending.fileType, "ubinary") {
		item.Mergeability, item.Reason = "unsupported", "P4 reports a binary pending asset"
		return nil
	}
	if len(pending.resolves) != 1 {
		item.Reason = "the file does not have exactly one pending resolve record"
		return nil
	}
	resolve := pending.resolves[0]
	item.Sides.Base, item.Sides.Theirs = resolve.base, resolve.incoming
	if resolve.kind != "content" {
		item.Mergeability, item.Reason = "needs_review", "P4 requires a "+resolve.kind+" resolve"
		return nil
	}
	if resolve.base == "" || resolve.incoming == "" {
		item.Reason = "P4 did not return exact base and incoming file revisions"
		return nil
	}

	realProject, err := filepath.EvalSymlinks(project)
	if err != nil {
		return err
	}
	realFile, err := filepath.EvalSymlinks(expected)
	if err != nil || !sameWorkPath(filepath.Join(realProject, filepath.FromSlash(item.Path)), realFile) {
		item.Reason = "the current P4 client file is missing or redirects outside its asset path"
		return nil
	}
	info, err := os.Stat(realFile)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		item.Reason = "the current P4 client file cannot be read as a regular Unity asset"
		return nil
	}
	ours, err := readMergeOutput(realFile, maxFileBytes)
	if err != nil || len(ours) > maxFileBytes {
		item.Reason = "the current P4 client file could not be read"
		return nil
	}
	item.Sides.Ours = fmt.Sprintf("workspace:sha256:%x", sha256.Sum256(ours))
	local := func(_ context.Context, refs []file, consume func(file, []byte) error) error {
		for _, ref := range refs {
			if err := consume(ref, ours); err != nil {
				return err
			}
		}
		return nil
	}
	versions := [3]*Version{
		pendingVersion("p4", item.Path, resolve.base, options.read),
		pendingVersion("p4", item.Path, item.Sides.Ours, local),
		pendingVersion("p4", item.Path, resolve.incoming, options.read),
	}
	return inspection.inspect(ctx, item, versions)
}
