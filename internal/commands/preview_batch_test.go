package commands

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestPreviewBatchUsageIdentifiesInvalidArgument(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--output-dir", "out"}, "--config"},
		{[]string{"--config", "cases.json"}, "--output-dir"},
		{[]string{"--config", "cases.json", "--output-dir", "out", "--project-path", "A"}, "playerExe"},
		{[]string{"--config", "cases.json", "--output-dir", "out", "--player-path", "B"}, "playerExe"},
		{[]string{"--config", "cases.json", "--output-dir", "out", "--timeout=-1s"}, "--timeout"},
		{[]string{"--config", "cases.json", "--output-dir", "out", "extra"}, "positional"},
	} {
		_, err := PreviewBatchCommand().Run(&Runtime{Opts: &options.Options{}}, tc.args)
		if err == nil || protocol.AsUpipeError(err).Code != protocol.ExitUsage || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: expected usage error mentioning %q, got %v", tc.args, tc.want, err)
		}
	}
}

func TestPreviewResolutionExpansion(t *testing.T) {
	dir := t.TempDir()
	path, out := filepath.Join(dir, "input.json"), filepath.Join(dir, "out")
	read := func(cases string) (previewBatchConfig, error) {
		t.Helper()
		if err := os.WriteFile(path, []byte(`{"playerExe":"Test.exe","cases":[`+cases+`]}`), 0600); err != nil {
			t.Fatal(err)
		}
		return readPreviewBatch(path, out)
	}
	spec, err := read(`{"id":"ui","bundleDir":"A","captureNode":"/Panel/Title","clip":"Open","time":0,
		"resolutions":[{"width":640,"height":360,"baseline":"screen.png","nodeBaseline":"part.png"},{"width":480,"height":800}]},
		{"id":"old","bundleDir":"B"}`)
	if err != nil || len(spec.Cases) != 3 {
		t.Fatalf("manifest: %+v %v", spec, err)
	}
	a, b, c := spec.Cases[0], spec.Cases[1], spec.Cases[2]
	if a.ID != "ui-640x360" || a.NodeBaseline != filepath.Join(dir, "part.png") || a.Baseline != filepath.Join(dir, "screen.png") ||
		b.ID != "ui-480x800" || b.NodeBaseline != "" || b.Baseline != "" || b.CaptureNode != "/Panel/Title" || b.Time == nil || *b.Time != 0 ||
		c.ID != "old" || c.Width != 768 || c.Height != 768 {
		t.Fatalf("incorrect expansion: %+v", spec)
	}
	for _, tail := range []string{
		`"resolutions":[]}`,
		`"resolutions":[{"width":100}]}`,
		`"resolutions":[{"width":63,"height":100}]}`,
		`"width":200,"resolutions":[{"width":100,"height":100}]}`,
		`"baseline":"shared.png","resolutions":[{"width":100,"height":100}]}`,
		`"resolutions":[{"width":100,"height":100},{"width":100,"height":100}]}`,
		`"resolutions":[{"width":100,"height":100}]},{"id":"UI-100x100","bundleDir":"B"}`,
		`"captureNode":"/Text","resolutions":[{"width":100,"height":100,"nodeBaseline":"out/item.png"}]}`,
		`"captureNode":"Title"}`, `"captureNode":"/Panel//Title"}`, `"captureNode":"/Title","node":"/Title"}`, `"nodeBaseline":"a.png"}`,
	} {
		if _, err := read(`{"id":"ui","bundleDir":"A",` + tail); err == nil {
			t.Errorf("accepted %s", tail)
		}
	}
}

