package application

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type fakeOCRConfigSource struct {
	ocr domain.OCRConfig
	ai  domain.AIConfig
}

func (f fakeOCRConfigSource) GetOCRConfig(context.Context) (domain.OCRConfig, error) {
	return f.ocr, nil
}

func (f fakeOCRConfigSource) GetAIConfig(context.Context, string) (domain.AIConfig, error) {
	return f.ai, nil
}

type fakeOCRRecognizer struct {
	lines []string
	err   error
}

func (f fakeOCRRecognizer) Recognize(_ context.Context, args RecognizeImageArgs) ([]string, error) {
	if args.Image.ContentType == "" {
		return nil, errors.New("missing content type")
	}
	return f.lines, f.err
}

type fakeImportStructurer struct {
	drafts []domain.ImportedHoldingDraft
	err    error
}

func (f fakeImportStructurer) Structure(context.Context, string, domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	return f.drafts, f.err
}

// blockingImportStructurer stands in for an AI provider that accepted the call
// and never answered — a proxy with no route out, which is what happened on
// 2026-08-05.
type blockingImportStructurer struct{}

func (blockingImportStructurer) Structure(ctx context.Context, _ string, _ domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// captureLogs points the standard logger at a buffer for one test. The import
// path logs through the package-level logger, like the rest of the application
// layer.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	flags := log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
		log.SetFlags(flags)
	})
	return &buf
}

type fakeFundMatcher struct {
	candidates []domain.FundMatchCandidate
	err        error
}

func (f fakeFundMatcher) Match(context.Context, string) ([]domain.FundMatchCandidate, error) {
	return f.candidates, f.err
}

func TestPortfolioImportServiceBuildsPreview(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{
			ocr: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey", Region: "ap-guangzhou"},
			ai:  domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentCodex}},
		},
		OCR: fakeOCRRecognizer{lines: []string{"鹏华新能源汽车主题混合C", "金额", "1,503.04"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{
			{Name: "鹏华新能源汽车主题混合C", Amount: 1503.04, YesterdayGain: -26.25, HoldingGain: -169.32},
			{Name: "", Amount: 10},
		}},
		Matcher: fakeFundMatcher{candidates: []domain.FundMatchCandidate{
			{Code: "016067", Name: "鹏华新能源汽车主题混合C", Source: "EastMoney", Confidence: 0.93},
		}},
	})

	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{Filename: "holdings.png", ContentType: "image/png", Bytes: []byte("png")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.ID == "" {
		t.Fatal("expected preview id")
	}
	if preview.OCRProvider != "tencent_cloud" {
		t.Fatalf("unexpected provider %q", preview.OCRProvider)
	}
	if len(preview.Items) != 1 {
		t.Fatalf("expected one valid item, got %+v", preview.Items)
	}
	item := preview.Items[0]
	if item.RecommendedCode != "016067" || item.MatchConfidence != 0.93 {
		t.Fatalf("unexpected match: %+v", item)
	}
	if item.YesterdayGain != -26.25 || item.HoldingGain != -169.32 {
		t.Fatalf("expected gains preserved for preview, got %+v", item)
	}
	// The second draft has an amount but no name — a common OCR miss on the
	// name column. It was dropped in silence, so a 5-row screenshot could
	// preview as 4 rows and be imported as a complete portfolio.
	if !strings.Contains(strings.Join(preview.Warnings, "|"), "未识别到名称") {
		t.Fatalf("dropping a nameless row must be reported: %+v", preview.Warnings)
	}
}

func TestPortfolioImportServiceReturnsWarningWhenNoHoldings(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ocr: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey"}},
		OCR:        fakeOCRRecognizer{lines: []string{"客服", "市场"}},
		Structurer: fakeImportStructurer{drafts: nil},
		Matcher:    fakeFundMatcher{},
	})

	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{Filename: "holdings.jpg", ContentType: "image/jpeg", Bytes: []byte("jpg")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Items) != 0 {
		t.Fatalf("expected no items, got %+v", preview.Items)
	}
	if len(preview.Warnings) == 0 || !strings.Contains(preview.Warnings[0], "未识别") {
		t.Fatalf("expected no-holdings warning, got %+v", preview.Warnings)
	}
}

func TestPortfolioImportServiceRejectsNonFiniteAmount(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{ocr: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey"}},
		OCR:    fakeOCRRecognizer{lines: []string{"某基金"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{
			{Name: "NaN 基金", Amount: math.NaN()},
			{Name: "Inf 基金", Amount: math.Inf(1)},
		}},
		Matcher: fakeFundMatcher{},
	})

	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{Filename: "holdings.png", ContentType: "image/png", Bytes: []byte("png")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Items) != 0 {
		t.Fatalf("expected non-finite amounts to be rejected, got items %+v", preview.Items)
	}
	if len(preview.Warnings) < 2 {
		t.Fatalf("expected an invalid-amount warning per draft, got %+v", preview.Warnings)
	}
}

func TestPortfolioImportServiceValidatesImage(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{})
	_, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{Filename: "x.gif", ContentType: "image/gif", Bytes: []byte("gif")}},
	})
	if err == nil || !errors.Is(err, domain.ErrInvalidHolding) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestPortfolioImportServiceKeepsGoingWhenMatcherFails(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ocr: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey"}},
		OCR:        fakeOCRRecognizer{lines: []string{"中欧医疗创新股票C", "974.05"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{{Name: "中欧医疗创新股票C", Amount: 974.05}}},
		Matcher:    fakeFundMatcher{err: errors.New("search unavailable")},
	})

	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{Filename: "holdings.png", ContentType: "image/png", Bytes: []byte("png")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Items) != 1 || preview.Items[0].RecommendedCode != "" {
		t.Fatalf("expected item without recommendation, got %+v", preview.Items)
	}
	if len(preview.Items[0].Warnings) == 0 {
		t.Fatalf("expected item warning, got %+v", preview.Items[0])
	}
}

