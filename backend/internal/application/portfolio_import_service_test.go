package application

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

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
		Image: ImportImage{Filename: "holdings.png", ContentType: "image/png", Bytes: []byte("png")},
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
		Image: ImportImage{Filename: "holdings.jpg", ContentType: "image/jpeg", Bytes: []byte("jpg")},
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
		Image: ImportImage{Filename: "holdings.png", ContentType: "image/png", Bytes: []byte("png")},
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
		Image: ImportImage{Filename: "x.gif", ContentType: "image/gif", Bytes: []byte("gif")},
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
		Image: ImportImage{Filename: "holdings.png", ContentType: "image/png", Bytes: []byte("png")},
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

type fakeVisionStructurer struct {
	perCall [][]domain.ImportedHoldingDraft
	errs    []error
	calls   int
}

func (f *fakeVisionStructurer) StructureImage(_ context.Context, _ ImportImage, _ domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	idx := f.calls
	f.calls++
	if idx < len(f.errs) && f.errs[idx] != nil {
		return nil, f.errs[idx]
	}
	if idx < len(f.perCall) {
		return f.perCall[idx], nil
	}
	return []domain.ImportedHoldingDraft{}, nil
}

func TestImportScreenshotUsesVisionForOpenAICompatibleProvider(t *testing.T) {
	vision := &fakeVisionStructurer{perCall: [][]domain.ImportedHoldingDraft{{
		{Name: "华夏成长混合", Amount: 500},
	}}}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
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
	if vision.calls != 1 {
		t.Fatalf("expected 1 vision call for a normal-shaped image, got %d", vision.calls)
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
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)},
	}); err != nil {
		t.Fatal(err)
	}
	if vision.calls != 5 {
		t.Fatalf("expected 5 vision calls for a 100x500 image, got %d", vision.calls)
	}
}

// One unreadable slice must not sink the rest of the import.
func TestImportScreenshotSurvivesSingleSliceFailure(t *testing.T) {
	vision := &fakeVisionStructurer{
		errs: []error{nil, errors.New("rate limited")},
		perCall: [][]domain.ImportedHoldingDraft{
			{{Name: "华夏成长混合", Amount: 500}},
		},
	}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)},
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

// ACP is a stdio protocol; it cannot carry an image, so that provider must go
// straight to OCR rather than failing.
func TestImportScreenshotUsesOCRForACPProvider(t *testing.T) {
	vision := &fakeVisionStructurer{}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderACP}, ocr: validImportOCRConfig()},
		Vision:     vision,
		OCR:        fakeOCRRecognizer{lines: []string{"华夏成长混合 500"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{{Name: "华夏成长混合", Amount: 500}}},
		Matcher:    fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if vision.calls != 0 {
		t.Fatalf("expected no vision calls for ACP, got %d", vision.calls)
	}
	if preview.Engine != domain.ImportEngineOCR {
		t.Fatalf("expected OCR engine, got %q", preview.Engine)
	}
}

func TestImportScreenshotFallsBackToOCRWhenVisionFails(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}, ocr: validImportOCRConfig()},
		Vision:     &fakeVisionStructurer{errs: []error{errors.New("no vision support")}},
		OCR:        fakeOCRRecognizer{lines: []string{"华夏成长混合 500"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{{Name: "华夏成长混合", Amount: 500}}},
		Matcher:    fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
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
}

func TestImportScreenshotReportsBothFailuresWhenNeitherPathWorks(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  &fakeVisionStructurer{errs: []error{errors.New("no vision support")}},
		Matcher: fakeFundMatcher{},
	})
	_, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
	})
	if err == nil {
		t.Fatal("expected an error when neither vision nor OCR can run")
	}
	if !strings.Contains(err.Error(), "OCR") {
		t.Fatalf("error should mention the OCR fallback, got %v", err)
	}
}

func TestImportScreenshotFlagsTotalMismatch(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision: &fakeVisionStructurer{perCall: [][]domain.ImportedHoldingDraft{{
			{Name: "华夏成长混合", Amount: 500},
			{Name: "中欧医疗创新股票C", Amount: 300},
		}}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image:       ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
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
		Vision: &fakeVisionStructurer{perCall: [][]domain.ImportedHoldingDraft{{
			{Name: "华夏成长混合", Amount: 800},
		}}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image:       ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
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
		Vision: &fakeVisionStructurer{perCall: [][]domain.ImportedHoldingDraft{{
			{Name: "华夏成长混合", Amount: 800},
		}}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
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
