package protocol

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestWriteResponseLossStopsReplay(t *testing.T) {
	for _, cmd := range []struct {
		name string
		job  bool
	}{
		{"change_object", false}, {"set_serialized_fields", false}, {"eval", false}, {"editor_status", true},
	} {
		t.Run(cmd.name, func(t *testing.T) {
			ft := &fakeTransport{steps: []fakeStep{{err: errors.New("EOF")}, okStep()}}
			_, err := newTestClient(ft).ExecReloadTolerant(cmd.name, ExecOptions{Job: cmd.job}, 3)
			failure := AsUpipeError(err)
			if failure == nil || failure.Code != ExitConnectionLost || failure.Kind != "ConnectionLost" || failure.Retryable {
				t.Fatalf("unexpected error: %+v", failure)
			}
			state, ok := failure.Data.(map[string]string)
			if g := failure.Guidance; g == nil || g.Category != "outcome_unknown" || g.Action != "verify_state" {
				t.Fatalf("lost write guidance: %+v", g)
			}
			if !ok || state["outcome"] != "unknown" || state["command"] != cmd.name || ft.calls != 1 {
				t.Fatalf("outcome = %v, calls = %d", failure.Data, ft.calls)
			}
		})
	}
}

func TestReloadTolerantCanRetryBeforeSendAndForKnownReads(t *testing.T) {
	for _, test := range []struct {
		command string
		err     error
	}{
		{"change_object", &RequestNotSent{Cause: errors.New("connection refused")}},
		{"editor_status", errors.New("EOF")},
	} {
		ft := &fakeTransport{steps: []fakeStep{{err: test.err}, okStep()}}
		if _, err := newTestClient(ft).ExecReloadTolerant(test.command, ExecOptions{}, 2); err != nil || ft.calls != 2 {
			t.Fatalf("%s: calls = %d, err = %v", test.command, ft.calls, err)
		}
	}
}

func TestReloadTolerantReturnsModalBusyImmediately(t *testing.T) {
	body := `{"status":"busy","busyReason":"blocked_by_dialog","retryable":true}`
	ft := &fakeTransport{steps: []fakeStep{{resp: Response{StatusCode: 503, Body: []byte(body)}}, okStep()}}
	_, err := newTestClient(ft).ExecReloadTolerant("change_object", ExecOptions{}, 3)
	failure := AsUpipeError(err)
	if failure == nil || failure.Code != ExitBusy || !failure.Retryable || ft.calls != 1 {
		t.Fatalf("calls = %d, err = %+v", ft.calls, failure)
	}
}

// recordingTransport captures every request so tests can assert on the wire
// format (body fields, round-trip deadline) while scripting responses.
type recordingTransport struct {
	fakeTransport
	reqs []Request
}

func (r *recordingTransport) Do(req Request) (Response, error) {
	r.reqs = append(r.reqs, req)
	return r.fakeTransport.Do(req)
}

func okStep() fakeStep {
	return fakeStep{resp: Response{StatusCode: 200, Body: []byte(`{"success":true,"command":"x","result":null}`)}}
}

// The server consumes the request-body timeout as milliseconds
// (CommandExecutionRequest.Timeout → dispatcherTimeoutMs). The client must
// therefore send milliseconds, not seconds.
func TestExecSendsTimeoutInMillis(t *testing.T) {
	rt := &recordingTransport{fakeTransport: fakeTransport{steps: []fakeStep{okStep()}}}
	_, err := newTestClient(rt).Exec("x", ExecOptions{Timeout: 90 * time.Second})
	if err != nil {
		t.Fatalf("exec failed: %v", err)
	}
	if len(rt.reqs) != 1 {
		t.Fatalf("expected 1 request, got %d", len(rt.reqs))
	}
	var body struct {
		Timeout *int64 `json:"timeout"`
	}
	if err := json.Unmarshal(rt.reqs[0].Body, &body); err != nil {
		t.Fatalf("unmarshal request body: %v", err)
	}
	if body.Timeout == nil {
		t.Fatal("timeout field missing from request body")
	}
	if *body.Timeout != 90000 {
		t.Fatalf("body timeout = %d, want 90000 (90s in milliseconds)", *body.Timeout)
	}
}

