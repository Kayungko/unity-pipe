package commands

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

// RecompileCommand triggers a script recompile and (by default) polls
// recompile_status through the domain reload until completed/up_to_date.
// Compile errors surface as exit code 20 with the error list in error.data.
func RecompileCommand() SubCommand {
	return SubCommand{
		Name:     "recompile",
		Synopsis: "trigger a script recompile and wait for completion [--strict] [--no-wait]",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe recompile")
			noWait := fs.Bool("no-wait", false, "return right after triggering; poll recompile_status yourself")
			strict := fs.Bool("strict", false, "recompile all scripts and fail on compiler warnings")
			attachShared(fs, rt.Opts)
			if _, err := parseArgs(fs, args); err != nil {
				return nil, usageErr("recompile: " + err.Error())
			}

			if *strict && *noWait {
				return nil, usageErr("recompile: --strict requires waiting for the compiler result")
			}
			// Record the generation used for the trigger, not an earlier discovery
			// sample. The command and all status requests still read the port file.
			var before *protocol.InstanceDescriptor
			local, client := *rt, *rt.Client
			source := client.Source
			client.Source = func() (*protocol.InstanceDescriptor, error) {
				d, err := source()
				if err == nil && d != nil {
					snapshot := *d
					before = &snapshot
				}
				return d, err
			}
			local.Client = &client
			var id string
			if *strict {
				runID, err := startStrictRecompile(&local)
				if err != nil {
					return nil, err
				}
				id = runID
			} else {
				trigger, err := local.execSimple("recompile", map[string]any{})
				if err != nil || *noWait {
					return trigger, err
				}
				var receipt struct{ RunID string }
				if json.Unmarshal(protocol.UnwrapJSONString(trigger.Result), &receipt) == nil {
					id = receipt.RunID
				}
			}

			budget := rt.Opts.Timeout
			if budget <= 0 {
				budget = options.DefaultTimeout
			}
			deadline := time.Now().Add(budget)
			result, compileErr := rt.waitCompile(id, *strict)
			// Unity publishes completed before unloading the old domain. A strict
			// warning fails the check but still produces assemblies and reloads.
			if id != "" && before != nil && !before.StartedAt.IsZero() && result["status"] == "completed" {
				parent := rt.Client.Context
				if parent == nil {
					parent = context.Background()
				}
				ctx, cancel := context.WithDeadline(parent, deadline)
				defer cancel()
				_, readyErr := waitEditorGeneration(ctx, rt, -1, before)
				if readyErr != nil {
					if compileErr != nil {
						// Preserve the known warning result and its original JSON diagnostics.
						failure := *protocol.AsUpipeError(compileErr)
						failure.Message += " (Editor readiness not confirmed: " + readyErr.Error() + ")"
						return nil, &failure
					}
					failure := *protocol.AsUpipeError(readyErr)
					failure.Data = map[string]any{"operation": "compile", "id": id, "compilation": result, "readiness": failure.Data}
					failure.Retryable = false
					return nil, &failure
				}
			}
			if compileErr != nil {
				return nil, compileErr
			}
			return result, nil
		},
	}
}

func (rt *Runtime) waitCompile(id string, strict bool) (map[string]any, error) {
	statusParams := map[string]any{}
	if id != "" {
		statusParams["run_id"] = id
	}
	result, err := rt.pollCommandWithParams("recompile_status", statusParams, protocol.PollConfig{
		TerminalOK:   []string{"completed", "up_to_date"},
		TerminalFail: []string{"failed"},
	})
	if err != nil {
		return nil, err
	}
	// The Editor writes "completed" when compilation ends, including
	// failed compiles. Polling only observes the end of the operation.
	var detail struct {
		Failed          bool              `json:"failed"`
		RunID           string            `json:"runId"`
		Errors          []string          `json:"errors"`
		DiagnosticError string            `json:"diagnosticError"`
		Warnings        []json.RawMessage `json:"warnings"`
	}
	if err := json.Unmarshal(result.Body, &detail); err != nil {
		return nil, protocol.ErrProtocol("recompile_status returned an invalid result: " + err.Error())
	}
	if id != "" && detail.RunID != id {
		return nil, protocol.ErrProtocol("compilation reply did not match the requested run ID; rebuild or upgrade Pipeline")
	}
	if strict && (result.Status != "completed" || detail.Warnings == nil) {
		return nil, protocol.ErrProtocol("recompile_status did not return the requested strict compilation result")
	}
	report := map[string]any{
		"status":   result.Status,
		"detail":   json.RawMessage(result.Body),
		"attempts": result.Attempts,
	}
	if !detail.Failed {
		return report, nil
	}
	message := "script compilation failed"
	if strict && detail.DiagnosticError != "" {
		message = "could not read strict compiler diagnostics: " + detail.DiagnosticError
	} else if strict && len(detail.Errors) == 0 && len(detail.Warnings) > 0 {
		// Warnings alone still trigger a domain reload.
		return report, protocol.ErrCommandFailed(&protocol.ExecResponse{
			Error: "strict script compilation reported warnings", Result: result.Body,
		})
	}
	return nil, protocol.ErrCommandFailed(&protocol.ExecResponse{Error: message, Result: result.Body})
}

func startStrictRecompile(rt *Runtime) (string, error) {
	supported, err := commandHasParameter(rt, "recompile", "strict")
	if err != nil {
		return "", err
	}
	if !supported {
		return "", protocol.ErrProtocol("recompile --strict requires Pipeline 0.6.0-2022.38 or later with the strict parameter")
	}
	// Submit once. A dropped response can arrive after compilation is queued.
	trigger, err := rt.Client.Exec("recompile", protocol.ExecOptions{
		Parameters: map[string]any{"strict": true},
		Timeout:    rt.Opts.Timeout,
	})
	if err != nil {
		return "", err
	}
	var receipt struct {
		RunID string `json:"runId"`
	}
	if json.Unmarshal(protocol.UnwrapJSONString(trigger.Result), &receipt) != nil || receipt.RunID == "" {
		return "", protocol.ErrProtocol("recompile did not return a strict compilation run ID")
	}
	return receipt.RunID, nil
}

// pollCommand polls a server command's JSON status body until terminal.
func (rt *Runtime) pollCommand(command string, cfg protocol.PollConfig) (*protocol.PollResult, error) {
	return rt.pollCommandWithParams(command, map[string]any{}, cfg)
}

func (rt *Runtime) pollCommandWithParams(command string, params map[string]any, cfg protocol.PollConfig) (*protocol.PollResult, error) {
	deadline := cfg.Deadline
	if rt.Opts.Timeout > 0 {
		deadline = rt.Opts.Timeout
	}
	cfg.Deadline = deadline
	return protocol.Poll(func() (protocol.PollStep, error) {
		resp, err := rt.execSimple(command, params)
		if err != nil {
			return protocol.PollStep{}, err
		}
		// Commands like recompile_status return a double-encoded JSON string.
		body := protocol.UnwrapJSONString(resp.Result)
		return protocol.PollStep{
			Status: protocol.ExtractStatus(body),
			Body:   body,
		}, nil
	}, cfg, rt.Client.Sleep, nil)
}
