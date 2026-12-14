package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestPixelPreflight(t *testing.T) {
	for _, bad := range []string{
		`{"op":"assert","condition":"pixel","expected":"#000000","x":0}`,
		`{"op":"assert","condition":"pixel","expected":"#000000","x":0,"y":-1}`,
		`{"op":"assert","condition":"pixel","expected":"#000000","x":0,"y":0,"tolerance":256}`,
		`{"op":"assert","condition":"pixel","expected":"#12xy34","x":0,"y":0}`,
		`{"op":"assert","condition":"pixel","expected":"#000000","x":0,"y":0,"name":"X"}`,
		`{"op":"wait","condition":"pixel","expected":"#000000","x":0,"y":0}`,
		`{"op":"click","path":"X","x":0}`,
	} {
		_, err := parseSequence([]byte(`{"version":1,"steps":[{"op":"click","path":"A"},` + bad + `]} `))
		if err == nil || protocol.AsUpipeError(err).Data.(sequenceResult).FailedStep != 2 {
			t.Fatal(bad)
		}
	}
}

func TestPixelAssertionUsesSingleOriginalFrame(t *testing.T) {
	var buf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(1, 0, color.NRGBA{R: 250, G: 19, B: 50, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, source, want string
		x                  int
		pass               bool
	}{
		{"boundary", "screen", "#f81534", 1, true},
		{"mismatch", "screen", "#FA1632", 1, false},
		{"outside", "screen", "#FA1332", 2, false},
		{"fallback", "rerender", "#FA1332", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := map[string]any{"op": "assert", "condition": "pixel", "x": tc.x, "y": 0, "expected": tc.want, "tolerance": 2}
			steps := []any{raw}
			if !tc.pass {
				steps = append(steps, map[string]any{"op": "click", "path": "never"})
			}
			doc, _ := json.Marshal(map[string]any{"version": 1, "steps": steps})
			plan, err := parseSequence(doc)
			if err != nil || validatePixelTarget(plan, false) == nil || validatePixelTarget(plan, true) != nil {
				t.Fatalf("preflight: %v", err)
			}
			archive, err := newSequenceArchive(filepath.Join(t.TempDir(), "proof"), true)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			tr := &sequenceTransport{}
			tr.handle = func(req protocol.Request) (protocol.Response, error) {
				switch tr.calls[len(tr.calls)-1] {
				case "console":
					return execResp(`{"success":true,"result":{"session":"s","cursor":0,"entries":[]}}`), nil
				case "runtime_screenshot":
					calls++
					if strings.Contains(string(req.Body), "allow_rerender") {
						t.Fatal("fallback requested")
					}
					data, _ := json.Marshal(map[string]any{"success": true, "result": map[string]any{"frame": 15, "source": tc.source, "base64": buf.Bytes(), "width": 2, "height": 2}})
					return execResp(string(data)), nil
				default:
					t.Fatal("unexpected action")
				}
				return protocol.Response{}, nil
			}
			out, err := executeSequence(context.Background(), sequenceClient(tr), plan, archive)
			if calls != 1 || (err == nil) != tc.pass || err != nil && (protocol.AsUpipeError(err).Code != 20 || out.FailedStep != 1) {
				t.Fatalf("calls=%d result=%+v error=%v", calls, out, err)
			}
			if tc.source != "screen" {
				if out.Report.Screenshots != 0 {
					t.Fatal("archived fallback")
				}
				return
			}
			original, err := os.ReadFile(filepath.Join(out.Report.Directory, "step-001.png"))
			if err != nil || !bytes.Equal(original, buf.Bytes()) || archive.Steps[0].Frame != 15 {
				t.Fatal("lost asserted frame", err)
			}
			if tc.x == 1 {
				v := out.Steps[0].Result.(map[string]any)
				if v["actual"] != "#FA1332" || v["matched"] != tc.pass {
					t.Fatal(v)
				}
			}
		})
	}
}
