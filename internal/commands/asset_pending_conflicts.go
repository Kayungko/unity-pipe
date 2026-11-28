package commands

import (
	"os"
	"path/filepath"

	"github.com/Kayungko/unity-pipe/internal/assetversion"
)

func AssetConflictsCommand() SubCommand {
	return SubCommand{
		Name: "asset-conflicts", NoRuntime: true,
		Synopsis: "list unresolved Unity assets from the Git index or P4 workspace",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe asset-conflicts")
			explain := fs.Bool("explain", false, "include three-way Prefab or Scene field details")
			tool := fs.String("unity-yaml-merge", "", "verify mergeable candidates using this UnityYAMLMerge executable")
			source := attachAssetSource(fs)
			fs.Lookup("p4-root").Usage = "exact depot root mapped to the selected project directory"
			attachShared(fs, rt.Opts)
			rest, err := parseArgs(fs, args)
			if err != nil {
				return nil, err
			}
			if len(rest) != 0 || rt.Opts.ProjectPath == "" {
				return nil, usageErr("asset-conflicts: specify --project-path and no positional arguments")
			}
			if err := source.validate(); err != nil {
				return nil, err
			}
			inspection := assetversion.ConflictInspection{Explain: *explain}
			project, err := filepath.Abs(rt.Opts.ProjectPath)
			if err != nil {
				return nil, usageErr("asset-conflicts: invalid --project-path")
			}
			if *tool != "" {
				inspection.MergeTool, err = filepath.Abs(*tool)
				if err != nil {
					return nil, usageErr("asset-conflicts: invalid --unity-yaml-merge path")
				}
				if info, err := os.Stat(inspection.MergeTool); err != nil || !info.Mode().IsRegular() {
					return nil, usageErr("asset-conflicts: --unity-yaml-merge must name an existing executable file")
				}
				inspection.Scratch, err = mergeOutputParent(os.TempDir(), project)
				if err != nil {
					return nil, usageErr("asset-conflicts: " + err.Error())
				}
			}
			ctx, cancel := assetDeadline(rt)
			defer cancel()
			var result assetversion.PendingConflicts
			if source.p4.Root != "" {
				result, err = assetversion.ListP4Conflicts(ctx, project, source.p4, inspection)
			} else {
				result, err = assetversion.ListGitConflicts(ctx, project, inspection)
			}
			if err != nil {
				return nil, assetError(ctx, err)
			}
			return result, nil
		},
	}
}
