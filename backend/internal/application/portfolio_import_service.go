package application

import (
	"context"
	"errors"
	"fmt"
	"log"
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
// piece is its own high-detail multimodal completion. These numbers used to be
// squeezed under a browser timeout, which is a deadline recognition cannot meet
// and should never have been measured against: the request answered at 180s with
// nothing, because a 150s recognition pass plus the code lookups that follow it
// does not fit in 180s (nginx logged the 499 — the browser hung up first).
//
// Recognition now runs as a task, so the only deadlines left are the ones that
// stop a stalled provider from holding a worker forever. They still have to be
// read together: ceil(maxImageSlices / visionSliceConcurrency) waves of
// visionSliceTimeout must fit inside visionBudget, or the budget would cut off a
// run that was going to finish. TestVisionBudgetFitsTheWorstCase pins that.
const (
	// Six at a time. It was four, on the grounds that a wider fan-out trips the
	// provider's rate limit and fails every slice at once — true until the vision
	// call started waiting out a 429 and trying again (retryOnRateLimit in
	// internal/infrastructure/ai), which turns that risk into latency instead of
	// a hole in the import. Six is what lets maxImageSlices double without the
	// worst case outgrowing the budget: 24 slices are 4 waves, not 6.
	visionSliceConcurrency = 6
	// One slice's own deadline. Without it a single upstream call that never
	// answers consumes the whole pass — the openai client sets no HTTP timeout of
	// its own and relies purely on the context it is given. Generous now that no
	// browser is waiting: a full-detail slice that needs a minute is a slow
	// answer, not a hang, and the user can watch the progress or cancel.
	visionSliceTimeout = 90 * time.Second
	// The whole recognition pass. Past this, what was read is returned with a
	// warning naming the slices that were not. Above the worst case rather than
	// equal to it: a budget equal to the worst case cuts off the run it was sized
	// for, and the waves now contain rate-limit waits of their own.
	visionBudget = 14 * time.Minute
	// The ACP tier. Every ACP call spawns a fresh agent subprocess, hands it the
	// handshake, sets the model and only then sends the prompt — seconds of setup
	// before the model has seen anything, once per slice. 90s would time out
	// slices that were going to answer.
	//
	// Both numbers stay under the store's one-hour TTL: a pass that outlived the
	// screenshot it is reading would reach a slice whose source had been purged,
	// and the retry button exists precisely so a failed import never needs the
	// file again. TestVisionBudgetStaysUnderTheImportStoreTTL pins that.
	acpVisionSliceTimeout = 3 * time.Minute
	acpVisionBudget       = 25 * time.Minute
	// The OCR path's AI leg: one call that turns a whole screenshot's OCR text
	// into rows. Reached now only when the model cannot be shown a picture at all
	// or when someone opted into the fallback — ACP used to come through here
	// unconditionally, on the belief that a stdio protocol cannot carry an image,
	// which was never true of ACP. Its own deadline is five minutes
	// (domain.ACPConfig.Timeout). With nothing shorter around it, a provider that
	// could not be reached at all was left to hold the import for 4m30s before
	// the error surfaced (2026-08-05: every node behind the egress proxy was
	// dead, and the claude CLI answered ECONNRESET at its own leisure). Two
	// minutes sits above the 40~100s an ACP agent spends on a JSON extraction of
	// this size and still gives up less than half as late.
	ocrStructureTimeout = 2 * time.Minute
	// Code lookups, once the names are read. One EastMoney search per holding,
	// and they used to run one after another outside every budget — thirty
	// holdings meant thirty round trips added to whatever recognition had already
	// spent. Bounded and parallel now, and a row whose lookup does not land keeps
	// its name and asks the user for the code.
	matchConcurrency = 4
	matchTimeout     = 15 * time.Second
	// Fits inside the text-import client timeout (90s in
	// frontend/src/lib/portfolio-import-api.ts), which shares this path.
	matchBudget = 60 * time.Second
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
	// Store holds the uploaded screenshot until a worker reads it, and the
	// preview afterwards. Required for the task path (RunImportTask).
	Store *ImportStore
	Now   func() time.Time
}

type PortfolioImportService struct {
	config     PortfolioImportConfig
	ocr        OCRRecognizer
	structurer ImportStructurer
	vision     VisionStructurer
	matcher    FundMatcher
	store      *ImportStore
	now        func() time.Time
	// Injectable so a test can exercise the deadline paths without waiting for
	// the real ones.
	sliceTimeout     time.Duration
	structureTimeout time.Duration
	visionBudget     time.Duration
	matchBudget      time.Duration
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
		vision:     args.Vision,
		matcher:    args.Matcher,
		store:      args.Store,
		now:        now,
		// Left zero on purpose: recognizeSlices derives both from the configured
		// provider (visionTimingsFor). Filling them in here with the HTTP tier's
		// numbers would pin every provider to it — which is what happened, and is
		// why an ACP tier would have been dead code.
		sliceTimeout:     0,
		structureTimeout: ocrStructureTimeout,
		visionBudget:     0,
		matchBudget:      matchBudget,
	}
}

