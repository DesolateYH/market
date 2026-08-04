package application

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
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

type VisionStructurer interface {
	StructureImage(ctx context.Context, img ImportImage, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error)
}

// Long-screenshot recognition budget.
//
// A real Alipay long screenshot (1080x12000) slices into 11 pieces, and each
// piece is its own high-detail multimodal completion. Recognized one after
// another that is 11 upstream round trips inside a single HTTP request, which
// took minutes — and the browser gave up first, so the import failed on exactly
// the screenshots the slicing was built for.
//
// The four numbers below are one budget and have to be read together:
// ceil(maxImageSlices / visionSliceConcurrency) waves of visionSliceTimeout each
// must fit inside visionBudget, and visionBudget must leave room before
// visionClientTimeoutHint. TestVisionBudgetLeavesRoomBeforeTheClientGivesUp
// fails if any of those stops holding.
const (
	// Four at a time, not more: each call uploads a full-detail image, and a
	// wider fan-out trips the provider's rate limit, which fails every slice at
	// once instead of slowing them down.
	visionSliceConcurrency = 4
	// One slice's own deadline. Without it a single upstream call that never
	// answers consumed the entire request — the openai client sets no HTTP
	// timeout of its own and relies purely on the context it is given.
	visionSliceTimeout = 45 * time.Second
	// The whole recognition pass. Running past this means finishing work for a
	// response nobody is listening for, so what was read is returned with a
	// warning about what was not.
	visionBudget = 150 * time.Second
	// The browser's own timeout, mirrored here so the relationship can be
	// asserted. Keep in step with frontend/src/lib/portfolio-import-api.ts.
	visionClientTimeoutHint = 180 * time.Second
)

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
	Vision     VisionStructurer
	Matcher    FundMatcher
	Now        func() time.Time
}

type PortfolioImportService struct {
	config     PortfolioImportConfig
	ocr        OCRRecognizer
	structurer ImportStructurer
	vision     VisionStructurer
	matcher    FundMatcher
	now        func() time.Time
	// Injectable so a test can exercise the deadline paths without waiting for
	// the real ones.
	sliceTimeout time.Duration
	visionBudget time.Duration
}

func NewPortfolioImportService(args PortfolioImportServiceArgs) PortfolioImportService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return PortfolioImportService{
		config:       args.Config,
		ocr:          args.OCR,
		structurer:   args.Structurer,
		vision:       args.Vision,
		matcher:      args.Matcher,
		now:          now,
		sliceTimeout: visionSliceTimeout,
		visionBudget: visionBudget,
	}
}

type ImportPortfolioScreenshotArgs struct {
	UserID string
	Image  ImportImage
	// TotalAmount is the total the user copied off the Alipay screen. It must
	// come from the user, not from the same image the numbers were read from:
	// a total read by the same model on the same picture fails together with
	// the rows it is meant to check.
	TotalAmount float64
}

func (s PortfolioImportService) ImportScreenshot(ctx context.Context, args ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error) {
	if err := validateImportImage(args.Image); err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	if s.config == nil || s.matcher == nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("portfolio import service is not configured")
	}
	aiConfig, err := s.config.GetAIConfig(ctx, args.UserID)
	if err != nil {
		return domain.PortfolioImportPreview{}, err
	}

	drafts, engine, warnings, err := s.recognize(ctx, args.Image, aiConfig)
	if err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	merged, mergeWarnings := mergeImportDrafts(drafts)
	warnings = append(warnings, mergeWarnings...)
	return s.buildPreview(ctx, merged, warnings, engine, args.TotalAmount), nil
}