func validImportOCRConfig() domain.OCRConfig {
	return domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey", Region: "ap-guangzhou"}
}

// fakeVisionStructurer keys its answers by SLICE, not by call order. Slices are
// recognized concurrently, so "the second call" is not a stable identity — a
// fixture indexed by call order would silently attach the failure to whichever
// goroutine happened to arrive second.
type fakeVisionStructurer struct {
	mu sync.Mutex
	// bySlice / errBySlice are keyed by slice number (1-based), matching the
	// "slice-N.png" filenames SliceLongScreenshot stamps.
	bySlice    map[int][]domain.ImportedHoldingDraft
	errBySlice map[int]error
	// blockSlice makes that slice hang until its context is cancelled, standing
	// in for an upstream call that never answers.
	blockSlice map[int]bool
	delay      time.Duration

	calls         int
	inFlight      int
	maxConcurrent int
}

func (f *fakeVisionStructurer) enter(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.inFlight++
	if f.inFlight > f.maxConcurrent {
		f.maxConcurrent = f.inFlight
	}
}

func (f *fakeVisionStructurer) leave() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inFlight--
}

func (f *fakeVisionStructurer) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeVisionStructurer) peakConcurrency() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.maxConcurrent
}

// sliceNumber reads the 1-based slice index off the filename. A pass-through
// (normal-shaped) image keeps the caller's filename, which is slice 1.
func sliceNumber(img ImportImage) int {
	var n int
	if _, err := fmt.Sscanf(img.Filename, "slice-%d.png", &n); err == nil && n > 0 {
		return n
	}
	return 1
}

func (f *fakeVisionStructurer) StructureImage(ctx context.Context, img ImportImage, _ domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	n := sliceNumber(img)
	f.enter(n)
	defer f.leave()

	if f.blockSlice[n] {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err, ok := f.errBySlice[n]; ok && err != nil {
		return nil, err
	}
	if drafts, ok := f.bySlice[n]; ok {
		return drafts, nil
	}
	return []domain.ImportedHoldingDraft{}, nil
}

func TestImportScreenshotUsesVisionForOpenAICompatibleProvider(t *testing.T) {
	vision := &fakeVisionStructurer{bySlice: map[int][]domain.ImportedHoldingDraft{
		1: {{Name: "华夏成长混合", Amount: 500}},
	}}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Engine != domain.ImportEngineVision {
		t.Fatalf("expected vision engine, got %q", preview.Engine)
	}
	if len(preview.Items) != 1 || preview.Items[0].Name != "华夏成长混合" {
		t.Fatalf("unexpected items: %+v", preview.Items)
	}
	if vision.callCount() != 1 {
		t.Fatalf("expected 1 vision call for a normal-shaped image, got %d", vision.callCount())
	}
}

func TestImportScreenshotCallsVisionOncePerSlice(t *testing.T) {
	vision := &fakeVisionStructurer{}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	if _, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)}},
	}); err != nil {
		t.Fatal(err)
	}
	if vision.callCount() != 5 {
		t.Fatalf("expected 5 vision calls for a 100x500 image, got %d", vision.callCount())
	}
}

// One unreadable slice must not sink the rest of the import.
func TestImportScreenshotSurvivesSingleSliceFailure(t *testing.T) {
	vision := &fakeVisionStructurer{
		bySlice:    map[int][]domain.ImportedHoldingDraft{1: {{Name: "华夏成长混合", Amount: 500}}},
		errBySlice: map[int]error{2: errors.New("rate limited")},
	}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Items) != 1 {
		t.Fatalf("expected the readable slice to survive, got %+v", preview.Items)
	}
	joined := strings.Join(preview.Warnings, " ")
	if !strings.Contains(joined, "第 2 段") {
		t.Fatalf("expected a warning naming the failed slice, got %v", preview.Warnings)
	}
}

/*
Every provider gets the vision path; whether it can read a picture is the
provider's own answer.

This test used to assert the opposite, on the belief that "ACP is a stdio
protocol, it cannot carry an image". That was never true of the protocol — ACP
has an image content block — and it stopped being true of the agent: claude-code-acp
declares promptCapabilities.image and forwards the block to the model. The
belief cost the deployment every screenshot import it ever ran: the gate sent
all of them to OCR, which flattens the table into bare text lines and leaves the
model guessing which amount belongs to which fund.
*/
func TestImportScreenshotUsesVisionForACPProvider(t *testing.T) {
	vision := &fakeVisionStructurer{bySlice: map[int][]domain.ImportedHoldingDraft{
		1: {{Name: "华夏成长混合", Amount: 500}},
	}}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderACP}, ocr: validImportOCRConfig()},
		Vision:     vision,
		OCR:        fakeOCRRecognizer{lines: []string{"华夏成长混合 500"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{{Name: "华夏成长混合", Amount: 500}}},
		Matcher:    fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if vision.callCount() != 1 {
		t.Fatalf("expected the ACP provider to be shown the image, got %d vision calls", vision.callCount())
	}
	if preview.Engine != domain.ImportEngineVision {
		t.Fatalf("expected vision engine, got %q", preview.Engine)
	}
}

