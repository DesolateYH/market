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