// recognize picks the reading path. Vision reads the layout directly, which is
// why it is preferred; OCR flattens the table into bare text lines and leaves
// the model guessing which amount belongs to which fund.
func (s PortfolioImportService) recognize(ctx context.Context, img ImportImage, aiConfig domain.AIConfig) ([]domain.ImportedHoldingDraft, string, []string, error) {
	warnings := []string{}
	canUseVision := s.vision != nil && aiConfig.NormalizedProvider() == domain.AIProviderOpenAICompatible
	if !canUseVision {
		drafts, err := s.recognizeWithOCR(ctx, img, aiConfig)
		if err != nil {
			return nil, "", nil, err
		}
		return drafts, domain.ImportEngineOCR, warnings, nil
	}

	slices, truncated, err := SliceLongScreenshot(img)
	if err != nil {
		return nil, "", nil, err
	}
	if truncated {
		warnings = append(warnings, fmt.Sprintf("图片太长，只识别了前 %d 段，剩余部分请再传一次", maxImageSlices))
	}

	perSlice, sliceErrs := s.recognizeSlices(ctx, slices, aiConfig)

	drafts := []domain.ImportedHoldingDraft{}
	failed := 0
	var lastErr error
	// Concatenated in slice order, not completion order: the dedupe downstream
	// keeps the first occurrence of a name, and a holding visible in two
	// overlapping slices would otherwise be kept from whichever call happened to
	// answer first.
	for i := range slices {
		if err := sliceErrs[i]; err != nil {
			failed++
			lastErr = err
			warnings = append(warnings, fmt.Sprintf("第 %d 段识别失败：%v", i+1, err))
			continue
		}
		drafts = append(drafts, perSlice[i]...)
	}
	if failed < len(slices) {
		return drafts, domain.ImportEngineVision, warnings, nil
	}

	ocrDrafts, ocrErr := s.recognizeWithOCR(ctx, img, aiConfig)
	if ocrErr != nil {
		return nil, "", nil, fmt.Errorf("视觉识别失败（%v）；OCR 回退也失败：%w", lastErr, ocrErr)
	}
	return ocrDrafts, domain.ImportEngineOCR, append(warnings, "视觉识别失败，已回退到 OCR"), nil
}

// recognizeSlices reads every slice, at most visionSliceConcurrency at a time,
// and returns the drafts and the error per slice index.
//
// Each slice gets its own deadline so one unanswered upstream call costs one
// slice rather than the import, and the whole pass gets a budget so the handler
// answers before the browser stops listening. A slice that never got a turn is
// reported as a failure with a reason, not silently dropped — the caller turns
// each one into a 「第 N 段识别失败」 warning the user can act on.
func (s PortfolioImportService) recognizeSlices(ctx context.Context, slices []ImportImage, aiConfig domain.AIConfig) ([][]domain.ImportedHoldingDraft, []error) {
	budget := s.visionBudget
	if budget <= 0 {
		budget = visionBudget
	}
	perSliceTimeout := s.sliceTimeout
	if perSliceTimeout <= 0 {
		perSliceTimeout = visionSliceTimeout
	}

	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	drafts := make([][]domain.ImportedHoldingDraft, len(slices))
	errs := make([]error, len(slices))

	sem := make(chan struct{}, visionSliceConcurrency)
	var wg sync.WaitGroup
	for i, slice := range slices {
		wg.Add(1)
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			// Out of budget before this slice even started.
			wg.Done()
			errs[i] = fmt.Errorf("识别超时：整体时间已用完（上限 %s），这一段没来得及识别", budget)
			continue
		}
		go func(i int, slice ImportImage) {
			defer wg.Done()
			defer func() { <-sem }()
			sliceCtx, cancelSlice := context.WithTimeout(ctx, perSliceTimeout)
			defer cancelSlice()
			got, err := s.vision.StructureImage(sliceCtx, slice, aiConfig)
			if err != nil {
				errs[i] = sliceFailureReason(err, perSliceTimeout)
				return
			}
			drafts[i] = got
		}(i, slice)
	}
	wg.Wait()
	return drafts, errs
}

// sliceFailureReason turns our own deadlines into something the user can act on.
// Left alone, a slice that ran out of time reports "context deadline exceeded" —
// Go's internal wording, in English, in a Chinese UI, and it points at nothing
// the user could do about it. A provider's own error is passed through unchanged,
// because that text is the useful part.
func sliceFailureReason(err error, perSliceTimeout time.Duration) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("识别超时（单段上限 %s），可稍后重试，或把截图裁短一些再传", perSliceTimeout)
	case errors.Is(err, context.Canceled):
		return errors.New("识别超时：整体时间已用完，这一段被中断")
	}
	return err
}

