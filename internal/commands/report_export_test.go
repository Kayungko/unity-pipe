package commands

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func exportFixture(t *testing.T) (string, []byte) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "本地 报告")
	a, err := newSequenceArchive(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	buf := new(bytes.Buffer)
	if err = png.Encode(buf, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	step := archivedStep{stepReport: stepReport{Index: 1, Op: "assert", Status: "failed", Result: map[string]any{"id": int64(9007199254740993)}},
		Logs: []consoleEntry{{Message: "private log <script>"}}}
	if err = a.saveCapture(&step, &sequenceCapture{Base64: buf.Bytes(), Frame: 45, Source: "screen"}); err != nil {
		t.Fatal(err)
	}
	a.Steps = []archivedStep{step}
	a.finish(sequenceResult{FailedStep: 1, Status: "failed"}, "bad pixel <script>", 20)
	if a.summary.Status != "complete" {
		t.Fatal(a.summary)
	}
	return dir, buf.Bytes()
}

func TestReportExportPortable(t *testing.T) {
	dir, pngBytes := exportFixture(t)
	output := filepath.Join(t.TempDir(), "独立 report.html")
	command := ReportExportCommand()
	if !command.NoRuntime {
		t.Fatal("must not resolve an instance")
	}
	rt := &Runtime{Opts: &options.Options{}}
	args := []string{"--report-dir", dir, "--output", output}
	data, err := command.Run(rt, args)
	if err != nil {
		t.Fatal(err)
	}
	r := data.(exportReceipt)
	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if r.ExitCode != 20 || r.FailedStep != 1 || r.Verified != 1 || r.Screenshots != 1 || r.SHA256 != fmt.Sprintf("%x", sha256.Sum256(raw)) || r.Bytes != int64(len(raw)) {
		t.Fatalf("bad receipt: %+v", r)
	}
	page := string(raw)
	if strings.Count(page, "bad pixel &lt;script&gt;") != 2 {
		t.Fatal("missing failure message in summary or step")
	}
	for _, need := range []string{"bad pixel &lt;script&gt;", "9007199254740993", "img-src data:", "href=\"#step-1\"", "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes), fmt.Sprintf("%x", sha256.Sum256(pngBytes))} {
		if !strings.Contains(page, need) {
			t.Fatalf("missing %q", need)
		}
	}
	for _, bad := range []string{"private log", "<script>", "report.json", dir, "#ZgotmplZ", "src=\"step-"} {
		if strings.Contains(page, bad) {
			t.Fatalf("found %s", bad)
		}
	}
	if _, err = command.Run(rt, args); err == nil || protocol.AsUpipeError(err).Code != 20 {
		t.Fatal("existing output accepted")
	}
	if after, err := os.ReadFile(output); err != nil || !bytes.Equal(after, raw) {
		t.Fatal("output changed")
	}
	if _, err = command.Run(rt, nil); err == nil || protocol.AsUpipeError(err).Code != 2 {
		t.Fatal("missing flags")
	}
}

func TestReportExportOldCaptureAndInterruptedStep(t *testing.T) {
	dir, _ := exportFixture(t)
	manifest := filepath.Join(dir, "report.json")
	var a sequenceArchive
	b, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &a); err != nil {
		t.Fatal(err)
	}
	a.Steps[0].ImageSHA256 = ""
	a.Steps[0].Source = "rerender"
	a.Steps[0].Status = "completed"
	a.Steps = append(a.Steps, archivedStep{stepReport: stepReport{Op: "wait", Index: 2, Status: "cancelled"}})
	a.Completed, a.Status, a.FailedStep, a.ExitCode = 1, "cancelled", 2, 22
	if err = os.WriteFile(manifest, mustMarshal(a), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "report.html")
	r, err := exportSequence(dir, out, true)
	if err != nil || r.Verified != 0 || r.Screenshots != 1 || r.ExitCode != 22 {
		t.Fatal(r, err)
	}
	page, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"private log &lt;script&gt;", "Camera re-render", "No screenshot recorded", "Failed step 2"} {
		if !bytes.Contains(page, []byte(want)) {
			t.Fatal(want)
		}
	}
}

func TestReportExportRejectsBadEvidence(t *testing.T) {
	for _, kind := range []string{"escape", "missing", "corrupt", "replaced", "link", "trailing", "wrongStep", "missingSummary"} {
		t.Run(kind, func(t *testing.T) {
			dir, pic := exportFixture(t)
			manifest := filepath.Join(dir, "report.json")
			file := filepath.Join(dir, "step-001.png")
			out := filepath.Join(t.TempDir(), "report.html")
			raw, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "escape":
				raw = bytes.ReplaceAll(raw, []byte("step-001.png"), []byte("../step-001.png"))
				err = os.WriteFile(filepath.Join(dir, "..", "step-001.png"), pic, 0600)
			case "missing":
				err = os.Remove(file)
			case "link":
				other := filepath.Join(dir, "other.png")
				if err = os.Rename(file, other); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(other, file); err != nil {
					t.Skip(err)
				}
			case "corrupt", "replaced":
				img := new(bytes.Buffer)
				if err = png.Encode(img, image.NewGray(image.Rect(0, 0, 2, 3))); err != nil {
					t.Fatal(err)
				}
				if kind == "corrupt" {
					raw = bytes.ReplaceAll(raw, []byte("imageSha256"), []byte("legacy"))
					img.Truncate(img.Len() - 5)
				}
				err = os.WriteFile(file, img.Bytes(), 0600)
			case "trailing":
				raw = append(raw, []byte("{}")...)
			case "wrongStep":
				raw = bytes.ReplaceAll(raw, []byte(`"index": 1`), []byte(`"index": 2`))
			case "missingSummary":
				raw = []byte("{}")
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(manifest, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err = exportSequence(dir, out, false); err == nil {
				t.Fatal("accepted invalid input")
			}
			if _, err = os.Stat(out); !os.IsNotExist(err) {
				t.Fatal("unexpected artifact")
			}
		})
	}
}