/*
The OCR fallback is opt-in, and it is off by default.

Falling back silently is how a low-accuracy reading gets presented as a
successful import: the rows are there, the totals look plausible, and nothing on
the screen says the amounts came from flattened text rather than from the model
reading the table. A holdings list that is confidently wrong is worse than an
import that failed — the failure is one tap from a retry, and the screenshot is
still on the server.
*/
func TestImportScreenshotDoesNotFallBackToOCRUnlessAsked(t *testing.T) {
	ocr := validImportOCRConfig()
	ocr.AllowFallback = false
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}, ocr: ocr},
		Vision:     &fakeVisionStructurer{errBySlice: map[int]error{1: errors.New("upstream said no")}},
		OCR:        fakeOCRRecognizer{lines: []string{"华夏成长混合 500"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{{Name: "华夏成长混合", Amount: 500}}},
		Matcher:    fakeFundMatcher{},
	})
	_, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}},
	})
	if err == nil {
		t.Fatal("expected the import to fail rather than quietly hand back an OCR reading")
	}
	if !strings.Contains(err.Error(), "upstream said no") {
		t.Fatalf("the error should carry why vision failed, got %v", err)
	}
}

// A model that cannot be shown a picture at all is the one case where OCR is not
// a downgrade but the only path — and it still has to be configured.
func TestImportScreenshotUsesOCRWhenTheModelCannotReadImages(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderACP}, ocr: validImportOCRConfig()},
		Vision:     &fakeVisionStructurer{errBySlice: map[int]error{1: domain.ErrAIImageUnsupported}},
		OCR:        fakeOCRRecognizer{lines: []string{"华夏成长混合 500"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{{Name: "华夏成长混合", Amount: 500}}},
		Matcher:    fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Engine != domain.ImportEngineOCR {
		t.Fatalf("expected OCR engine, got %q", preview.Engine)
	}
	if !slices.ContainsFunc(preview.Warnings, func(w string) bool { return strings.Contains(w, "不支持读取图片") }) {
		t.Fatalf("the reader has to be told why this was not read by the model, got %v", preview.Warnings)
	}
}

func TestImportScreenshotFallsBackToOCRWhenVisionFails(t *testing.T) {
	ocr := validImportOCRConfig()
	ocr.AllowFallback = true
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}, ocr: ocr},
		Vision:     &fakeVisionStructurer{errBySlice: map[int]error{1: errors.New("no vision support")}},
		OCR:        fakeOCRRecognizer{lines: []string{"华夏成长混合 500"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{{Name: "华夏成长混合", Amount: 500}}},
		Matcher:    fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Engine != domain.ImportEngineOCR {
		t.Fatalf("expected OCR engine after fallback, got %q", preview.Engine)
	}
	if len(preview.Items) != 1 {
		t.Fatalf("expected the OCR result, got %+v", preview.Items)
	}
	if !slices.ContainsFunc(preview.Warnings, func(w string) bool { return strings.Contains(w, "OCR") }) {
		t.Fatalf("an opted-in fallback still has to say the reading came from OCR, got %v", preview.Warnings)
	}
}

// Someone who opted into the fallback and then hit a second wall has to be told
// about both: "OCR failed" alone sends them to configure OCR when the thing that
// actually broke was the model, and "vision failed" alone hides that the safety
// net they turned on was never there.
func TestImportScreenshotReportsBothFailuresWhenNeitherPathWorks(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{
			ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible},
			// Fallback allowed, but no credentials behind it.
			ocr: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, AllowFallback: true},
		},
		Vision:  &fakeVisionStructurer{errBySlice: map[int]error{1: errors.New("no vision support")}},
		Matcher: fakeFundMatcher{},
	})
	_, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}},
	})
	if err == nil {
		t.Fatal("expected an error when neither vision nor OCR can run")
	}
	if !strings.Contains(err.Error(), "OCR") || !strings.Contains(err.Error(), "no vision support") {
		t.Fatalf("error should name both failures, got %v", err)
	}
}

func TestImportScreenshotFlagsTotalMismatch(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision: &fakeVisionStructurer{bySlice: map[int][]domain.ImportedHoldingDraft{1: {
			{Name: "华夏成长混合", Amount: 500},
			{Name: "中欧医疗创新股票C", Amount: 300},
		}}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images:      []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}},
		TotalAmount: 1200,
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.ItemsTotal != 800 {
		t.Fatalf("expected items total 800, got %v", preview.ItemsTotal)
	}
	if preview.DeclaredTotal != 1200 {
		t.Fatalf("expected declared total 1200, got %v", preview.DeclaredTotal)
	}
	if preview.TotalDiff != -400 {
		t.Fatalf("expected diff -400, got %v", preview.TotalDiff)
	}
	if !strings.Contains(strings.Join(preview.Warnings, " "), "合计") {
		t.Fatalf("expected a total mismatch warning, got %v", preview.Warnings)
	}
}

func TestImportScreenshotAcceptsTotalWithinTolerance(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision: &fakeVisionStructurer{bySlice: map[int][]domain.ImportedHoldingDraft{1: {
			{Name: "华夏成长混合", Amount: 800},
		}}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images:      []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}},
		TotalAmount: 800.5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(preview.Warnings, " "), "合计") {
		t.Fatalf("rounding-level gaps should not warn, got %v", preview.Warnings)
	}
}

