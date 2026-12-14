package commands

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func runPlayerSequence(parent context.Context, rt *Runtime, dir, exe string, plan []sequenceStep, screen bool) (data any, err error) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return nil, usageErr("workflow sequence requires Windows x64")
	}
	path, err := filepath.Abs(exe)
	if err != nil {
		return nil, err
	}
	path, err = resolveIL2CPPPlayer(path)
	if err != nil {
		return nil, batchErr("PlayerArtifactUnavailable", err.Error())
	}
	if err := validatePlayerOutput(dir, filepath.Dir(path)); err != nil {
		return nil, err
	}
	release, err := reservePlayerDirectory(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer release()
	archive, err := newSequenceArchive(filepath.Join(dir, "report"), true)
	if err != nil {
		return nil, err
	}
	// Unity resets its working directory to the executable directory on Windows.
	source, err := PlayerPortFileSource(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	budget := rt.Opts.Timeout
	if budget == 0 {
		budget = time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	archive.requireScreen = screen
	var player *batchEditor
	if screen {
		player, err = startScreenPlayer(path, dir)
	} else {
		cmd := exec.Command(path, "-batchmode", "-force-d3d11", "-logFile", filepath.Join(dir, "player.log"))
		cmd.Dir = dir
		player, err = startScopedUnityProcess(cmd)
	}
	if err != nil {
		return nil, batchErr("PlayerStartupFailed", err.Error())
	}
	defer func() {
		if e := player.close(); e != nil && !player.exited() {
			_ = player.process.Kill()
		}
		select {
		case <-player.done:
		case <-time.After(5 * time.Second):
			data = nil
			err = batchErr("PlayerShutdownFailed", "sequence Player still running")
		}
	}()
	client := *rt.Client
	client.Context = ctx
	client.Source = func() (*protocol.InstanceDescriptor, error) {
		d, e := source()
		if e != nil || d.Pid != player.process.Pid || player.exited() {
			return nil, fmt.Errorf("waiting for launched Player descriptor")
		}
		return d, nil
	}
	// Ask only the owned runtime to quit. The process scope remains the
	// fallback for a disconnected or unresponsive development Player.
	defer func() {
		if player.exited() {
			return
		}
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		client.Context = shutdown
		if _, e := client.Source(); e != nil {
			return
		}
		_, _ = client.Exec("quit", protocol.ExecOptions{Parameters: map[string]any{"exitCode": 0}, Timeout: time.Second})
		select {
		case <-player.done:
		case <-shutdown.Done():
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil, buildRunPlayerContextError(ctx.Err())
		case <-player.done:
			return nil, batchErr("PlayerStartupFailed", "Player exited before attaching")
		case <-time.After(150 * time.Millisecond):
			if _, e := client.Source(); e == nil {
				if _, e = client.StatusWithin(time.Second); e == nil {
					result, err := executeSequence(ctx, &client, plan, archive)
					return map[string]any{"playerPid": player.process.Pid, "sequence": result}, err
				}
			}
		}
	}
}
