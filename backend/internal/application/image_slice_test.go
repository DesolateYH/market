package application

import (
	"bytes"
	"image"
	"image/color"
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
	slices, truncated, err := SliceLongScreenshot(img, maxImageSlices)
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
	slices, _, err := SliceLongScreenshot(img, maxImageSlices)
	if err != nil {
		t.Fatal(err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
}

func TestSliceLongScreenshotCutsTallImageWithOverlap(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)}
	slices, truncated, err := SliceLongScreenshot(img, maxImageSlices)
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
	// Height derived from the cap, not written down. A fixture with a literal
	// height stops testing truncation the moment the cap is raised — it did,
	// silently, when 24 became 40.
	const width = 100
	sliceHeight := int(float64(width) * sliceHeightRatio)
	step := sliceHeight - int(float64(sliceHeight)*sliceOverlapRatio)
	height := sliceHeight + (maxImageSlices+2)*step

	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, width, height)}
	slices, truncated, err := SliceLongScreenshot(img, maxImageSlices)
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

/*
The budget belongs to the import, not to the image.

A long screenshot arrives as several client-side chunks, and each one is handed
what the ones before it left. Without that the cap would multiply by however many
pieces the client happened to cut — a number the user never chose and cannot see.
*/
func TestSliceLongScreenshotSpendsOnlyTheBudgetItIsGiven(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 4000)}
	slices, truncated, err := SliceLongScreenshot(img, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(slices) != 3 {
		t.Fatalf("expected the budget to be respected, got %d slices", len(slices))
	}
	if !truncated {
		t.Fatal("a chunk cut short by the budget has to say so, or the tail is dropped in silence")
	}
}

