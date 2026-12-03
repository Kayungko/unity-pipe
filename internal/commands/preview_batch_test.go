package commands

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestPreviewBatchPreflightAndCancellationReport(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "manifest.json")
	out := filepath.Join(dir, "output")
	input := previewBatchConfig{PlayerExe: "Preview.exe", Cases: []previewBatchCase{
		{ID: "mesh", BundleDir: "bundle", Baseline: "baseline.png"},
		{ID: "Mesh", BundleDir: "bundle"},
	}}
	save := func() {
		t.Helper()
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(config, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save()
	if _, err := readPreviewBatch(config, out); err == nil {
		t.Fatal("case-insensitive duplicate IDs must be refused")
	}

	input.Cases[1].ID = "retry"
	input.Cases[0].Baseline = filepath.Join(out, "mesh", "preview.png")
	save()
	if _, err := readPreviewBatch(config, out); err == nil {
		t.Fatal("a case may not use its own generated image as a baseline")
	}

	input.Cases[0].Baseline = "baseline.png"
	save()
	spec, err := readPreviewBatch(config, out)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Cases[0].Width != 768 || spec.Cases[0].Baseline != filepath.Join(dir, "baseline.png") {
		t.Fatalf("missing defaults or incorrect baseline resolution: %#v", spec.Cases[0])
	}
	if err := os.Mkdir(out, 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = runPreviewBatch(ctx, spec, out, 0, false)
	if ue := protocol.AsUpipeError(err); ue == nil || ue.Code != protocol.ExitJobCancelled {
		t.Fatalf("expected cancelled batch, got %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report previewBatchReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.ExitCode != protocol.ExitJobCancelled || len(report.Cases) != 2 ||
		report.Cases[0].Status != "not_run" || report.Cases[1].Status != "not_run" {
		t.Fatalf("missing unstarted cases in cancellation report: %#v", report)
	}
}
