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
		Synopsis: "check a Unity Git revision, submitted P4 changelist or P4 shelf for CI",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe repo-check")
			at := fs.String("at", "", "Git revision (default HEAD) or submitted P4 changelist")
			base := fs.String("base", "", "compare with a Git revision or submitted P4 changelist and block on new findings")
			shelved := fs.String("shelved", "", "check a P4 shelved changelist against the required submitted --base")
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
			var atSpecified, baseSpecified, shelfSpecified bool
			fs.Visit(func(f *flag.Flag) {
				switch f.Name {
				case "at":
					atSpecified = true
				case "base":
					baseSpecified = true
				case "shelved":
					shelfSpecified = true
				}
			})
			if baseSpecified {
				if strings.TrimSpace(*base) == "" {
					return nil, usageErr("repo-check: --base must specify a revision")
				}
			}
			target := *at
			if shelfSpecified {
				if source.p4.Root == "" || !baseSpecified || atSpecified {
					return nil, usageErr("repo-check: --shelved requires --p4-root and --base, and cannot be combined with --at")
				}
				target = *shelved
			} else if target == "" && source.p4.Root == "" {
				target = "HEAD"
			}
			revisions := []string{target}
			if baseSpecified {
				revisions = append(revisions, *base)
			}
			if err := source.validate(revisions...); err != nil {
				return nil, err
			}
			ctx, cancel := assetDeadline(rt)
			defer cancel()
			project := rt.Opts.ProjectPath
			var report assetversion.RepoCheckResult
			if shelfSpecified {
				report, err = inspectShelvedRepository(ctx, source.p4, project, target, *base, *minSize<<20)
			} else {
				report, err = inspectRepository(ctx, rt, source, target, *minSize<<20)
			}
			if err != nil {
				return nil, assetError(ctx, err)
			}
			if baseSpecified && !shelfSpecified {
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

func inspectShelvedRepository(ctx context.Context, options assetversion.P4Options, project, change, base string, minBytes int64) (assetversion.RepoCheckResult, error) {
	baseline, shelf, err := openP4ShelfComparison(ctx, options, base, change)
	if err != nil {
		return assetversion.RepoCheckResult{}, err
	}
	report, err := shelf.CheckRepository(ctx, project, minBytes)
	if err != nil {
		return report, err
	}
	before, err := baseline.CheckRepository(ctx, project, minBytes)
	if err != nil {
		return report, err
	}
	if err := shelf.Verify(ctx); err != nil {
		return report, err
	}
	report.CompareBaseline(before)
	report.Shelf = &shelf.Source
	return report, nil
}

func openP4ShelfComparison(ctx context.Context, options assetversion.P4Options, base, change string) (*assetversion.Version, *assetversion.P4Shelf, error) {
	baseline, err := assetversion.OpenP4Project(ctx, options, base)
	if err != nil {
		return nil, nil, err
	}
	shelf, err := assetversion.OpenP4Shelf(ctx, options, baseline, change)
	return baseline, shelf, err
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
