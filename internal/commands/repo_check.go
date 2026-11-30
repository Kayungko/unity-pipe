package commands

import (
	"github.com/Kayungko/unity-pipe/internal/assetversion"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func RepoCheckCommand() SubCommand {
	return SubCommand{
		Name: "repo-check", NoRuntime: true,
		Synopsis: "check a Unity Git revision or submitted P4 changelist for CI",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe repo-check")
			at := fs.String("at", "", "Git revision (default HEAD) or submitted P4 changelist")
			fail := fs.String("fail-on", "error", "blocking severity: none, error or warning")
			minSize := fs.Int64("lfs-min-mib", 50, "warn about Git assets at or above this size without an LFS filter (MiB)")
			source := attachAssetSource(fs)
			attachShared(fs, rt.Opts)
			rest, err := parseArgs(fs, args)
			if err != nil {
				return nil, err
			}
			if len(rest) > 0 || rt.Opts.ProjectPath == "" {
				return nil, usageErr("repo-check: specify --project-path and no positional arguments")
			}
			if *fail != "none" && *fail != "error" && *fail != "warning" {
				return nil, usageErr("repo-check: --fail-on must be none, error or warning")
			}
			if *minSize < 1 || *minSize > (1<<43)-1 {
				return nil, usageErr("repo-check: --lfs-min-mib must be a positive MiB value")
			}
			if *at == "" && source.p4.Root == "" {
				*at = "HEAD"
			}
			if err := source.validate(*at); err != nil {
				return nil, err
			}
			ctx, cancel := assetDeadline(rt)
			defer cancel()
			var snapshot *assetversion.Version
			if source.p4.Root != "" {
				snapshot, err = assetversion.OpenP4Project(ctx, source.p4, *at)
			} else {
				snapshot, err = assetversion.OpenGitProject(ctx, rt.Opts.ProjectPath, *at)
			}
			if err != nil {
				return nil, assetError(ctx, err)
			}
			report, err := snapshot.CheckRepository(ctx, rt.Opts.ProjectPath, *minSize<<20)
			if err != nil {
				return nil, assetError(ctx, err)
			}
			report.ApplyThreshold(*fail)
			if report.Blocked {
				return nil, &protocol.UpipeError{Code: protocol.ExitCommandFailed,
					Kind: "CommandFailed", Message: "repository check has findings at the blocking severity", Data: report}
			}
			return report, nil
		},
	}
}
