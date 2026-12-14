package commands

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func WaitCommand() SubCommand {
	return SubCommand{
		Name:     "wait",
		Synopsis: "upipe wait ready | wait compile | wait build | wait operation | wait test --run-id ID | wait runtime --condition KIND",
		Run: func(rt *Runtime, args []string) (any, error) {
			if len(args) > 0 {
				switch args[0] {
				case "compile", "build", "operation":
					return waitOperationCommand(args[0]).Run(rt, args[1:])
				case "ready":
					return waitReadyCommand().Run(rt, args[1:])
				case "test":
					return testStatusCommand("wait test", true).Run(rt, args[1:])
				case "runtime":
					return WaitRuntimeCommand().Run(rt, args[1:])
				}
			}
			flags := newFlagSet("upipe wait")
			attachShared(flags, rt.Opts)
			if _, err := parseArgs(flags, args); err != nil {
				return nil, usageErr("wait: " + err.Error())
			}
			return nil, usageErr("wait: expected ready, compile, build, operation, test or runtime")
		},
	}
}

func waitReadyCommand() SubCommand {
	return SubCommand{
		Name:     "wait ready",
		Synopsis: "wait until the requested Editor can execute a main-thread command",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe wait ready")
			after := flags.Int("after-code-load", -1, "require a code load count greater than this count from the same Editor session")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr("wait ready: " + err.Error())
			}
			if *after < -1 {
				return nil, usageErr("wait ready: --after-code-load must be non-negative when provided")
			}
			if len(rest) != 0 || rt.Opts.ProjectPath == "" || rt.Opts.Timeout < 0 {
				return nil, usageErr("wait ready: provide --project-path and a non-negative --timeout")
			}
			if info, err := os.Stat(filepath.Join(rt.ProjectPath, "ProjectSettings", "ProjectVersion.txt")); err != nil || !info.Mode().IsRegular() {
				return nil, usageErr("wait ready: --project-path must contain a Unity project")
			}
			budget := rt.Opts.Timeout
			if budget == 0 {
				budget = options.DefaultTimeout
			}
			parent, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			ctx, cancel := context.WithTimeout(parent, budget)
			defer cancel()
			return waitEditorReady(ctx, rt, *after)
		},
	}
}

type editorReadyResult struct {
	ProjectPath   string          `json:"projectPath"`
	Phase         string          `json:"phase"`
	Instance      map[string]any  `json:"instance,omitempty"`
	CodeLoadCount *int            `json:"codeLoadCount,omitempty"`
	Dialog        json.RawMessage `json:"dialog,omitempty"`
	Attempts      int             `json:"attempts"`
}

type readyGeneration struct {
	pid, port, codeLoadCount int
	startedAt                time.Time
}

func waitEditorReady(ctx context.Context, rt *Runtime, after int) (editorReadyResult, error) {
	return waitEditorGeneration(ctx, rt, after, nil)
}