// An exhausted budget means the chunks before this one already filled the import.
// Returning "nothing, and it was cut short" is what makes the caller stop.
func TestSliceLongScreenshotReportsAnExhaustedBudget(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 4000)}
	slices, truncated, err := SliceLongScreenshot(img, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(slices) != 0 || !truncated {
		t.Fatalf("expected no slices and truncation, got %d slices truncated=%v", len(slices), truncated)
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
	if _, _, err := SliceLongScreenshot(img, maxImageSlices); err == nil {
		t.Fatal("expected an error for undecodable bytes")
	}
}

// listPNGBytes builds something shaped like a holdings list: bands of content
// separated by flat gaps, at proportions a phone screenshot actually has (the
// gap search window is 15% of a slice, and a row pitch is smaller than that).
func listPNGBytes(t *testing.T, width, height, contentHeight, gapHeight int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	pitch := contentHeight + gapHeight
	for y := 0; y < height; y++ {
		inGap := (y % pitch) < gapHeight
		for x := 0; x < width; x++ {
			if inGap {
				img.Set(x, y, color.RGBA{250, 250, 250, 255})
				continue
			}
			// Text-like: alternating dark and light across the row, so the row
			// cannot pass for one flat shade.
			shade := uint8(250)
			if (x/3)%2 == 0 {
				shade = 20
			}
			img.Set(x, y, color.RGBA{shade, shade, shade, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// rowIsFlat reports whether a decoded slice's row is a single shade — which is
// what a gap between two holdings looks like.
func rowIsFlat(t *testing.T, data []byte, y int) bool {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	bounds := img.Bounds()
	first, _, _, _ := img.At(bounds.Min.X, bounds.Min.Y+y).RGBA()
	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		r, _, _, _ := img.At(x, bounds.Min.Y+y).RGBA()
		if r != first {
			return false
		}
	}
	return true
}

// The reason to prefer a gap: a cut through a row leaves it half-visible in both
// neighbours, and the prompt tells the model to skip what it cannot see whole, so
// only the overlap could rescue it. Cut in the gap and there is nothing to
// rescue.
func TestSliceLongScreenshotCutsBetweenRowsNotThroughThem(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: listPNGBytes(t, 200, 2000, 20, 8)}

	slices, truncated, err := SliceLongScreenshot(img, maxImageSlices)
	if err != nil {
		t.Fatal(err)
	}
	if truncated {
		t.Fatal("expected no truncation")
	}
	if len(slices) < 3 {
		t.Fatalf("expected several slices, got %d", len(slices))
	}
	// The last slice is anchored to the bottom of the image, so its end is the
	// image's end rather than a chosen cut.
	for i, slice := range slices[:len(slices)-1] {
		_, height := decodeSize(t, slice.Bytes)
		if !rowIsFlat(t, slice.Bytes, height-1) {
			t.Fatalf("slice %d ends inside a row (last row is not a flat gap)", i+1)
		}
	}
}

// Cutting in the gaps means the overlap no longer has to be tall enough to
// rescue a split row, and a narrower overlap is fewer slices for the same image.
func TestSliceLongScreenshotNeedsFewerSlicesWhenItCanCutInGaps(t *testing.T) {
	const width, height = 200, 2000
	sliceHeight := int(float64(width) * sliceHeightRatio)
	fixedStep := sliceHeight - int(float64(sliceHeight)*sliceOverlapRatio)
	fixedCount := 1 + (height-sliceHeight+fixedStep-1)/fixedStep

	slices, _, err := SliceLongScreenshot(ImportImage{
		ContentType: "image/png", Bytes: listPNGBytes(t, width, height, 20, 8),
	}, maxImageSlices)
	if err != nil {
		t.Fatal(err)
	}

	if len(slices) >= fixedCount {
		t.Fatalf("expected fewer than the %d slices a fixed step needs, got %d", fixedCount, len(slices))
	}
}

// Quiet everywhere is not a gap: a blank stretch says nothing about where a row
// ends, and shortening every slice on that evidence would cost slices for
// nothing. Quiet nowhere is not a gap either. Both keep the fixed cut and the
// wider overlap that exists for exactly this case.
func TestGapCutFallsBackWithoutEvidence(t *testing.T) {
	t.Run("all quiet", func(t *testing.T) {
		quiet := make([]bool, 300)
		for i := range quiet {
			quiet[i] = true
		}
		if cut, wide := gapCut(quiet, 0, 240, 36, 5); wide || cut != 240 {
			t.Fatalf("expected the fixed cut, got %d wide=%v", cut, wide)
		}
	})
	t.Run("none quiet", func(t *testing.T) {
		if cut, wide := gapCut(make([]bool, 300), 0, 240, 36, 5); wide || cut != 240 {
			t.Fatalf("expected the fixed cut, got %d wide=%v", cut, wide)
		}
	})
	t.Run("a gap outside the window is ignored", func(t *testing.T) {
		quiet := make([]bool, 300)
		quiet[100] = true
		if cut, wide := gapCut(quiet, 0, 240, 36, 5); wide || cut != 240 {
			t.Fatalf("expected the fixed cut, got %d wide=%v", cut, wide)
		}
	})
}

func TestQuietRowsSeparatesGapsFromContent(t *testing.T) {
	decoded, _, err := image.Decode(bytes.NewReader(listPNGBytes(t, 200, 400, 20, 8)))
	if err != nil {
		t.Fatal(err)
	}
	quiet := quietRows(decoded)

	for y := 0; y < 8; y++ {
		if !quiet[y] {
			t.Fatalf("row %d is a flat gap and must read as quiet", y)
		}
	}
	for y := 8; y < 28; y++ {
		if quiet[y] {
			t.Fatalf("row %d carries content and must not read as quiet", y)
		}
	}
}

// The cap used to stop at 14538px of a 20000px screenshot and report the rest as
// truncated — an import quietly missing a quarter of its holdings, with only a
// warning to say so.
func TestSliceLongScreenshotCoversAFullPhoneScreenshot(t *testing.T) {
	slices, truncated, err := SliceLongScreenshot(ImportImage{
		ContentType: "image/png", Bytes: testPNGBytes(t, 1170, 20000),
	}, maxImageSlices)
	if err != nil {
		t.Fatal(err)
	}
	if truncated {
		t.Fatalf("a 1170x20000 screenshot must fit in %d slices, got %d and truncation", maxImageSlices, len(slices))
	}
}

// The space between two lines of one holding (name above, amount below) is
// whitespace too, and cutting there splits a row that then looks whole in
// neither slice. The wider band is the one between two holdings, so the widest
// band in the window wins — and the cut goes in its middle, the furthest point
// from content on either side.
func TestGapCutPrefersTheWidestBandNotTheNearest(t *testing.T) {
	quiet := make([]bool, 300)
	// A wide band (between two holdings) at 206..217, and a narrow one (between
	// the two lines of the next holding) at 232..234, closer to the ideal cut.
	for y := 206; y <= 217; y++ {
		quiet[y] = true
	}
	for y := 232; y <= 234; y++ {
		quiet[y] = true
	}

	cut, wide := gapCut(quiet, 0, 240, 36, 5)

	if cut != 212 {
		t.Fatalf("expected the middle of the wide band (212), got %d", cut)
	}
	if !wide {
		t.Fatal("a 12-row band must count as the space between two holdings")
	}
}

// A narrow band is still a better place to cut than an arbitrary offset, but it
// does not earn the narrow overlap: if it turns out to be the gap inside a row,
// the wide overlap is what keeps that row readable in the next slice.
func TestGapCutKeepsTheWideOverlapForANarrowBand(t *testing.T) {
	quiet := make([]bool, 300)
	quiet[230], quiet[231] = true, true

	cut, wide := gapCut(quiet, 0, 240, 36, 5)

	if cut < 230 || cut > 231 {
		t.Fatalf("expected the cut inside the narrow band (230..231), got %d", cut)
	}
	if wide {
		t.Fatal("a 2-row band must not be trusted as a holding boundary")
	}
}

// A gap straddling the window edge is as wide as it is; measuring only the part
// inside the window would call it narrow and cost it the narrow overlap.
func TestGapCutMeasuresBandsBeyondTheWindow(t *testing.T) {
	quiet := make([]bool, 300)
	for y := 236; y <= 260; y++ { // starts inside the window, runs well past it
		quiet[y] = true
	}

	cut, wide := gapCut(quiet, 0, 240, 36, 5)

	if !wide {
		t.Fatal("a 25-row band must be trusted even though most of it is past the cut")
	}
	if cut != 240 {
		t.Fatalf("the cut must not run past the ideal bottom, got %d", cut)
	}
}

// twoLineListPNG is the layout that makes the widest-band rule necessary: each
// 150px holding is a name line, 14px of whitespace, an amount line — and 40px of
// background between one holding and the next. Cutting the narrow band splits a
// holding into a name with no amount and an amount with no name; cutting the
// wide one splits nothing.
func twoLineListPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	bg := color.RGBA{250, 250, 250, 255}
	dark := color.RGBA{30, 30, 30, 255}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, bg)
		}
		band := y % 150
		if !(band >= 26 && band < 74) && !(band >= 88 && band < 136) {
			continue
		}
		for x := 40; x < width-40; x++ {
			if (x/4)%2 == 0 {
				img.Set(x, y, dark)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The layout above in the form gapCut sees it: which rows are flat. Between two
// holdings is 40px (the 14px tail of one row plus the 26px head of the next);
// inside one holding, between its name and its amount, is 14px.
func twoLineQuietRows(height int) []bool {
	quiet := make([]bool, height)
	for y := 0; y < height; y++ {
		band := y % 150
		quiet[y] = !(band >= 26 && band < 74) && !(band >= 88 && band < 136)
	}
	return quiet
}

func betweenHoldings(y int) bool { band := y % 150; return band >= 136 || band < 26 }
func insideAHolding(y int) bool  { band := y % 150; return band >= 74 && band < 88 }

// The property that matters, checked at every offset a cut could fall on: the cut
// lands in the space between two holdings, never in the space between a holding's
// own two lines. Cutting the latter yields a name with no amount in one slice and
// an amount with no name in the next — two rows the import cannot use, from one
// row it could have read.
func TestGapCutAlwaysLandsBetweenHoldingsNotInsideOne(t *testing.T) {
	const width = 1170
	sliceHeight := int(float64(width) * sliceHeightRatio)
	search := int(float64(sliceHeight) * gapSearchRatio)
	minRun := int(float64(sliceHeight) * minGapRunRatio)
	quiet := twoLineQuietRows(sliceHeight + 4*150)

	// Every starting offset within a row's pitch, so no alignment gets a pass.
	for offset := 0; offset < 150; offset++ {
		bottom := sliceHeight + offset
		cut, wide := gapCut(quiet, 0, bottom, search, minRun)
		if insideAHolding(cut) {
			t.Fatalf("offset %d: cut %d splits a holding between its name and its amount", offset, cut)
		}
		if !betweenHoldings(cut) {
			t.Fatalf("offset %d: cut %d is not in the space between two holdings", offset, cut)
		}
		if !wide {
			t.Fatalf("offset %d: a 40px band between holdings must earn the narrow overlap", offset)
		}
	}
}

// A band can be much taller than the search window — the space above the list, a
// banner, the end of the page. Its middle then sits outside the window, and
// cutting there would move the slice further than the window was allowed to.
func TestGapCutClampsAHugeBandToTheWindow(t *testing.T) {
	t.Run("band reaching up from before the window", func(t *testing.T) {
		quiet := make([]bool, 400)
		for y := 40; y <= 230; y++ { // middle is 135, far above the window
			quiet[y] = true
		}

		cut, wide := gapCut(quiet, 0, 240, 36, 5)

		if cut != 204 { // bottom - search
			t.Fatalf("expected the cut clamped to the window start (204), got %d", cut)
		}
		if !wide {
			t.Fatal("a band that tall is certainly not the gap inside a row")
		}
		if !quiet[cut] {
			t.Fatal("the clamped cut must still land in clear space")
		}
	})
	t.Run("band running down past the ideal cut", func(t *testing.T) {
		quiet := make([]bool, 400)
		for y := 220; y <= 390; y++ { // middle is 305, well past the cut
			quiet[y] = true
		}

		cut, wide := gapCut(quiet, 0, 240, 36, 5)

		if cut != 240 {
			t.Fatalf("expected the cut clamped to the ideal bottom (240), got %d", cut)
		}
		if !wide {
			t.Fatal("expected the full band width to be trusted")
		}
	})
}
