package protocol

import (
	"context"
	"encoding/json"
	"testing"
)

func TestCommandGuidance(t *testing.T) {
	for _, tc := range []struct {
		command, code, result, category, action string
	}{
		{"qa", "INVALID_COMMAND_ARGS", "null", "invalid_arguments", "inspect_inputs"},
		{"qa", "PARAMETER_VALIDATION_FAILED", "null", "invalid_arguments", "inspect_inputs"},
		{"qa", "COMMAND_NOT_FOUND", "null", "unavailable", "discover_commands"},
		{"qa", ReportedCommandFailure, `{"reason":"unavailable"}`, "unavailable", "check_requirements"},
		{"qa", ReportedCommandFailure, `{"reason":"rejected"}`, "command_rejected", "check_preconditions"},
		{"runtime_interact", ReportedCommandFailure, `{"reason":"blocked","injected":false}`, "command_rejected", "check_preconditions"},
		{"runtime_interact", ReportedCommandFailure, `{"reason":"blocked","injected":true}`, "command_failed", "verify_state"},
		{"qa", ReportedCommandFailure, `{"injected":false}`, "command_failed", "inspect_diagnostics"},
		{"qa", "COMMAND_EXECUTION_FAILED", `{"reason":"rejected"}`, "command_failed", "inspect_diagnostics"},
		{"qa", "", "null", "command_failed", "inspect_diagnostics"},
	} {
		body, _ := json.Marshal(ExecResponse{Command: tc.command, ErrorCode: tc.code, Error: "Command Not Found", ErrorDetails: "detail", Result: json.RawMessage(tc.result)})
		ft := &fakeTransport{steps: []fakeStep{{resp: Response{StatusCode: 400, Body: body}}, okStep()}}
		_, err := newTestClient(ft).ExecReloadTolerant(tc.command, ExecOptions{}, 3)
		ue := AsUpipeError(err)
		if ue == nil || ue.Code != 20 || ue.Kind != "CommandFailed" || ue.Message != "detail" || ue.Retryable || ft.calls != 1 {
			t.Fatalf("%+v: %v, calls=%d", tc, ue, ft.calls)
		}
		if g := ue.Guidance; g == nil || g.Category != tc.category || g.Action != tc.action || g.Hint == "" {
			t.Fatalf("%+v: guidance=%+v", tc, g)
		}
		expected := string(body)
		if tc.code == ReportedCommandFailure {
			expected = tc.result
		}
		if data, err := json.Marshal(ue.Data); err != nil || string(data) != expected {
			t.Fatalf("data changed: %s %v", data, err)
		}
	}
}

func TestUnconfirmedWriteGuidance(t *testing.T) {
	for _, tc := range []struct {
		step fakeStep
		code int
	}{
		{fakeStep{err: context.DeadlineExceeded}, ExitTimeout},
		{fakeStep{resp: Response{StatusCode: 200, Body: []byte("truncated")}}, ExitProtocol},
		{fakeStep{resp: Response{StatusCode: 500, Body: []byte("truncated")}}, ExitCommandFailed},
	} {
		ft := &fakeTransport{steps: []fakeStep{tc.step, okStep()}}
		_, err := newTestClient(ft).ExecReloadTolerant("write", ExecOptions{BinaryIO: true}, 3)
		ue := AsUpipeError(err)
		if ue == nil || ue.Code != tc.code || ue.Retryable || ue.Guidance == nil || ue.Guidance.Category != "outcome_unknown" || ue.Guidance.Action != "verify_state" || ft.calls != 1 {
			t.Fatalf("write=%+v, calls=%d", ue, ft.calls)
		}
	}
}