func TestImportScreenshotSkipsTotalCheckWhenNotProvided(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision: &fakeVisionStructurer{bySlice: map[int][]domain.ImportedHoldingDraft{1: {
			{Name: "华夏成长混合", Amount: 800},
		}}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.DeclaredTotal != 0 || preview.TotalDiff != 0 {
		t.Fatalf("expected no total check, got declared=%v diff=%v", preview.DeclaredTotal, preview.TotalDiff)
	}
	if preview.ItemsTotal != 800 {
		t.Fatalf("items total should still be reported, got %v", preview.ItemsTotal)
	}
}

func TestImportTextBuildsPreviewWithoutAI(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportText(context.Background(), ImportPortfolioTextArgs{Text: "华夏成长混合 500"})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Engine != domain.ImportEngineText {
		t.Fatalf("expected text engine, got %q", preview.Engine)
	}
	if len(preview.Items) != 1 || preview.Items[0].Amount != 500 {
		t.Fatalf("unexpected items: %+v", preview.Items)
	}
}

// A six-digit fund code needs no fuzzy matching, and sending it through the
// name matcher would risk swapping it for a similarly named fund.
func TestImportTextUsesSixDigitCodeDirectly(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportText(context.Background(), ImportPortfolioTextArgs{Text: "016067 1503.04"})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Items) != 1 {
		t.Fatalf("unexpected items: %+v", preview.Items)
	}
	if preview.Items[0].RecommendedCode != "016067" || preview.Items[0].MatchConfidence != 1 {
		t.Fatalf("expected the code used as-is, got %+v", preview.Items[0])
	}
}

func TestImportTextSurfacesBadLines(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportText(context.Background(), ImportPortfolioTextArgs{Text: "华夏成长混合 500\n坏行"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(preview.Warnings, " "), "第 2 行") {
		t.Fatalf("expected the bad line reported, got %v", preview.Warnings)
	}
}

func TestImportTextRejectsEmptyInput(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{},
		Matcher: fakeFundMatcher{},
	})
	if _, err := svc.ImportText(context.Background(), ImportPortfolioTextArgs{Text: "   "}); err == nil {
		t.Fatal("expected an error for empty text")
	}
}

// --- long-screenshot latency ---

// The bug this pins: a real Alipay long screenshot (1080x12000) slices into 11
// pieces, each of which is a high-detail multimodal completion. Recognized one
// after another that is 11 upstream round trips inside one HTTP request, and the
// browser gives up at 120s — so the import always timed out on exactly the
// screenshots the slicing exists for.
func TestImportScreenshotRecognizesSlicesConcurrently(t *testing.T) {
	vision := &fakeVisionStructurer{delay: 40 * time.Millisecond}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	if _, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 1000)}},
	}); err != nil {
		t.Fatal(err)
	}
	if vision.callCount() < 8 {
		t.Fatalf("expected a tall image to slice into many pieces, got %d", vision.callCount())
	}
	// Observed concurrency rather than wall-clock: a stopwatch assertion on a
	// loaded machine is a flaky test, and peak in-flight count is the actual
	// mechanism being fixed.
	if peak := vision.peakConcurrency(); peak < 2 {
		t.Fatalf("slices are still recognized one at a time (peak in-flight %d)", peak)
	}
	if peak := vision.peakConcurrency(); peak > visionSliceConcurrency {
		t.Fatalf("peak in-flight %d exceeded the cap %d — an unbounded fan-out would hit the "+
			"provider's rate limit and fail every slice at once", peak, visionSliceConcurrency)
	}
}

// Concurrency must not reorder the result. Dedupe downstream keeps the first
// occurrence of a name, so if slices land out of order the surviving copy of a
// holding that appears in two overlapping slices changes from run to run.
func TestImportScreenshotKeepsSliceOrderDespiteConcurrency(t *testing.T) {
	vision := &fakeVisionStructurer{
		// Later slices answer fastest, so any order-by-completion shows up here.
		delay: 0,
		bySlice: map[int][]domain.ImportedHoldingDraft{
			1: {{Name: "第一段基金", Amount: 100}},
			2: {{Name: "第二段基金", Amount: 200}},
			3: {{Name: "第三段基金", Amount: 300}},
		},
	}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 300)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, item := range preview.Items {
		got = append(got, item.Name)
	}
	want := []string{"第一段基金", "第二段基金", "第三段基金"}
	if len(got) != len(want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("slices came back out of order: expected %v, got %v", want, got)
		}
	}
}

// One upstream call that never answers used to consume the entire request. Each
// slice gets its own deadline so a hung call costs one slice, not the import.
func TestImportScreenshotBoundsEachSliceSeparately(t *testing.T) {
	vision := &fakeVisionStructurer{
		blockSlice: map[int]bool{2: true},
		bySlice: map[int][]domain.ImportedHoldingDraft{
			1: {{Name: "读到的基金", Amount: 100}},
			3: {{Name: "另一只基金", Amount: 200}},
		},
	}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	svc.sliceTimeout = 80 * time.Millisecond

	start := time.Now()
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 300)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("a single hung slice held the whole import for %v", elapsed)
	}
	if len(preview.Items) != 2 {
		t.Fatalf("expected the two readable slices to survive, got %+v", preview.Items)
	}
	if !strings.Contains(strings.Join(preview.Warnings, " "), "第 2 段") {
		t.Fatalf("expected the hung slice named in the warnings, got %v", preview.Warnings)
	}
}

// When the budget runs out part-way, answer with what was read. This is the
// symptom the user reported: a spinner, then a timeout, and none of the slices
// that had already succeeded — because the work carried on past the point the
// browser stopped listening, and nothing was returned at all.
func TestImportScreenshotReturnsWhatItReadWhenTheBudgetRunsOut(t *testing.T) {
	vision := &fakeVisionStructurer{
		bySlice: map[int][]domain.ImportedHoldingDraft{
			1: {{Name: "第一段基金", Amount: 100}},
			2: {{Name: "第二段基金", Amount: 200}},
		},
		blockSlice: map[int]bool{3: true, 4: true, 5: true},
	}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	svc.sliceTimeout = 5 * time.Second
	svc.visionBudget = 150 * time.Millisecond

	start := time.Now()
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)}},
	})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("a partial read must not fail the import: %v", err)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("expected the budget to cut the work off, took %v", elapsed)
	}
	if len(preview.Items) != 2 {
		t.Fatalf("expected the two slices that were read, got %+v", preview.Items)
	}
	joined := strings.Join(preview.Warnings, " ")
	for _, want := range []string{"第 3 段", "第 4 段", "第 5 段"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %s named in the warnings, got %v", want, preview.Warnings)
		}
	}
	if preview.Engine != domain.ImportEngineVision {
		t.Fatalf("expected the vision engine, got %q", preview.Engine)
	}
}