func TestExecSendsDefaultTimeoutWhenUnset(t *testing.T) {
	rt := &recordingTransport{fakeTransport: fakeTransport{steps: []fakeStep{okStep()}}}
	_, err := newTestClient(rt).Exec("x", ExecOptions{})
	if err != nil {
		t.Fatalf("exec failed: %v", err)
	}
	var body struct {
		Timeout *int64 `json:"timeout"`
	}
	if err := json.Unmarshal(rt.reqs[0].Body, &body); err != nil {
		t.Fatalf("unmarshal request body: %v", err)
	}
	if body.Timeout == nil {
		t.Fatal("timeout must be sent when unset so the server does not fall back to 60s")
	}
	want := DefaultRoundTripTimeout.Milliseconds()
	if *body.Timeout != want {
		t.Fatalf("body timeout = %d, want %d (10m default in milliseconds)", *body.Timeout, want)
	}
}

// Without an explicit timeout the round-trip deadline must be the 10-minute
// default (+30s margin), not the transport's 120s default.
func TestExecSendsVerboseTrue(t *testing.T) {
	rt := &recordingTransport{fakeTransport: fakeTransport{steps: []fakeStep{okStep()}}}
	_, err := newTestClient(rt).Exec("x", ExecOptions{})
	if err != nil {
		t.Fatalf("exec failed: %v", err)
	}
	var body struct {
		Verbose bool `json:"verbose"`
	}
	if err := json.Unmarshal(rt.reqs[0].Body, &body); err != nil {
		t.Fatalf("unmarshal request body: %v", err)
	}
	if !body.Verbose {
		t.Fatal("verbose must default true so 0.6 lean envelopes keep command/executedAt")
	}
}

func TestExecAppliesDefaultRoundTripTimeout(t *testing.T) {
	rt := &recordingTransport{fakeTransport: fakeTransport{steps: []fakeStep{okStep()}}}
	_, err := newTestClient(rt).Exec("x", ExecOptions{})
	if err != nil {
		t.Fatalf("exec failed: %v", err)
	}
	want := DefaultRoundTripTimeout + 30*time.Second
	if got := rt.reqs[0].Timeout; got != want {
		t.Fatalf("round-trip deadline = %v, want %v (10m default + 30s margin)", got, want)
	}

	// Explicit timeout keeps the same structure: value + 30s margin.
	rt2 := &recordingTransport{fakeTransport: fakeTransport{steps: []fakeStep{okStep()}}}
	_, _ = newTestClient(rt2).Exec("x", ExecOptions{Timeout: 2 * time.Minute})
	if got, want := rt2.reqs[0].Timeout, 2*time.Minute+30*time.Second; got != want {
		t.Fatalf("explicit round-trip = %v, want %v", got, want)
	}
}

func TestWaitResultUsesBoundedRoundTripAndExitTimeout(t *testing.T) {
	rt := &recordingTransport{fakeTransport: fakeTransport{steps: []fakeStep{
		{resp: Response{StatusCode: 200, Body: []byte(`{"success":true,"result":{"status":"timed_out","condition":"playing"}}`)}},
	}}}
	_, err := newTestClient(rt).Exec("wait", ExecOptions{
		Parameters: map[string]any{"timeout_ms": float64(350)},
	})
	failure := AsUpipeError(err)
	if failure == nil || failure.Code != ExitTimeout || failure.Data == nil {
		t.Fatalf("wait error = %v, want exit 21 with details", err)
	}
	if got, want := rt.reqs[0].Timeout, 2350*time.Millisecond; got != want {
		t.Fatalf("wait round-trip = %v, want %v", got, want)
	}
}