type ImportPortfolioScreenshotArgs struct {
	UserID string
	// Images are the chunks of one screenshot, in top-to-bottom order. A capture
	// that fits on a screen is a list of one; a tall one is cut by the client
	// before upload, because one full-size canvas is 250MB of WebView memory it
	// does not have. Order matters all the way down: the dedupe keeps the first
	// reading of a name, so out-of-order chunks would keep whichever amount
	// happened to be read first.
	Images []ImportImage
	// TotalAmount is the total the user copied off the Alipay screen. It must
	// come from the user, not from the same image the numbers were read from:
	// a total read by the same model on the same picture fails together with
	// the rows it is meant to check.
	TotalAmount float64
	// OnProgress, when non-nil, is called as each slice is read and each name is
	// looked up. Recognition takes minutes on a long screenshot, and a spinner
	// with no numbers behind it is indistinguishable from a hang.
	OnProgress func(domain.AnalysisProgress)
}

func (s PortfolioImportService) ImportScreenshot(ctx context.Context, args ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error) {
	if len(args.Images) == 0 {
		return domain.PortfolioImportPreview{}, fmt.Errorf("%w：没有收到截图", domain.ErrInvalidHolding)
	}
	for _, img := range args.Images {
		if err := ValidateImportImage(img); err != nil {
			return domain.PortfolioImportPreview{}, err
		}
	}
	if s.config == nil || s.matcher == nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("portfolio import service is not configured")
	}
	aiConfig, err := s.config.GetAIConfig(ctx, args.UserID)
	if err != nil {
		return domain.PortfolioImportPreview{}, err
	}

	drafts, engine, warnings, err := s.recognize(ctx, args.Images, aiConfig, args.OnProgress)
	if err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	merged, mergeWarnings := mergeImportDrafts(drafts)
	warnings = append(warnings, mergeWarnings...)
	return s.buildPreview(ctx, merged, warnings, engine, args.TotalAmount, args.OnProgress), nil
}

// RunImportTask is the task-worker entry point: it reads the screenshot the
// upload parked in the store, recognizes it, and stores the preview under the
// same id so a page that was reloaded mid-recognition can still collect it.
//
// The id is returned as the task's result, which is how it reaches the page —
// the same field an analysis task uses for its run id.
func (s PortfolioImportService) RunImportTask(ctx context.Context, userID string, spec ImportTaskSpec, onProgress func(domain.AnalysisProgress)) (string, error) {
	if s.store == nil {
		return "", fmt.Errorf("portfolio import service has no import store")
	}
	images, err := s.store.Images(userID, spec.ImportID)
	if err != nil {
		return "", fmt.Errorf("%w：请重新上传截图", err)
	}
	// Minutes of work with an AI call in the middle, and nothing else on the box
	// records that it happened: without these lines the only way to explain a slow
	// import is to pair nginx timestamps against the provider's stderr.
	start := time.Now()
	total := 0
	for _, img := range images {
		total += len(img.Bytes)
	}
	log.Printf("portfolio import %s: start (%d chunk(s), %d bytes, %s)",
		spec.ImportID, len(images), total, images[0].ContentType)
	preview, err := s.ImportScreenshot(ctx, ImportPortfolioScreenshotArgs{
		UserID:      userID,
		Images:      images,
		TotalAmount: spec.TotalAmount,
		OnProgress:  onProgress,
	})
	if err != nil {
		log.Printf("portfolio import %s: failed after %s: %v", spec.ImportID, since(start), err)
		return "", err
	}
	// The preview is addressed by the import id, not by the random id buildPreview
	// minted: the page only ever learns the former.
	preview.ID = spec.ImportID
	if err := s.store.SavePreview(spec.ImportID, preview); err != nil {
		log.Printf("portfolio import %s: failed after %s: %v", spec.ImportID, since(start), err)
		return "", err
	}
	log.Printf("portfolio import %s: done in %s (engine=%s items=%d warnings=%d)",
		spec.ImportID, since(start), preview.Engine, len(preview.Items), len(preview.Warnings))
	return spec.ImportID, nil
}

