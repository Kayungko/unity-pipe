package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

type previewBatchConfig struct {
	reusePlayer bool
	PlayerExe   string             `json:"playerExe"`
	Cases       []previewBatchCase `json:"cases"`
}

type previewResolution struct {
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	Baseline       string `json:"baseline,omitempty"`
	NodeBaseline   string `json:"nodeBaseline,omitempty"`
	BeforeBaseline string `json:"beforeBaseline,omitempty"`
}

type previewBatchCase struct {
	previewAnimation
	Resolutions      []previewResolution `json:"resolutions,omitempty"`
	CaptureNode      string              `json:"captureNode,omitempty"`
	NodeBaseline     string              `json:"nodeBaseline,omitempty"`
	ID               string              `json:"id"`
	BundleDir        string              `json:"bundleDir"`
	Baseline         string              `json:"baseline,omitempty"`
	BeforeBaseline   string              `json:"beforeBaseline,omitempty"`
	Node             string              `json:"node,omitempty"`
	Component        string              `json:"component,omitempty"`
	CropToNode       bool                `json:"cropToNode,omitempty"`
	Width            int                 `json:"width,omitempty"`
	Height           int                 `json:"height,omitempty"`
	MaterialSlot     int                 `json:"materialSlot,omitempty"`
	ChannelTolerance int                 `json:"channelTolerance,omitempty"`
	MaxChangedPixels int                 `json:"maxChangedPixels,omitempty"`
}

type previewBatchReport struct {
	Session    *previewSessionReport    `json:"session,omitempty"`
	ReportPath string                   `json:"reportPath"`
	HTMLPath   string                   `json:"htmlReportPath,omitempty"`
	ExitCode   int                      `json:"exitCode"`
	Cases      []previewBatchCaseReport `json:"cases"`
}

type previewBatchCaseReport struct {
	Width       int                `json:"width,omitempty"`
	Height      int                `json:"height,omitempty"`
	ID          string             `json:"id"`
	Status      string             `json:"status"`
	ExitCode    *int               `json:"exitCode,omitempty"`
	Message     string             `json:"message,omitempty"`
	Preview     *previewResult     `json:"preview,omitempty"`
	Comparisons []previewImageDiff `json:"comparisons"`
	Change      *previewImageDiff  `json:"replacementDiff,omitempty"`
}

var previewCaseID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

func PreviewBatchCommand() SubCommand {
	return SubCommand{
		Name: "preview-batch", NoRuntime: true,
		Synopsis: "capture and compare multiple Unity previews from a JSON manifest",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe preview-batch")
			config := fs.String("config", "", "JSON manifest of playerExe and cases with optional resolutions, captureNode and nodeBaseline")
			output := fs.String("output-dir", "", "new directory for images, diffs, logs and report.json")
			html := fs.Bool("html", false, "write an offline HTML report with before, after and difference images")
			reuse := fs.Bool("reuse-player", false, "reuse one compatible preview Player for this batch and stop it on exit")
			attachShared(fs, rt.Opts)
			rest, err := parseArgs(fs, args)
			if err != nil {
				return nil, err
			}
			switch {
			case rt.Opts.ProjectPath != "" || rt.Opts.PlayerPath != "":
				return nil, usageErr("preview-batch selects the Player via playerExe in the --config manifest. Omit --project-path and --player-path.")
			case len(rest) != 0:
				return nil, usageErr("preview-batch does not accept positional arguments")
			case rt.Opts.Timeout < 0:
				return nil, usageErr("preview-batch requires a non-negative --timeout")
			case *config == "" || *output == "":
				return nil, usageErr("preview-batch requires --config and --output-dir")
			}
			if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
				return nil, usageErr("preview-batch: Windows x64 is required")
			}
			directory, err := filepath.Abs(*output)
			if err != nil {
				return nil, usageErr("preview-batch: invalid --output-dir")
			}
			spec, err := readPreviewBatch(*config, directory)
			if err != nil {
				return nil, usageErr("preview-batch: " + err.Error())
			}
			if err := os.Mkdir(directory, 0755); err != nil {
				return nil, usageErr("preview-batch: create a new output directory under an existing parent: " + err.Error())
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			spec.reusePlayer = *reuse
			return runPreviewBatch(ctx, spec, directory, rt.Opts.Timeout, *html)
		},
	}
}

