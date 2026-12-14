package commands

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The regular archive links its PNGs. Only the offline exporter builds data
// URLs, from validated in-directory images, never from a JSON-provided URL.
type sequencePage struct {
	*sequenceArchive
	Standalone  bool
	IncludeLogs bool
	Verified    int
	Images      map[int]template.URL
}

type exportReceipt struct {
	Output      string `json:"output"`
	SHA256      string `json:"sha256"`
	Bytes       int64  `json:"bytes"`
	Status      string `json:"sequenceStatus"`
	ExitCode    int    `json:"sequenceExitCode"`
	FailedStep  int    `json:"failedStep,omitempty"`
	Steps       int    `json:"steps"`
	Screenshots int    `json:"screenshots"`
	Verified    int    `json:"verifiedScreenshots"`
	IncludeLogs bool   `json:"includeLogs"`
}

func ReportExportCommand() SubCommand {
	return SubCommand{Name: "report-export", NoRuntime: true,
		Synopsis: "export a sequence report as one offline HTML file without connecting to Unity",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe report-export")
			dir := fs.String("report-dir", "", "sequence directory containing report.json and step PNGs")
			output := fs.String("output", "", "new standalone .html file (existing parent directory)")
			logs := fs.Bool("include-logs", false, "include console messages and stack traces; review sensitive content before sharing")
			attachShared(fs, rt.Opts)
			rest, err := parseArgs(fs, args)
			if err != nil {
				return nil, usageErr("report-export: " + err.Error())
			}
			if len(rest) != 0 || *dir == "" || !strings.EqualFold(filepath.Ext(*output), ".html") {
				return nil, usageErr("report-export: provide --report-dir and a new --output file ending in .html")
			}
			receipt, err := exportSequence(*dir, *output, *logs)
			if err != nil {
				return nil, batchErr("ReportExportFailed", "report-export: "+err.Error())
			}
			return receipt, nil
		}}
}

func readReportFile(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("%s: expected a regular file within the report size limit", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("%s changed while opening", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() {
		return nil, fmt.Errorf("%s changed while reading", path)
	}
	return data, nil
}

func exportSequence(dir, output string, logs bool) (exportReceipt, error) {
	var receipt exportReceipt
	data, err := readReportFile(filepath.Join(dir, "report.json"), 16<<20)
	if err != nil {
		return receipt, err
	}
	var a sequenceArchive
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber() // preserve large identifiers in step results
	if err = decoder.Decode(&a); err != nil {
		return receipt, fmt.Errorf("report.json: %w", err)
	}
	if decoder.Decode(new(json.RawMessage)) != io.EOF || !validSequenceSummary(&a) {
		return receipt, fmt.Errorf("invalid sequence report.json")
	}
	page := sequencePage{sequenceArchive: &a, Standalone: true, IncludeLogs: logs, Images: make(map[int]template.URL)}
	remaining := int64(64 << 20)
	for i := range a.Steps {
		s := &a.Steps[i]
		if s.Index != i+1 || s.Op == "" || s.Status == "" || (i+1 <= a.Completed && s.Status != "completed") ||
			(i+1 > a.Completed && s.Status != a.Status) {
			return receipt, fmt.Errorf("invalid step %d", i+1)
		}
		if s.Image == "" && s.Source == "" && s.ImageSHA256 == "" && s.Frame == 0 {
			// Timeout, cancellation and disconnect can leave a step without an image.
			continue
		}
		if s.Image != fmt.Sprintf("step-%03d.png", s.Index) || (s.Source != "screen" && s.Source != "rerender") {
			return receipt, fmt.Errorf("invalid screenshot reference at step %d", s.Index)
		}
		pic, err := readReportFile(filepath.Join(dir, s.Image), remaining)
		if err != nil {
			return receipt, err
		}
		remaining -= int64(len(pic))
		hash := fmt.Sprintf("%x", sha256.Sum256(pic))
		if s.ImageSHA256 != "" {
			if s.ImageSHA256 != hash {
				return receipt, fmt.Errorf("%s: SHA256 mismatch", s.Image)
			}
			page.Verified++
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(pic))
		if err != nil || int64(cfg.Width)*int64(cfg.Height) > 16777216 {
			return receipt, fmt.Errorf("%s: invalid PNG dimensions", s.Image)
		}
		reader := bytes.NewReader(pic)
		if _, err = png.Decode(reader); err != nil || reader.Len() != 0 {
			return receipt, fmt.Errorf("%s: invalid PNG", s.Image)
		}
		s.ImageSHA256 = hash
		page.Images[s.Index] = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(pic))
	}

	f, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return receipt, err
	}
	h := sha256.New()
	err = sequenceTemplate.Execute(io.MultiWriter(f, h), page)
	size, statErr := f.Stat()
	closeErr := f.Close()
	for _, e := range []error{err, statErr, closeErr} {
		if e != nil {
			_ = os.Remove(output)
			return receipt, e
		}
	}
	receipt.Output, receipt.Bytes, receipt.SHA256 = output, size.Size(), fmt.Sprintf("%x", h.Sum(nil))
	receipt.Status, receipt.ExitCode, receipt.FailedStep = a.Status, a.ExitCode, a.FailedStep
	receipt.Steps, receipt.Screenshots, receipt.IncludeLogs = len(a.Steps), len(page.Images), logs
	receipt.Verified = page.Verified
	return receipt, nil
}

func validSequenceSummary(a *sequenceArchive) bool {
	n := len(a.Steps)
	if n == 0 || (a.Target != "Editor" && a.Target != "Player") {
		return false
	}
	switch a.Status {
	case "completed":
		return a.Completed == n && a.FailedStep == 0 && a.ExitCode == 0
	case "failed", "timed_out", "cancelled", "disconnected":
		// A strict screen capture can fail after the last action completed.
		return a.ExitCode != 0 && a.FailedStep == n && (a.Completed == n-1 || a.Completed == n && a.Status == "failed")
	}
	return false
}