// If nothing at all was read, an empty preview would say "this screenshot has no
// holdings", which is a different and wrong claim. It stays an error — but the
// error has to name the timeout, so the user knows to retry or shorten the
// screenshot rather than going to configure OCR credentials.
func TestImportScreenshotTimingOutEverywhereBlamesTheTimeout(t *testing.T) {
	vision := &fakeVisionStructurer{blockSlice: map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true}}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	svc.sliceTimeout = 60 * time.Millisecond
	svc.visionBudget = 150 * time.Millisecond

	_, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)}},
	})
	if err == nil {
		t.Fatal("expected an error when not one slice could be read")
	}
	if !strings.Contains(err.Error(), "识别超时") {
		t.Fatalf("expected the timeout named in the error, got %v", err)
	}
}

// The OCR path ends in a single AI call, and ACP — the provider that always
// comes through here, because it cannot carry an image — bounds that call at its
// own five minutes. On 2026-08-05 that is exactly what an unreachable provider
// cost: the upload was accepted, then nothing was said for 4m30s. The deadline
// that matters has to be ours.
func TestImportScreenshotBoundsTheOCRPathsAICall(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderACP}, ocr: validImportOCRConfig()},
		OCR:        fakeOCRRecognizer{lines: []string{"华夏成长混合 500"}},
		Structurer: blockingImportStructurer{},
		Matcher:    fakeFundMatcher{},
	})
	svc.structureTimeout = 80 * time.Millisecond

	start := time.Now()
	_, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images: []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}},
	})
	if err == nil {
		t.Fatal("expected an error when the AI leg never answers")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("a hung AI call held the import for %v", elapsed)
	}
	if !strings.Contains(err.Error(), "识别超时") {
		t.Fatalf("expected the timeout named in Chinese, got %v", err)
	}
	if strings.Contains(err.Error(), "context deadline") {
		t.Fatalf("Go's own wording must not reach the UI: %v", err)
	}
}

// A deadline at or above the provider's own changes nothing — ACP's five minutes
// would still be what the user sits through.
func TestOCRStructureTimeoutStaysUnderTheProviderDefault(t *testing.T) {
	if acpDefault := (domain.ACPConfig{}).Timeout(); ocrStructureTimeout >= acpDefault {
		t.Fatalf("ocrStructureTimeout %v must stay under ACP's own %v", ocrStructureTimeout, acpDefault)
	}
}

// Nothing waits on the request any more, so the budget is no longer measured
// against a browser — but it still has to be big enough to let a run that was
// going to finish actually finish. A budget under the worst case truncates the
// longest screenshots, which are the ones slicing exists for.
func TestVisionBudgetFitsTheWorstCase(t *testing.T) {
	// Every provider tier, because the slice cap is shared and a tier sized for
	// the old one truncates runs it was supposed to finish.
	for _, provider := range []domain.AIProvider{domain.AIProviderOpenAICompatible, domain.AIProviderACP} {
		perSlice, budget := visionTimingsFor(domain.AIConfig{Provider: provider})
		// One slice must not be able to eat the whole budget by itself.
		if perSlice >= budget {
			t.Fatalf("%s: per-slice timeout %v must be smaller than the budget %v", provider, perSlice, budget)
		}
		// Worst case must fit: ceil(maxImageSlices / concurrency) waves of one
		// per-slice timeout each.
		waves := (maxImageSlices + visionSliceConcurrency - 1) / visionSliceConcurrency
		if worst := time.Duration(waves) * perSlice; worst > budget {
			t.Fatalf("%s: worst case %v (%d waves x %v) exceeds the budget %v — the budget would "+
				"truncate a run that could have finished", provider, worst, waves, perSlice, budget)
		}
	}
}

/*
ACP gets a longer leash than an HTTP endpoint, and it needs one.

Every ACP call spawns a fresh agent subprocess, hands it the handshake, sets the
model and only then sends the prompt — seconds of setup before the model has
seen anything, repeated once per slice. The 90s that fits an OpenAI-compatible
request would time out slices that were going to answer.
*/
func TestVisionTimingsGiveACPMoreRoomThanAnHTTPEndpoint(t *testing.T) {
	httpSlice, httpBudget := visionTimingsFor(domain.AIConfig{Provider: domain.AIProviderOpenAICompatible})
	acpSlice, acpBudget := visionTimingsFor(domain.AIConfig{Provider: domain.AIProviderACP})
	if acpSlice <= httpSlice {
		t.Fatalf("ACP per-slice %v should exceed the HTTP one %v", acpSlice, httpSlice)
	}
	if acpBudget <= httpBudget {
		t.Fatalf("ACP budget %v should exceed the HTTP one %v", acpBudget, httpBudget)
	}
}

/*
A recognition pass must not be able to outlive the screenshot it is reading.

The store drops an import an hour after it was parked. A budget longer than that
would let a run reach a slice whose source image had already been purged — and
the retry button, which exists precisely so a failed import does not need the
file again, would find nothing to retry.
*/
func TestVisionBudgetStaysUnderTheImportStoreTTL(t *testing.T) {
	for _, provider := range []domain.AIProvider{domain.AIProviderOpenAICompatible, domain.AIProviderACP} {
		_, budget := visionTimingsFor(domain.AIConfig{Provider: provider})
		if budget >= importStoreTTL {
			t.Fatalf("%s: budget %v must stay under the store TTL %v", provider, budget, importStoreTTL)
		}
	}
}

