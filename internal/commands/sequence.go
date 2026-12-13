package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func SequenceCommand() SubCommand {
	return SubCommand{Name: "sequence", Synopsis: "run a JSON sequence once on --project-path or --player-path, stopping at the first failure", Run: func(rt *Runtime, args []string) (any, error) {
		fs := newFlagSet("upipe sequence")
		file := fs.String("file", "", "version 1 JSON file with query, click, type, toggle, slide, wait and assert steps (pixel requires a Player screen)")
		directory := fs.String("report-dir", "", "new directory for offline HTML, step results, screenshots and console logs")
		attachShared(fs, rt.Opts)
		rest, err := parseArgs(fs, args)
		if err != nil {
			return nil, usageErr("sequence: " + err.Error())
		}
		if len(rest) != 0 || *file == "" || rt.Opts.Timeout < 0 {
			return nil, usageErr("sequence: provide --file and a non-negative --timeout")
		}
		raw, err := os.ReadFile(*file)
		if err != nil {
			return nil, usageErr("sequence: " + err.Error())
		}
		plan, err := parseSequence(raw)
		if err != nil {
			return nil, err
		}
		if err := validatePixelTarget(plan, rt.Opts.PlayerPath != ""); err != nil {
			return nil, err
		}
		budget := rt.Opts.Timeout
		if budget == 0 {
			budget = options.DefaultTimeout
		}
		parent, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		ctx, cancel := context.WithTimeout(parent, budget)
		defer cancel()
		if *directory == "" {
			return runSequence(ctx, rt.Client, plan)
		}
		archive, err := newSequenceArchive(*directory, rt.Opts.PlayerPath != "")
		if err != nil {
			return nil, usageErr("sequence: --report-dir: " + err.Error())
		}
		return executeSequence(ctx, rt.Client, plan, archive)
	}}
}

type sequenceStep struct {
	X          *int `json:"x"`
	Y          *int `json:"y"`
	Tolerance  *int `json:"tolerance"`
	rgb        [3]byte
	Op         string   `json:"op"`
	Path       string   `json:"path"`
	Name       string   `json:"name"`
	Scene      string   `json:"scene"`
	InstanceID int      `json:"instanceId"`
	As         string   `json:"as"`
	Ref        string   `json:"ref"`
	Condition  string   `json:"condition"`
	Expected   any      `json:"expected"`
	Changed    bool     `json:"changed"`
	Normalized *float64 `json:"normalizedValue"`
	Text       *string  `json:"text"`
	Timeout    string   `json:"timeout"`
	budget     time.Duration
	predicate  runtimeCondition
}

type sequenceResult struct {
	Status     string          `json:"status"`
	Completed  int             `json:"completed"`
	FailedStep int             `json:"failedStep,omitempty"`
	Steps      []stepReport    `json:"steps"`
	Report     *sequenceReport `json:"report,omitempty"`
}
type stepReport struct {
	Index   int    `json:"index"`
	Op      string `json:"op"`
	Status  string `json:"status"`
	Outcome string `json:"outcome,omitempty"`
	Result  any    `json:"result,omitempty"`
}

// Validate all steps and references before sending even the first query.
func parseSequence(raw []byte) ([]sequenceStep, error) {
	var doc struct {
		Version int               `json:"version"`
		Steps   []json.RawMessage `json:"steps"`
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, usageErr("sequence: " + err.Error())
	}
	if dec.Decode(new(json.RawMessage)) != io.EOF || doc.Version != 1 || len(doc.Steps) == 0 {
		return nil, usageErr("sequence: expected one version 1 document with a non-empty steps array")
	}
	plan := make([]sequenceStep, len(doc.Steps))
	aliases := map[string]bool{}
	for i, rawStep := range doc.Steps {
		st := &plan[i]
		err := st.prepare(rawStep, aliases)
		if err != nil {
			failure := usageErr(fmt.Sprintf("sequence step %d: %s", i+1, err))
			failure.Data = sequenceResult{Status: "invalid", FailedStep: i + 1, Steps: []stepReport{}}
			return nil, failure
		}
	}
	return plan, nil
}

