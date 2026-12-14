package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestSequenceArchivePortable(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "first")
	a, err := newSequenceArchive(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = newSequenceArchive(dir, true); err == nil {
		t.Fatal("reused report directory")
	}
	var pic bytes.Buffer
	if err = png.Encode(&pic, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	tr := &sequenceTransport{}
	tr.handle = func(req protocol.Request) (protocol.Response, error) {
		switch len(tr.calls) {
		case 1:
			return execResp(`{"success":true,"result":{"session":"test","cursor":3,"entries":[{"seq":3,"message":"earlier"}]}}`), nil
		case 2:
			return execResp(`{"success":true,"result":{"frame":4,"matched":1,"nodes":[{"instanceId":123,"activeInHierarchy":true}]}}`), nil
		case 3:
			if !strings.Contains(string(req.Body), `"since":3`) {
				t.Fatal("missing console baseline")
			}
			return execResp(`{"success":true,"result":{"session":"test","cursor":4,"entries":[{"seq":4,"message":"<script>bad()</script>"}]}}`), nil
		default:
			raw, _ := json.Marshal(map[string]any{"success": true, "result": map[string]any{"frame": 5, "width": 3, "height": 2, "source": "rerender", "base64": pic.Bytes()}})
			return execResp(string(raw)), nil
		}
	}
	plan, _ := parseSequence([]byte(`{"version":1,"steps":[{"op":"assert","path":"X","condition":"active","expected":false},{"op":"click","path":"skip"}]}`))
	out, err := executeSequence(context.Background(), sequenceClient(tr), plan, a)
	if err == nil || protocol.AsUpipeError(err).Code != 20 || out.Report.Screenshots != 1 || out.Report.Status != "complete" || strings.Join(tr.calls, ",") != "console,runtime_query,console,runtime_screenshot" {
		t.Fatalf("%+v %v %v", out.Report, err, tr.calls)
	}
	moved := filepath.Join(root, "moved")
	if err = os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		data, e := os.ReadFile(filepath.Join(moved, name))
		if e != nil {
			t.Fatal(e)
		}
		return data
	}
	html := string(read("index.html"))
	if strings.Contains(html, "<script>") || strings.Contains(html, "earlier") || !strings.Contains(html, "&lt;script&gt;") || !strings.Contains(html, `src="step-001.png"`) || !bytes.Equal(read("step-001.png"), pic.Bytes()) {
		t.Fatal("missing or unsafe portable content")
	}
	var archive sequenceArchive
	if json.Unmarshal(read("report.json"), &archive) != nil || archive.ExitCode != 20 || archive.FailedStep != 1 || archive.Steps[0].Frame != 5 || len(archive.Steps[0].Logs) != 1 {
		t.Fatal("lost failure details")
	}
}

func TestSequenceReportDegradation(t *testing.T) {
	for _, mode := range []string{"corrupt", "cancel", "write", "disconnect"} {
		t.Run(mode, func(t *testing.T) {
			a, err := newSequenceArchive(filepath.Join(t.TempDir(), "run"), false)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			tr := &sequenceTransport{}
			tr.handle = func(req protocol.Request) (protocol.Response, error) {
				switch len(tr.calls) {
				case 1:
					return execResp(`{"success":true,"result":{"session":"test","cursor":3}}`), nil
				case 2:
					if mode == "cancel" {
						cancel()
						return protocol.Response{}, ctx.Err()
					}
					if mode == "disconnect" {
						return protocol.Response{}, os.ErrClosed
					}
					if mode == "write" {
						if err := os.WriteFile(filepath.Join(a.summary.Directory, "index.html"), []byte("existing"), 0600); err != nil {
							t.Fatal(err)
						}
					}
					return execResp(`{"success":true,"result":{"action":"click","instanceId":-17,"verified":true,"injected":true}}`), nil
				case 3:
					return execResp(`{"success":true,"result":{"session":"new","reset":true,"entries":[{"seq":1,"message":"unrelated"}]}}`), nil
				default:
					return execResp(`{"success":true,"result":{"source":"screen","frameStatus":"fresh","base64":"eA=="}}`), nil
				}
			}
			plan, _ := parseSequence([]byte(`{"version":1,"steps":[{"op":"click","path":"Button"}]}`))
			out, err := executeSequence(ctx, sequenceClient(tr), plan, a)
			if out.Report.Status != "partial" || out.Report.Screenshots != 0 || strings.Count(strings.Join(tr.calls, ","), "runtime_interact") != 1 {
				t.Fatal(out, tr.calls)
			}
			if mode == "cancel" || mode == "disconnect" {
				want := 11
				if mode == "cancel" {
					want = 22
				}
				if err == nil || protocol.AsUpipeError(err).Code != want || out.Steps[0].Outcome != "unknown" || len(tr.calls) != 2 {
					t.Fatal(err, tr.calls)
				}
			} else if err != nil || len(tr.calls) != 4 || out.Completed != 1 || len(a.Steps[0].Logs) != 0 {
				t.Fatal(err, tr.calls)
			}
			if mode == "write" {
				content, _ := os.ReadFile(filepath.Join(a.summary.Directory, "index.html"))
				if string(content) != "existing" || len(out.Report.Warnings) != 3 {
					t.Fatal(out.Report)
				}
			}
		})
	}
}

func TestScreenCaptureRefusesRerenderAndStopsSequence(t *testing.T) {
	a, err := newSequenceArchive(filepath.Join(t.TempDir(), "screen"), true)
	if err != nil {
		t.Fatal(err)
	}
	a.requireScreen = true
	tr := &sequenceTransport{}
	tr.handle = func(req protocol.Request) (protocol.Response, error) {
		switch tr.calls[len(tr.calls)-1] {
		case "console":
			return execResp(`{"success":true,"result":{"session":"s","cursor":0,"entries":[]}}`), nil
		case "runtime_query":
			return execResp(`{"success":true,"result":{"frame":4,"matched":1,"nodes":[{"instanceId":123,"activeInHierarchy":true}]}}`), nil
		case "runtime_screenshot":
			if strings.Contains(string(req.Body), "allow_rerender") {
				t.Fatal("requested fallback")
			}
			return execResp(`{"success":true,"result":{"source":"rerender","base64":"AQ=="}}`), nil
		default:
			t.Fatal("sent a later action")
		}
		return protocol.Response{}, nil
	}
	plan, err := parseSequence([]byte(`{"version":1,"steps":[{"op":"query","path":"X"},{"op":"click","path":"X"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := executeSequence(context.Background(), sequenceClient(tr), plan, a)
	if err == nil || protocol.AsUpipeError(err).Code != 20 || out.Completed != 1 || out.FailedStep != 1 || out.Report.Screenshots != 0 || !strings.Contains(strings.Join(out.Report.Warnings, " "), "composited Player screen") {
		t.Fatalf("%+v %v", out, err)
	}
}
