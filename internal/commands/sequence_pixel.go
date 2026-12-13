package commands

import (
	"context"
	"encoding/hex"
	"fmt"
	"image/color"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

// Pixel checks use the original Player PNG, with the same top-left origin as
// the offline report. A reconstructed frame cannot prove what was displayed.
func (s *sequenceStep) preparePixel() error {
	if s.Op != "assert" || s.Changed || s.Path != "" || s.Name != "" || s.Scene != "" || s.Ref != "" || s.InstanceID != 0 {
		return fmt.Errorf("pixel requires assert without node filters or changed")
	}
	if s.X == nil || s.Y == nil || *s.X < 0 || *s.Y < 0 {
		return fmt.Errorf("pixel requires non-negative integer x and y")
	}
	if s.Tolerance != nil && (*s.Tolerance < 0 || *s.Tolerance > 255) {
		return fmt.Errorf("pixel tolerance must be 0 to 255")
	}
	want, _ := s.Expected.(string)
	if len(want) != 7 || want[0] != '#' {
		return fmt.Errorf("pixel expected must be #RRGGBB")
	}
	if _, err := hex.Decode(s.rgb[:], []byte(want[1:])); err != nil {
		return fmt.Errorf("pixel expected must be #RRGGBB")
	}
	return nil
}

func validatePixelTarget(plan []sequenceStep, screen bool) error {
	if !screen {
		for i, s := range plan {
			if s.Condition == "pixel" {
				return usageErr(fmt.Sprintf("sequence step %d: pixel requires --player-path or workflow sequence capture=screen", i+1))
			}
		}
	}
	return nil
}

func pixelContextError(err error) error {
	if err == context.DeadlineExceeded {
		return protocol.ErrTimeout("pixel assertion timed out")
	}
	return protocol.ErrJobCancelled("pixel assertion cancelled")
}

func (s sequenceStep) assertPixel(ctx context.Context, session *runtimeSession, step *stepReport) (*sequenceCapture, error) {
	if ctx.Err() != nil {
		return nil, pixelContextError(ctx.Err())
	}
	reply, err := session.exec(ctx, "runtime_screenshot", map[string]any{})
	if err != nil {
		return nil, err
	}
	capture, img, err := decodeSequenceCapture(reply.Result, "runtime_screenshot", true)
	if err != nil {
		return nil, batchErr("PlayerCaptureFailed", err.Error())
	}
	if ctx.Err() != nil {
		return capture, pixelContextError(ctx.Err())
	}
	x, y := *s.X, *s.Y
	tolerance := 0
	if s.Tolerance != nil {
		tolerance = *s.Tolerance
	}
	result := map[string]any{
		"condition": "pixel", "x": x, "y": y, "expected": fmt.Sprintf("#%X", s.rgb),
		"tolerance": tolerance, "source": capture.Source, "frame": capture.Frame,
		"width": capture.Width, "height": capture.Height, "matched": false,
	}
	step.Result = result
	if x >= capture.Width || y >= capture.Height {
		return capture, batchErr("CommandFailed", fmt.Sprintf("pixel (%d,%d) outside %dx%d frame", x, y, capture.Width, capture.Height))
	}
	p := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	actual := fmt.Sprintf("#%02X%02X%02X", p.R, p.G, p.B)
	result["actual"] = actual
	for i, v := range []byte{p.R, p.G, p.B} {
		delta := int(v) - int(s.rgb[i])
		if delta > tolerance || delta < -tolerance {
			return capture, batchErr("CommandFailed", fmt.Sprintf("pixel (%d,%d) expected %s with tolerance %d, got %s", x, y, s.Expected, tolerance, actual))
		}
	}
	result["matched"] = true
	return capture, nil
}
