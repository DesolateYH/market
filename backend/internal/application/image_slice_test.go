package application

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func testPNGBytes(t *testing.T, width int, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decodeSize(t *testing.T, data []byte) (int, int) {
	t.Helper()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width, cfg.Height
}

func TestSliceLongScreenshotKeepsNormalImageWhole(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}
	slices, truncated, err := SliceLongScreenshot(img)
	if err != nil {
		t.Fatal(err)
	}
	if truncated {
		t.Fatal("expected no truncation")
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
	if !bytes.Equal(slices[0].Bytes, img.Bytes) {
		t.Fatal("expected the original bytes to pass through untouched")
	}
}

// The cut-off is deliberately exclusive: an image exactly twice as tall as it
// is wide still reads fine, so it must not pay the slicing cost.
func TestSliceLongScreenshotTreatsExactlyTwiceAsTallAsNormal(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 200)}
	slices, _, err := SliceLongScreenshot(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
}

func TestSliceLongScreenshotCutsTallImageWithOverlap(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)}
	slices, truncated, err := SliceLongScreenshot(img)
	if err != nil {
		t.Fatal(err)
	}
	if truncated {
		t.Fatal("expected no truncation")
	}
	if len(slices) != 5 {
		t.Fatalf("expected 5 slices, got %d", len(slices))
	}
	for i, slice := range slices {
		width, height := decodeSize(t, slice.Bytes)
		if width != 100 || height != 120 {
			t.Fatalf("slice %d: expected 100x120, got %dx%d", i, width, height)
		}
		if slice.ContentType != "image/png" {
			t.Fatalf("slice %d: expected image/png, got %q", i, slice.ContentType)
		}
	}
}

// Truncating in silence would let a partial import look complete.
func TestSliceLongScreenshotReportsTruncation(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 4000)}
	slices, truncated, err := SliceLongScreenshot(img)
	if err != nil {
		t.Fatal(err)
	}
	if !truncated {
		t.Fatal("expected truncation to be reported")
	}
	if len(slices) != maxImageSlices {
		t.Fatalf("expected %d slices, got %d", maxImageSlices, len(slices))
	}
}

// The whole point of overlapping is that a row straddling a cut stays whole in
// one of the two neighbours. That only holds while the overlap is taller than a
// row: shrink sliceOverlapRatio past that and rows start falling into the gap,
// readable in neither slice and silently missing from the import.
func TestSliceOverlapExceedsATypicalRowHeight(t *testing.T) {
	// A phone screenshot of the Alipay holdings list: ~1170px wide, and each
	// fund occupies roughly 150px (name, amount, and two lines of small print).
	const phoneWidth = 1170
	const typicalRowHeight = 150

	sliceHeight := int(float64(phoneWidth) * sliceHeightRatio)
	overlap := int(float64(sliceHeight) * sliceOverlapRatio)
	if overlap <= typicalRowHeight {
		t.Fatalf("overlap %dpx must exceed a %dpx row, otherwise rows on a cut are lost", overlap, typicalRowHeight)
	}
}

func TestSliceLongScreenshotRejectsUndecodableBytes(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: []byte("not an image")}
	if _, _, err := SliceLongScreenshot(img); err == nil {
		t.Fatal("expected an error for undecodable bytes")
	}
}
