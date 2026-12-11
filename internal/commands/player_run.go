package commands

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func PlayerRunCommand() SubCommand {
	return SubCommand{
		Name:      "player-run",
		NoRuntime: true,
		Synopsis:  "start an existing Windows IL2CPP Development Player and capture its startup scene",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe player-run")
			executable := flags.String("player-exe", "", "existing Windows IL2CPP Development Player executable")
			output := flags.String("output-dir", "", "new directory outside the Player build for the log and startup screenshot")
			readiness := attachBuildRunReadiness(flags)
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr("player-run: " + err.Error())
			}
			if len(rest) != 0 || *executable == "" || *output == "" {
				return nil, usageErr("player-run: provide --player-exe and --output-dir")
			}
			if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
				return nil, usageErr("player-run: Windows x64 host required")
			}
			if rt.Opts.Timeout < 0 || !strings.EqualFold(filepath.Ext(*executable), ".exe") {
				return nil, usageErr("player-run: provide an .exe and a non-negative --timeout")
			}
			if err := readiness.validate(); err != nil {
				return nil, usageErr("player-run: " + err.Error())
			}

			playerPath, err := filepath.Abs(*executable)
			if err != nil {
				return nil, usageErr("player-run: invalid --player-exe: " + err.Error())
			}
			directory, err := filepath.Abs(*output)
			if err != nil {
				return nil, usageErr("player-run: invalid --output-dir: " + err.Error())
			}
			result := buildRunResult{Stage: "preflight", PlayerPath: playerPath, OutputDir: directory}
			canonical, err := resolveIL2CPPPlayer(playerPath)
			if err != nil {
				failure := batchErr("PlayerArtifactUnavailable", err.Error())
				failure.Data = result
				return nil, failure
			}
			result.PlayerPath = canonical
			if err := validatePlayerOutput(directory, filepath.Dir(canonical)); err != nil {
				return nil, usageErr("player-run: " + err.Error())
			}
			if err := os.Mkdir(directory, 0755); err != nil {
				return nil, usageErr("player-run: cannot create --output-dir: " + err.Error())
			}

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			budget := rt.Opts.Timeout
			if budget == 0 {
				budget = time.Minute
			}
			result.Stage = "player"
			if *readiness != (buildRunReadiness{}) {
				result.Readiness = readiness
			}
			if err := captureBuiltPlayer(ctx, &result, budget); err != nil {
				failure := *protocol.AsUpipeError(err)
				failure.Data = result
				return nil, &failure
			}
			return result, nil
		},
	}
}

func resolveIL2CPPPlayer(executable string) (string, error) {
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return "", fmt.Errorf("could not find the Player executable %s: %w", executable, err)
	}
	directory := filepath.Dir(resolved)
	dataDir := strings.TrimSuffix(resolved, filepath.Ext(resolved)) + "_Data"
	for _, artifact := range []string{
		resolved,
		filepath.Join(directory, "UnityPlayer.dll"),
		filepath.Join(directory, "GameAssembly.dll"),
		filepath.Join(dataDir, "il2cpp_data", "Metadata", "global-metadata.dat"),
	} {
		info, err := os.Stat(artifact)
		if err != nil {
			return "", fmt.Errorf("Windows IL2CPP Player artifact %s is unavailable: %w", artifact, err)
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("Windows IL2CPP Player artifact must be a file: %s", artifact)
		}
	}
	return resolved, nil
}

func validatePlayerOutput(output, buildDirectory string) error {
	parent, err := filepath.EvalSymlinks(filepath.Dir(output))
	if err != nil {
		return fmt.Errorf("could not resolve the output directory's parent: %w", err)
	}
	relative, err := filepath.Rel(buildDirectory, parent)
	if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("--output-dir must be outside the Player build directory")
	}
	return nil
}
