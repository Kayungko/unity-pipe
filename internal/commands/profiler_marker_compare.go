package commands

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
)

type profilerMarkerKey struct {
	Marker string `json:"marker"`
	Group  string `json:"group"`
	Thread string `json:"thread"`
}

type profilerMarkerPeak struct {
	Frame       int     `json:"frame"`
	ThreadIndex int     `json:"threadIndex"`
	SampleIndex int     `json:"sampleIndex"`
	SelfMs      float64 `json:"selfMs"`
}

type profilerMarkerStats struct {
	profilerMarkerKey
	ThreadID  string              `json:"threadId"`
	Samples   int                 `json:"samples"`
	Frames    int                 `json:"frames"`
	TotalMs   *float64            `json:"totalMs"`
	SelfMs    *float64            `json:"selfMs"`
	CoveredMs *float64            `json:"coveredMs"`
	Peak      *profilerMarkerPeak `json:"peak"`
}

type profilerMarkerReport struct {
	SessionID       string                `json:"sessionId"`
	FirstFrame      *int                  `json:"firstFrame"`
	LastFrame       *int                  `json:"lastFrame"`
	MatchingMarkers int                   `json:"matchingMarkers"`
	Markers         []profilerMarkerStats `json:"markers"`
}

func readProfilerMarkers(path string, summary profilerSummary) (profilerMarkerReport, error) {
	var report profilerMarkerReport
	content, err := readProfilerResult(path, "profiler_rank_markers")
	if err != nil {
		return report, err
	}
	if err := json.Unmarshal(content, &report); err != nil {
		return report, err
	}
	if report.SessionID == "" || report.SessionID != summary.SessionID ||
		report.FirstFrame == nil || report.LastFrame == nil ||
		*report.FirstFrame != *summary.FirstFrame || *report.LastFrame != *summary.LastFrame {
		return report, fmt.Errorf("marker report must match the summary's session and frame range")
	}
	if report.Markers == nil || report.MatchingMarkers < len(report.Markers) {
		return report, fmt.Errorf("invalid marker report rows or count")
	}
	for _, row := range report.Markers {
		if row.Marker == "" || row.ThreadID == "" || row.Frames < 1 || row.Frames > summary.ValidFrames ||
			row.Samples < row.Frames || row.Peak == nil || row.Peak.Frame < *report.FirstFrame ||
			row.Peak.Frame > *report.LastFrame || row.Peak.ThreadIndex < 0 || row.Peak.SampleIndex < 0 ||
			row.TotalMs == nil || row.SelfMs == nil || row.CoveredMs == nil ||
			*row.TotalMs < 0 || *row.SelfMs < 0 || *row.CoveredMs < 0 {
			return report, fmt.Errorf("invalid marker row for %q", row.Marker)
		}
	}
	return report, nil
}

type profilerMarkerDelta struct {
	SamplesPerFrame   float64 `json:"samplesPerFrame"`
	SelfMsPerFrame    float64 `json:"selfMsPerFrame"`
	CoveredMsPerFrame float64 `json:"coveredMsPerFrame"`
}

type profilerMarkerComparison struct {
	profilerMarkerKey
	Status string                `json:"status"`
	Before []profilerMarkerStats `json:"before"`
	After  []profilerMarkerStats `json:"after"`
	Delta  *profilerMarkerDelta  `json:"delta"`
}

func compareProfilerMarkers(before, after profilerMarkerReport, beforeFrames, afterFrames int) any {
	grouped := make(map[profilerMarkerKey]*profilerMarkerComparison)
	add := func(markers []profilerMarkerStats, baseline bool) {
		for _, row := range markers {
			key := row.profilerMarkerKey
			item := grouped[key]
			if item == nil {
				item = &profilerMarkerComparison{profilerMarkerKey: key}
				grouped[key] = item
			}
			if baseline {
				item.Before = append(item.Before, row)
			} else {
				item.After = append(item.After, row)
			}
		}
	}
	add(before.Markers, true)
	add(after.Markers, false)
	rows := make([]*profilerMarkerComparison, 0, len(grouped))
	for _, row := range grouped {
		switch {
		case len(row.Before) > 1 || len(row.After) > 1:
			row.Status = "ambiguous_thread"
		case len(row.Before) == 0:
			row.Status = "after_only"
		case len(row.After) == 0:
			row.Status = "before_only"
		default:
			row.Status = "compared"
			first, last := row.Before[0], row.After[0]
			a, b := float64(beforeFrames), float64(afterFrames)
			row.Delta = &profilerMarkerDelta{
				SamplesPerFrame:   float64(last.Samples)/b - float64(first.Samples)/a,
				SelfMsPerFrame:    *last.SelfMs/b - *first.SelfMs/a,
				CoveredMsPerFrame: *last.CoveredMs/b - *first.CoveredMs/a,
			}
		}
		rows = append(rows, row)
	}
	magnitude := func(row *profilerMarkerComparison) float64 {
		if row.Delta == nil {
			return -1
		}
		return math.Abs(row.Delta.CoveredMsPerFrame)
	}
	slices.SortFunc(rows, func(a, b *profilerMarkerComparison) int {
		return cmp.Or(cmp.Compare(magnitude(b), magnitude(a)), cmp.Compare(a.Marker, b.Marker),
			cmp.Compare(a.Group, b.Group), cmp.Compare(a.Thread, b.Thread))
	})
	return map[string]any{
		"beforeMatchingMarkers": before.MatchingMarkers, "afterMatchingMarkers": after.MatchingMarkers,
		"beforeReturnedMarkers": len(before.Markers), "afterReturnedMarkers": len(after.Markers),
		"markers": rows,
	}
}
