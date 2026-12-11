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
		Synopsis: "watch source files and run filtered tests: upipe watch test --project-path DIR --unity PATH --filter NAME --output-dir DIR",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe watch")
			unity := flags.String("unity", "", "path to the Unity Editor executable")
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
			if *unity == "" || strings.TrimSpace(*filter) == "" || *output == "" || rt.Opts.ProjectPath == "" {
				return nil, usageErr("watch test: --unity, --project-path, --filter and --output-dir are required")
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
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			snapshot, err := readWatchFiles(ctx, rt.ProjectPath)
			if ctx.Err() != nil {
				return nil, protocol.ErrJobCancelled("test watch cancelled")
			}
			if err != nil {
				return nil, err
			}
			if err := os.Mkdir(directory, 0755); err != nil {
				return nil, usageErr("watch test: cannot create --output-dir: " + err.Error())
			}
			testArgs := []string{"--mode", *mode, "--filter=" + *filter, "--require-match"}
			return watchTests(ctx, rt, *unity, directory, *debounce, snapshot, testArgs)
		},
	}
}

func watchTests(ctx context.Context, rt *Runtime, unity, directory string, debounce time.Duration, files map[string]watchedFile, args []string) (any, error) {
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
		current, err := readWatchFiles(ctx, rt.ProjectPath)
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
		round, err := watchTestRound(ctx, rt, unity, directory, summary.Rounds+1, args)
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
	}
	err := protocol.ErrJobCancelled("test watch cancelled")
	err.Data = summary
	return nil, err
}

func watchTestRound(ctx context.Context, rt *Runtime, unity, directory string, number int, args []string) (*watchRound, error) {
	dir := filepath.Join(directory, fmt.Sprintf("round-%03d", number))
	if err := os.Mkdir(dir, 0755); err != nil {
		return nil, fmt.Errorf("create watch round directory: %w", err)
	}
	nunit := filepath.Join(dir, "nunit.xml")
	fmt.Fprintf(os.Stderr, "Starting test round %d. Reports: %s\n", number, dir)
	testArgs := append(append([]string{}, args...), "--nunit", nunit)
	data, testErr := runBatchEditorContext(ctx, rt, unity, filepath.Join(dir, "editor.log"), TestCommand(), testArgs, nil)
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
	fmt.Fprintf(os.Stderr, "Test round %d finished with exit %d. Reports: %s\n", number, round.ExitCode, dir)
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
			if !entry.Type().IsRegular() || !watchTestSource(name, entry.Name()) {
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
