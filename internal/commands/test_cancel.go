package commands

import (
	"encoding/json"
	"strings"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

// TestCancelCommand requests cancellation of one asynchronous test run.
func TestCancelCommand() SubCommand {
	return SubCommand{
		Name:     "test-cancel",
		Synopsis: "cancel a submitted test run by ID: upipe test-cancel --run-id ID",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe test-cancel")
			runID := flags.String("run-id", "", "runId returned by test --no-wait")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr("test-cancel: " + err.Error())
			}
			if len(rest) != 0 || strings.TrimSpace(*runID) == "" || rt.Opts.Timeout < 0 {
				return nil, usageErr("test-cancel: provide --run-id and a non-negative --timeout")
			}
			supported, err := testCommandHasParameter(rt, "cancel_tests", "run_id")
			if err != nil {
				return nil, err
			}
			if !supported {
				return nil, protocol.ErrProtocol("the connected Pipeline package does not support cancellation by Run ID")
			}

			// A lost response can follow a successful cancellation. Leave
			// reconciliation to test-status and issue the mutation only once.
			reply, err := rt.Client.Exec("cancel_tests", protocol.ExecOptions{
				Parameters: map[string]any{"run_id": *runID},
				Timeout:    rt.Opts.Timeout,
			})
			if err != nil {
				return nil, err
			}
			body := protocol.UnwrapJSONString(reply.Result)
			var receipt struct {
				RunID   string `json:"runId"`
				Status  string `json:"status"`
				Message string `json:"message"`
			}
			if json.Unmarshal(body, &receipt) != nil || receipt.RunID != *runID || receipt.Status == "" {
				return nil, protocol.ErrProtocol("cancel_tests did not return a status for the requested run ID")
			}
			if receipt.Status != "cancelled" {
				return nil, testStatusFailure(body, firstNonEmpty(receipt.Message, "test run status: "+receipt.Status))
			}
			return body, nil
		},
	}
}
