package commands

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

type openEditorResult struct {
	ProjectPath    string         `json:"projectPath"`
	Phase          string         `json:"phase"`
	Reused         bool           `json:"reused"`
	EditorPID      int            `json:"editorPid,omitempty"`
	EditorExitCode *int           `json:"editorExitCode,omitempty"`
	LogFile        string         `json:"logFile,omitempty"`
	Instance       map[string]any `json:"instance,omitempty"`
}

func OpenEditorCommand() SubCommand {
	return SubCommand{
		Name:     "open",
		Synopsis: "start or reuse a resident Unity Editor and wait for Pipeline readiness",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe open")
			unity := flags.String("unity", "", "Unity executable to use when a new batchmode Editor is needed")
			logFile := flags.String("log-file", "", "new log path for an Editor started by this call")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr("open: " + err.Error())
			}
			if len(rest) != 0 || rt.Opts.ProjectPath == "" || rt.Opts.Timeout < 0 {
				return nil, usageErr("open: provide --project-path and a non-negative --timeout")
			}
			if info, err := os.Stat(filepath.Join(rt.ProjectPath, "ProjectSettings", "ProjectVersion.txt")); err != nil || !info.Mode().IsRegular() {
				return nil, usageErr("open: --project-path must contain a Unity project")
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return openEditor(ctx, rt, *unity, *logFile)
		},
	}
}

func openEditor(parent context.Context, rt *Runtime, unity, logPath string) (out openEditorResult, err error) {
	out = openEditorResult{ProjectPath: rt.ProjectPath, Phase: "starting"}
	var owned *batchEditor
	defer func() {
		if err == nil {
			return
		}
		failure := *protocol.AsUpipeError(err)
		failure.Data = out
		err = &failure
	}()

	budget := rt.Opts.Timeout
	if budget == 0 {
		budget = options.DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()

	unlock, err := waitForEditorLaunchLock(ctx, rt.ProjectPath, tick.C)
	if err != nil {
		return out, err
	}
	defer unlock()
	// Keep the project launch lock until any failed process is gone.
	defer func() {
		if err != nil && owned != nil {
			reapOpenedEditor(owned)
			out.EditorExitCode = owned.exitCode()
		}
	}()

	for {
		if err := ctx.Err(); err != nil {
			return out, openContextError(err)
		}
		desc, err := activeEditorDescriptor(rt.Client.Source, rt.ProjectPath)
		if err != nil {
			return out, err
		}
		if desc != nil {
			out.EditorPID, out.Reused = desc.Pid, true
			out.Instance = PublicDescriptor(desc)
			break
		}
		release, held, err := tryEditorFileLock(filepath.Join(rt.ProjectPath, "Temp", "UnityLockfile"), false)
		if err != nil {
			return out, batchErr("EditorStartupFailed", "could not check the Unity project lock: "+err.Error())
		}
		if release != nil {
			_ = release()
		}
		if !held {
			break
		}
		out.Phase = "waiting_for_existing_editor"
		select {
		case <-ctx.Done():
			return out, openContextError(ctx.Err())
		case <-tick.C:
		}
	}

	if !out.Reused {
		if info, statErr := os.Stat(unity); statErr != nil || !info.Mode().IsRegular() {
			return out, usageErr("open: --unity must point to an Editor executable when starting the project")
		}
		out.LogFile, err = reserveLog(rt.ProjectPath, logPath)
		if err != nil {
			return out, usageErr("open: could not reserve Editor log: " + err.Error())
		}
		if err := ctx.Err(); err != nil {
			return out, openContextError(err)
		}
		owned, err = startBatchEditor(unity, rt.ProjectPath, out.LogFile)
		if err != nil {
			return out, batchErr("EditorStartupFailed", "could not start the Editor: "+err.Error())
		}
		out.EditorPID, out.Phase = owned.process.Pid, "starting"
	}

	if err = waitForOpenedEditor(ctx, rt, &out, owned, tick.C); err != nil {
		return out, err
	}
	if err := ctx.Err(); err != nil {
		return out, openContextError(err)
	}
	if owned != nil {
		if err = owned.detach(); err != nil {
			return out, batchErr("EditorStartupFailed", "could not leave the Editor running: "+err.Error())
		}
	}
	return out, nil
}

func tryEditorLaunchLock(project string) (func() error, bool, error) {
	dir := filepath.Join(project, "Library")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, false, err
	}
	return tryEditorFileLock(filepath.Join(dir, ".upipe-editor-launch.lock"), true)
}

