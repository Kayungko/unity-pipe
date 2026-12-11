package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

type consoleTransport func(protocol.Request) (protocol.Response, error)

func (f consoleTransport) Do(req protocol.Request) (protocol.Response, error) { return f(req) }
func (consoleTransport) Close() error                                         { return nil }

func TestFollowConsoleCarriesCursorAcrossReconnectAndReportsReset(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var output bytes.Buffer
	var steps int
	client := protocol.PipelineClient{
		Source: func() (*protocol.InstanceDescriptor, error) { return &protocol.InstanceDescriptor{Port: 7802}, nil },
		Transport: consoleTransport(func(req protocol.Request) (protocol.Response, error) {
			if !req.CloseConnection {
				t.Fatal("Console queries must not leave an idle HTTP connection across Editor reloads")
			}
			var body struct {
				Command string         `json:"command"`
				Params  map[string]any `json:"parameters"`
			}
			if err := json.Unmarshal(req.Body, &body); err != nil {
				t.Fatal(err)
			}
			steps++
			switch steps {
			case 1:
				if body.Command != "console_status" {
					t.Fatalf("tail=0 must start at the live cursor: %+v", body)
				}
				return execResp(`{"success":true,"result":{"session":"one","cursor":21,"entries":[]}}`), nil
			case 2, 3:
				if body.Command != "console" || body.Params["since-session"] != "one" ||
					body.Params["since"] != float64(21) || body.Params["tail"] != float64(consoleCapacity) || body.Params["level"] != "warn" {
					t.Fatalf("incorrect query after initial baseline or reconnect: %+v", body)
				}
				if steps == 2 {
					return protocol.Response{}, errors.New("Editor reloading")
				}
				return execResp(`{"success":true,"result":{"session":"two","cursor":5,"entries":[{"seq":4,"level":"error","message":"Assets\\BurstProbe.cs(8,9): error BC1016: Invalid parameter"}],"dropped":true,"reset":true}}`), nil
			case 4:
				if body.Params["since-session"] != "two" || body.Params["since"] != float64(5) {
					t.Fatalf("new cursor must include skipped level-filtered entries: %+v", body)
				}
				cancel()
				return protocol.Response{}, context.Canceled
			default:
				t.Fatal("unexpected extra poll")
				return protocol.Response{}, nil
			}
		}),
	}
	err := protocol.AsUpipeError(followConsole(ctx, client, 0, "warn", &output, true))
	if err == nil || err.Code != protocol.ExitJobCancelled {
		t.Fatalf("cancellation: %v", err)
	}
	if got := err.Data; got != (consoleFollowSummary{Session: "two", Cursor: 5, Gaps: 1, Emitted: 1}) {
		t.Fatalf("unexpected final cursor: %+v", got)
	}
	dec := json.NewDecoder(&output)
	var gap, entry consoleEvent
	if dec.Decode(&gap) != nil || dec.Decode(&entry) != nil || dec.More() ||
		gap.Event != "gap" || !gap.Reset || !gap.Dropped || gap.Session != "two" ||
		entry.Event != "entry" || entry.Entry == nil || entry.Entry.Diagnostic == nil ||
		entry.Entry.Diagnostic.Code != "BC1016" || entry.Entry.Diagnostic.File != "Assets/BurstProbe.cs" ||
		entry.Entry.Diagnostic.Line != 8 || entry.Entry.Diagnostic.Column != 9 {
		t.Fatalf("unexpected Console stream: gap=%+v entry=%+v", gap, entry)
	}
}
