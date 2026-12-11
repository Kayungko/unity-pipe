package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

type profilerCPUStats struct {
	Median *float64 `json:"median"`
	P95    *float64 `json:"p95"`
	Max    *float64 `json:"max"`
}

type profilerGCStats struct {
	Median *int64 `json:"median"`
	P95    *int64 `json:"p95"`
	Total  *int64 `json:"total"`
}

type profilerBudgetStats struct {
	FrameBudgetMs     float64  `json:"frameBudgetMs"`
	FramesOverBudget  *int     `json:"framesOverBudget"`
	PercentOverBudget *float64 `json:"percentOverBudget"`
}

type profilerSlowFrame struct {
	Frame      int     `json:"frame"`
	Ms         float64 `json:"ms"`
	GCBytes    *int64  `json:"gcBytes"`
	OverBudget bool    `json:"overBudget"`
}

type profilerSummary struct {
	SessionID     string              `json:"sessionId,omitempty"`
	FirstFrame    *int                `json:"firstFrame"`
	LastFrame     *int                `json:"lastFrame"`
	ValidFrames   int                 `json:"validFrames"`
	SkippedFrames *int                `json:"skippedFrames"`
	GCFrames      *int                `json:"gcFrames"`
	CPU           profilerCPUStats    `json:"cpuMs"`
	GC            *profilerGCStats    `json:"gcBytes"`
	Budget        profilerBudgetStats `json:"budget"`
	SlowFrames    []profilerSlowFrame `json:"slowFrames"`
}

func ProfilerCompareCommand() SubCommand {
	return SubCommand{
		Name: "profiler-compare", NoRuntime: true,
		Synopsis: "compare saved Profiler reports without Unity: upipe profiler-compare --before FILE --after FILE [--before-markers FILE --after-markers FILE]",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe profiler-compare")
			beforePath := flags.String("before", "", "profiler_summary JSON from before the change")
			afterPath := flags.String("after", "", "profiler_summary JSON from after the change")
			beforeMarkers := flags.String("before-markers", "", "profiler_rank_markers JSON for the same baseline session and range")
			afterMarkers := flags.String("after-markers", "", "profiler_rank_markers JSON for the same comparison session and range")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr("profiler-compare: " + err.Error())
			}
			if len(rest) != 0 || *beforePath == "" || *afterPath == "" {
				return nil, usageErr("profiler-compare: provide --before and --after")
			}
			if (*beforeMarkers == "") != (*afterMarkers == "") {
				return nil, usageErr("profiler-compare: provide --before-markers and --after-markers together")
			}
			before, err := readProfilerSummary(*beforePath)
			if err != nil {
				return nil, profilerInputError("before", *beforePath, err)
			}
			after, err := readProfilerSummary(*afterPath)
			if err != nil {
				return nil, profilerInputError("after", *afterPath, err)
			}
			result := compareProfilerSummaries(before, after)
			if *beforeMarkers != "" {
				baseline, err := readProfilerMarkers(*beforeMarkers, before)
				if err != nil {
					return nil, profilerInputError("before-markers", *beforeMarkers, err)
				}
				current, err := readProfilerMarkers(*afterMarkers, after)
				if err != nil {
					return nil, profilerInputError("after-markers", *afterMarkers, err)
				}
				result["hotspots"] = compareProfilerMarkers(baseline, current, before.ValidFrames, after.ValidFrames)
			}
			return result, nil
		},
	}
}

func profilerInputError(side, path string, err error) *protocol.UpipeError {
	return &protocol.UpipeError{
		Code: protocol.ExitCommandFailed, Kind: "CommandFailed",
		Message: fmt.Sprintf("read %s profiler report: %v", side, err),
		Data:    map[string]string{"input": side, "path": path},
	}
}

func readProfilerSummary(path string) (profilerSummary, error) {
	var summary profilerSummary
	content, err := readProfilerResult(path, "profiler_summary")
	if err != nil {
		return summary, err
	}
	if err := json.Unmarshal(content, &summary); err != nil {
		return summary, err
	}
	return summary, validateProfilerSummary(summary)
}

