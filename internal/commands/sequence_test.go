package commands

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestSequencePreflightChecksAllSteps(t *testing.T) {
	for _, bad := range []string{
		`{"op":"click","ref":"later"}`,
		`{"op":"query","path":"X","as":"submit"}`,
		`{"op":"type","path":"Input"}`,
		`{"op":"click","name":"not-a-path"}`,
		`{"op":"assert","condition":"text","changed":true,"path":"X"}`,
		`{"op":"wait","condition":"active","expected":"false","path":"X"}`,
		`{"op":"wait","condition":"scene","expected":"UI","timeout":"0s"}`,
		`{"op":"slide","normalizedValue":1.1,"path":"X"}`,
		`{"op":"click","path":"X","retry":true}`,
	} {
		raw := `{"version":1,"steps":[{"op":"query","path":"X","as":"submit"},{"op":"click","ref":"submit"},` + bad + `]}`
		plan, err := parseSequence([]byte(raw))
		if err == nil || plan != nil {
			t.Fatalf("accepted %s", bad)
		}
		failure := protocol.AsUpipeError(err)
		if failure.Code != 2 || failure.Data.(sequenceResult).FailedStep != 3 {
			t.Fatal(failure)
		}
	}
}

type sequenceTransport struct {
	calls  []string
	handle func(protocol.Request) (protocol.Response, error)
}

func (s *sequenceTransport) Close() error { return nil }
func (s *sequenceTransport) Do(req protocol.Request) (protocol.Response, error) {
	var body struct{ Command string }
	if err := json.Unmarshal(req.Body, &body); err != nil {
		return protocol.Response{}, err
	}
	s.calls = append(s.calls, body.Command)
	return s.handle(req)
}

func sequenceClient(s *sequenceTransport) *protocol.PipelineClient {
	return &protocol.PipelineClient{Transport: s, Source: func() (*protocol.InstanceDescriptor, error) {
		return &protocol.InstanceDescriptor{Pid: os.Getpid(), Port: 7800}, nil
	}}
}

func TestSequenceReferenceAndFailFast(t *testing.T) {
	plan, err := parseSequence([]byte(`{"version":1,"steps":[
 {"op":"query","name":"X","as":"button"},
 {"op":"click","ref":"button"},
 {"op":"assert","ref":"button","condition":"active","expected":false},
 {"op":"toggle","path":"never"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	tr := &sequenceTransport{}
	tr.handle = func(req protocol.Request) (protocol.Response, error) {
		if len(tr.calls) > 1 && !strings.Contains(string(req.Body), `"instanceId":-17`) {
			t.Fatal("lost reference")
		}
		if len(tr.calls) == 2 {
			return execResp(`{"success":true,"result":{"action":"click","instanceId":-17,"verified":true,"injected":true}}`), nil
		}
		return execResp(`{"success":true,"result":{"frame":4,"matched":1,"nodes":[{"instanceId":-17,"activeInHierarchy":true}]}}`), nil
	}
	out, err := runSequence(context.Background(), sequenceClient(tr), plan)
	if err == nil || protocol.AsUpipeError(err).Code != 20 || out.Completed != 2 || out.FailedStep != 3 || len(out.Steps) != 3 || strings.Join(tr.calls, ",") != "runtime_query,runtime_interact,runtime_query" {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestSequenceNeverReplaysInFlightInteraction(t *testing.T) {
	for _, tc := range []struct {
		mode string
		code int
	}{
		{"disconnect", 11}, {"cancel", 22}, {"timeout", 21}, {"corrupt", 30},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			plan, err := parseSequence([]byte(`{"version":1,"steps":[{"op":"click","path":"Button","timeout":"100ms"},{"op":"click","path":"never"}]}`))
			if err != nil {
				t.Fatal(err)
			}
			tr := &sequenceTransport{handle: func(req protocol.Request) (protocol.Response, error) {
				switch tc.mode {
				case "disconnect":
					return protocol.Response{}, errors.New("lost reply")
				case "corrupt":
					return execResp("invalid"), nil
				case "cancel":
					cancel()
				}
				select {
				case <-req.Context.Done():
					return protocol.Response{}, req.Context.Err()
				case <-time.After(time.Second):
					t.Fatal("context did not propagate")
					return protocol.Response{}, nil
				}
			}}
			out, err := runSequence(ctx, sequenceClient(tr), plan)
			if err == nil {
				t.Fatal("unexpected success")
			}
			fail := protocol.AsUpipeError(err)
			if fail.Code != tc.code || fail.Retryable || out.FailedStep != 1 || out.Steps[0].Outcome != "unknown" || len(tr.calls) != 1 {
				t.Fatalf("%+v %v", out, fail)
			}
			if _, err = json.Marshal(fail); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSequenceKeepsSessionAcrossSteps(t *testing.T) {
	plan, err := parseSequence([]byte(`{"version":1,"steps":[{"op":"assert","condition":"absent","name":"X"},{"op":"click","path":"never"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	tr := &sequenceTransport{handle: func(req protocol.Request) (protocol.Response, error) {
		return execResp(`{"success":true,"result":{"frame":1,"matched":0,"nodes":[]}}`), nil
	}}
	client := sequenceClient(tr)
	client.Source = func() (*protocol.InstanceDescriptor, error) {
		return &protocol.InstanceDescriptor{Pid: os.Getpid(), Port: 7800 + len(tr.calls)}, nil
	}
	out, err := runSequence(context.Background(), client, plan)
	if err == nil || protocol.AsUpipeError(err).Code != 11 || len(tr.calls) != 1 || out.FailedStep != 2 {
		t.Fatalf("%+v %v", out, err)
	}
}
