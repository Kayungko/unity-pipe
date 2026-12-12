package commands

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

// Trace every request so a retry of the mutating command cannot pass as a poll.
type buildTrace struct {
	t        *testing.T
	calls    []string
	terminal string
}

func (b *buildTrace) Close() error { return nil }
func (b *buildTrace) Do(req protocol.Request) (protocol.Response, error) {
	cmd, _, _, _ := execBody(b.t, &captureTransport{last: req})
	b.calls = append(b.calls, cmd)
	result := b.terminal
	switch len(b.calls) {
	case 1:
		result = `{"status":"queued","buildId":"b1"}`
	case 2:
		return protocol.Response{}, errors.New("connection dropped during reload")
	case 3:
		result = `{"status":"building","buildId":"b1","elapsedMs":1200}`
	}
	// build_status returns a JSON string, build returns an object.
	if len(b.calls) > 1 {
		wire, _ := json.Marshal(result)
		result = string(wire)
	}
	return protocol.Response{StatusCode: 200, Body: []byte(`{"success":true,"result":` + result + `}`)}, nil
}

func TestBuildReloadOnlyRetriesStatus(t *testing.T) {
	for _, tc := range []struct {
		name, terminal string
		code           int
	}{
		{"success", `{"buildId":"b1","status":"completed","result":"Succeeded"}`, 0},
		{"warnings only", `{"buildId":"b1","status":"completed","result":"Succeeded","totalErrors":0,"errors":[],"totalWarnings":2}`, 0},
		{"contradictory summary", `{"buildId":"b1","status":"completed","result":"Succeeded","totalErrors":1}`, 20},
		{"step assertion", `{"buildId":"b1","status":"completed","result":"Succeeded","totalErrors":0,"errors":[{"message":"Assertion failed"}]}`, 20},
		{"cancelled with errors", `{"buildId":"b1","status":"completed","result":"Cancelled","totalErrors":1}`, 22},
		{"failed", `{"buildId":"b1","status":"completed","result":"Failed","totalErrors":1}`, 20},
		{"interrupted", `{"buildId":"b1","status":"interrupted","message":"queue lost"}`, 20},
		{"cancelled", `{"buildId":"b1","status":"completed","result":"Cancelled"}`, 22},
		{"foreign report", `{"buildId":"b2","status":"completed","result":"Succeeded"}`, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			transport := &buildTrace{t: t, terminal: tc.terminal}
			rt := newJobRuntime(nil, 5*time.Second)
			rt.Client.Transport = transport
			got, err := BuildCommand().Run(rt, []string{"--confirm"})
			if tc.code != 0 {
				failure := protocol.AsUpipeError(err)
				if failure == nil || failure.Code != tc.code {
					t.Fatalf("expected exit %d, got %v", tc.code, err)
				}
				got = failure.Data
			} else if err != nil {
				t.Fatal(err)
			}
			if len(transport.calls) != 4 || transport.calls[0] != "build" {
				t.Fatalf("requests: %v", transport.calls)
			}
			for _, cmd := range transport.calls[1:] {
				if cmd != "build_status" {
					t.Fatalf("unexpected retry: %v", transport.calls)
				}
			}
			if string(mustMarshal(got)) != tc.terminal {
				t.Fatalf("lost terminal report: %s", mustMarshal(got))
			}
		})
	}
}
