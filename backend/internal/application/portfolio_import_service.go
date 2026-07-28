package application

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"market-backend/internal/domain"

	"github.com/google/uuid"
)

const maxImportImageBytes = 8 << 20

type ImportImage struct {
	Filename    string
	ContentType string
	Bytes       []byte
}

type RecognizeImageArgs struct {
	Image  ImportImage
	Config domain.OCRConfig
}

type OCRRecognizer interface {
	Recognize(ctx context.Context, args RecognizeImageArgs) ([]string, error)
}

type ImportStructurer interface {
	Structure(ctx context.Context, ocrText string, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error)
}

type FundMatcher interface {
	Match(ctx context.Context, name string) ([]domain.FundMatchCandidate, error)
}

type PortfolioImportConfig interface {
	GetOCRConfig(ctx context.Context) (domain.OCRConfig, error)
	GetAIConfig(ctx context.Context, userID string) (domain.AIConfig, error)
}

type PortfolioImportServiceArgs struct {
	Config     PortfolioImportConfig
	OCR        OCRRecognizer
	Structurer ImportStructurer
	Matcher    FundMatcher
	Now        func() time.Time
}

type PortfolioImportService struct {
	config     PortfolioImportConfig
	ocr        OCRRecognizer
	structurer ImportStructurer
	matcher    FundMatcher
	now        func() time.Time
}

func NewPortfolioImportService(args PortfolioImportServiceArgs) PortfolioImportService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return PortfolioImportService{
		config:     args.Config,
		ocr:        args.OCR,
		structurer: args.Structurer,
		matcher:    args.Matcher,
		now:        now,
	}
}

type ImportPortfolioScreenshotArgs struct {
	UserID string
	Image  ImportImage
}

func (s PortfolioImportService) ImportScreenshot(ctx context.Context, args ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error) {
	if err := validateImportImage(args.Image); err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	if s.config == nil || s.ocr == nil || s.structurer == nil || s.matcher == nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("portfolio import service is not configured")
	}

	ocrConfig, err := s.config.GetOCRConfig(ctx)
	if err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	if err := ocrConfig.Validate(); err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	aiConfig, err := s.config.GetAIConfig(ctx, args.UserID)
	if err != nil {
		return domain.PortfolioImportPreview{}, err
	}

	lines, err := s.ocr.Recognize(ctx, RecognizeImageArgs{Image: args.Image, Config: ocrConfig})
	if err != nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("ocr recognize: %w", err)
	}
	drafts, err := s.structurer.Structure(ctx, strings.Join(lines, "\n"), aiConfig)
	if err != nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("structure import text: %w", err)
	}

	preview := domain.PortfolioImportPreview{
		ID:          uuid.NewString(),
		Items:       []domain.ImportedHoldingPreview{},
		Warnings:    []string{},
		OCRProvider: string(ocrConfig.NormalizedProvider()),
		GeneratedAt: s.now(),
	}
	nameless := 0
	for _, draft := range drafts {
		name := strings.TrimSpace(draft.Name)
		if name == "" {
			// An amount with no name is what OCR produces when it misses the
			// name column; dropping it in silence made the preview look
			// complete when it wasn't.
			nameless++
			continue
		}
		if draft.Amount <= 0 || math.IsNaN(draft.Amount) || math.IsInf(draft.Amount, 0) {
			preview.Warnings = append(preview.Warnings, fmt.Sprintf("%s 金额无效，已忽略", name))
			continue
		}
		item := domain.ImportedHoldingPreview{
			Name:          name,
			Amount:        draft.Amount,
			YesterdayGain: draft.YesterdayGain,
			HoldingGain:   draft.HoldingGain,
			Candidates:    []domain.FundMatchCandidate{},
			Warnings:      []string{},
		}
		candidates, err := s.matcher.Match(ctx, name)
		if err != nil {
			item.Warnings = append(item.Warnings, fmt.Sprintf("基金代码匹配失败: %v", err))
		} else {
			item.Candidates = candidates
			if len(candidates) > 0 {
				item.RecommendedCode = candidates[0].Code
				item.MatchConfidence = candidates[0].Confidence
			}
		}
		preview.Items = append(preview.Items, item)
	}
	if nameless > 0 {
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("有 %d 行未识别到名称，已忽略", nameless))
	}
	if len(preview.Items) == 0 {
		preview.Warnings = append(preview.Warnings, "未识别到可导入的持仓")
	}
	return preview, nil
}

func validateImportImage(image ImportImage) error {
	if len(image.Bytes) == 0 {
		return fmt.Errorf("%w：请选择图片", domain.ErrInvalidHolding)
	}
	if len(image.Bytes) > maxImportImageBytes {
		return fmt.Errorf("%w：图片不能超过 8MB", domain.ErrInvalidHolding)
	}
	if image.ContentType != "image/png" && image.ContentType != "image/jpeg" {
		return fmt.Errorf("%w：不支持的图片格式", domain.ErrInvalidHolding)
	}
	return nil
}