// ImportTaskSpec is what a queued screenshot import needs to run. It mirrors
// task.PortfolioImportSpec; the application layer does not import the task
// package, and the task package does not import this one.
type ImportTaskSpec struct {
	ImportID    string
	TotalAmount float64
}

// recognize picks the reading path. Vision reads the layout directly, which is
// why it is preferred; OCR flattens the table into bare text lines and leaves
// the model guessing which amount belongs to which fund.
func (s PortfolioImportService) recognize(ctx context.Context, images []ImportImage, aiConfig domain.AIConfig, onProgress func(domain.AnalysisProgress)) ([]domain.ImportedHoldingDraft, string, []string, error) {
	warnings := []string{}
	// Whether the configured model can be shown a picture is the provider's own
	// answer, asked at its handshake — not something this layer guesses from the
	// provider name. It used to be `provider == openai_compatible`, which was a
	// stand-in for "has an image path at all" and went stale the moment ACP grew
	// one: on an ACP deployment that check sent every screenshot to OCR, which
	// flattens the table into bare text lines and leaves the model guessing which
	// amount belongs to which fund. A provider that truly cannot read images now
	// says so with domain.ErrAIImageUnsupported and the reader is told.
	canUseVision := s.vision != nil
	if !canUseVision {
		report(onProgress, domain.AnalysisProgress{Stage: domain.StageRecognize, Message: "正在用 OCR 读取截图"})
		drafts, err := s.recognizeEveryChunkWithOCR(ctx, images, aiConfig)
		if err != nil {
			return nil, "", nil, err
		}
		return drafts, domain.ImportEngineOCR, warnings, nil
	}

	// One budget for the whole import, spent chunk by chunk in order. Per-image
	// would multiply by however many pieces the client happened to cut, which is
	// a number the user never chose and cannot see.
	slices := make([]ImportImage, 0, maxImageSlices)
	truncated := false
	for _, img := range images {
		part, cut, err := SliceLongScreenshot(img, maxImageSlices-len(slices))
		if err != nil {
			return nil, "", nil, err
		}
		slices = append(slices, part...)
		if cut {
			truncated = true
			break
		}
	}
	if truncated {
		warnings = append(warnings, fmt.Sprintf("图片太长，只识别了前 %d 段，剩余部分请再传一次", maxImageSlices))
	}

	perSlice, sliceErrs := s.recognizeSlices(ctx, slices, aiConfig, onProgress)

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

	// Cancelled, or out of budget: OCR gets the same exhausted context and cannot
	// do better with it, and "去配置腾讯云 OCR" is the wrong thing to tell someone
	// whose import was cut short by a timeout or by their own cancel.
	if ctx.Err() != nil {
		return nil, "", nil, fmt.Errorf("截图识别失败：%w", lastErr)
	}

	// Two different situations wear the same clothes here, and only one of them
	// is a downgrade.
	//
	// A model that cannot be shown a picture at all leaves OCR as the only path,
	// so it runs — and says why, because "the amounts came from flattened text"
	// is the single most useful thing the reader can know while checking them.
	//
	// A model that tried and failed is the other one, and there OCR is a strictly
	// worse reading of the same screenshot. Handing it back unasked is how a
	// confidently wrong holdings list gets presented as a successful import: rows,
	// names, plausible totals, and nothing on screen saying where the numbers came
	// from. Failing is better — it is one tap from a retry, and the screenshot is
	// still on the server. `allow_fallback` is how someone says otherwise.
	unsupported := errors.Is(lastErr, domain.ErrAIImageUnsupported)
	if !unsupported && !s.ocrFallbackAllowed(ctx) {
		return nil, "", nil, fmt.Errorf("截图识别失败：%w", lastErr)
	}
	report(onProgress, domain.AnalysisProgress{Stage: domain.StageRecognize, Message: "视觉识别没成功，正在改用 OCR"})
	ocrDrafts, ocrErr := s.recognizeEveryChunkWithOCR(ctx, images, aiConfig)
	if ocrErr != nil {
		return nil, "", nil, fmt.Errorf("视觉识别失败（%v）；OCR 回退也失败：%w", lastErr, ocrErr)
	}
	note := "视觉识别失败，已回退到 OCR（金额来自扁平化文本，请逐行核对）"
	if unsupported {
		note = "当前模型不支持读取图片，已改用 OCR（金额来自扁平化文本，请逐行核对）"
	}
	return ocrDrafts, domain.ImportEngineOCR, append(warnings, note), nil
}