func readPreviewBatch(path, output string) (previewBatchConfig, error) {
	var spec previewBatchConfig
	full, err := filepath.Abs(path)
	if err != nil {
		return spec, err
	}
	if err := decodeManifest(full, &spec); err != nil {
		return spec, err
	}
	return preparePreviewBatch(spec, full, output)
}
func decodeManifest(full string, target any) error {
	file, err := os.Open(full)
	if err != nil {
		return err
	}
	defer file.Close()
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return err
	}
	if len(raw) > limit {
		return fmt.Errorf("manifest exceeds 1 MiB")
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return fmt.Errorf("invalid manifest: %w", err)
	}
	if dec.Decode(new(json.RawMessage)) != io.EOF {
		return fmt.Errorf("manifest must contain one JSON object")
	}
	return nil
}
func preparePreviewBatch(spec previewBatchConfig, full, output string) (previewBatchConfig, error) {
	var err error
	if spec.PlayerExe == "" || !strings.EqualFold(filepath.Ext(spec.PlayerExe), ".exe") || len(spec.Cases) == 0 {
		return spec, fmt.Errorf("set playerExe to a Windows Player executable and supply at least one case")
	}
	base := filepath.Dir(full)
	resolve := func(input string) string {
		if input == "" || filepath.IsAbs(input) {
			return input
		}
		return filepath.Join(base, input)
	}
	spec.PlayerExe = resolve(spec.PlayerExe)
	spec.Cases, err = expandPreviewCases(spec.Cases)
	if err != nil {
		return spec, err
	}
	seen := make(map[string]bool)
	for i := range spec.Cases {
		item := &spec.Cases[i]
		id := strings.ToLower(item.ID)
		if !previewCaseID.MatchString(item.ID) || !filepath.IsLocal(item.ID) || seen[id] {
			return spec, fmt.Errorf("case %d has an invalid or duplicate id", i+1)
		}
		seen[id] = true
		if item.Width == 0 {
			item.Width = 768
		}
		if item.Height == 0 {
			item.Height = 768
		}
		if err := item.validate(); err != nil {
			return spec, fmt.Errorf("case %s: %w", item.ID, err)
		}
		item.BundleDir = resolve(item.BundleDir)
		item.Baseline, item.BeforeBaseline = resolve(item.Baseline), resolve(item.BeforeBaseline)
		item.NodeBaseline = resolve(item.NodeBaseline)
		for _, baseline := range []string{item.Baseline, item.BeforeBaseline, item.NodeBaseline} {
			if baseline == "" {
				continue
			}
			rel, err := filepath.Rel(output, baseline)
			if err == nil && filepath.IsLocal(rel) {
				return spec, fmt.Errorf("case %s: the baseline must be outside the output directory", item.ID)
			}
		}
	}
	return spec, nil
}

// Expand before validating paths and IDs so collisions with manually named
// cases are caught before creating output or starting a Player.
func expandPreviewCases(cases []previewBatchCase) ([]previewBatchCase, error) {
	var expanded []previewBatchCase
	for _, item := range cases {
		if item.Resolutions == nil {
			expanded = append(expanded, item)
			continue
		}
		if len(item.Resolutions) == 0 || item.Width != 0 || item.Height != 0 ||
			item.Baseline != "" || item.BeforeBaseline != "" || item.NodeBaseline != "" {
			return nil, fmt.Errorf("case %s: supply dimensions and baselines inside a nonempty resolutions array only", item.ID)
		}
		if !previewCaseID.MatchString(item.ID) {
			return nil, fmt.Errorf("invalid case id %q", item.ID)
		}
		for _, size := range item.Resolutions {
			if !validPreviewSize(size.Width, size.Height) {
				return nil, fmt.Errorf("case %s: each resolution needs width and height from 64 to 4096", item.ID)
			}
			row := item
			row.Resolutions = nil
			row.ID = fmt.Sprintf("%s-%dx%d", item.ID, size.Width, size.Height)
			row.Width, row.Height = size.Width, size.Height
			row.Baseline, row.BeforeBaseline, row.NodeBaseline = size.Baseline, size.BeforeBaseline, size.NodeBaseline
			expanded = append(expanded, row)
		}
	}
	return expanded, nil
}