func (s *sequenceStep) prepare(raw json.RawMessage, aliases map[string]bool) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(s); err != nil {
		return err
	}
	if s.Timeout != "" {
		duration, err := time.ParseDuration(s.Timeout)
		if err != nil || duration <= 0 {
			return fmt.Errorf("timeout must be a positive duration")
		}
		s.budget = duration
	}
	if s.As != "" {
		if s.Op != "query" || aliases[s.As] || strings.TrimSpace(s.As) == "" {
			return fmt.Errorf("as must be a unique query alias")
		}
	}
	read := s.Op == "query" || s.Op == "assert" || s.Op == "wait"
	check := s.Op == "wait" || s.Op == "assert"
	if !read && (s.Name != "" || s.Scene != "") {
		return fmt.Errorf("use path, instanceId or ref for interactions")
	}
	if !check && (s.Condition != "" || s.Expected != nil || s.Changed) {
		return fmt.Errorf("conditions apply only to wait and assert")
	}
	if s.Op != "type" && s.Text != nil || s.Op != "slide" && s.Normalized != nil {
		return fmt.Errorf("unexpected text or normalizedValue")
	}
	if s.Ref != "" && (!aliases[s.Ref] || s.InstanceID != 0) {
		return fmt.Errorf("ref must name an earlier query and excludes instanceId")
	}
	if s.InstanceID < math.MinInt32 || s.InstanceID > math.MaxInt32 {
		return fmt.Errorf("invalid instanceId")
	}
	if s.Condition == "pixel" {
		return s.preparePixel()
	}
	if s.X != nil || s.Y != nil || s.Tolerance != nil {
		return fmt.Errorf("x, y and tolerance require a pixel assertion")
	}
	if check && s.Condition == "scene" {
		if s.Path != "" || s.Name != "" || s.Scene != "" || s.InstanceID != 0 || s.Ref != "" {
			return fmt.Errorf("scene condition takes no node filters")
		}
	} else if s.Path == "" && s.Name == "" && s.InstanceID == 0 && s.Ref == "" {
		return fmt.Errorf("missing node selector")
	}
	switch s.Op {
	case "query":
		if s.As != "" {
			aliases[s.As] = true
		}
	case "click", "toggle":
	case "type":
		if s.Text == nil || len(utf16.Encode([]rune(*s.Text))) > 1024 {
			return fmt.Errorf("type requires text of at most 1024 UTF-16 units")
		}
	case "slide":
		if s.Normalized == nil || *s.Normalized < 0 || *s.Normalized > 1 {
			return fmt.Errorf("slide requires normalizedValue in [0,1]")
		}
	case "wait", "assert":
		if s.Changed && s.Op != "wait" {
			return fmt.Errorf("only wait accepts changed")
		}
		s.predicate = runtimeCondition{kind: s.Condition, changed: s.Changed}
		if s.Expected != nil {
			switch s.Condition {
			case "text", "scene":
				if _, ok := s.Expected.(string); !ok {
					return fmt.Errorf("expected must be a string")
				}
			case "value":
				if _, ok := s.Expected.(float64); !ok {
					return fmt.Errorf("expected must be a number")
				}
			default:
				if _, ok := s.Expected.(bool); !ok {
					return fmt.Errorf("expected must be a boolean")
				}
			}
		}
		return s.predicate.setExpectation(fmt.Sprint(s.Expected), s.Expected != nil)
	default:
		return fmt.Errorf("unsupported op %q", s.Op)
	}
	return nil
}

func runSequence(ctx context.Context, client *protocol.PipelineClient, plan []sequenceStep) (sequenceResult, error) {
	return executeSequence(ctx, client, plan, nil)
}