// ocrFallbackAllowed answers false whenever the setting cannot be read: an
// unreadable config is not consent, and the failure mode of guessing yes is a
// wrong holdings list that looks right.
func (s PortfolioImportService) ocrFallbackAllowed(ctx context.Context) bool {
	if s.config == nil {
		return false
	}
	cfg, err := s.config.GetOCRConfig(ctx)
	if err != nil {
		return false
	}
	return cfg.AllowFallback
}

// visionTimingsFor answers how long one slice and the whole pass may take, for
// the provider that is going to read them.
//
// One pair of numbers for every provider was a number sized for an HTTP request,
// applied to a transport that starts an operating-system process first.
func visionTimingsFor(config domain.AIConfig) (perSlice time.Duration, budget time.Duration) {
	if config.NormalizedProvider() == domain.AIProviderACP {
		return acpVisionSliceTimeout, acpVisionBudget
	}
	return visionSliceTimeout, visionBudget
}

// recognizeSlices reads every slice, at most visionSliceConcurrency at a time,
// and returns the drafts and the error per slice index.
//
// Each slice gets its own deadline so one unanswered upstream call costs one
// slice rather than the import, and the whole pass gets a budget so the handler
// answers before the browser stops listening. A slice that never got a turn is
// reported as a failure with a reason, not silently dropped — the caller turns
// each one into a 「第 N 段识别失败」 warning the user can act on.
func (s PortfolioImportService) recognizeSlices(ctx context.Context, slices []ImportImage, aiConfig domain.AIConfig, onProgress func(domain.AnalysisProgress)) ([][]domain.ImportedHoldingDraft, []error) {
	defaultPerSlice, defaultBudget := visionTimingsFor(aiConfig)
	budget := s.visionBudget
	if budget <= 0 {
		budget = defaultBudget
	}
	perSliceTimeout := s.sliceTimeout
	if perSliceTimeout <= 0 {
		perSliceTimeout = defaultPerSlice
	}

	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	drafts := make([][]domain.ImportedHoldingDraft, len(slices))
	errs := make([]error, len(slices))

	// Slices finish out of order, so progress counts how many are done rather
	// than which one is running: "3/11" is the honest version of that.
	//
	// The increment and the report are one step. Releasing the lock in between
	// let the worker that took 3 report before the worker that took 2, so the
	// line the user reads counted backwards and the final event was whichever
	// worker won the race rather than the last to finish — an import that
	// stopped at "4/5 段" and never filled. Serialising the callback costs a
	// mutex hold per slice against a read that takes up to 90 seconds.
	var doneMu sync.Mutex
	done := 0
	// The count and its emission stay inside one lock. Incrementing under the
	// lock and reporting outside it lets two finishers interleave — 4 and 5 are
	// assigned in order and published in the other one — so the last event the
	// client sees is "4/5" on an import that finished. A progress bar stuck one
	// short of the end is the exact failure this reporting was added to remove.
	//
	// It serialises the callback across at most four concurrent slices, which is
	// what a fan-out to an SSE channel costs anyway; the work being counted is a
	// multi-second model call.
	finished := func() {
		doneMu.Lock()
		defer doneMu.Unlock()
		done++
		report(onProgress, domain.AnalysisProgress{
			Stage:   domain.StageRecognize,
			Message: fmt.Sprintf("正在识别截图 %d/%d 段", done, len(slices)),
			Current: done,
			Total:   len(slices),
		})
	}
	report(onProgress, domain.AnalysisProgress{
		Stage:   domain.StageRecognize,
		Message: fmt.Sprintf("正在识别截图 0/%d 段", len(slices)),
		Total:   len(slices),
	})

	start := time.Now()
	sem := make(chan struct{}, visionSliceConcurrency)
	var wg sync.WaitGroup
	for i, slice := range slices {
		wg.Add(1)
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			// Out of budget before this slice even started. It is finished all
			// the same — as a failure — and has to be counted, or the progress
			// line stops short of the total and reads as a hang while the
			// import goes on to return its warnings.
			wg.Done()
			errs[i] = fmt.Errorf("识别超时：整体时间已用完（上限 %s），这一段没来得及识别", budget)
			finished()
			continue
		}
		go func(i int, slice ImportImage) {
			defer wg.Done()
			defer func() { <-sem }()
			defer finished()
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
	read := 0
	for i := range errs {
		if errs[i] == nil {
			read++
		}
	}
	log.Printf("portfolio import: vision read %d/%d slices in %s", read, len(slices), since(start))
	return drafts, errs
}

// report is the nil-safe progress call. Every caller has an optional callback and
// none of them should have to say so.
func report(onProgress func(domain.AnalysisProgress), p domain.AnalysisProgress) {
	if onProgress != nil {
		onProgress(p)
	}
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

// structureFailureReason does for the OCR path's AI call what sliceFailureReason
// does for a vision slice. It points at the AI service rather than at the
// picture: this deadline has nothing to do with how long the screenshot is, so
// "把截图裁短一些" would be the wrong advice here.
func structureFailureReason(err error, timeout time.Duration) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("识别超时：AI 抽取 %s 没有返回，请稍后重试，或检查 AI 服务是否可用", timeout)
	case errors.Is(err, context.Canceled):
		return errors.New("识别中断：AI 抽取被取消")
	}
	return fmt.Errorf("structure import text: %w", err)
}

