package commands

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

type previewImageDiff struct {
	Image            string `json:"image"`
	Baseline         string `json:"baseline"`
	Status           string `json:"status"`
	Message          string `json:"message,omitempty"`
	DiffPath         string `json:"diffPath,omitempty"`
	Width            int    `json:"width"`
	Height           int    `json:"height"`
	BaselineWidth    int    `json:"baselineWidth"`
	BaselineHeight   int    `json:"baselineHeight"`
	TotalPixels      int    `json:"totalPixels"`
	ChangedPixels    int    `json:"changedPixels"`
	MaxChannelDelta  int    `json:"maxChannelDelta"`
	ChannelTolerance int    `json:"channelTolerance"`
	MaxChangedPixels int    `json:"maxChangedPixels"`
}

func comparePreviewImages(ctx context.Context, actualPath, baselinePath, diffPath string, tolerance, budget int) (previewImageDiff, error) {
	result := previewImageDiff{Baseline: baselinePath, Status: "failed", ChannelTolerance: tolerance, MaxChangedPixels: budget}
	actual, err := decodePreviewImage(actualPath)
	if err != nil {
		return result, fmt.Errorf("read captured PNG: %w", err)
	}
	baseline, err := decodePreviewImage(baselinePath)
	if err != nil {
		return result, fmt.Errorf("read baseline PNG: %w", err)
	}
	bounds, expected := actual.Bounds(), baseline.Bounds()
	result.Width, result.Height = bounds.Dx(), bounds.Dy()
	result.BaselineWidth, result.BaselineHeight = expected.Dx(), expected.Dy()
	if result.Width != result.BaselineWidth || result.Height != result.BaselineHeight {
		result.Status = "size_mismatch"
		return result, nil
	}
	diff := image.NewNRGBA(image.Rect(0, 0, result.Width, result.Height))
	result.TotalPixels = result.Width * result.Height
	for y := 0; y < result.Height; y++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		for x := 0; x < result.Width; x++ {
			a := color.NRGBAModel.Convert(actual.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			b := color.NRGBAModel.Convert(baseline.At(expected.Min.X+x, expected.Min.Y+y)).(color.NRGBA)
			delta := max(previewChannelDelta(a.R, b.R), previewChannelDelta(a.G, b.G), previewChannelDelta(a.B, b.B), previewChannelDelta(a.A, b.A))
			result.MaxChannelDelta = max(result.MaxChannelDelta, delta)
			if delta > tolerance {
				result.ChangedPixels++
				diff.SetNRGBA(x, y, color.NRGBA{R: 255, B: 255, A: 255})
			} else {
				gray := uint8((int(a.R)*30 + int(a.G)*59 + int(a.B)*11) / 240)
				diff.SetNRGBA(x, y, color.NRGBA{R: gray, G: gray, B: gray, A: 255})
			}
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, diff); err != nil {
		return result, err
	}
	if err := writePreviewPNG(diffPath, encoded.Bytes()); err != nil {
		return result, err
	}
	result.DiffPath = diffPath
	result.Status = "match"
	if result.ChangedPixels > budget {
		result.Status = "different"
	}
	return result, nil
}

func previewChannelDelta(a, b uint8) int {
	return max(int(a)-int(b), int(b)-int(a))
}

func decodePreviewImage(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 128<<20 {
		return nil, fmt.Errorf("%s must be a regular PNG file of at most 128 MiB", filepath.Base(path))
	}
	config, err := png.DecodeConfig(file)
	if err != nil {
		return nil, err
	}
	if config.Width < 1 || config.Width > 4096 || config.Height < 1 || config.Height > 4096 {
		return nil, fmt.Errorf("PNG dimensions exceed the supported range")
	}
	if _, err := file.Seek(0, 0); err != nil {
		return nil, err
	}
	return png.Decode(file)
}