func executeSequence(ctx context.Context, client *protocol.PipelineClient, plan []sequenceStep, archive *sequenceArchive) (sequenceResult, error) {
	out := sequenceResult{Status: "completed", Steps: make([]stepReport, 0, len(plan))}
	session := runtimeSession{source: client}
	if archive != nil {
		out.Report = &archive.summary
		archive.begin(ctx, &session)
	}
	ids := map[string]int{}
	for i, step := range plan {
		report := stepReport{Index: i + 1, Op: step.Op, Status: "completed"}
		stepCtx := ctx
		var cancel context.CancelFunc
		if step.budget > 0 {
			stepCtx, cancel = context.WithTimeout(ctx, step.budget)
		}
		started := time.Now()
		var frame *sequenceCapture
		var err error
		if step.Condition == "pixel" {
			frame, err = step.assertPixel(stepCtx, &session, &report)
		} else {
			err = step.run(stepCtx, &session, ids, &report)
		}
		if cancel != nil {
			cancel()
		}
		if err != nil {
			failure := *protocol.AsUpipeError(err)
			switch failure.Code {
			case protocol.ExitTimeout:
				report.Status = "timed_out"
			case protocol.ExitJobCancelled:
				report.Status = "cancelled"
			case protocol.ExitConnectionLost:
				report.Status = "disconnected"
			default:
				report.Status = "failed"
			}
			out.Status = report.Status
			out.FailedStep = report.Index
			out.Steps = append(out.Steps, report)
			failure.Message = fmt.Sprintf("sequence step %d (%s): %s", report.Index, step.Op, failure.Message)
			// Re-running the entire file could duplicate earlier writes.
			failure.Retryable = false
			if archive != nil {
				archive.collect(ctx, &session, report, step, time.Since(started), frame)
				archive.finish(out, failure.Message, failure.Code)
			}
			failure.Data = out
			return out, &failure
		}
		out.Steps = append(out.Steps, report)
		out.Completed++
		if archive != nil {
			archive.collect(ctx, &session, report, step, time.Since(started), frame)
			// The action already ran. Stop before the next action, but keep its
			// completion in the report so a failed capture cannot imply safe replay.
			if archive.requireScreen && archive.Steps[len(archive.Steps)-1].Image == "" {
				failure := batchErr("PlayerCaptureFailed", fmt.Sprintf("step %d completed without the required Player screen", report.Index))
				if ctx.Err() != nil {
					failure = protocol.AsUpipeError(buildRunPlayerContextError(ctx.Err()))
				}
				failure.Retryable = false
				out.Status = "failed"
				out.FailedStep = report.Index
				archive.finish(out, failure.Message, failure.Code)
				failure.Data = out
				return out, failure
			}
		}
	}
	if archive != nil {
		archive.finish(out, "", 0)
	}
	return out, nil
}

func (s sequenceStep) run(ctx context.Context, session *runtimeSession, ids map[string]int, r *stepReport) error {
	if ctx.Err() == context.DeadlineExceeded {
		return protocol.ErrTimeout("deadline expired before step")
	}
	if ctx.Err() != nil {
		return protocol.ErrJobCancelled("sequence cancelled before step")
	}
	params := map[string]any{}
	if s.Ref != "" {
		s.InstanceID = ids[s.Ref]
	}
	if s.InstanceID != 0 {
		params["instanceId"] = s.InstanceID
	}
	if s.Path != "" {
		params["path"] = s.Path
	}
	if s.Name != "" {
		params["name"] = s.Name
	}
	if s.Scene != "" {
		params["scene"] = s.Scene
	}
	switch s.Op {
	case "wait", "assert":
		if s.Condition == "scene" {
			params["sceneOnly"] = true
		} else {
			params["limit"] = 1
		}
		s.predicate.params = params
		observation, err := session.poll(ctx, s.predicate, s.Op == "assert")
		r.Result = observation
		return err
	case "query":
		params["limit"] = 1
		reply, err := session.exec(ctx, "runtime_query", params)
		if err != nil {
			return err
		}
		r.Result = reply.Result
		node, err := (runtimeCondition{kind: "present"}).observe(reply.Result)
		if err != nil {
			return err
		}
		if node.InstanceID == 0 {
			return batchErr("CommandFailed", "query matched no node")
		}
		if s.As != "" {
			ids[s.As] = node.InstanceID
		}
		return nil
	}
	params["action"] = s.Op
	if s.Text != nil {
		params["text"] = *s.Text
	}
	if s.Normalized != nil {
		params["normalizedValue"] = *s.Normalized
	}
	// Exec is single-shot. Never use ExecReloadTolerant for an interaction.
	reply, err := session.exec(ctx, "runtime_interact", params)
	if err != nil {
		failure := protocol.AsUpipeError(err)
		r.Result = failure.Data
		switch detail := failure.Data.(type) {
		case map[string]string:
			r.Outcome = detail["outcome"]
		case json.RawMessage:
			// Never embed an invalid HTTP error body in the single JSON envelope.
			if !json.Valid(detail) {
				r.Result = nil
				r.Outcome = "unknown"
			} else {
				var state struct{ Injected *bool }
				if json.Unmarshal(detail, &state) == nil && state.Injected != nil {
					r.Outcome = "rejected"
					if *state.Injected {
						r.Outcome = "unverified"
					}
				}
			}
		}
		return err
	}
	r.Result = reply.Result
	var result struct {
		Injected, Verified bool
		Action             string
		InstanceID         int
	}
	if json.Unmarshal(reply.Result, &result) != nil || !result.Injected || !result.Verified || result.Action != s.Op || result.InstanceID == 0 || (s.InstanceID != 0 && result.InstanceID != s.InstanceID) {
		r.Outcome = "unknown"
		return protocol.ErrProtocol("interaction did not return a verified result")
	}
	r.Outcome = "verified"
	return nil
}