// matchFailureReason says what to do about a lookup that did not land. Our own
// deadlines would otherwise reach a Chinese UI as "context deadline exceeded",
// which reads as a crash and suggests nothing; a search service's own error is
// passed through, because that text is the useful part.
func matchFailureReason(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "代码匹配超时，请手动填写代码"
	}
	return fmt.Sprintf("基金代码匹配失败: %v", err)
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
	return s.buildPreview(ctx, drafts, problems, domain.ImportEngineText, args.TotalAmount, nil), nil
}

func (s PortfolioImportService) resolveCandidates(ctx context.Context, name string) ([]domain.FundMatchCandidate, error) {
	if pureFundCodePattern.MatchString(name) {
		return []domain.FundMatchCandidate{{Code: name, Name: name, Source: "input", Confidence: 1}}, nil
	}
	return s.matcher.Match(ctx, name)
}

// recognizeEveryChunkWithOCR runs the OCR path over every chunk and concatenates
// the readings in order.
//
// Reading only the first chunk here would be the worst possible place to lose
// the rest: this path is reached when the model could not read the picture, so
// the reader is already being handed the weaker answer, and a weaker answer that
// is also four fifths missing looks exactly like a short holdings list.
func (s PortfolioImportService) recognizeEveryChunkWithOCR(ctx context.Context, images []ImportImage, aiConfig domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	drafts := []domain.ImportedHoldingDraft{}
	for i, img := range images {
		part, err := s.recognizeWithOCR(ctx, img, aiConfig)
		if err != nil {
			// One unreadable chunk is not a partial import: the rows it held would
			// be missing with nothing on screen to say so.
			return nil, fmt.Errorf("第 %d 块 OCR 失败：%w", i+1, err)
		}
		drafts = append(drafts, part...)
	}
	return drafts, nil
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
	startOCR := time.Now()
	lines, err := s.ocr.Recognize(ctx, RecognizeImageArgs{Image: img, Config: ocrConfig})
	if err != nil {
		log.Printf("portfolio import: ocr failed after %s: %v", since(startOCR), err)
		return nil, fmt.Errorf("ocr recognize: %w", err)
	}
	log.Printf("portfolio import: ocr read %d lines in %s", len(lines), since(startOCR))

	timeout := s.structureTimeout
	if timeout <= 0 {
		timeout = ocrStructureTimeout
	}
	structureCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	startAI := time.Now()
	drafts, err := s.structurer.Structure(structureCtx, strings.Join(lines, "\n"), aiConfig)
	if err != nil {
		log.Printf("portfolio import: ai structuring failed after %s: %v", since(startAI), err)
		return nil, structureFailureReason(err, timeout)
	}
	log.Printf("portfolio import: ai structured %d holdings in %s", len(drafts), since(startAI))
	return drafts, nil
}

