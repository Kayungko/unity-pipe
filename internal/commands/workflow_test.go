package commands

import (
	"context"
	"github.com/Kayungko/unity-pipe/internal/protocol"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkflowRecoveryNeverRepeatsUnacknowledgedWork(t *testing.T) {
	dir := t.TempDir()
	calls := 0
	action := func(context.Context, *Runtime, string) (any, error) {
		calls++
		if calls == 2 {
			return nil, protocol.ErrTimeout("lost response")
		}
		return true, nil
	}
	steps := []workflowStep{{Op: "preview", action: action}, {Op: "sequence", action: action}}
	run := func(key string, resume bool) error {
		_, err := executeWorkflow(context.Background(), nil, steps, key, dir, resume)
		return err
	}
	if err := run("a", false); err == nil || protocol.AsUpipeError(err).Data.(workflowReport).FailedStep != 2 {
		t.Fatal(err)
	}
	if run("b", true) == nil || run("a", true) == nil || calls != 2 {
		t.Fatal("replayed or accepted modified config")
	}
	if err := publishStep(filepath.Join(dir, "002-sequence", "result.json"), true); err != nil {
		t.Fatal(err)
	}
	if run("a", true) != nil || calls != 2 {
		t.Fatal("completed steps were replayed")
	}
}
func TestWorkflowPreflight(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "flow.json")
	for _, bad := range []string{`{"op":"compile","capture":"screen"}`, `{"op":"exec"}`, `{"op":"test","file":"a"}`, `{"op":"sequence","file":"missing"}`, `{"op":"player-run"}`} {
		if err := os.WriteFile(file, []byte(`{"version":1,"steps":[{"op":"compile"},`+bad+`]}`), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := prepareWorkflow(file, dir, dir, false); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
