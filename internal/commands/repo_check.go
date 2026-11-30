package commands

import (
	"context"
	"flag"
	"strings"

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
			base := fs.String("base", "", "compare with a Git revision or submitted P4 changelist and block on new findings")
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
			revisions := []string{*at}
			baseSpecified := false
			fs.Visit(func(f *flag.Flag) { baseSpecified = baseSpecified || f.Name == "base" })
			if baseSpecified {
				if strings.TrimSpace(*base) == "" {
					return nil, usageErr("repo-check: --base must specify a revision")
				}
				revisions = append(revisions, *base)
			}
			if err := source.validate(revisions...); err != nil {
				return nil, err
			}
			ctx, cancel := assetDeadline(rt)
			defer cancel()
			report, err := inspectRepository(ctx, rt, source, *at, *minSize<<20)
			if err != nil {
				return nil, assetError(ctx, err)
			}
			if baseSpecified {
				baseline, err := inspectRepository(ctx, rt, source, *base, *minSize<<20)
				if err != nil {
					return nil, assetError(ctx, err)
				}
				report.CompareBaseline(baseline)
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

func inspectRepository(ctx context.Context, rt *Runtime, source *assetSourceFlags, revision string, minBytes int64) (assetversion.RepoCheckResult, error) {
	var snapshot *assetversion.Version
	var err error
	project := rt.Opts.ProjectPath
	if source.p4.Root != "" {
		snapshot, err = assetversion.OpenP4Project(ctx, source.p4, revision)
	} else {
		snapshot, err = assetversion.OpenGitProject(ctx, project, revision)
	}
	if err != nil {
		return assetversion.RepoCheckResult{}, err
	}
	return snapshot.CheckRepository(ctx, project, minBytes)
}