// A server that stays busy (503) through the whole ladder must surface
// ErrBusy (exit 13) on exhaustion, not ErrConnectionLost (exit 11).
func TestReloadTolerantExhaustionPropagatesBusy(t *testing.T) {
	ft := &fakeTransport{steps: []fakeStep{
		{resp: Response{StatusCode: 503, Body: []byte(`{"error":"Busy","errorDetails":"editor settling"}`)}},
		{resp: Response{StatusCode: 503, Body: []byte(`{"error":"Busy","errorDetails":"editor settling"}`)}},
		{resp: Response{StatusCode: 503, Body: []byte(`{"error":"Busy","errorDetails":"editor settling"}`)}},
	}}
	_, err := newTestClient(ft).ExecReloadTolerant("x", ExecOptions{}, 3)
	ue := AsUpipeError(err)
	if ue.Code != ExitBusy {
		t.Fatalf("want ExitBusy (13) after busy-exhausted ladder, got %+v", ue)
	}
	if !ue.Retryable {
		t.Fatalf("exhausted-busy must stay retryable: %+v", ue)
	}
	if ft.calls != 3 {
		t.Fatalf("expected exactly 3 attempts, got %d", ft.calls)
	}
}

// Connection-class exhaustion keeps the ErrConnectionLost contract.
func TestReloadTolerantExhaustionKeepsConnectionLost(t *testing.T) {
	ft := &fakeTransport{} // connection refused forever
	_, err := newTestClient(ft).ExecReloadTolerant("x", ExecOptions{}, 3)
	ue := AsUpipeError(err)
	if ue.Code != ExitConnectionLost {
		t.Fatalf("want ExitConnectionLost (11), got %+v", ue)
	}
}

// ErrBusy must carry the server's 503/429 response envelope in Data.
func TestErrBusyCarriesServerEnvelope(t *testing.T) {
	serverBody := `{"error":"Busy","errorDetails":"job queue full","activeJobs":100}`
	ft := &fakeTransport{steps: []fakeStep{
		{resp: Response{StatusCode: 503, Body: []byte(serverBody)}},
	}}
	_, err := newTestClient(ft).Exec("x", ExecOptions{})
	ue := AsUpipeError(err)
	if ue.Code != ExitBusy {
		t.Fatalf("want ExitBusy, got %+v", ue)
	}
	raw, ok := ue.Data.(json.RawMessage)
	if !ok || len(raw) == 0 {
		t.Fatalf("ErrBusy.Data must be a non-empty json.RawMessage, got %#v", ue.Data)
	}
	if string(raw) != serverBody {
		t.Fatalf("ErrBusy.Data = %s, want the server 503 body verbatim", raw)
	}
}

func TestCancelJobBodyUsesId(t *testing.T) {
	rt := &recordingTransport{fakeTransport: fakeTransport{steps: []fakeStep{
		{resp: Response{StatusCode: 200, Body: []byte(`{"jobId":"abc","state":"canceled"}`)}},
	}}}
	got, err := newTestClient(rt).CancelJob("abc")
	if err != nil {
		t.Fatalf("CancelJob: %v", err)
	}
	if got.JobId != "abc" || got.State != "canceled" {
		t.Fatalf("response = %+v, want jobId=abc state=canceled", got)
	}
	if len(rt.reqs) != 1 || rt.reqs[0].Path != "/api/job/cancel" {
		t.Fatalf("request = %+v, want POST /api/job/cancel", rt.reqs)
	}
	var body map[string]string
	if err := json.Unmarshal(rt.reqs[0].Body, &body); err != nil {
		t.Fatalf("body %s: %v", rt.reqs[0].Body, err)
	}
	if body["id"] != "abc" {
		t.Fatalf("id = %q, want abc (server reads parsed[\"id\"])", body["id"])
	}
}
