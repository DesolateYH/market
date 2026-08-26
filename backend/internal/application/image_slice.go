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
	// Overlap for a cut that had to land at a fixed offset because no gap
	// between rows could be found near it. It has to stay taller than a row, so
	// a row the cut went through survives whole in one of the two neighbours.
	sliceOverlapRatio = 0.15
	// Overlap for a cut that landed in a confirmed gap between rows. The cut
	// went through nothing, so this is insurance against a misread gap rather
	// than the mechanism keeping rows whole — and a narrower overlap means fewer
	// slices and fewer rows read twice.
	gapOverlapRatio = 0.05
	// How far back from a fixed cut to look for that gap. Further would buy a
	// cleaner cut by making every slice shorter, which costs slices.
	gapSearchRatio = 0.15
	// How tall a flat band has to be before the narrow overlap is trusted.
	//
	// Not every band of background is the boundary between two holdings: a row
	// carries the fund name on one line and the amount below it, with whitespace
	// in between, and cutting there splits a row that looks whole in neither
	// slice — a name with no amount on one side, an amount with no name on the
	// other. The space between two holdings is wider (padding plus a divider)
	// than the space between two lines of one holding, so width is what tells
	// them apart. A real gap judged too narrow only loses the narrower overlap;
	// the cut still lands in whitespace, and the wide overlap still covers it.
	minGapRunRatio = 0.02
	// 40, not 24: the cap is a budget for the whole import now, not for one
	// image, and a long screenshot arrives as several client-side chunks whose
	// overlaps cost slices of their own. 24 was already where a 12-screen capture
	// landed, so chunking it would have pushed the tail over — and over means the
	// holdings past it are dropped with one line of warning. Six at a time makes
	// 40 seven waves; the per-provider budgets are sized for that.
	maxImageSlices = 40
)