// The lookups share the text-import request path, where a browser does still
// wait. Keep in step with the client timeout in
// frontend/src/lib/portfolio-import-api.ts.
func TestMatchBudgetStaysUnderTheTextImportClientTimeout(t *testing.T) {
	const textImportClientTimeout = 90 * time.Second
	if matchBudget >= textImportClientTimeout {
		t.Fatalf("matchBudget %v must stay under the client's %v", matchBudget, textImportClientTimeout)
	}
	if matchTimeout >= matchBudget {
		t.Fatalf("one lookup (%v) must not be able to eat the whole budget (%v)", matchTimeout, matchBudget)
	}
}

// recordingProgress collects what the UI would have been told, in order.
type recordingProgress struct {
	mu     sync.Mutex
	events []domain.AnalysisProgress
}

func (r *recordingProgress) fn() func(domain.AnalysisProgress) {
	return func(p domain.AnalysisProgress) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.events = append(r.events, p)
	}
}

func (r *recordingProgress) at(stage domain.AnalysisStage) []domain.AnalysisProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []domain.AnalysisProgress{}
	for _, e := range r.events {
		if e.Stage == stage {
			out = append(out, e)
		}
	}
	return out
}

// progressRecorder watches the progress callback for the two things a counter
// shown to a user has to guarantee: it never goes down, and it is never being
// written by two workers at once. The sleep widens the window — slices finish
// within microseconds of each other against a fake, so without it an
// interleaving would only show up occasionally.
type progressRecorder struct {
	stage domain.AnalysisStage

	mu       sync.Mutex
	seen     []int
	total    int
	inFlight int
	overlaps int
}

func (r *progressRecorder) fn() func(domain.AnalysisProgress) {
	return func(p domain.AnalysisProgress) {
		if p.Stage != r.stage {
			return
		}
		r.mu.Lock()
		r.inFlight++
		if r.inFlight > 1 {
			r.overlaps++
		}
		r.seen = append(r.seen, p.Current)
		if p.Total > r.total {
			r.total = p.Total
		}
		r.mu.Unlock()

		time.Sleep(2 * time.Millisecond)

		r.mu.Lock()
		r.inFlight--
		r.mu.Unlock()
	}
}

// check asserts the sequence the user actually watched.
func (r *progressRecorder) check(t *testing.T) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.overlaps > 0 {
		t.Fatalf("progress was reported by %d overlapping calls: the count and the report are not one step, so the numbers can arrive out of order (%v)", r.overlaps, r.seen)
	}
	for i := 1; i < len(r.seen); i++ {
		if r.seen[i] < r.seen[i-1] {
			t.Fatalf("progress counted backwards: %v", r.seen)
		}
	}
	if len(r.seen) == 0 {
		t.Fatal("no progress was reported at all")
	}
	if last := r.seen[len(r.seen)-1]; last != r.total {
		t.Fatalf("progress stopped at %d of %d: the bar never fills (%v)", last, r.total, r.seen)
	}
}

// The count was incremented under a lock and reported after releasing it, so
// the worker that took 3 could report before the worker that took 2: the line
// the user reads counted backwards, and the final event was whichever worker
// won the race rather than the last one to finish. Slicing is concurrent by
// design, so the increment and the report have to be one step.
func TestImportScreenshotProgressOnlyEverCountsUp(t *testing.T) {
	vision := &fakeVisionStructurer{bySlice: map[int][]domain.ImportedHoldingDraft{
		1: {{Name: "华夏成长混合", Amount: 500}},
	}}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	recorder := &progressRecorder{stage: domain.StageRecognize}

	if _, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images:     []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)}},
		OnProgress: recorder.fn(),
	}); err != nil {
		t.Fatal(err)
	}
	recorder.check(t)
}

// Name matching runs concurrently for the same reason and had the same shape of
// bug, so it gets the same guarantee.
func TestImportScreenshotMatchProgressOnlyEverCountsUp(t *testing.T) {
	vision := &fakeVisionStructurer{bySlice: map[int][]domain.ImportedHoldingDraft{
		1: {{Name: "华夏成长混合", Amount: 500}, {Name: "易方达蓝筹", Amount: 600}},
		2: {{Name: "兴全合润", Amount: 700}, {Name: "中欧医疗", Amount: 800}},
		3: {{Name: "招商中证白酒", Amount: 900}},
	}}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	recorder := &progressRecorder{stage: domain.StageMatch}

	if _, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images:     []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)}},
		OnProgress: recorder.fn(),
	}); err != nil {
		t.Fatal(err)
	}
	recorder.check(t)
}

// A slice dropped because the overall budget ran out before it started reported
// nothing at all, so the count stopped short of the total — the import finished
// with warnings while the progress line still read "正在识别截图 2/5 段". Those
// slices are finished, as failures, and have to be counted as such.
func TestImportScreenshotProgressReachesTotalWhenSlicesRunOutOfBudget(t *testing.T) {
	// Taller than 6 slices on purpose: only a slice that never gets a
	// concurrency slot takes the never-started path, and the first wave is
	// visionSliceConcurrency wide.
	blocked := map[int]bool{}
	for i := 2; i <= 20; i++ {
		blocked[i] = true
	}
	vision := &fakeVisionStructurer{
		bySlice:    map[int][]domain.ImportedHoldingDraft{1: {{Name: "第一段基金", Amount: 100}}},
		blockSlice: blocked,
	}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	svc.sliceTimeout = 5 * time.Second
	svc.visionBudget = 150 * time.Millisecond
	recorder := &progressRecorder{stage: domain.StageRecognize}

	if _, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images:     []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 1400)}},
		OnProgress: recorder.fn(),
	}); err != nil {
		t.Fatalf("a partial read must not fail the import: %v", err)
	}
	if recorder.total <= visionSliceConcurrency {
		t.Fatalf("this test needs more slices than the %d-wide first wave, got %d — otherwise no slice takes the never-started path", visionSliceConcurrency, recorder.total)
	}
	recorder.check(t)
}

