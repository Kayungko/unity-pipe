package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

const watchInterval = 250 * time.Millisecond

type watchSummary struct {
	OutputDirectory string      `json:"outputDirectory"`
	Rounds          int         `json:"rounds"`
	Passed          int         `json:"passed"`
	Failed          int         `json:"failed"`
	Cancelled       int         `json:"cancelled"`
	LastRound       *watchRound `json:"lastRound,omitempty"`
}

type watchRound struct {
	Number   int                  `json:"round"`
	ExitCode int                  `json:"exitCode"`
	NUnit    string               `json:"nunit,omitempty"`
	Data     any                  `json:"data,omitempty"`
	Error    *protocol.UpipeError `json:"error,omitempty"`
}

func WatchCommand() SubCommand {
	return SubCommand{
		Name:     "watch",
		Synopsis: "watch preview with a live Editor, or run filtered tests: upipe watch test --project-path DIR --unity PATH --filter NAME --output-dir DIR",
		Run: func(rt *Runtime, args []string) (any, error) {
			if len(args) > 0 && (args[0] == "preview" || args[0] == "workflow") {
				return liveWatchCommand(args[0]).Run(rt, args[1:])
			}
			flags := newFlagSet("upipe watch")
			unity := flags.String("unity", "", "path to the Unity Editor executable")
			assets := flags.Bool("assets", false, "include saved visual assets")
			limit := flags.Int("max-rounds", 0, "stop after N rounds, 0 watches continuously")
			affected := flags.Bool("affected", false, "select affected tests from revision snapshots")
			source := attachAssetSource(flags)
			from := flags.String("from", "", "base revision")
			to := flags.String("to", "", "target revision")
			filter := flags.String("filter", "", "test name filter (case-insensitive partial match)")
			mode := flags.String("mode", "editor", "editor | playmode | all")
			output := flags.String("output-dir", "", "new directory for per-round Editor logs, NUnit XML and JSON results")
			debounce := flags.Duration("debounce", 750*time.Millisecond, "quiet time after the last observed source change")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr("watch: " + err.Error())
			}
			if len(rest) != 1 || rest[0] != "test" {
				return nil, usageErr("watch: expected the 'test' subcommand")
			}
			if *unity == "" || (*affected == (strings.TrimSpace(*filter) != "")) || (!*affected && (*from != "" || *to != "" || source.p4.Root != "" || source.p4.Port != "" || source.p4.Client != "" || source.p4.User != "")) || *output == "" || rt.Opts.ProjectPath == "" {
				return nil, usageErr("watch test: --unity, --project-path, one of --filter or --affected --from REV --to REV, and --output-dir are required")
			}
			if *debounce <= 0 || rt.Opts.Timeout < 0 {
				return nil, usageErr("watch test: durations must be positive (zero timeout uses the default)")
			}
			if *mode != "editor" && *mode != "playmode" && *mode != "all" {
				return nil, usageErr("watch test: --mode must be editor, playmode or all")
			}
			if info, err := os.Stat(*unity); err != nil || !info.Mode().IsRegular() {
				return nil, usageErr("watch test: --unity must point to a Unity Editor executable")
			}
			if _, err := os.Stat(filepath.Join(rt.ProjectPath, "ProjectSettings", "ProjectVersion.txt")); err != nil {
				return nil, usageErr("watch test: --project-path must contain a Unity project")
			}
			directory, err := filepath.Abs(*output)
			if err != nil {
				return nil, usageErr("watch test: invalid --output-dir: " + err.Error())
			}
			args = []string{"--mode", *mode, "--require-match"}
			if *affected {
				if err := source.validate(*from, *to); err != nil {
					return nil, err
				}
				args = append(args, "--affected", "--from="+*from, "--to="+*to)
				if source.p4.Root != "" {
					args = append(args, "--p4-root="+source.p4.Root, "--p4-ops="+source.p4.Script, "--p4-port="+source.p4.Port, "--p4-user="+source.p4.User, "--p4-client="+source.p4.Client)
				}
			} else {
				args = append(args, "--filter="+*filter)
			}
			return watchProject(rt, directory, *debounce, *assets, *limit, func(ctx context.Context, dir string) (any, error) {
				testArgs := append(append([]string{}, args...), "--nunit", filepath.Join(dir, "nunit.xml"))
				return runBatchEditorContext(ctx, rt, *unity, filepath.Join(dir, "editor.log"), TestCommand(), testArgs, nil)
			})
		}}
}

type roundAction func(context.Context, string) (any, error)