// SliceLongScreenshot cuts a tall scrolling screenshot into overlapping
// slices, spending at most `budget` of them. Normal-shaped images pass through
// untouched. The bool reports whether the image needed more slices than the
// budget allowed — the budget belongs to the whole import, so a caller feeding
// several chunks passes what is left after the ones before it.
//
// Cuts prefer the gaps between list rows over a fixed offset: a cut through a
// row leaves it half-visible in both neighbours, and the model is asked to skip
// what it cannot see whole, so the overlap is what has to rescue it. Landing in
// the gap instead means there is nothing to rescue.
func SliceLongScreenshot(img ImportImage, budget int) ([]ImportImage, bool, error) {
	if budget <= 0 {
		return nil, true, nil
	}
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
	if sliceHeight <= 0 {
		sliceHeight = height
	}
	gapSearch := int(float64(sliceHeight) * gapSearchRatio)
	fixedOverlap := int(float64(sliceHeight) * sliceOverlapRatio)
	gapOverlap := int(float64(sliceHeight) * gapOverlapRatio)
	minGapRun := int(float64(sliceHeight) * minGapRunRatio)
	quiet := quietRows(decoded)

	slices := make([]ImportImage, 0, maxImageSlices)
	truncated := false
	for top := 0; top < height; {
		bottom := top + sliceHeight
		overlap := fixedOverlap
		if bottom >= height {
			// Anchor the last slice to the bottom so it keeps a full height
			// instead of ending up as a sliver.
			bottom = height
			if height-sliceHeight > 0 {
				top = height - sliceHeight
			} else {
				top = 0
			}
		} else if cut, wideGap := gapCut(quiet, top, bottom, gapSearch, minGapRun); cut != bottom {
			// Cutting in whitespace is worth doing even when the band is too
			// narrow to be sure it separates two holdings; only the overlap
			// depends on being sure.
			bottom = cut
			if wideGap {
				overlap = gapOverlap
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
		if len(slices) >= budget {
			truncated = true
			break
		}
		next := bottom - overlap
		if next <= top {
			// Cannot happen while the overlaps stay below sliceHeight - gapSearch,
			// but a loop that stops making progress would hang the import rather
			// than fail it, so refuse to go backwards.
			next = top + 1
		}
		top = next
	}
	return slices, truncated, nil
}

// gapCut picks where to end a slice that would otherwise end at bottom: the
// middle of the widest flat band within search px above it. The bool reports
// whether that band was wide enough to be the space between two holdings rather
// than the space between two lines of one — see minGapRunRatio.
//
// The middle, not the last row: it is the furthest point from content on either
// side, so both neighbours end and start in clear space.
//
// "Quiet everywhere" is not a gap: a blank stretch of background, or an image
// with no content at all, says nothing about where a row ends, and treating it
// as a gap would shorten every slice on the strength of no evidence. Neither is
// "quiet nowhere" — dense text with no visible separation. Both keep the fixed
// cut and the wider overlap that exists for exactly this case.
func gapCut(quiet []bool, top, bottom, search, minRun int) (int, bool) {
	if search <= 0 || bottom <= top || len(quiet) == 0 {
		return bottom, false
	}
	earliest := bottom - search
	if earliest <= top {
		earliest = top + 1
	}
	latest := min(bottom, len(quiet)-1)
	if earliest > latest {
		return bottom, false
	}

	allQuiet := true
	for y := earliest; y <= latest; y++ {
		if !quiet[y] {
			allQuiet = false
			break
		}
	}
	if allQuiet {
		return bottom, false
	}

	// Runs are measured beyond the window on purpose: a gap that straddles the
	// window edge is as wide as it is, and judging it by the part that happens to
	// fall inside would call a wide gap narrow.
	bestStart, bestLen := -1, 0
	for y := earliest; y <= latest; y++ {
		if !quiet[y] {
			continue
		}
		start, end := y, y
		for start > 0 && quiet[start-1] {
			start--
		}
		for end+1 < len(quiet) && quiet[end+1] {
			end++
		}
		if length := end - start + 1; length >= bestLen {
			// >= so a later run of equal width wins: a longer slice for the same
			// quality of cut.
			bestStart, bestLen = start, length
		}
		y = end
	}
	if bestStart < 0 {
		return bottom, false
	}

	cut := bestStart + bestLen/2
	// Clamp into the window. A band can be much taller than the window — the
	// space above the list, a banner, the end of the page — and its middle can
	// sit either side of it; cutting there would make the slice shorter or longer
	// than the search window was allowed to move it. Both ends of the window are
	// inside the band whenever the middle is outside it, so the clamp still cuts
	// in clear space.
	if cut > bottom {
		cut = bottom
	}
	if cut < earliest {
		cut = earliest
	}
	if cut <= top {
		return bottom, false
	}
	return cut, bestLen >= minRun
}

// Sampling and tolerances for quietRows. A gap between two holdings is a band of
// one flat shade across the whole width; so is the divider line drawn in it, and
// both are good places to cut.
const (
	// Enough columns to catch a single-column number without walking 1080 pixels
	// per row on a 12000px image.
	quietRowSamples = 256
	// Two shades apart on an 8-bit channel is compression noise, not content.
	quietShadeTolerance = 6
	// Above this fraction of off-shade samples, the row has something in it.
	quietInkFraction = 0.01
)

// quietRows marks every row that is a single flat shade across the width.
func quietRows(img image.Image) []bool {
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	quiet := make([]bool, height)
	if width <= 0 {
		return quiet
	}
	step := width / quietRowSamples
	if step < 1 {
		step = 1
	}
	samples := 0
	for x := 0; x < width; x += step {
		samples++
	}
	budget := int(float64(samples) * quietInkFraction)

	var histogram [256]int
	shades := make([]uint8, 0, samples)
	for y := 0; y < height; y++ {
		shades = shades[:0]
		for x := 0; x < width; x += step {
			r, g, b, _ := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			// Rec. 601 luma on 8-bit channels; alpha is ignored on purpose, so a
			// transparent PNG reads as one flat shade rather than as content.
			shade := uint8((299*(r>>8) + 587*(g>>8) + 114*(b>>8)) / 1000)
			shades = append(shades, shade)
			histogram[shade]++
		}
		mode, modeCount := uint8(0), -1
		for shade, count := range histogram {
			if count > modeCount {
				mode, modeCount = uint8(shade), count
			}
		}
		ink := 0
		for _, shade := range shades {
			if absDiff(shade, mode) > quietShadeTolerance {
				ink++
			}
		}
		quiet[y] = ink <= budget
		for _, shade := range shades {
			histogram[shade] = 0
		}
	}
	return quiet
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a) - int(b)
	}
	return int(b) - int(a)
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