func (item previewBatchCase) validate() error {
	if err := validateCaptureNode(item.CaptureNode, item.Node); err != nil {
		return err
	}
	if item.NodeBaseline != "" && item.CaptureNode == "" {
		return errors.New("nodeBaseline requires captureNode")
	}
	if err := item.previewAnimation.validate(item.Node); err != nil {
		return err
	}
	if item.BundleDir == "" || !validPreviewSize(item.Width, item.Height) {
		return fmt.Errorf("set bundleDir and use dimensions from 64 to 4096")
	}
	if item.Node != "" && !validPreviewNode(item.Node) {
		return fmt.Errorf("node must be an absolute scene hierarchy path")
	}
	if item.CropToNode && item.Component != "image" {
		return fmt.Errorf("cropToNode requires component image")
	}
	if item.MaterialSlot < 0 || (item.Node == "" && (item.MaterialSlot != 0 || item.BeforeBaseline != "")) ||
		(item.Component != "" && (item.Component != "image" || item.Node == "" || item.MaterialSlot != 0)) {
		return fmt.Errorf("materialSlot and beforeBaseline require a scene replacement, and component image takes no material slot")
	}
	if item.ChannelTolerance < 0 || item.ChannelTolerance > 255 ||
		item.MaxChangedPixels < 0 || item.MaxChangedPixels > item.Width*item.Height {
		return fmt.Errorf("visual thresholds are outside the image or channel range")
	}
	return nil
}

