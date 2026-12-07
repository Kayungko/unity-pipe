package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

const profilerComparisonFixture = `{
    "sessionId":"capture","firstFrame":4,"lastFrame":13,"validFrames":10,"skippedFrames":0,
    "gcFrames":10,"cpuMs":{"median":8,"p95":20,"max":30},"gcBytes":{"median":0,"p95":1024,"total":4096},
    "budget":{"frameBudgetMs":16.67,"framesOverBudget":4,"percentOverBudget":40},
    "slowFrames":[{"frame":6,"ms":30,"gcBytes":1024,"overBudget":true}]
}`

func TestProfilerCompareDistinguishesZeroAndMissingGC(t *testing.T) {
	for _, scenario := range []struct {
		name, afterGC string
		gcMissing     bool
	}{
		{"measured zero", `"gcFrames":10,"cpuMs":{"median":8,"p95":20,"max":30},"gcBytes":{"median":0,"p95":0,"total":0}`, false},
		{"missing data", `"gcFrames":0,"cpuMs":{"median":8,"p95":20,"max":30},"gcBytes":null`, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			dir := t.TempDir()
			prior := profilerComparisonFixture
			current := strings.Replace(prior,
				`"gcFrames":10,"cpuMs":{"median":8,"p95":20,"max":30},"gcBytes":{"median":0,"p95":1024,"total":4096}`,
				scenario.afterGC, 1)
			before := writeProfilerComparisonFixture(t, dir, "before.json",
				`{"ok":true,"data":{"success":true,"command":"profiler_summary","result":`+prior+`}}`)
			after := writeProfilerComparisonFixture(t, dir, "after.json", current)
			value, err := ProfilerCompareCommand().Run(&Runtime{Opts: &options.Options{}},
				[]string{"--before", before, "--after", after})
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Before profilerSummary `json:"before"`
				After  profilerSummary `json:"after"`
				Delta  struct {
					FramesOverBudget *int             `json:"framesOverBudget"`
					GC               *profilerGCStats `json:"gcBytes"`
				} `json:"delta"`
			}
			if err := json.Unmarshal(mustMarshal(value), &result); err != nil {
				t.Fatal(err)
			}
			if (result.Delta.GC == nil) != scenario.gcMissing || (result.After.GC == nil) != scenario.gcMissing {
				t.Fatalf("incorrect GC availability: %s", mustMarshal(value))
			}
			if result.Delta.GC != nil && (*result.After.GC.P95 != 0 || *result.Delta.GC.P95 != -1024 ||
				*result.Delta.GC.Total != -4096) {
				t.Fatalf("incorrect measured delta: %s", mustMarshal(value))
			}
			if result.Delta.FramesOverBudget == nil || *result.Delta.FramesOverBudget != 0 ||
				result.Before.SlowFrames[0].Frame != 6 {
				t.Fatalf("incorrect frame delta or lost frame ID: %s", mustMarshal(value))
			}
		})
	}
}

func TestProfilerCompareChecksCoverageAndReportShape(t *testing.T) {
	dir := t.TempDir()
	before := writeProfilerComparisonFixture(t, dir, "before.json", profilerComparisonFixture)
	after := writeProfilerComparisonFixture(t, dir, "after.json", strings.NewReplacer(
		`"gcFrames":10`, `"gcFrames":9`, `"frameBudgetMs":16.67`, `"frameBudgetMs":20`,
	).Replace(profilerComparisonFixture))
	rt := &Runtime{Opts: &options.Options{}}
	data, err := ProfilerCompareCommand().Run(rt, []string{"--before", before, "--after", after})
	if err != nil {
		t.Fatal(err)
	}
	delta := data.(map[string]any)["delta"].(map[string]any)
	gc := delta["gcBytes"].(map[string]any)
	if delta["framesOverBudget"] != nil || delta["overBudgetPercentagePoints"] != nil || gc["total"] != nil || gc["p95"] != int64(0) {
		t.Fatalf("compared incompatible statistics: %s", mustMarshal(data))
	}
	bad := writeProfilerComparisonFixture(t, dir, "bad.json", strings.Replace(profilerComparisonFixture, `,"p95":20`, "", 1))
	_, err = ProfilerCompareCommand().Run(rt, []string{"--before", before, "--after", bad})
	failure := protocol.AsUpipeError(err)
	if failure == nil || failure.Code != protocol.ExitCommandFailed || !strings.Contains(failure.Message, "CPU") {
		t.Fatalf("incomplete CPU summary returned %v", err)
	}
}

func writeProfilerComparisonFixture(t *testing.T, dir, filename, content string) string {
	t.Helper()
	path := filepath.Join(dir, filename)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
