package commands

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestComparePreviewImagesThresholdAndAlpha(t *testing.T) {
	dir := t.TempDir()
	baseline := filepath.Join(dir, "reference.png")
	actual := filepath.Join(dir, "actual.png")
	pixels := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			pixels.SetNRGBA(x, y, color.NRGBA{R: 30, G: 70, B: 90, A: 255})
		}
	}
	save := func(path string) {
		t.Helper()
		var buf bytes.Buffer
		if err := png.Encode(&buf, pixels); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	}
	save(baseline)
	pixels.SetNRGBA(0, 0, color.NRGBA{R: 32, G: 70, B: 90, A: 255})
	pixels.SetNRGBA(0, 1, color.NRGBA{R: 30, G: 70, B: 90, A: 155})
	save(actual)

	diff := filepath.Join(dir, "diff.png")
	result, err := comparePreviewImages(context.Background(), actual, baseline, diff, 2, 0)
	if err != nil || result.Status != "different" || result.ChangedPixels != 1 || result.MaxChannelDelta != 100 {
		t.Fatalf("unexpected comparison: %#v, %v", result, err)
	}
	drawn, err := decodePreviewImage(diff)
	if err != nil {
		t.Fatal(err)
	}
	highlight := color.NRGBAModel.Convert(drawn.At(0, 1)).(color.NRGBA)
	if highlight != (color.NRGBA{R: 255, B: 255, A: 255}) {
		t.Fatalf("changed pixel was not highlighted: %v", highlight)
	}
	snapshot := filepath.Join(dir, "copied-baseline.png")
	result, err = comparePreviewBaseline(context.Background(), actual, baseline, filepath.Join(dir, "allowed.png"), snapshot, 2, 1)
	if err != nil || result.Status != "match" || result.ChangedPixels != 1 ||
		result.Baseline != baseline || result.BaselineImagePath != snapshot {
		t.Fatalf("unexpected permitted comparison: %#v, %v", result, err)
	}
	from, err := os.ReadFile(baseline)
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(snapshot)
	if err != nil || !bytes.Equal(copied, from) {
		t.Fatalf("baseline snapshot differs from the input: %v", err)
	}
	pixels = image.NewNRGBA(image.Rect(0, 0, 65, 64))
	save(baseline)
	result, err = comparePreviewImages(context.Background(), actual, baseline, filepath.Join(dir, "wrong-size.png"), 0, 0)
	if err != nil || result.Status != "size_mismatch" || result.BaselineWidth != 65 || result.DiffPath != "" {
		t.Fatalf("unexpected size mismatch: %#v, %v", result, err)
	}
}