func runPreviewBatch(ctx context.Context, spec previewBatchConfig, directory string, budget time.Duration, html bool) (any, error) {
	report := previewBatchReport{ReportPath: filepath.Join(directory, "report.json"),
		Cases: make([]previewBatchCaseReport, len(spec.Cases))}
	for i, item := range spec.Cases {
		report.Cases[i] = previewBatchCaseReport{ID: item.ID, Width: item.Width, Height: item.Height, Status: "not_run", Comparisons: []previewImageDiff{}}
	}
	var session *previewSession
	if spec.reusePlayer {
		session = &previewSession{directory: directory}
		report.Session = &session.report
	}
	for i, item := range spec.Cases {
		if ctx.Err() != nil || (session != nil && session.broken) {
			break
		}
		row := &report.Cases[i]
		err := runPreviewBatchCase(ctx, spec.PlayerExe, filepath.Join(directory, item.ID), budget, item, row, html, session)
		code := 0
		if err != nil {
			result := protocol.AsUpipeError(err)
			code, row.Message = result.Code, result.Message
			if ctx.Err() != nil || code == protocol.ExitJobCancelled {
				code, row.Status = protocol.ExitJobCancelled, "cancelled"
			} else if row.Status == "not_run" {
				row.Status = "failed"
			}
			report.ExitCode = protocol.ExitCommandFailed
		}
		row.ExitCode = &code
	}
	if session != nil {
		if err := session.finish(ctx); err != nil {
			report.Session.Error = err.Error()
			report.ExitCode = protocol.ExitCommandFailed
		}
		for _, row := range report.Cases {
			if row.Preview != nil && row.Preview.PlayerPID != 0 {
				row.Preview.PlayerExitCode = report.Session.PlayerExitCode
			}
		}
	}
	if ctx.Err() != nil {
		report.ExitCode = protocol.ExitJobCancelled
	}
	var htmlErr error
	if html {
		report.HTMLPath = filepath.Join(directory, "report.html")
		if htmlErr = writePreviewBatchHTML(directory, report); htmlErr != nil {
			report.HTMLPath = ""
			report.ExitCode = protocol.ExitInternal
		}
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err == nil {
		file, openErr := os.OpenFile(report.ReportPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		err = openErr
		if err == nil {
			_, writeErr := file.Write(append(data, '\n'))
			err = errors.Join(writeErr, file.Close())
		}
	}
	if err = errors.Join(err, htmlErr); err != nil {
		report.ExitCode = protocol.ExitInternal
		return nil, &protocol.UpipeError{Code: report.ExitCode, Kind: "PreviewBatchReportFailed", Message: err.Error(), Data: report}
	}
	if report.ExitCode == protocol.ExitJobCancelled {
		result := protocol.ErrJobCancelled("preview batch cancelled")
		result.Data = report
		return nil, result
	}
	if report.ExitCode != 0 {
		result := batchErr("PreviewBatchFailed", "one or more preview cases failed or differed from their baselines")
		result.Data = report
		return nil, result
	}
	return report, nil
}

func runPreviewBatchCase(ctx context.Context, executable, directory string, budget time.Duration, item previewBatchCase, row *previewBatchCaseReport, html bool, session *previewSession) error {
	if err := os.Mkdir(directory, 0755); err != nil {
		return err
	}
	image := filepath.Join(directory, "preview.png")
	replacement := previewReplacement{Node: item.Node, MaterialSlot: item.MaterialSlot, Image: item.Component == "image", CropToNode: item.CropToNode}
	replacement.previewAnimation = item.previewAnimation
	replacement.CaptureNode = item.CaptureNode
	if item.Node != "" {
		replacement.BeforePath = filepath.Join(directory, "before.png")
	}
	capture, err := renderPreviewInContext(ctx, executable, item.BundleDir, image, filepath.Join(directory, "player.log"),
		item.Width, item.Height, budget, replacement, session)
	row.Preview = &capture
	if err != nil {
		return err
	}
	if html && capture.BeforeImagePath != "" {
		change, err := comparePreviewImages(ctx, capture.ImagePath, capture.BeforeImagePath,
			filepath.Join(directory, "replacement-diff.png"), item.ChannelTolerance, 0)
		if err != nil {
			return batchErr("PreviewComparisonFailed", err.Error())
		}
		change.Image = "replacement"
		row.Change = &change
	}

	type comparisonTarget struct{ image, actual, baseline string }
	targets := []comparisonTarget{
		{"before", capture.BeforeImagePath, item.BeforeBaseline},
		{"preview", capture.ImagePath, item.Baseline},
	}
	if capture.NodeCapture != nil {
		targets = append(targets, comparisonTarget{"node", capture.NodeCapture.ImagePath, item.NodeBaseline})
	}
	row.Status = "captured"
	different := false
	var comparisonErr error
	for _, target := range targets {
		if target.baseline == "" {
			continue
		}
		var baselineSnapshot string
		if html {
			baselineSnapshot = filepath.Join(directory, target.image+"-baseline.png")
		}
		diff, err := comparePreviewBaseline(ctx, target.actual, target.baseline,
			filepath.Join(directory, target.image+"-diff.png"), baselineSnapshot, item.ChannelTolerance, item.MaxChangedPixels)
		diff.Image = target.image
		if err != nil {
			diff.Message = err.Error()
			comparisonErr = errors.Join(comparisonErr, err)
		}
		row.Comparisons = append(row.Comparisons, diff)
		different = different || diff.Status != "match"
	}
	if comparisonErr != nil {
		row.Status = "failed"
		return batchErr("PreviewComparisonFailed", comparisonErr.Error())
	}
	if different {
		row.Status = "different"
		return batchErr("PreviewDifference", "visual difference exceeds the configured threshold or image dimensions differ")
	}
	if len(row.Comparisons) != 0 {
		row.Status = "passed"
	}
	return nil
}