func waitForEditorLaunchLock(ctx context.Context, project string, ticks <-chan time.Time) (func() error, error) {
	for ctx.Err() == nil {
		release, held, err := tryEditorLaunchLock(project)
		if err != nil {
			return nil, batchErr("EditorStartupFailed", "could not lock Editor launch: "+err.Error())
		}
		if !held {
			return release, nil
		}
		select {
		case <-ctx.Done():
		case <-ticks:
		}
	}
	return nil, openContextError(ctx.Err())
}

func activeEditorDescriptor(source protocol.DescriptorSource, project string) (*protocol.InstanceDescriptor, error) {
	desc, err := source()
	if err != nil || desc == nil || desc.Pid <= 0 || !processAlive(desc.Pid) {
		return nil, nil
	}
	want, err := os.Stat(project)
	if err != nil {
		return nil, err
	}
	have, err := os.Stat(desc.ProjectPath)
	if err != nil || !os.SameFile(want, have) || (desc.Mode != "editor" && desc.Mode != "batchmode") || desc.EvalToken == "" {
		return nil, protocol.ErrProtocol("open: live Pipeline descriptor does not identify the requested Editor")
	}
	return desc, nil
}

func waitForOpenedEditor(ctx context.Context, rt *Runtime, out *openEditorResult, owned *batchEditor, ticks <-chan time.Time) error {
	var stopped <-chan struct{}
	if owned != nil {
		stopped = owned.done
	}
	client := *rt.Client
	client.Context = ctx
	for ctx.Err() == nil {
		if (owned != nil && owned.exited()) || !processAlive(out.EditorPID) {
			return batchErr("EditorStartupFailed", "Editor exited before Pipeline became ready")
		}
		desc, err := activeEditorDescriptor(rt.Client.Source, rt.ProjectPath)
		if err != nil {
			return err
		}
		if desc != nil {
			if desc.Pid != out.EditorPID {
				return batchErr("EditorStartupFailed", "a different Editor acquired the project")
			}
			client.Source = func() (*protocol.InstanceDescriptor, error) { return desc, nil }
			raw, err := client.StatusWithin(time.Second)
			if err == nil && ctx.Err() == nil {
				out.Phase = editorStatusPhase(raw)
				out.Instance = PublicDescriptor(desc)
				switch out.Phase {
				case "ready":
					return nil
				case "compile_failed", "error", "blocked_by_dialog":
					return batchErr("EditorStartupFailed", "Editor entered "+out.Phase)
				}
			}
		}
		select {
		case <-stopped:
			return batchErr("EditorStartupFailed", "Editor exited before Pipeline became ready")
		case <-ctx.Done():
		case <-ticks:
		}
	}
	return openContextError(ctx.Err())
}

func editorStatusPhase(body json.RawMessage) string {
	var status struct {
		Status string `json:"status"`
		Phase  string `json:"phase"`
	}
	if json.Unmarshal(body, &status) == nil {
		if status.Phase != "" {
			return status.Phase
		}
		if status.Status != "" {
			return status.Status
		}
	}
	return "starting"
}

func reapOpenedEditor(editor *batchEditor) {
	if editor.exited() {
		_ = editor.close()
		return
	}
	if err := editor.close(); err != nil {
		_ = editor.process.Kill()
	}
	select {
	case <-editor.done:
	case <-time.After(5 * time.Second):
		_ = editor.process.Kill()
		select {
		case <-editor.done:
		case <-time.After(time.Second):
		}
	}
}

func openContextError(err error) error {
	if err == context.DeadlineExceeded {
		failure := protocol.ErrTimeout("Editor did not become ready before the open deadline")
		failure.Retryable = false
		return failure
	}
	return protocol.ErrJobCancelled("Editor open cancelled before readiness")
}
