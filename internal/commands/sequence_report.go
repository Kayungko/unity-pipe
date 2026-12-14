package commands

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"time"
)

// Only this short receipt is added to the CLI envelope. All links in the
// portable report are relative to index.html, never to the Unity project.
type sequenceReport struct {
	Directory   string   `json:"directory"`
	Status      string   `json:"status"`
	Screenshots int      `json:"screenshots"`
	Rerendered  int      `json:"rerendered,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
}

type archivedStep struct {
	stepReport
	ElapsedMS   int64          `json:"elapsedMs"`
	Selector    string         `json:"selector,omitempty"`
	Image       string         `json:"image,omitempty"`
	ImageSHA256 string         `json:"imageSha256,omitempty"`
	Source      string         `json:"source,omitempty"`
	Frame       int            `json:"frame,omitempty"`
	Logs        []consoleEntry `json:"logs"`
	Notes       []string       `json:"notes,omitempty"`
}

type sequenceArchive struct {
	requireScreen bool
	summary       sequenceReport
	cursor        int64
	session       string
	Target        string         `json:"target"`
	Status        string         `json:"status"`
	ExitCode      int            `json:"exitCode"`
	Completed     int            `json:"completed"`
	FailedStep    int            `json:"failedStep,omitempty"`
	Message       string         `json:"message,omitempty"`
	Steps         []archivedStep `json:"steps"`
}

func newSequenceArchive(directory string, player bool) (*sequenceArchive, error) {
	path, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	// Never mix a new run with an old result, even in an empty-looking directory.
	if err = os.Mkdir(path, 0700); err != nil {
		return nil, err
	}
	a := &sequenceArchive{Target: "Editor", summary: sequenceReport{Directory: path, Status: "complete"}}
	if player {
		a.Target = "Player"
	}
	return a, nil
}

func (a *sequenceArchive) begin(ctx context.Context, s *runtimeSession) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	r, err := s.exec(ctx, "console", map[string]any{"tail": 1})
	var page consolePage
	if err == nil && json.Unmarshal(r.Result, &page) == nil {
		a.session, a.cursor = page.Session, page.Cursor
	}
}

func (a *sequenceArchive) logs(ctx context.Context, s *runtimeSession, step *archivedStep) {
	if a.session == "" {
		step.Notes = append(step.Notes, "Console baseline unavailable; earlier messages excluded.")
		return
	}
	r, err := s.exec(ctx, "console", map[string]any{"tail": 200, "since": a.cursor, "since-session": a.session})
	var page consolePage
	if err != nil || json.Unmarshal(r.Result, &page) != nil || page.Session != a.session || page.Reset || page.Cursor < a.cursor {
		// A later tail could span several steps. Do not assign it to the next one.
		a.session = ""
		step.Notes = append(step.Notes, "Console unavailable or session changed.")
		return
	}
	if page.Dropped || page.Cursor-a.cursor > int64(len(page.Entries)) {
		step.Notes = append(step.Notes, "Console truncated (up to 200 entries per step).")
	}
	for _, entry := range page.Entries {
		if entry.Seq > a.cursor && entry.Seq <= page.Cursor {
			step.Logs = append(step.Logs, entry)
		}
	}
	a.cursor = page.Cursor
}

func (a *sequenceArchive) screenshot(ctx context.Context, s *runtimeSession, step *archivedStep) error {
	command, params := "runtime_screenshot", map[string]any{}
	if a.Target == "Editor" {
		command = "capture_game_view"
		params["source"] = "screen"
		params["width"], params["height"] = 0, 0
		params["require_fresh_frame"] = true
	} else if !a.requireScreen {
		params["allow_rerender"] = true
	}
	reply, err := s.exec(ctx, command, params)
	if err != nil {
		return fmt.Errorf("%s: %w", command, err)
	}
	capture, _, err := decodeSequenceCapture(reply.Result, command, a.requireScreen)
	if err != nil {
		return err
	}
	return a.saveCapture(step, capture)
}

type sequenceCapture struct {
	Base64               []byte
	Frame, Width, Height int
	FrameStatus, Source  string
}

func decodeSequenceCapture(raw json.RawMessage, command string, requireScreen bool) (*sequenceCapture, image.Image, error) {
	var capture sequenceCapture
	if json.Unmarshal(raw, &capture) != nil || len(capture.Base64) == 0 {
		return nil, nil, fmt.Errorf("missing PNG from %s", command)
	}
	if command == "capture_game_view" && (capture.FrameStatus != "fresh" || capture.Source != "screen") {
		return nil, nil, fmt.Errorf("no fresh composited Game view")
	}
	if requireScreen && capture.Source != "screen" {
		return nil, nil, fmt.Errorf("required a composited Player screen")
	}
	if capture.Source != "screen" && capture.Source != "rerender" {
		return nil, nil, fmt.Errorf("unrecognized screenshot source")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(capture.Base64))
	if err != nil || cfg.Width != capture.Width || cfg.Height != capture.Height || int64(cfg.Width)*int64(cfg.Height) > 16777216 {
		return nil, nil, fmt.Errorf("invalid screenshot dimensions")
	}
	img, err := png.Decode(bytes.NewReader(capture.Base64))
	if err != nil {
		return nil, nil, fmt.Errorf("invalid PNG: %w", err)
	}
	return &capture, img, nil
}

func (a *sequenceArchive) saveCapture(step *archivedStep, capture *sequenceCapture) error {
	name := fmt.Sprintf("step-%03d.png", step.Index)
	if err := a.write(name, capture.Base64); err != nil {
		return err
	}
	step.Image, step.Frame = name, capture.Frame
	step.ImageSHA256 = fmt.Sprintf("%x", sha256.Sum256(capture.Base64))
	step.Source = capture.Source
	if step.Source == "rerender" {
		a.summary.Rerendered++
	}
	a.summary.Screenshots++
	return nil
}

func (a *sequenceArchive) collect(ctx context.Context, s *runtimeSession, r stepReport, input sequenceStep, elapsed time.Duration, frame *sequenceCapture) {
	step := archivedStep{stepReport: r, Logs: []consoleEntry{}, ElapsedMS: elapsed.Milliseconds()}
	for _, field := range []struct{ key, value string }{
		{"scene", input.Scene}, {"path", input.Path}, {"name", input.Name}, {"ref", input.Ref}, {"as", input.As}, {"condition", input.Condition},
	} {
		if field.value != "" {
			step.Selector += fmt.Sprintf("%s=%q ", field.key, field.value)
		}
	}
	if input.InstanceID != 0 {
		step.Selector += fmt.Sprintf("instanceId=%d", input.InstanceID)
	}
	// Archive exactly the asserted PNG, even on mismatch. Do not sample
	// a later frame to replace a failed or missing visual observation.
	if frame != nil {
		if err := a.saveCapture(&step, frame); err != nil {
			step.Notes = append(step.Notes, err.Error())
		}
	}
	if ctx.Err() != nil || s.pinned == nil || r.Status == "disconnected" || r.Status == "cancelled" || r.Outcome == "unknown" {
		step.Notes = append(step.Notes, "Further capture skipped after interruption or unknown outcome.")
	} else {
		ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		a.logs(ctx, s, &step)
		if input.Condition != "pixel" {
			if err := a.screenshot(ctx, s, &step); err != nil {
				step.Notes = append(step.Notes, err.Error())
			}
		} else if frame == nil {
			step.Notes = append(step.Notes, "No original Player screen available for pixel assertion.")
		}
	}
	if len(step.Notes) > 0 {
		a.summary.Status = "partial"
		for _, note := range step.Notes {
			a.summary.Warnings = append(a.summary.Warnings, fmt.Sprintf("step %d: %s", r.Index, note))
		}
	}
	a.Steps = append(a.Steps, step)
}

func (a *sequenceArchive) write(name string, data []byte) error {
	f, err := os.OpenFile(filepath.Join(a.summary.Directory, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

//go:embed sequence_report.html
var sequenceHTML string

var sequenceTemplate = template.Must(template.New("sequence").Funcs(template.FuncMap{
	"pretty": func(v any) string { b, _ := json.MarshalIndent(v, "", "  "); return string(b) },
}).Parse(sequenceHTML))

func (a *sequenceArchive) finish(out sequenceResult, message string, code int) {
	a.Status, a.Completed, a.FailedStep, a.Message, a.ExitCode = out.Status, out.Completed, out.FailedStep, message, code
	record := func(name string, data []byte, err error) {
		if err == nil {
			err = a.write(name, data)
		}
		if err != nil {
			a.summary.Status = "partial"
			a.summary.Warnings = append(a.summary.Warnings, name+": "+err.Error())
		}
	}
	data, err := json.MarshalIndent(a, "", "  ")
	record("report.json", data, err)
	var page bytes.Buffer
	err = sequenceTemplate.Execute(&page, sequencePage{sequenceArchive: a, IncludeLogs: true})
	record("index.html", page.Bytes(), err)
}
