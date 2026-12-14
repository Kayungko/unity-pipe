package commands

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

type workflowStep struct {
	Op        string `json:"op"`
	Config    string `json:"config,omitempty"`
	File      string `json:"file,omitempty"`
	Filter    string `json:"filter,omitempty"`
	PlayerExe string `json:"playerExe,omitempty"`
	Capture   string `json:"capture,omitempty"`
	command   SubCommand
	args      []string
	action    liveAction
}
type workflowReport struct {
	Directory  string `json:"directory"`
	Completed  int    `json:"completed"`
	FailedStep int    `json:"failedStep,omitempty"`
	Operation  string `json:"operation,omitempty"`
	Cause      any    `json:"cause,omitempty"`
}

func WorkflowCommand() SubCommand {
	return SubCommand{Name: "workflow", Synopsis: "workflow run --config FILE --output-dir DIR --confirm [--resume]", Run: func(rt *Runtime, args []string) (any, error) {
		fs := newFlagSet("upipe workflow run")
		config := fs.String("config", "", "version 1 workflow JSON")
		output := fs.String("output-dir", "", "external workflow directory")
		resume := fs.Bool("resume", false, "reuse completed steps and observe outstanding receipts only")
		confirm := fs.Bool("confirm", false, "execute the listed steps")
		attachShared(fs, rt.Opts)
		rest, err := parseArgs(fs, args)
		if err != nil || len(rest) != 1 || rest[0] != "run" || !*confirm || *config == "" || *output == "" || rt.Opts.ProjectPath == "" || rt.Opts.Timeout < 0 {
			return nil, usageErr("workflow run requires --project-path --config --output-dir --confirm")
		}
		dir, err := filepath.Abs(*output)
		if err != nil {
			return nil, err
		}
		if rel, err := filepath.Rel(rt.ProjectPath, dir); err == nil && filepath.IsLocal(rel) {
			return nil, usageErr("workflow: keep reports outside the project")
		}
		run, err := prepareWorkflow(*config, dir, rt.ProjectPath, *resume)
		if err != nil {
			return nil, usageErr("workflow: " + err.Error())
		}
		if !*resume {
			if err := os.Mkdir(dir, 0700); err != nil {
				return nil, usageErr("workflow: " + err.Error())
			}
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return run(ctx, rt, dir)
	}}
}

func prepareWorkflow(config, output, project string, resume bool) (liveAction, error) {
	var doc struct {
		Version int            `json:"version"`
		Steps   []workflowStep `json:"steps"`
	}
	if err := decodeManifest(config, &doc); err != nil {
		return nil, err
	}
	if doc.Version != 1 || len(doc.Steps) == 0 || len(doc.Steps) > 128 {
		return nil, fmt.Errorf("expected version 1 and 1 to 128 steps")
	}
	resolve := func(path string) string {
		if filepath.IsAbs(path) {
			return path
		}
		return filepath.Join(filepath.Dir(config), path)
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "%s\x00%s\x00%s", project, filepath.Clean(config), mustMarshal(doc))
	var lastBuild string
	for i := range doc.Steps {
		s := &doc.Steps[i]
		if (s.Op == "build" || s.Op == "preview") != (s.Config != "") || (s.Op == "sequence") != (s.File != "") || s.Op != "test" && s.Filter != "" || s.PlayerExe != "" && s.Op != "player-run" && s.Op != "sequence" {
			return nil, fmt.Errorf("invalid fields for step %d (%s)", i+1, s.Op)
		}
		if s.Capture != "" && (s.Op != "sequence" || s.Capture != "screen") {
			return nil, fmt.Errorf("step %d: capture must be screen and requires sequence", i+1)
		}
		switch s.Op {
		case "compile":
			s.command = RecompileCommand()
		case "test":
			s.command = TestCommand()
			s.args = []string{"--filter=" + s.Filter}
		case "build":
			b, err := loadNamedBuild(project, s.Config)
			if err != nil {
				return nil, err
			}
			if err := validateBuildRunConfig(b); err != nil {
				return nil, err
			}
			hash.Write(mustMarshal(b))
			lastBuild = b.OutputPath
			if !filepath.IsAbs(lastBuild) {
				lastBuild = filepath.Join(project, lastBuild)
			}
			s.command = BuildCommand()
			s.args = []string{"--target=" + b.Target, "--output-path=" + b.OutputPath, "--confirm"}
			for _, v := range b.Scenes {
				s.args = append(s.args, "--scene="+v)
			}
			for _, v := range b.Options {
				s.args = append(s.args, "--option="+v)
			}
		case "preview":
			file := resolve(s.Config)
			action, err := prepareLivePreview(file, output)
			if err != nil {
				return nil, err
			}
			data, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			hash.Write(data)
			s.action = action
		case "player-run", "sequence":
			exe := lastBuild
			if s.PlayerExe != "" {
				exe = resolve(s.PlayerExe)
			}
			if exe == "" {
				return nil, fmt.Errorf("step %d requires playerExe or an earlier build", i+1)
			}
			if s.Op == "player-run" {
				s.action = func(ctx context.Context, rt *Runtime, dir string) (any, error) {
					return PlayerRunCommand().Run(rt, []string{"--player-exe", exe, "--output-dir", filepath.Join(dir, "startup")})
				}
			} else {
				raw, err := os.ReadFile(resolve(s.File))
				if err != nil {
					return nil, err
				}
				plan, err := parseSequence(raw)
				if err != nil {
					return nil, err
				}
				if err := validatePixelTarget(plan, s.Capture == "screen"); err != nil {
					return nil, err
				}
				hash.Write(raw)
				s.action = func(ctx context.Context, rt *Runtime, dir string) (any, error) {
					return runPlayerSequence(ctx, rt, dir, exe, plan, s.Capture == "screen")
				}
			}
		default:
			return nil, fmt.Errorf("unsupported step %d: %q", i+1, s.Op)
		}
	}
	key := fmt.Sprintf("%x", hash.Sum(nil))
	return func(ctx context.Context, rt *Runtime, dir string) (any, error) {
		return executeWorkflow(ctx, rt, doc.Steps, key, dir, resume)
	}, nil
}

// A new directory claims each step before dispatch. A missing acknowledgement
// can never be interpreted as permission to send the same write again.
func executeWorkflow(ctx context.Context, rt *Runtime, steps []workflowStep, key, dir string, resume bool) (any, error) {
	marker := filepath.Join(dir, "workflow.sha256")
	if resume {
		body, err := os.ReadFile(marker)
		if err != nil || string(body) != key {
			return nil, usageErr("resume requires the same workflow, project and configuration")
		}
	} else if err := os.WriteFile(marker, []byte(key), 0600); err != nil {
		return nil, err
	}
	result := workflowReport{Directory: dir}
	for i, step := range steps {
		sub := filepath.Join(dir, fmt.Sprintf("%03d-%s", i+1, step.Op))
		err := step.execute(ctx, rt, sub, resume)
		if err != nil {
			failure := *protocol.AsUpipeError(err)
			result.FailedStep = i + 1
			result.Operation = step.Op
			result.Cause = failure.Data
			failure.Data = result
			_ = os.WriteFile(filepath.Join(sub, "error.json"), mustMarshal(failure), 0600)
			return nil, &failure
		}
		result.Completed++
	}
	return result, nil
}

func (s workflowStep) execute(ctx context.Context, rt *Runtime, dir string, resume bool) error {
	if ctx.Err() != nil {
		return protocol.ErrJobCancelled("workflow cancelled")
	}
	done := filepath.Join(dir, "result.json")
	receipt := filepath.Join(dir, "receipt.json")
	err := os.Mkdir(dir, 0700)
	existing := os.IsExist(err)
	if err != nil && (!existing || !resume) {
		return err
	}
	if existing {
		if raw, err := os.ReadFile(done); err == nil && json.Valid(raw) {
			return nil
		}
		if s.action != nil {
			return unknownStep()
		}
	}
	var data any
	if s.action != nil {
		data, err = s.action(ctx, rt, dir)
	} else {
		if !existing {
			// A saved fix must be importable while the previous compile is failed.
			if s.Op != "compile" {
				if _, err := waitReadyCommand().Run(rt, nil); err != nil {
					return err
				}
			}
			if ctx.Err() != nil {
				return protocol.ErrJobCancelled("workflow cancelled")
			}
			reply, err := s.command.Run(rt, append(s.args, "--no-wait"))
			if err != nil {
				return err
			}
			if err := publishStep(receipt, map[string]any{"ok": true, "data": reply}); err != nil {
				return unknownStep()
			}
		}
		raw, readErr := os.ReadFile(receipt)
		kind, id, parseErr := parseOperation(raw)
		if readErr != nil || parseErr != nil || kind != s.Op {
			return unknownStep()
		}
		if ctx.Err() != nil {
			return protocol.ErrJobCancelled("workflow cancelled; resume with the saved receipt")
		}
		if kind == "test" {
			data, err = testStatusCommand("wait test", true).Run(rt, []string{"--run-id", id, "--require-match", "--nunit", filepath.Join(dir, "nunit.xml")})
		} else {
			flag := "--run-id"
			if kind == "build" {
				flag = "--build-id"
			}
			data, err = waitOperationCommand(kind).Run(rt, []string{flag, id})
		}
	}
	if err != nil {
		return err
	}
	return publishStep(done, data)
}
func unknownStep() error {
	e := protocol.ErrProtocol("workflow step outcome unknown: no usable receipt, refusing to replay")
	e.MarkOutcomeUnknown()
	return e
}
func publishStep(path string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".saving-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
