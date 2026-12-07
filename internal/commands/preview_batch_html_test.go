package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewBatchHTMLUsesRelativeArtifactLinks(t *testing.T) {
	dir := t.TempDir()
	caseDir := filepath.Join(dir, "screen")
	report := previewBatchReport{
		HTMLPath: filepath.Join(dir, "report.html"),
		Cases: []previewBatchCaseReport{{
			ID: "screen", Status: "captured", Message: "layout <changed>",
			Preview: &previewResult{
				BeforeImagePath: filepath.Join(caseDir, "before.png"),
				ImagePath:       filepath.Join(caseDir, "preview.png"),
				LogFile:         filepath.Join(caseDir, "player.log"),
			},
			Change: &previewImageDiff{DiffPath: filepath.Join(caseDir, "replacement-diff.png")},
			Comparisons: []previewImageDiff{{
				Image: "preview", Baseline: filepath.Join(dir, "..", "reference.png"),
				BaselineImagePath: filepath.Join(caseDir, "preview-baseline.png"),
				DiffPath:          filepath.Join(caseDir, "preview-diff.png"),
			}},
		}},
	}
	if err := writePreviewBatchHTML(dir, report); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(report.HTMLPath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, want := range []string{
		`src="screen/before.png"`, `src="screen/preview.png"`, `src="screen/replacement-diff.png"`,
		`href="screen/player.log"`, `href="report.json"`, "layout &lt;changed&gt;",
		`src="screen/preview-baseline.png"`, `href="screen/preview-diff.png"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML does not contain %q", want)
		}
	}
	if strings.Contains(html, dir) || strings.Contains(html, "reference.png") {
		t.Fatal("HTML contains an absolute staging path")
	}
}