var pureFundCodePattern = regexp.MustCompile(`^\d{6}$`)

type ImportPortfolioTextArgs struct {
	UserID      string
	Text        string
	TotalAmount float64
}

// ImportText is the manual fallback: recognition will always leave a few rows
// unmatched, and retyping them must not mean re-uploading the screenshot.
func (s PortfolioImportService) ImportText(ctx context.Context, args ImportPortfolioTextArgs) (domain.PortfolioImportPreview, error) {
	if strings.TrimSpace(args.Text) == "" {
		return domain.PortfolioImportPreview{}, fmt.Errorf("%w：请粘贴至少一行持仓", domain.ErrInvalidHolding)
	}
	if s.matcher == nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("portfolio import service is not configured")
	}
	drafts, problems := ParseHoldingsText(args.Text)
	return s.buildPreview(ctx, drafts, problems, domain.ImportEngineText, args.TotalAmount), nil
}

func (s PortfolioImportService) resolveCandidates(ctx context.Context, name string) ([]domain.FundMatchCandidate, error) {
	if pureFundCodePattern.MatchString(name) {
		return []domain.FundMatchCandidate{{Code: name, Name: name, Source: "input", Confidence: 1}}, nil
	}
	return s.matcher.Match(ctx, name)
}

func (s PortfolioImportService) recognizeWithOCR(ctx context.Context, img ImportImage, aiConfig domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	if s.ocr == nil || s.structurer == nil {
		return nil, fmt.Errorf("%w：当前 AI 模型无法读图，请配置腾讯云 OCR", domain.ErrInvalidOCRConfig)
	}
	ocrConfig, err := s.config.GetOCRConfig(ctx)
	if err != nil {
		return nil, err
	}
	if err := ocrConfig.Validate(); err != nil {
		return nil, err
	}
	lines, err := s.ocr.Recognize(ctx, RecognizeImageArgs{Image: img, Config: ocrConfig})
	if err != nil {
		return nil, fmt.Errorf("ocr recognize: %w", err)
	}
	drafts, err := s.structurer.Structure(ctx, strings.Join(lines, "\n"), aiConfig)
	if err != nil {
		return nil, fmt.Errorf("structure import text: %w", err)
	}
	return drafts, nil
}

func (s PortfolioImportService) buildPreview(ctx context.Context, drafts []domain.ImportedHoldingDraft, warnings []string, engine string, declaredTotal float64) domain.PortfolioImportPreview {
	preview := domain.PortfolioImportPreview{
		ID:          uuid.NewString(),
		Items:       []domain.ImportedHoldingPreview{},
		Warnings:    append([]string{}, warnings...),
		Engine:      engine,
		OCRProvider: engine,
		GeneratedAt: s.now(),
	}
	nameless := 0
	for _, draft := range drafts {
		name := strings.TrimSpace(draft.Name)
		if name == "" {
			// An amount with no name is what a misread produces when it misses
			// the name column; dropping it in silence made the preview look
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
		candidates, err := s.resolveCandidates(ctx, name)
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

	itemsTotal := 0.0
	for _, item := range preview.Items {
		itemsTotal += item.Amount
	}
	preview.ItemsTotal = math.Round(itemsTotal*100) / 100
	if declaredTotal > 0 {
		preview.DeclaredTotal = declaredTotal
		preview.TotalDiff = math.Round((preview.ItemsTotal-declaredTotal)*100) / 100
		tolerance := math.Max(1, declaredTotal*0.005)
		if math.Abs(preview.TotalDiff) > tolerance {
			preview.Warnings = append(preview.Warnings, fmt.Sprintf(
				"识别出的合计 %.2f 与你填写的 %.2f 相差 %.2f，可能有漏读或读错，请逐行核对",
				preview.ItemsTotal, declaredTotal, preview.TotalDiff))
		}
	}
	return preview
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