func TestPreviewAnimationSampleValidation(t *testing.T) {
	for _, tc := range []struct {
		input string
		valid bool
	}{
		{`{}`, true},
		{`{"clip":"Walk","time":0}`, true},
		{`{"clip":"Walk","time":0.125}`, true},
		{`{"clip":"Walk"}`, false},
		{`{"time":0}`, false},
		{`{"clip":"Walk","time":null}`, false},
		{`{"clip":"Walk","time":-0.1}`, false},
		{`{"clip":"Walk","time":1e100}`, false},
		{`{"clip":" ","time":0}`, false},
		{`{"clip":"Walk","time":0,"node":"/Image"}`, false},
	} {
		item := previewBatchCase{BundleDir: "A", Width: 768, Height: 768}
		if err := json.Unmarshal([]byte(tc.input), &item); err != nil {
			t.Fatal(err)
		}
		if err := item.validate(); (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.input, err)
		}
		if tc.valid {
			job := previewSessionRequest{previewAnimation: item.previewAnimation}
			var sent previewAnimation
			if err := json.Unmarshal(mustMarshal(job), &sent); err != nil || sent.Clip != item.Clip ||
				(sent.Time == nil) != (item.Time == nil) || sent.Time != nil && *sent.Time != *item.Time {
				t.Errorf("animation request lost precision or presence: %s", tc.input)
			}
		}
	}
	for _, seconds := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if (previewAnimation{Clip: "Walk", Time: &seconds}).validate("") == nil {
			t.Errorf("accepted %v", seconds)
		}
	}
}

func TestPreviewSamplingRequiresAdvertisedSupport(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "Legacy.exe")
	metadata := []byte(`{"schema":1,"target":"StandaloneWindows64","unityVersion":"2022.3.23f1","projectGuid":"example","previewSession":true}`)
	if err := os.WriteFile(exe+".scene-preview.json", metadata, 0600); err != nil {
		t.Fatal(err)
	}
	zero := 0.0
	request := previewReplacement{previewAnimation: previewAnimation{Clip: "Walk", Time: &zero}}
	got, err := renderPreviewInContext(context.Background(), exe, dir, filepath.Join(dir, "shot.png"), "", 768, 768, time.Second, request, nil)
	if err == nil || !strings.Contains(err.Error(), "animation sampling") || got.PlayerPID != 0 || got.Stage != "validate" {
		t.Fatalf("must reject unsupported Player before launch: %+v %v", got, err)
	}
}

func TestPreviewSessionRequiresAdvertisedSupport(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "Legacy.exe")
	metadata := []byte(`{"schema":1,"target":"StandaloneWindows64","unityVersion":"2022.3.23f1","projectGuid":"example"}`)
	if err := os.WriteFile(exe+".scene-preview.json", metadata, 0600); err != nil {
		t.Fatal(err)
	}
	spec := previewBatchConfig{reusePlayer: true, PlayerExe: exe, Cases: []previewBatchCase{
		{ID: "first", BundleDir: dir}, {ID: "second", BundleDir: dir},
	}}
	_, err := runPreviewBatch(context.Background(), spec, dir, time.Second, false)
	failure := protocol.AsUpipeError(err)
	if failure == nil || failure.Code != protocol.ExitCommandFailed {
		t.Fatalf("legacy host: %v", err)
	}
	report := failure.Data.(previewBatchReport)
	if report.Session == nil || report.Session.PlayerPID != 0 || report.Session.Requests != 0 ||
		!strings.Contains(report.Cases[0].Message, "--reuse-player") || report.Cases[1].Status != "not_run" {
		t.Fatalf("legacy Player must not launch: %+v", report)
	}
}

func TestPreviewSessionDoesNotReadPreviousReceipt(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "1"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "1", "result.json"), []byte(`{"success":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := previewSession{root: root, player: &batchEditor{done: make(chan struct{})}, report: previewSessionReport{Requests: 1, PlayerPID: 17}}
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	var result previewResult
	job := previewSessionRequest{Directory: "bundle-B", Width: 512, Height: 256, Node: "/Target", Image: true, Crop: true}
	_, err := s.capture(ctx, "", job, &result)
	if err != context.DeadlineExceeded || !s.broken || result.SessionRequest != 2 || result.PlayerPID != 17 {
		t.Fatalf("stale result or replay: %+v %v", result, err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "2", "request.json"))
	var sent previewSessionRequest
	if err != nil || json.Unmarshal(raw, &sent) != nil || sent != job {
		t.Fatalf("request: %s %v", raw, err)
	}
}

func TestPreviewSessionStopsOnPlayerExit(t *testing.T) {
	done := make(chan struct{})
	close(done)
	s := previewSession{root: t.TempDir(), player: &batchEditor{done: done}}
	_, err := s.capture(context.Background(), "", previewSessionRequest{}, &previewResult{})
	if err == nil || !s.broken || s.report.Requests != 0 {
		t.Fatalf("dead Player: %v", err)
	}
}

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