func waitEditorGeneration(ctx context.Context, rt *Runtime, after int, before *protocol.InstanceDescriptor) (out editorReadyResult, err error) {
	out = editorReadyResult{ProjectPath: rt.ProjectPath, Phase: "connecting"}
	defer func() {
		if err != nil {
			failure := *protocol.AsUpipeError(err)
			failure.Data = out
			err = &failure
		}
	}()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	client := *rt.Client
	client.Context = ctx
	// A domain reload can briefly answer GET /api/status with a bare 400.
	// Allow one fresh descriptor probe, never a retry of a rejected command.
	retriedBadStatus := false
	retryProbe := func(err error) bool {
		if out.Phase == "blocked_by_dialog" {
			return false
		}
		failure := protocol.AsUpipeError(err)
		if out.Phase == "connecting" && !retriedBadStatus && failure.HTTPStatus == http.StatusBadRequest && failure.Data == nil {
			retriedBadStatus = true
			return true
		}
		return retryEditorReady(err)
	}
	var pinnedPID int
	if before != nil {
		pinnedPID = before.Pid
	}
	var previous readyGeneration
	for ctx.Err() == nil {
		out.Attempts++
		if pinnedPID != 0 && !processAlive(pinnedPID) {
			out.Phase = "exited"
			return out, protocol.ErrNoInstance("the Editor exited before becoming ready")
		}
		desc, err := activeEditorDescriptor(rt.Client.Source, rt.ProjectPath)
		if err != nil {
			return out, err
		}

		var current readyGeneration
		if desc != nil {
			if pinnedPID != 0 && pinnedPID != desc.Pid {
				return out, protocol.ErrConnectionLost("a different Editor acquired the requested project")
			}
			pinnedPID = desc.Pid
			out.Instance = PublicDescriptor(desc)
			client.Source = func() (*protocol.InstanceDescriptor, error) { return desc, nil }
			ready, err := observeEditor(&client, &out, after)
			if ctx.Err() != nil {
				break
			}
			if err != nil && !retryProbe(err) {
				return out, err
			}
			// A failed tool (e.g. Bee) can prevent reload with no C# diagnostics.
			// Observe failures above, but never accept readiness from the old domain.
			if before != nil && !desc.StartedAt.After(before.StartedAt) {
				ready = false
				out.Phase = "awaiting_code_reload"
			}
			if ready {
				current = getReadyGeneration(desc, out.CodeLoadCount)
				if current == previous {
					// Validate the live main-thread gate as well as the sampled
					// phase. Two observations of one generation avoid using a
					// readiness sample left over from a transitioning domain.
					confirmed, err := confirmEditorReady(&client, &out, after)
					if ctx.Err() != nil {
						break
					}
					if err != nil && !retryProbe(err) {
						return out, err
					}
					fresh, sourceErr := rt.Client.Source()
					if confirmed && ctx.Err() == nil && sourceErr == nil && fresh != nil && getReadyGeneration(fresh, out.CodeLoadCount) == current {
						return out, nil
					}
					current = readyGeneration{}
				}
			}
		} else {
			out.Phase = "connecting"
		}
		previous = current
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	if ctx.Err() == context.DeadlineExceeded {
		timeout := protocol.ErrTimeout("Editor did not become ready before the wait deadline")
		timeout.Retryable = false
		return out, timeout
	}
	return out, protocol.ErrJobCancelled("Editor readiness wait cancelled")
}

func getReadyGeneration(desc *protocol.InstanceDescriptor, count *int) readyGeneration {
	generation := readyGeneration{pid: desc.Pid, port: desc.Port, startedAt: desc.StartedAt, codeLoadCount: -1}
	if count != nil {
		generation.codeLoadCount = *count
	}
	return generation
}

func retryEditorReady(err error) bool {
	switch protocol.AsUpipeError(err).Code {
	case protocol.ExitNoInstance, protocol.ExitConnectionLost, protocol.ExitBusy, protocol.ExitTimeout:
		return true
	default:
		return false
	}
}

func observeEditor(client *protocol.PipelineClient, out *editorReadyResult, after int) (bool, error) {
	raw, err := client.StatusWithin(time.Second)
	if err != nil {
		out.Phase = "connecting"
		return false, err
	}
	var status struct {
		EditorState struct {
			CodeLoadCount     *int `json:"codeLoadCount"`
			CompilationFailed bool `json:"compilationFailed"`
		} `json:"editorState"`
		Dialog json.RawMessage `json:"dialog"`
	}
	if json.Unmarshal(raw, &status) != nil {
		return false, protocol.ErrProtocol("invalid Editor status response")
	}
	out.Phase = editorStatusPhase(raw)
	out.CodeLoadCount = status.EditorState.CodeLoadCount
	out.Dialog = status.Dialog
	switch {
	case out.Phase == "blocked_by_dialog":
		return false, protocol.ErrBusy("Editor is blocked by a modal dialog", nil)
	case out.Phase == "compile_failed" || (out.Phase == "ready" && status.EditorState.CompilationFailed):
		out.Phase = "compile_failed"
		return false, batchErr("CommandFailed", "Editor scripts failed to compile")
	case out.Phase == "error":
		return false, batchErr("CommandFailed", "Editor reported an error before becoming ready")
	case out.Phase != "ready":
		return false, nil
	case after >= 0 && (out.CodeLoadCount == nil || *out.CodeLoadCount <= after):
		out.Phase = "awaiting_code_reload"
		return false, nil
	default:
		return true, nil
	}
}

func confirmEditorReady(client *protocol.PipelineClient, out *editorReadyResult, after int) (bool, error) {
	reply, err := client.Exec("wait", protocol.ExecOptions{
		Parameters: map[string]any{"condition": "editor_ready", "timeout_ms": 500},
		Timeout:    2 * time.Second,
	})
	if err != nil {
		return false, err
	}
	switch protocol.ExtractStatus(reply.Result) {
	case "matched":
		return observeEditor(client, out, after)
	case "transitioning", "timed_out":
		return false, nil
	default:
		return false, protocol.ErrProtocol("Editor did not return a readiness probe result")
	}
}
