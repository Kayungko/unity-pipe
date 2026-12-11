package commands

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

const profilerMarkerFixture = `{"sessionId":"capture","firstFrame":4,"lastFrame":13,"matchingMarkers":1,"markers":[{
  "marker":"Refresh","group":"","thread":"Main Thread","threadId":"44","samples":20,"frames":5,
  "totalMs":50,"selfMs":4,"coveredMs":40,"peak":{"frame":6,"threadIndex":0,"sampleIndex":23,"selfMs":2}
}]}`

func TestProfilerCompareMarkersMatchesThreadsAcrossSessions(t *testing.T) {
	dir := t.TempDir()
	before := writeProfilerComparisonFixture(t, dir, "before.json", profilerComparisonFixture)
	after := writeProfilerComparisonFixture(t, dir, "after.json",
		strings.Replace(profilerComparisonFixture, `"sessionId":"capture"`, `"sessionId":"current"`, 1))
	baseline := writeProfilerComparisonFixture(t, dir, "before-markers.json",
		`{"ok":true,"data":{"success":true,"command":"profiler_rank_markers","result":`+profilerMarkerFixture+`}}`)
	current := writeProfilerComparisonFixture(t, dir, "after-markers.json", strings.NewReplacer(
		`"sessionId":"capture"`, `"sessionId":"current"`, `"threadId":"44"`, `"threadId":"97"`,
		`"samples":20`, `"samples":5`, `"coveredMs":40`, `"coveredMs":10`,
		`"sampleIndex":23`, `"sampleIndex":9`,
	).Replace(profilerMarkerFixture))
	rt := &Runtime{Opts: &options.Options{}}
	args := []string{"--before", before, "--after", after, "--before-markers", baseline, "--after-markers", current}
	data, err := ProfilerCompareCommand().Run(rt, args)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Hotspots struct{ Markers []profilerMarkerComparison }
	}
	if err := json.Unmarshal(mustMarshal(data), &result); err != nil {
		t.Fatal(err)
	}
	rows := result.Hotspots.Markers
	if len(rows) != 1 || rows[0].Marker != "Refresh" || rows[0].Status != "compared" || rows[0].Delta.CoveredMsPerFrame != -3 ||
		rows[0].Delta.SamplesPerFrame != -1.5 || rows[0].Before[0].Peak.SampleIndex != 23 || rows[0].After[0].Peak.SampleIndex != 9 {
		t.Fatalf("unexpected marker comparison: %s", mustMarshal(data))
	}
	args[len(args)-1] = baseline
	_, err = ProfilerCompareCommand().Run(rt, args)
	if failure := protocol.AsUpipeError(err); failure == nil || failure.Code != protocol.ExitCommandFailed ||
		!strings.Contains(failure.Message, "session and frame range") {
		t.Fatalf("mismatched capture returned %v", err)
	}
}

func TestProfilerMarkerComparisonKeepsMissingAndAmbiguousRows(t *testing.T) {
	dir := t.TempDir()
	path := writeProfilerComparisonFixture(t, dir, "markers.json", profilerMarkerFixture)
	var summary profilerSummary
	if err := json.Unmarshal([]byte(profilerComparisonFixture), &summary); err != nil {
		t.Fatal(err)
	}
	prior, err := readProfilerMarkers(path, summary)
	if err != nil {
		t.Fatal(err)
	}
	empty := profilerMarkerReport{Markers: []profilerMarkerStats{}, MatchingMarkers: 20}
	got := compareProfilerMarkers(prior, empty, 10, 10).(map[string]any)["markers"].([]*profilerMarkerComparison)
	if len(got) != 1 || got[0].Status != "before_only" || got[0].After != nil || got[0].Delta != nil {
		t.Fatalf("missing row produced a comparison: %s", mustMarshal(got))
	}
	duplicate := prior.Markers[0]
	duplicate.ThreadID = "55"
	current := profilerMarkerReport{Markers: []profilerMarkerStats{prior.Markers[0], duplicate}}
	got = compareProfilerMarkers(prior, current, 10, 10).(map[string]any)["markers"].([]*profilerMarkerComparison)
	if len(got) != 1 || got[0].Status != "ambiguous_thread" || len(got[0].After) != 2 || got[0].Delta != nil {
		t.Fatalf("ambiguous threads were paired: %s", mustMarshal(got))
	}
}
