package application

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // register the JPEG decoder
	"image/png"

	"market-backend/internal/domain"
)

const (
	// A screenshot taller than this multiple of its width is a scrolling
	// capture, not a single screen.
	longImageAspectRatio = 2.0
	// Each slice is kept close to a normal screen shape: a whole scrolling
	// screenshot gets scaled past legibility by both OCR services and vision
	// models, which is the main source of misreads.
	sliceHeightRatio = 1.2
	// Slices overlap because a cut landing mid-row would leave that row half
	// visible in both neighbours, so neither could read it.
	sliceOverlapRatio = 0.15
	maxImageSlices    = 12
)

// SliceLongScreenshot cuts a tall scrolling screenshot into overlapping
// slices. Normal-shaped images pass through untouched. The bool reports
// whether the image was longer than maxImageSlices could cover.
func SliceLongScreenshot(img ImportImage) ([]ImportImage, bool, error) {
	decoded, _, err := image.Decode(bytes.NewReader(img.Bytes))
	if err != nil {
		return nil, false, fmt.Errorf("%w：图片无法解析", domain.ErrInvalidHolding)
	}
	bounds := decoded.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, false, fmt.Errorf("%w：图片尺寸无效", domain.ErrInvalidHolding)
	}
	if float64(height) <= longImageAspectRatio*float64(width) {
		return []ImportImage{img}, false, nil
	}

	sliceHeight := int(float64(width) * sliceHeightRatio)
	step := sliceHeight - int(float64(sliceHeight)*sliceOverlapRatio)
	if step <= 0 {
		step = sliceHeight
	}

	slices := make([]ImportImage, 0, maxImageSlices)
	truncated := false
	for top := 0; top < height; top += step {
		bottom := top + sliceHeight
		if bottom > height {
			// Anchor the last slice to the bottom so it keeps a full height
			// instead of ending up as a sliver.
			bottom = height
			if height-sliceHeight > 0 {
				top = height - sliceHeight
			} else {
				top = 0
			}
		}
		encoded, err := encodeSlice(decoded, image.Rect(bounds.Min.X, bounds.Min.Y+top, bounds.Max.X, bounds.Min.Y+bottom))
		if err != nil {
			return nil, false, err
		}
		slices = append(slices, ImportImage{
			Filename:    fmt.Sprintf("slice-%d.png", len(slices)+1),
			ContentType: "image/png",
			Bytes:       encoded,
		})
		if bottom >= height {
			break
		}
		if len(slices) >= maxImageSlices {
			truncated = true
			break
		}
	}
	return slices, truncated, nil
}

func encodeSlice(src image.Image, rect image.Rectangle) ([]byte, error) {
	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(dst, dst.Bounds(), src, rect.Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, fmt.Errorf("encode image slice: %w", err)
	}
	return buf.Bytes(), nil
}
