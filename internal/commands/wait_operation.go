package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

// Only recognize actual submit responses. Never execute a command read from stdin.
func parseOperation(raw []byte) (string, string, error) {
	var envelope struct {
		OK   bool
		Data struct {
			Command, BuildID, RunID, Status string
			Result                          json.RawMessage
		}
	}
	bad := usageErr("wait operation: expected a single successful --no-wait receipt with an unambiguous ID (Pipeline 0.6.0-2022.51+ for compile)")
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte{239, 187, 191}), &envelope) != nil || !envelope.OK {
		return "", "", bad
	}
	d := envelope.Data
	if d.RunID != "" {
		return "", "", bad
	}
	if d.Command == "" && d.Status == "queued" && strings.TrimSpace(d.BuildID) != "" && len(d.Result) == 0 {
		return "build", d.BuildID, nil
	}
	var payload struct{ RunID, BuildID string }
	if d.BuildID != "" || json.Unmarshal(protocol.UnwrapJSONString(d.Result), &payload) != nil || payload.BuildID != "" || strings.TrimSpace(payload.RunID) == "" {
		return "", "", bad
	}
	switch d.Command {
	case "recompile":
		return "compile", payload.RunID, nil
	case "run_tests":
		return "test", payload.RunID, nil
	}
	return "", "", bad
}

func waitOperationCommand(kind string) SubCommand {
	name := "wait " + kind
	return SubCommand{Name: name, Synopsis: "resume " + kind + " without resubmitting the operation", Run: func(rt *Runtime, args []string) (any, error) {
		fs := newFlagSet("upipe " + name)
		var value string
		switch kind {
		case "compile":
			fs.StringVar(&value, "run-id", "", "compilation run ID")
		case "build":
			fs.StringVar(&value, "build-id", "", "queued build ID")
		case "operation":
			fs.StringVar(&value, "from", "-", "--no-wait JSON receipt file, or - for stdin")
		}
		attachShared(fs, rt.Opts)
		rest, err := parseArgs(fs, args)
		if err != nil || len(rest) != 0 || strings.TrimSpace(value) == "" || rt.Opts.Timeout < 0 {
			return nil, usageErr(name + ": provide an operation ID or receipt and a nonnegative timeout")
		}
		op, id := kind, value
		if kind == "operation" {
			input := os.Stdin
			if value != "-" {
				input, err = os.Open(value)
				if err != nil {
					return nil, usageErr(name + ": " + err.Error())
				}
				defer input.Close()
			}
			const max = 4 << 20
			body, err := io.ReadAll(io.LimitReader(input, max+1))
			if err != nil || len(body) > max {
				return nil, usageErr(name + ": cannot read receipt (maximum 4 MiB)")
			}
			op, id, err = parseOperation(body)
			if err != nil {
				return nil, err
			}
		}
		if op == "test" {
			return testStatusCommand("wait test", true).Run(rt, []string{"--run-id", id})
		}
		parent, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		budget := rt.Opts.Timeout
		if budget == 0 {
			budget = options.DefaultTimeout
		}
		ctx, cancel := context.WithTimeout(parent, budget)
		defer cancel()
		copyRT, client := *rt, *rt.Client
		client.Context = ctx
		client.Sleep = func(d time.Duration) {
			select {
			case <-ctx.Done():
			case <-time.After(d):
			}
		}
		copyRT.Client = &client
		var result any
		if op == "build" {
			result, err = copyRT.waitForBuild(id)
		} else {
			result, err = copyRT.waitCompile(id, false)
		}
		if ctx.Err() != nil {
			failure := protocol.ErrJobCancelled(name + " cancelled")
			if ctx.Err() == context.DeadlineExceeded {
				failure = protocol.ErrTimeout(name + " timed out")
			}
			failure.Data = map[string]string{"operation": op, "id": id}
			return nil, failure
		}
		return result, err
	}}
}
