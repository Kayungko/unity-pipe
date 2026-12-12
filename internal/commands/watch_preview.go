package commands

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func liveWatchCommand(kind string) SubCommand {
	name := "watch " + kind
	return SubCommand{Name: name, Synopsis: "run " + kind + " in a live project after a quiet period", Run: func(rt *Runtime, args []string) (any, error) {
		fs := newFlagSet("upipe " + name)
		config := fs.String("config", "", "JSON manifest")
		output := fs.String("output-dir", "", "new external reports directory")
		limit := fs.Int("max-rounds", 0, "stop after N rounds (0 watches continuously)")
		quiet := fs.Duration("debounce", 750*time.Millisecond, "quiet time after each change")
		confirm := fs.Bool("confirm", false, "allow executing the manifest on each change")
		attachShared(fs, rt.Opts)
		rest, err := parseArgs(fs, args)
		dir, pathErr := filepath.Abs(*output)
		if err != nil || pathErr != nil || len(rest) != 0 || !*confirm || *config == "" || *output == "" || rt.Opts.ProjectPath == "" {
			return nil, usageErr(name + ": supply --config --output-dir --project-path and --confirm")
		}
		if _, err := os.Stat(filepath.Join(rt.ProjectPath, "ProjectSettings", "ProjectVersion.txt")); err != nil {
			return nil, usageErr("missing Unity project")
		}
		var action liveAction
		if kind == "workflow" {
			action, err = prepareWorkflow(*config, dir, rt.ProjectPath, false)
		} else {
			action, err = prepareLivePreview(*config, dir)
		}
		if err != nil {
			return nil, usageErr(name + ": " + err.Error())
		}
		return watchProject(rt, dir, *quiet, true, *limit, func(ctx context.Context, round string) (any, error) {
			return action(ctx, rt, round)
		})
	}}
}

type liveAction func(context.Context, *Runtime, string) (any, error)
type liveCase struct {
	previewBatchCase
	Asset string `json:"asset"`
	Kind  string `json:"replacementKind,omitempty"`
}

func prepareLivePreview(config, output string) (liveAction, error) {
	full, err := filepath.Abs(config)
	if err != nil {
		return nil, err
	}
	var manifest struct {
		PlayerExe string     `json:"playerExe"`
		Cases     []liveCase `json:"cases"`
	}
	if err := decodeManifest(full, &manifest); err != nil {
		return nil, err
	}
	spec := previewBatchConfig{PlayerExe: manifest.PlayerExe, reusePlayer: true}
	for i, item := range manifest.Cases {
		if item.BundleDir != "" || !strings.HasPrefix(item.Asset, "Assets/") || strings.Contains(item.Asset, "\\") || filepath.ToSlash(filepath.Clean(item.Asset)) != item.Asset ||
			(item.Kind != "" && item.Kind != "material" && item.Kind != "sprite") || (item.Kind == "") != (item.Node == "") {
			return nil, fmt.Errorf("case %d: use a project asset under Assets/ instead of bundleDir, and replacementKind only with node", i+1)
		}
		item.BundleDir = filepath.Join(output, fmt.Sprintf("bundle-%03d", i+1))
		spec.Cases = append(spec.Cases, item.previewBatchCase)
	}
	spec, err = preparePreviewBatch(spec, full, output)
	if err != nil {
		return nil, err
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return nil, fmt.Errorf("live preview requires Windows x64")
	}
	if _, err := resolveIL2CPPPlayer(spec.PlayerExe); err != nil {
		return nil, err
	}
	return func(ctx context.Context, rt *Runtime, dir string) (any, error) {
		local, client := *rt, *rt.Client
		client.Context = ctx
		local.Client = &client
		if _, err := RecompileCommand().Run(&local, nil); err != nil {
			return nil, err
		}
		if _, err := waitReadyCommand().Run(&local, nil); err != nil {
			return nil, err
		}
		for i, item := range manifest.Cases {
			args := []string{"--asset", item.Asset, "--output-dir", filepath.Join(dir, fmt.Sprintf("bundle-%03d", i+1)), "--confirm", "--replacement-kind=" + item.Kind}
			if _, err := previewPackCommand().Run(&local, args); err != nil {
				return nil, err
			}
		}
		batch := spec
		batch.Cases = append([]previewBatchCase(nil), spec.Cases...)
		for i, item := range batch.Cases {
			batch.Cases[i].BundleDir = filepath.Join(dir, filepath.Base(item.BundleDir))
		}
		captures := filepath.Join(dir, "captures")
		if err := os.Mkdir(captures, 0755); err != nil {
			return nil, err
		}
		return runPreviewBatch(ctx, batch, captures, rt.Opts.Timeout, true)
	}, nil
}
