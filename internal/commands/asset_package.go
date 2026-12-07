package commands

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/Kayungko/unity-pipe/internal/protocol"
	"github.com/Kayungko/unity-pipe/internal/unitypackage"
)

func AssetPackageInspectCommand() SubCommand {
	return SubCommand{
		Name:      "asset-package-inspect",
		Synopsis:  "list stored .unitypackage contents without Unity: upipe asset-package-inspect --file FILE",
		NoRuntime: true,
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe asset-package-inspect")
			file := flags.String("file", "", "path to the .unitypackage file")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr("asset-package-inspect: " + err.Error())
			}
			if len(rest) != 0 || !strings.EqualFold(filepath.Ext(*file), ".unitypackage") || rt.Opts.Timeout < 0 {
				return nil, usageErr("asset-package-inspect: provide a .unitypackage --file and a non-negative --timeout")
			}
			name, err := filepath.Abs(*file)
			if err != nil {
				return nil, usageErr("asset-package-inspect: invalid --file")
			}
			ctx, stop := assetDeadline(rt)
			defer stop()
			report, err := unitypackage.Inspect(ctx, name)
			if err == nil {
				return report, nil
			}
			if ctx.Err() == context.DeadlineExceeded {
				return nil, protocol.ErrTimeout(".unitypackage inspection timed out")
			}
			return nil, protocol.ErrCommandFailed(&protocol.ExecResponse{Error: err.Error()})
		},
	}
}

func AssetPackageExportCommand() SubCommand {
	return SubCommand{
		Name:     "asset-package-export",
		Synopsis: "export saved project assets: upipe asset-package-export --asset Assets/PATH [--asset PATH] --output FILE [--include-dependencies]",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe asset-package-export")
			assets := multiFlag{}
			flags.Var(&assets, "asset", "saved Unity asset or folder path (repeatable)")
			output := flags.String("output", "", "path for the new .unitypackage file")
			dependencies := flags.Bool("include-dependencies", false, "ask Unity to include asset dependencies")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr("asset-package-export: " + err.Error())
			}
			if len(rest) != 0 || len(assets) == 0 || !strings.EqualFold(filepath.Ext(*output), ".unitypackage") || rt.Opts.Timeout < 0 {
				return nil, usageErr("asset-package-export: provide --asset, a .unitypackage --output and a non-negative --timeout")
			}
			name, err := filepath.Abs(*output)
			if err != nil {
				return nil, usageErr("asset-package-export: invalid --output")
			}
			reply, err := rt.Client.Exec("export_asset_package", protocol.ExecOptions{
				Parameters: map[string]any{"assets": []string(assets), "output": name, "include_dependencies": *dependencies},
				Timeout:    rt.Opts.Timeout,
			})
			if err != nil {
				return nil, err
			}
			return protocol.UnwrapJSONString(reply.Result), nil
		},
	}
}