// since is the one rounding rule for every duration these logs report:
// milliseconds, because a leg measured in minutes reads no better with the
// nanoseconds attached.
func since(start time.Time) time.Duration {
	return time.Since(start).Round(time.Millisecond)
}

func (s PortfolioImportService) buildPreview(ctx context.Context, drafts []domain.ImportedHoldingDraft, warnings []string, engine string, declaredTotal float64, onProgress func(domain.AnalysisProgress)) domain.PortfolioImportPreview {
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
		preview.Items = append(preview.Items, domain.ImportedHoldingPreview{
			Name:          name,
			Amount:        draft.Amount,
			YesterdayGain: draft.YesterdayGain,
			HoldingGain:   draft.HoldingGain,
			Candidates:    []domain.FundMatchCandidate{},
			Warnings:      []string{},
		})
	}
	if nameless > 0 {
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("有 %d 行未识别到名称，已忽略", nameless))
	}
	s.fillCandidates(ctx, preview.Items, onProgress)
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

// fillCandidates looks every recognized name up and fills in the code it should
// map to, at most matchConcurrency at a time and no longer than the budget.
//
// This was the second half of the timeout the user reported. Recognition had its
// own budget; the lookups did not, and they ran one after another — one
// EastMoney search per holding, ten seconds each in the worst case, added on top
// of a recognition pass that had already used its whole allowance. A row whose
// lookup does not land is not a failure: it keeps its name and amount and asks
// for the code, which the preview already knows how to show.
func (s PortfolioImportService) fillCandidates(ctx context.Context, items []domain.ImportedHoldingPreview, onProgress func(domain.AnalysisProgress)) {
	if len(items) == 0 {
		return
	}
	budget := s.matchBudget
	if budget <= 0 {
		budget = matchBudget
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	// One step, for the reason spelled out in recognizeSlices: lookups also
	// finish out of order, and a count reported outside the lock arrives out of
	// order with it.
	var doneMu sync.Mutex
	done := 0
	finished := func() {
		doneMu.Lock()
		defer doneMu.Unlock()
		done++
		report(onProgress, domain.AnalysisProgress{
			Stage:   domain.StageMatch,
			Message: fmt.Sprintf("正在匹配基金代码 %d/%d", done, len(items)),
			Current: done,
			Total:   len(items),
		})
	}

	sem := make(chan struct{}, matchConcurrency)
	var wg sync.WaitGroup
	for i := range items {
		wg.Add(1)
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			// Counted like the slices above: this lookup is over, and leaving
			// it out would park the count below the total.
			wg.Done()
			items[i].Warnings = append(items[i].Warnings, "代码匹配超时，请手动填写代码")
			finished()
			continue
		}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			defer finished()
			matchCtx, cancelMatch := context.WithTimeout(ctx, matchTimeout)
			defer cancelMatch()
			candidates, err := s.resolveCandidates(matchCtx, items[i].Name)
			if err != nil {
				items[i].Warnings = append(items[i].Warnings, matchFailureReason(err))
				return
			}
			items[i].Candidates = candidates
			if len(candidates) > 0 {
				items[i].RecommendedCode = candidates[0].Code
				items[i].MatchConfidence = candidates[0].Confidence
			}
		}(i)
	}
	wg.Wait()
}

// ValidateImportImage is checked twice on purpose: at the upload, so a wrong
// format is a 400 the user can act on immediately, and again in the worker, which
// is the only place that knows the bytes were not swapped in between.
func ValidateImportImage(image ImportImage) error {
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
