package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

// TestStatusCommand rejoins an asynchronous run without submitting tests again.
func TestStatusCommand() SubCommand {
	return testStatusCommand("test-status", false)
}

func testStatusCommand(name string, forceWait bool) SubCommand {
	synopsis := "inspect a submitted test run by ID: upipe test-status --run-id ID [--wait] [--detail full|failures|summary] [--nunit FILE]"
	if forceWait {
		synopsis = "wait for a submitted test run: upipe wait test --run-id ID [--detail full|failures|summary] [--nunit FILE]"
	}
	return SubCommand{
		Name:     name,
		Synopsis: synopsis,
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe " + name)
			runID := flags.String("run-id", "", "runId returned by test --no-wait")
			wait := forceWait
			if !forceWait {
				flags.BoolVar(&wait, "wait", false, "wait for this test run to finish")
			}
			detail := flags.String("detail", "full", "test results: full | failures | summary")
			nunit := flags.String("nunit", "", "write NUnit 3 XML for the completed run")
			requireMatch := flags.Bool("require-match", false, "report an error if the run matched zero tests")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr(name + ": " + err.Error())
			}
			if len(rest) != 0 || strings.TrimSpace(*runID) == "" || rt.Opts.Timeout < 0 {
				return nil, usageErr(name + ": provide --run-id and a non-negative --timeout")
			}
			switch *detail {
			case "full", "failures", "summary":
			default:
				return nil, usageErr(name + ": --detail must be full, failures, or summary")
			}

			params := map[string]any{"run_id": *runID}
			if *detail != "full" && *nunit == "" {
				params["detail"] = *detail
			}
			budget := rt.Opts.Timeout
			if budget == 0 {
				budget = options.DefaultTimeout
			}
			parent, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			ctx, cancel := context.WithTimeout(parent, budget)
			defer cancel()
			sleep := func(delay time.Duration) {
				timer := time.NewTimer(delay)
				defer timer.Stop()
				select {
				case <-ctx.Done():
				case <-timer.C:
				}
			}
			client := *rt.Client
			client.Context, client.Sleep = ctx, sleep
			read := func() (protocol.PollStep, error) {
				reply, err := client.ExecReloadTolerant("test_status", protocol.ExecOptions{Parameters: params, Timeout: budget}, 0)
				if err := ctx.Err(); err != nil {
					var failure *protocol.UpipeError
					if err == context.DeadlineExceeded {
						failure = protocol.ErrTimeout("test-status observation timed out")
					} else {
						failure = protocol.ErrJobCancelled("test-status observation cancelled")
					}
					failure.Retryable = false
					return protocol.PollStep{}, failure
				}
				if err != nil {
					return protocol.PollStep{}, err
				}
				body := protocol.UnwrapJSONString(reply.Result)
				var identity struct {
					RunID  string `json:"runId"`
					Status string `json:"status"`
				}
				if err := json.Unmarshal(body, &identity); err != nil || identity.Status == "" {
					return protocol.PollStep{}, protocol.ErrProtocol("test_status did not return a test run")
				}
				if identity.RunID != *runID {
					return protocol.PollStep{}, protocol.ErrProtocol("test_status did not return the requested run ID")
				}
				switch identity.Status {
				case "queued", "running", "cancelled", "canceled", "error", "interrupted", "completed", "timed_out", "no_tests":
				default:
					return protocol.PollStep{}, protocol.ErrProtocol(fmt.Sprintf("unexpected test run status %q", identity.Status))
				}
				return protocol.PollStep{Status: identity.Status, Body: body}, nil
			}
			var step protocol.PollStep
			if wait {
				cfg := testTerminalStatuses()
				cfg.Deadline = budget
				result, err := protocol.Poll(read, cfg, sleep, nil)
				if err != nil {
					return nil, err
				}
				step = protocol.PollStep{Status: result.Status, Body: result.Body}
			} else {
				step, err = read()
				if err != nil {
					return nil, err
				}
			}

			switch step.Status {
			case "running", "queued":
				return step.Body, nil
			case "cancelled", "canceled":
				failure := protocol.ErrJobCancelled("test run cancelled")
				failure.Data = step.Body
				return nil, failure
			case "error", "interrupted":
				return nil, testStatusFailure(step.Body, fmt.Sprintf("terminal status %q", step.Status))
			default:
				return finishTestStatus(step.Status, step.Body, *nunit, *detail, *requireMatch, false)
			}
		},
	}
}

func testTerminalStatuses() protocol.PollConfig {
	return protocol.PollConfig{
		TerminalOK:     []string{"completed", "no_tests", "timed_out"},
		TerminalFail:   []string{"error", "interrupted"},
		TerminalCancel: []string{"cancelled", "canceled"},
	}
}

func testStatusFailure(body json.RawMessage, message string) *protocol.UpipeError {
	return &protocol.UpipeError{
		Code: protocol.ExitCommandFailed, Kind: "CommandFailed", Message: message, Data: body,
	}
}

func finishTestStatus(status string, body json.RawMessage, nunit, detail string, requireMatch, legacy bool) (any, error) {
	if status == "timed_out" {
		failure := protocol.ErrTimeout("test run timed out")
		failure.Data = body
		return nil, failure
	}
	if nunit != "" {
		var report testRunReport
		if json.Unmarshal(body, &report) != nil {
			return nil, protocol.ErrProtocol("invalid terminal result for NUnit XML")
		}
		if err := writeNUnit(nunit, report); err != nil {
			return nil, err
		}
		if detail != "full" {
			var err error
			body, err = projectTestDetail(body, detail)
			if err != nil {
				return nil, err
			}
		}
	}
	var final struct {
		Summary json.RawMessage `json:"summary"`
		Error   string          `json:"error"`
	}
	_ = json.Unmarshal(body, &final)
	var summary struct {
		Total  *int `json:"total"`
		Failed int  `json:"failed"`
	}
	if status == "completed" {
		if err := json.Unmarshal(final.Summary, &summary); err != nil || summary.Total == nil {
			return nil, protocol.ErrProtocol("completed test run did not return a test summary")
		}
	}
	if status == "no_tests" || (*summary.Total == 0 && summary.Failed == 0) {
		if requireMatch {
			return nil, protocol.ErrCommandFailed(&protocol.ExecResponse{Error: "filter matched no tests", Result: body})
		}
		if legacy {
			if status == "no_tests" {
				return map[string]any{"status": "no_tests"}, nil
			}
			return map[string]any{"status": "completed", "message": "filter matched no tests", "summary": final.Summary}, nil
		}
	}
	if summary.Failed > 0 {
		return nil, testStatusFailure(body, firstNonEmpty(final.Error, fmt.Sprintf("test run finished with %d failure(s)", summary.Failed)))
	}
	return body, nil
}
