package commands

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestRuntimeWaitObservations(t *testing.T) {
	const missing = `{"frame":7,"matched":0,"nodes":[]}`
	const found = `{"frame":9,"matched":1,"nodes":[{"instanceId":-42,"activeInHierarchy":false,"components":[{"text":""},{"control":{"isOn":false,"value":0,"interactable":true}}]}]}`
	for _, tc := range []struct {
		kind     string
		expected any
		want     bool
	}{
		{"present", nil, true}, {"absent", nil, false}, {"text", "", true}, {"value", float32(0), true},
		{"active", false, true}, {"is-on", false, true}, {"interactable", true, true}, {"text", "new", false},
	} {
		c := runtimeCondition{kind: tc.kind, expected: tc.expected}
		for raw, want := range map[string]bool{missing: tc.kind == "absent", found: tc.want} {
			o, err := c.observe(json.RawMessage(raw))
			if err != nil || c.matches(&runtimeWaitResult{Last: o}) != want {
				t.Fatalf("%s %s: %+v %v", tc.kind, raw, o, err)
			}
		}
	}
	c := runtimeCondition{kind: "scene", changed: true}
	out := runtimeWaitResult{}
	for i, handle := range []int{1, 1, 2} {
		out.Last = &runtimeObservation{Value: "same name", SceneHandle: handle}
		if c.matches(&out) != (i == 2) {
			t.Fatal("scene handle change")
		}
	}
}

func TestRuntimeWaitRefusesUncertainMatches(t *testing.T) {
	for _, tc := range []struct {
		kind, raw string
		exit      int
	}{
		{"absent", `{"frame":1}`, 30},
		{"absent", `{"frame":1,"matched":0,"nodes":null}`, 30},
		{"scene", `{"frame":1,"matched":0,"nodes":[]}`, 30},
		{"text", `{"frame":1,"matched":2,"nodes":[{}]}`, 20},
		{"text", `{"frame":1,"matched":1,"nodes":[{"instanceId":1,"activeInHierarchy":true,"components":[]}]}`, 20},
	} {
		_, err := (runtimeCondition{kind: tc.kind}).observe(json.RawMessage(tc.raw))
		if err == nil || protocol.AsUpipeError(err).Code != tc.exit {
			t.Errorf("%s: %v", tc.raw, err)
		}
	}
}

func TestRuntimeWaitRejectsInvalidOptions(t *testing.T) {
	for _, args := range [][]string{
		{"--condition", "absent"}, {"--condition", "present", "--path", "A", "--changed"},
		{"--condition", "value", "--name", "A", "--expected", "NaN"},
		{"--condition", "text", "--name", "A", "--expected", "x", "--changed"},
		{"--condition", "active", "--name", "A", "--expected", "off"},
		{"--condition", "scene", "--name", "A", "--changed"},
	} {
		_, err := WaitRuntimeCommand().Run(&Runtime{Opts: &options.Options{}}, args)
		if err == nil || protocol.AsUpipeError(err).Code != 2 {
			t.Errorf("%v: %v", args, err)
		}
	}
}

type waitingTransport struct{ cancel context.CancelFunc }

func (w waitingTransport) Close() error { return nil }
func (w waitingTransport) Do(req protocol.Request) (protocol.Response, error) {
	if w.cancel != nil {
		w.cancel()
	}
	<-req.Context.Done()
	return protocol.Response{}, req.Context.Err()
}

func TestRuntimeWaitStopsInflightAndPinsSession(t *testing.T) {
	for _, mode := range []string{"cancel", "timeout", "replace"} {
		t.Run(mode, func(t *testing.T) {
			budget := time.Second
			if mode == "timeout" {
				budget = 50 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(context.Background(), budget)
			defer cancel()
			calls := 0
			client := &protocol.PipelineClient{Source: func() (*protocol.InstanceDescriptor, error) {
				calls++
				return &protocol.InstanceDescriptor{Pid: os.Getpid(), Port: 7810 + calls}, nil
			}}
			want := 22
			switch mode {
			case "cancel":
				client.Transport = waitingTransport{cancel}
			case "timeout":
				client.Transport = waitingTransport{}
				want = 21
			case "replace":
				client.Transport = &scriptedExecTransport{steps: []protocol.Response{execResp(`{"success":true,"result":{"frame":8,"matched":0,"nodes":[]}}`)}}
				want = 11
			}
			out, err := waitRuntime(ctx, client, runtimeCondition{kind: "present"})
			if err == nil || protocol.AsUpipeError(err).Code != want || out.Attempts != 1 {
				t.Fatalf("%+v %v", out, err)
			}
			if mode == "replace" && (out.Last == nil || out.Last.Frame != 8) {
				t.Fatal("missing last observation")
			}
		})
	}
}