// A long screenshot takes minutes to read. Without numbers behind it, a spinner
// is indistinguishable from the hang this used to be.
func TestImportScreenshotReportsProgressPerSlice(t *testing.T) {
	vision := &fakeVisionStructurer{bySlice: map[int][]domain.ImportedHoldingDraft{
		1: {{Name: "华夏成长混合", Amount: 500}},
	}}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	progress := &recordingProgress{}

	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Images:     []ImportImage{ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)}},
		OnProgress: progress.fn(),
	})
	if err != nil {
		t.Fatal(err)
	}

	recognize := progress.at(domain.StageRecognize)
	if len(recognize) == 0 {
		t.Fatal("expected recognition progress to be reported")
	}
	total := recognize[0].Total
	if total < 2 {
		t.Fatalf("a 100x500 image should slice into several pieces, progress says %d", total)
	}
	last := recognize[len(recognize)-1]
	if last.Current != total {
		t.Fatalf("expected the last recognition event at %d/%d, got %d", total, total, last.Current)
	}
	// Counting up, never back. The count and its emission used to be in
	// different critical sections, so two slices finishing at once could publish
	// 5 then 4 — leaving a completed import showing 4/5 forever. The race is a
	// scheduling one, so no assertion makes it deterministic; checking the whole
	// sequence rather than only its last element caught it in 3 runs out of 8
	// against 1 in 8 before, and prints the shape of the interleaving when it
	// does.
	for i, event := range recognize {
		if event.Current != i {
			t.Fatalf("recognition progress went %v; event %d says %d/%d",
				currents(recognize), i, event.Current, event.Total)
		}
	}

	// And the lookups report too: they are the other half of the wait.
	match := progress.at(domain.StageMatch)
	if len(match) != len(preview.Items) {
		t.Fatalf("expected one match event per item (%d), got %d", len(preview.Items), len(match))
	}
}

// blockingMatcher stands in for a fund search that is slow, or never answers.
type blockingMatcher struct {
	mu       sync.Mutex
	delay    time.Duration
	block    bool
	inFlight int
	peak     int
}

func (m *blockingMatcher) Match(ctx context.Context, _ string) ([]domain.FundMatchCandidate, error) {
	m.mu.Lock()
	m.inFlight++
	if m.inFlight > m.peak {
		m.peak = m.inFlight
	}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.inFlight--
		m.mu.Unlock()
	}()

	if m.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	select {
	case <-time.After(m.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return []domain.FundMatchCandidate{{Code: "000001", Name: "n", Source: "t", Confidence: 1}}, nil
}

func (m *blockingMatcher) peakConcurrency() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.peak
}

// Eight names looked up one after another is eight round trips of latency added
// to an import that had already spent its recognition budget. That addition is
// what pushed the request past the point the browser was still listening.
func TestFillCandidatesLooksNamesUpInParallel(t *testing.T) {
	matcher := &blockingMatcher{delay: 60 * time.Millisecond}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{},
		Matcher: matcher,
	})
	drafts := make([]domain.ImportedHoldingDraft, 0, 8)
	for i := 0; i < 8; i++ {
		drafts = append(drafts, domain.ImportedHoldingDraft{Name: fmt.Sprintf("基金%d", i), Amount: 100})
	}

	preview := svc.buildPreview(context.Background(), drafts, nil, domain.ImportEngineVision, 0, nil)

	if len(preview.Items) != 8 {
		t.Fatalf("expected 8 items, got %d", len(preview.Items))
	}
	// Observed overlap, not wall clock: the matcher counts how many lookups were
	// ever in flight together, which says the same thing without depending on how
	// busy the machine is. A "took less than sequential would" bound has to sit
	// close to sequential to mean anything, and that is exactly where it starts
	// failing for reasons that have nothing to do with the code.
	if peak := matcher.peakConcurrency(); peak < 2 {
		t.Fatalf("expected the lookups to overlap, peak concurrency was %d", peak)
	}
	if peak := matcher.peakConcurrency(); peak > matchConcurrency {
		t.Fatalf("expected at most %d lookups at a time, saw %d", matchConcurrency, peak)
	}
}

// A fund search that never answers must cost the rows their codes, not the whole
// import: the names and amounts were read correctly and are worth keeping.
func TestFillCandidatesGivesUpOnBudgetAndAsksForTheCode(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{},
		Matcher: &blockingMatcher{block: true},
	})
	svc.matchBudget = 80 * time.Millisecond

	start := time.Now()
	preview := svc.buildPreview(context.Background(), []domain.ImportedHoldingDraft{
		{Name: "鹏华新能源汽车主题混合C", Amount: 1503.04},
		{Name: "中欧医疗创新股票C", Amount: 974.05},
	}, nil, domain.ImportEngineVision, 0, nil)
	elapsed := time.Since(start)

	if elapsed > 2*time.Second {
		t.Fatalf("expected the budget to cut the lookups off, took %v", elapsed)
	}
	if len(preview.Items) != 2 {
		t.Fatalf("expected both rows kept, got %+v", preview.Items)
	}
	for _, item := range preview.Items {
		if item.Amount == 0 {
			t.Fatalf("expected the amount kept for %q", item.Name)
		}
		joined := strings.Join(item.Warnings, " ")
		if !strings.Contains(joined, "代码匹配超时") {
			t.Fatalf("expected %q to say the lookup timed out, got %v", item.Name, item.Warnings)
		}
		// Go's own wording must not reach the UI.
		if strings.Contains(joined, "context deadline exceeded") || strings.Contains(joined, "context canceled") {
			t.Fatalf("expected a Chinese reason, got %v", item.Warnings)
		}
	}
}

