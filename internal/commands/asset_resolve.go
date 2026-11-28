package commands

import (
	"context"
	"encoding/hex"
	"os"
	"path/filepath"

	"github.com/Kayungko/unity-pipe/internal/assetversion"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func AssetResolveCommand() SubCommand {
	return SubCommand{
		Name: "asset-resolve", NoRuntime: true,
		Synopsis: "preview or explicitly apply one unresolved Git Prefab or Scene",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe asset-resolve")
			method := fs.String("method", "merge", "resolution method: merge, ours or theirs")
			tool := fs.String("unity-yaml-merge", "", "UnityYAMLMerge executable for the merge method")
			confirm := fs.Bool("confirm", false, "apply the resolution identified by --plan")
			dryRun := fs.Bool("dry-run", false, "preview without changing the worktree or Git index (default)")
			plan := fs.String("plan", "", "planId from the preview")
			attachShared(fs, rt.Opts)
			paths, err := parseArgs(fs, args)
			if err != nil {
				return nil, err
			}
			if len(paths) != 1 || !assetversion.ValidUnityPath(paths[0]) || rt.Opts.ProjectPath == "" {
				return nil, usageErr("asset-resolve: specify --project-path and one project-relative .prefab or .unity path")
			}
			if *method != "merge" && *method != "ours" && *method != "theirs" {
				return nil, usageErr("asset-resolve: --method must be merge, ours or theirs")
			}
			if *confirm {
				id, err := hex.DecodeString(*plan)
				if *dryRun || err != nil || len(id) != 32 {
					return nil, usageErr("asset-resolve: --confirm requires --plan from the preview and excludes --dry-run")
				}
			} else if *plan != "" {
				return nil, usageErr("asset-resolve: --plan requires --confirm")
			}

			project, err := filepath.Abs(rt.Opts.ProjectPath)
			if err != nil {
				return nil, usageErr("asset-resolve: invalid --project-path")
			}
			opts := assetversion.GitResolutionOptions{Method: *method, PlanID: *plan}
			if *method == "merge" {
				opts.MergeTool, err = filepath.Abs(*tool)
				if err != nil || *tool == "" {
					return nil, usageErr("asset-resolve: merge requires --unity-yaml-merge")
				}
				if info, err := os.Stat(opts.MergeTool); err != nil || !info.Mode().IsRegular() {
					return nil, usageErr("asset-resolve: --unity-yaml-merge must name an existing executable file")
				}
				opts.Scratch, err = mergeOutputParent(os.TempDir(), project)
				if err != nil {
					return nil, usageErr("asset-resolve: " + err.Error())
				}
			}
			ctx, cancel := assetDeadline(rt)
			defer cancel()
			result, err := assetversion.ResolveGitConflict(ctx, project, paths[0], opts)
			if err != nil {
				if ctx.Err() == context.DeadlineExceeded {
					failure := protocol.ErrTimeout(err.Error())
					failure.Data = result
					return nil, failure
				}
				return nil, &protocol.UpipeError{Code: protocol.ExitCommandFailed,
					Kind: "CommandFailed", Message: err.Error(), Data: result}
			}
			return result, nil
		},
	}
}