func watchProject(rt *Runtime, directory string, debounce time.Duration, assets bool, limit int, run roundAction) (any, error) {
	if limit < 0 || debounce <= 0 || rt.Opts.Timeout < 0 {
		return nil, usageErr("watch: invalid debounce, timeout or round limit")
	}
	if rel, err := filepath.Rel(rt.ProjectPath, directory); err == nil && filepath.IsLocal(rel) && assets {
		return nil, usageErr("watch: put output outside the project")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	files, err := scanWatchFiles(ctx, rt.ProjectPath, assets)
	if ctx.Err() != nil {
		return nil, protocol.ErrJobCancelled("watch cancelled")
	}
	if err != nil {
		return nil, err
	}
	if err := os.Mkdir(directory, 0755); err != nil {
		return nil, usageErr("watch: cannot create --output-dir: " + err.Error())
	}
	summary := watchSummary{OutputDirectory: directory}
	state := watchChanges{files: files}
	fmt.Fprintf(os.Stderr, "Watching %s for Unity source changes. Reports: %s\n", rt.ProjectPath, directory)
	tick := time.NewTicker(watchInterval)
	defer tick.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			continue
		case <-tick.C:
		}
		current, err := scanWatchFiles(ctx, rt.ProjectPath, assets)
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			return nil, err
		}
		if !state.ready(current, time.Now(), debounce) {
			continue
		}

		// Keep rounds sequential. The next scan compares against the state
		// consumed here, so saves during a round can schedule the next one.
		round, err := watchOneRound(ctx, directory, summary.Rounds+1, run)
		if err != nil {
			return nil, err
		}
		summary.Rounds++
		summary.LastRound = round
		switch round.ExitCode {
		case protocol.ExitOK:
			summary.Passed++
		case protocol.ExitJobCancelled:
			summary.Cancelled++
		default:
			summary.Failed++
		}
		if limit > 0 && summary.Rounds >= limit {
			if round.Error != nil {
				failure := *round.Error
				failure.Data = summary
				return nil, &failure
			}
			return summary, nil
		}
	}
	failure := protocol.ErrJobCancelled("watch cancelled")
	failure.Data = summary
	return nil, failure
}

func watchOneRound(ctx context.Context, directory string, number int, run roundAction) (*watchRound, error) {
	dir := filepath.Join(directory, fmt.Sprintf("round-%03d", number))
	if err := os.Mkdir(dir, 0755); err != nil {
		return nil, fmt.Errorf("create watch round directory: %w", err)
	}
	nunit := filepath.Join(dir, "nunit.xml")
	fmt.Fprintf(os.Stderr, "Starting round %d. Reports: %s\n", number, dir)
	data, testErr := run(ctx, dir)
	round := &watchRound{Number: number, Data: data}
	if testErr != nil {
		round.Error = protocol.AsUpipeError(testErr)
		round.ExitCode = round.Error.Code
	}
	if _, err := os.Stat(nunit); err == nil {
		round.NUnit = nunit
	}
	body, err := json.MarshalIndent(round, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode watch round result: %w", err)
	}
	staged := filepath.Join(dir, ".result.tmp")
	defer os.Remove(staged)
	if err := os.WriteFile(staged, append(body, '\n'), 0600); err != nil {
		return nil, fmt.Errorf("write watch round result: %w", err)
	}
	if err := os.Rename(staged, filepath.Join(dir, "result.json")); err != nil {
		return nil, fmt.Errorf("publish watch round result: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Round %d finished with exit %d. Reports: %s\n", number, round.ExitCode, dir)
	return round, nil
}

type watchedFile struct {
	modified time.Time
	size     int64
}

type watchChanges struct {
	files     map[string]watchedFile
	changedAt time.Time
}

func (state *watchChanges) ready(files map[string]watchedFile, now time.Time, quiet time.Duration) bool {
	if !maps.Equal(state.files, files) {
		state.files = files
		state.changedAt = now
		return false
	}
	if state.changedAt.IsZero() || now.Sub(state.changedAt) < quiet {
		return false
	}
	state.changedAt = time.Time{}
	return true
}

func readWatchFiles(ctx context.Context, project string) (map[string]watchedFile, error) {
	return scanWatchFiles(ctx, project, false)
}
func scanWatchFiles(ctx context.Context, project string, assets bool) (map[string]watchedFile, error) {
	files := make(map[string]watchedFile)
	for _, name := range []string{"Assets", "Packages"} {
		root := filepath.Join(project, name)
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if os.IsNotExist(err) {
				return nil // saves can briefly remove a file before replacing it
			}
			if err != nil {
				return err
			}
			if !entry.Type().IsRegular() || !(watchTestSource(name, entry.Name()) || assets && watchVisualAsset(entry.Name())) {
				return nil
			}
			info, err := entry.Info()
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			files[path] = watchedFile{modified: info.ModTime(), size: info.Size()}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("scan Unity sources under %s: %w", root, err)
		}
	}
	return files, nil
}

func watchTestSource(root, name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".cs", ".asmdef", ".asmref", ".rsp":
		return true
	}
	return root == "Packages" && (name == "manifest.json" || name == "package.json")
}

func watchVisualAsset(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".unity", ".prefab", ".asset", ".mat", ".shader", ".shadergraph", ".png", ".jpg", ".jpeg", ".psd", ".tga", ".anim", ".controller", ".fbx", ".spriteatlas", ".meta":
		return true
	}
	return false
}