func TestRunImportTaskStoresThePreviewUnderTheImportID(t *testing.T) {
	store := NewImportStore()
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision: &fakeVisionStructurer{bySlice: map[int][]domain.ImportedHoldingDraft{
			1: {{Name: "华夏成长混合", Amount: 500}},
		}},
		Matcher: fakeFundMatcher{candidates: []domain.FundMatchCandidate{
			{Code: "000001", Name: "华夏成长混合", Source: "test", Confidence: 1},
		}},
		Store: store,
	})
	importID := store.Put("u1", ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)})

	resultID, err := svc.RunImportTask(context.Background(), "u1", ImportTaskSpec{ImportID: importID, TotalAmount: 500}, nil)
	if err != nil {
		t.Fatalf("run import task: %v", err)
	}
	if resultID != importID {
		t.Fatalf("the task result must be the id the page already has: got %q want %q", resultID, importID)
	}

	// This is the refresh: the page comes back knowing only the id.
	preview, err := store.Preview("u1", importID)
	if err != nil {
		t.Fatalf("expected the preview readable after the task finished: %v", err)
	}
	if preview.ID != importID {
		t.Fatalf("expected the preview keyed by the import id, got %q", preview.ID)
	}
	if len(preview.Items) != 1 || preview.Items[0].RecommendedCode != "000001" {
		t.Fatalf("unexpected preview items: %+v", preview.Items)
	}
	if preview.DeclaredTotal != 500 {
		t.Fatalf("expected the declared total carried through, got %v", preview.DeclaredTotal)
	}
}

// A retry long after the upload, or after the store filled up, has no picture to
// read. Say so in terms of what to do next.
func TestRunImportTaskExplainsAMissingImage(t *testing.T) {
	store := NewImportStore()
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  &fakeVisionStructurer{},
		Matcher: fakeFundMatcher{},
		Store:   store,
	})

	_, err := svc.RunImportTask(context.Background(), "u1", ImportTaskSpec{ImportID: "gone"}, nil)
	if err == nil {
		t.Fatal("expected an error when the screenshot is no longer held")
	}
	if !strings.Contains(err.Error(), "重新上传") {
		t.Fatalf("expected the error to say what to do, got %v", err)
	}
}

// A screenshot import is minutes of work with one AI call in the middle, and
// until now it left no trace: 48h of container logs held nothing but the news
// refresh, so "why was that slow" could only be answered by pairing nginx
// timestamps against a provider's stderr. Every run must say what it did.
func TestRunImportTaskLogsWhatItDid(t *testing.T) {
	logs := captureLogs(t)
	store := NewImportStore()
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision: &fakeVisionStructurer{bySlice: map[int][]domain.ImportedHoldingDraft{
			1: {{Name: "华夏成长混合", Amount: 500}},
		}},
		Matcher: fakeFundMatcher{},
		Store:   store,
	})
	importID := store.Put("u1", ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)})

	if _, err := svc.RunImportTask(context.Background(), "u1", ImportTaskSpec{ImportID: importID}, nil); err != nil {
		t.Fatalf("run import task: %v", err)
	}

	out := logs.String()
	for _, want := range []string{
		importID,
		"start",
		"vision read 1/1 slices",
		"done in",
		"engine=" + domain.ImportEngineVision,
		"items=1",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in the import log, got:\n%s", want, out)
		}
	}
}

// The failing leg has to be named. "The import failed" would have been true on
// 2026-08-05 and would not have pointed at the AI call, which is where the whole
// wait was spent.
func TestRunImportTaskLogsWhichLegFailed(t *testing.T) {
	logs := captureLogs(t)
	store := NewImportStore()
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderACP}, ocr: validImportOCRConfig()},
		OCR:        fakeOCRRecognizer{lines: []string{"华夏成长混合 500"}},
		Structurer: blockingImportStructurer{},
		Matcher:    fakeFundMatcher{},
		Store:      store,
	})
	svc.structureTimeout = 80 * time.Millisecond
	importID := store.Put("u1", ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)})

	if _, err := svc.RunImportTask(context.Background(), "u1", ImportTaskSpec{ImportID: importID}, nil); err == nil {
		t.Fatal("expected the hung AI call to fail the task")
	}

	out := logs.String()
	for _, want := range []string{importID, "ocr read 1 lines", "ai structuring failed", "failed after"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in the import log, got:\n%s", want, out)
		}
	}
}

// The store is per-user, and so is the task: reading someone else's import id
// must not hand over their holdings.
func TestRunImportTaskRefusesAnotherAccountsImport(t *testing.T) {
	store := NewImportStore()
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  &fakeVisionStructurer{},
		Matcher: fakeFundMatcher{},
		Store:   store,
	})
	importID := store.Put("u1", ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)})

	if _, err := svc.RunImportTask(context.Background(), "u2", ImportTaskSpec{ImportID: importID}, nil); err == nil {
		t.Fatal("expected another account's import to be refused")
	}
}

// currents is the progress sequence, for a failure message that shows the shape
// of the problem rather than one event out of it.
func currents(events []domain.AnalysisProgress) []int {
	out := make([]int, 0, len(events))
	for _, event := range events {
		out = append(out, event.Current)
	}
	return out
}