func readProfilerResult(path, command string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	content = bytes.TrimPrefix(content, []byte{0xef, 0xbb, 0xbf})
	var envelope struct {
		OK   *bool           `json:"ok"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(content, &envelope); err != nil {
		return nil, err
	}
	if envelope.OK != nil {
		var exec protocol.ExecResponse
		if !*envelope.OK || json.Unmarshal(envelope.Data, &exec) != nil ||
			!exec.Success || exec.Command != command {
			return nil, fmt.Errorf("expected a successful upipe exec %s response", command)
		}
		content = protocol.UnwrapJSONString(exec.Result)
	}
	return content, nil
}

func validateProfilerSummary(summary profilerSummary) error {
	if summary.FirstFrame == nil || summary.LastFrame == nil || summary.SkippedFrames == nil ||
		summary.ValidFrames < 1 || *summary.FirstFrame < 0 || *summary.LastFrame < *summary.FirstFrame ||
		*summary.SkippedFrames < 0 || *summary.LastFrame-*summary.FirstFrame-(*summary.SkippedFrames) != summary.ValidFrames-1 {
		return fmt.Errorf("invalid frame range or frame counts")
	}
	cpu := summary.CPU
	if cpu.Median == nil || cpu.P95 == nil || cpu.Max == nil ||
		*cpu.Median < 0 || *cpu.P95 < *cpu.Median || *cpu.Max < *cpu.P95 {
		return fmt.Errorf("invalid CPU frame time statistics")
	}
	budget := summary.Budget
	if budget.FrameBudgetMs <= 0 || budget.FramesOverBudget == nil || budget.PercentOverBudget == nil ||
		*budget.FramesOverBudget < 0 || *budget.FramesOverBudget > summary.ValidFrames ||
		*budget.PercentOverBudget < 0 || *budget.PercentOverBudget > 100 {
		return fmt.Errorf("invalid frame budget statistics")
	}
	if summary.GCFrames == nil || *summary.GCFrames < 0 || *summary.GCFrames > summary.ValidFrames ||
		(*summary.GCFrames == 0) != (summary.GC == nil) {
		return fmt.Errorf("GC statistics do not match the number of sampled frames")
	}
	if gc := summary.GC; gc != nil && (gc.Median == nil || gc.P95 == nil || gc.Total == nil ||
		*gc.Median < 0 || *gc.P95 < *gc.Median || *gc.Total < *gc.P95) {
		return fmt.Errorf("invalid GC allocation statistics")
	}
	return nil
}

func compareProfilerSummaries(before, after profilerSummary) map[string]any {
	sameFrameBudget := before.Budget.FrameBudgetMs == after.Budget.FrameBudgetMs
	sameValidFrames := before.ValidFrames == after.ValidFrames
	sameGCFrames := *before.GCFrames == *after.GCFrames
	delta := map[string]any{
		"cpuMs": map[string]float64{
			"median": *after.CPU.Median - *before.CPU.Median,
			"p95":    *after.CPU.P95 - *before.CPU.P95,
			"max":    *after.CPU.Max - *before.CPU.Max,
		},
		"framesOverBudget":           nil,
		"overBudgetPercentagePoints": nil,
		"gcBytes":                    nil,
	}
	if sameFrameBudget {
		delta["overBudgetPercentagePoints"] = *after.Budget.PercentOverBudget - *before.Budget.PercentOverBudget
		if sameValidFrames {
			delta["framesOverBudget"] = *after.Budget.FramesOverBudget - *before.Budget.FramesOverBudget
		}
	}
	if before.GC != nil && after.GC != nil {
		gcDelta := map[string]any{
			"median": *after.GC.Median - *before.GC.Median,
			"p95":    *after.GC.P95 - *before.GC.P95,
			"total":  nil,
		}
		if sameGCFrames {
			gcDelta["total"] = *after.GC.Total - *before.GC.Total
		}
		delta["gcBytes"] = gcDelta
	}
	return map[string]any{
		"before": before, "after": after, "delta": delta,
		"sameFrameBudget": sameFrameBudget, "sameValidFrameCount": sameValidFrames, "sameGCFrameCount": sameGCFrames,
	}
}
