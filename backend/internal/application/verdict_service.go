package application

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// VerdictGenerator turns one analysis into structured judgements
// (ai.VerdictStructurer).
type VerdictGenerator interface {
	Verdicts(ctx context.Context, analysis domain.PortfolioAnalysis, record *domain.VerdictTrackRecord, config domain.AIConfig) ([]domain.VerdictDraft, error)
}

// VerdictStore persists judgements and their settlements
// (repository.VerdictRepository).
type VerdictStore interface {
	ReplaceForRun(ctx context.Context, userID, runID string, verdicts []domain.Verdict) error
	ListByRun(ctx context.Context, userID, runID string) ([]domain.Verdict, error)
	ListSince(ctx context.Context, userID string, since time.Time, limit int) ([]domain.Verdict, error)
	ListByCode(ctx context.Context, userID, code string, limit int) ([]domain.Verdict, error)
	UpsertOutcome(ctx context.Context, outcome repository.VerdictOutcomeRow) error
}

// VerdictNavHistory yields a fund's cumulative net value history, oldest first
// (marketdata.CachingFundNavHistory).
type VerdictNavHistory interface {
	FundNavHistory(ctx context.Context, code string) ([]domain.FundNetValuePoint, error)
}

const (
	// DefaultScorecardWindowDays is how far back the scorecard looks by default.
	DefaultScorecardWindowDays = 180
	// maxScorecardWindowDays bounds it. Every verdict in the window costs one net
	// value history read; beyond this the page stops being a page load.
	maxScorecardWindowDays = 730
	// maxScorecardVerdicts bounds the scan for the same reason.
	maxScorecardVerdicts = 500
)

type VerdictServiceArgs struct {
	Store     VerdictStore
	Generator VerdictGenerator
	Nav       VerdictNavHistory
	// Index is the broad market's daily closes, so each settled judgement can be
	// read against what holding the market would have done over the same days.
	// Optional: without it the excess column is absent rather than zero.
	Index IndexCloseSource // optional
	Now   func() time.Time
}

type VerdictService struct {
	store     VerdictStore
	generator VerdictGenerator
	nav       VerdictNavHistory
	index     IndexCloseSource
	now       func() time.Time
}

func NewVerdictService(args VerdictServiceArgs) *VerdictService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &VerdictService{store: args.Store, generator: args.Generator, nav: args.Nav, index: args.Index, now: now}
}

// RecordForRun asks the model to compress one analysis into judgements and
// stores them.
//
// It returns warnings rather than errors for everything short of a total
// failure. The report is the primary product and it is already written by the
// time this runs; letting a JSON parse failure or a flaky second call fail the
// whole analysis would trade the thing the user asked for against the thing
// that makes it scoreable later.
func (s *VerdictService) RecordForRun(ctx context.Context, userID, runID string, analysis domain.PortfolioAnalysis, config domain.AIConfig) []string {
	if s == nil || s.store == nil || s.generator == nil {
		return nil
	}
	// How the earlier judgements actually turned out, so the model calibrates its
	// confidence against its own record instead of assigning it from scratch every
	// week. Best-effort and bounded: settling walks one net value history per code,
	// and the judgements this call exists to write must not wait on a hint. A
	// failure leaves the record absent, which is the state where the prompt says
	// nothing about history.
	recordCtx, cancelRecord := context.WithTimeout(ctx, verdictTrackRecordBudget)
	record, recordErr := s.TrackRecord(recordCtx, userID)
	cancelRecord()
	if recordErr != nil {
		log.Printf("verdict track record for %s: %v", userID, recordErr)
		record = nil
	}

	drafts, err := s.generator.Verdicts(ctx, analysis, record, config)
	if err != nil {
		return []string{"结构化判断生成失败，本次报告不带可对账的判断：" + err.Error()}
	}

	warnings := []string{}
	// 累计净值, matching the basis the settlement divides on. It is a snapshot for
	// display and for spotting an upstream restatement — the settlement itself
	// reads both ends out of the same series, so a missing snapshot here does not
	// stop this verdict from being scored.
	navByCode := map[string]float64{}
	for _, holding := range analysis.Holdings {
		if nav, _, ok := entryNavFromQuote(holding.Quote); ok {
			navByCode[holding.Code] = nav
		}
	}
	// The verdict date is the market's calendar day, not the server's: a run at
	// 23:30 UTC is the next trading day in Shanghai, and anchoring the evaluation
	// window to the wrong day shifts every settlement by one bar.
	verdictDate := s.now().In(marketLocation()).Format("2006-01-02")

	seen := map[string]struct{}{}
	verdicts := make([]domain.Verdict, 0, len(drafts))
	for _, draft := range drafts {
		normalized, err := domain.NormalizeVerdictDraft(draft)
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		if _, duplicate := seen[normalized.Code]; duplicate {
			warnings = append(warnings, fmt.Sprintf("%s 有多条结构化判断，只保留第一条", normalized.Code))
			continue
		}
		seen[normalized.Code] = struct{}{}
		if normalized.KeyAssumption == "" {
			// Not fatal, but worth saying: without it a wrong call cannot be
			// reviewed for what it actually got wrong.
			warnings = append(warnings, fmt.Sprintf("%s 的判断缺少关键假设，事后无法复盘它错在哪", normalized.Code))
		}
		verdicts = append(verdicts, domain.Verdict{
			RunID: runID, Code: normalized.Code, Name: normalized.Name,
			Action: normalized.Action, Confidence: normalized.Confidence,
			HorizonDays: normalized.HorizonDays, KeyAssumption: normalized.KeyAssumption,
			Rationale: normalized.Rationale, NavAtVerdict: navByCode[normalized.Code], VerdictDate: verdictDate,
			CreatedAt: s.now(),
		})
	}
	if len(verdicts) == 0 {
		return append(warnings, "本次没有产出任何可用的结构化判断")
	}
	if err := s.store.ReplaceForRun(ctx, userID, runID, verdicts); err != nil {
		return append(warnings, "结构化判断保存失败："+err.Error())
	}
	return warnings
}

// verdictTrackRecordBudget bounds the settlement of past judgements. It walks one
// net value history per distinct code; running out costs the calibration, not the
// judgements.
const verdictTrackRecordBudget = 45 * time.Second

// TrackRecord is this account's settled judgement history, compressed to what the
// structuring prompt can act on, or nil when there is not enough of it yet.
//
// Deliberately the same window as the scorecard page default: the two are read
// against each other, and a record that quietly measured a different period would
// look like the page was lying.
func (s *VerdictService) TrackRecord(ctx context.Context, userID string) (*domain.VerdictTrackRecord, error) {
	result, err := s.Scorecard(ctx, userID, DefaultScorecardWindowDays)
	if err != nil {
		return nil, err
	}
	return domain.BuildVerdictTrackRecord(result.WindowDays, result.Scorecard), nil
}

// ListByRun returns one analysis's judgements, actionable ones first.
func (s *VerdictService) ListByRun(ctx context.Context, userID, runID string) ([]domain.Verdict, error) {
	verdicts, err := s.store.ListByRun(ctx, userID, runID)
	if err != nil {
		return nil, err
	}
	domain.SortVerdicts(verdicts)
	return verdicts, nil
}

// ListByCode returns one asset's judgement history, newest first.
func (s *VerdictService) ListByCode(ctx context.Context, userID, code string, limit int) ([]domain.Verdict, error) {
	return s.store.ListByCode(ctx, userID, code, limit)
}

// VerdictScorecardResult is the scorecard plus the settled rows behind it.
type VerdictScorecardResult struct {
	WindowDays int                     `json:"window_days"`
	Scorecard  domain.VerdictScorecard `json:"scorecard"`
	Outcomes   []domain.VerdictOutcome `json:"outcomes"`
	// Skipped is every verdict that produced no outcome, each with a reason.
	// Dropping them silently would shrink the denominator without saying so.
	Skipped []domain.VerdictSkip `json:"skipped"`
}

// Scorecard settles every verdict in the window against what the price did.
func (s *VerdictService) Scorecard(ctx context.Context, userID string, windowDays int) (VerdictScorecardResult, error) {
	window, err := normalizeScorecardWindow(windowDays)
	if err != nil {
		return VerdictScorecardResult{}, err
	}
	since := s.now().AddDate(0, 0, -window)
	verdicts, err := s.store.ListSince(ctx, userID, since, maxScorecardVerdicts)
	if err != nil {
		return VerdictScorecardResult{}, err
	}

	result := VerdictScorecardResult{
		WindowDays: window,
		Outcomes:   []domain.VerdictOutcome{},
		Skipped:    []domain.VerdictSkip{},
	}
	// One net value history per code, not per verdict: the same fund is judged in
	// every weekly run, and each of those would otherwise be its own upstream read.
	seriesByCode := map[string][]domain.FundNetValuePoint{}
	failedCodes := map[string]struct{}{}

	// One index read for the whole card; see loadScorecardIndex for why a failure
	// here costs the excess column rather than the scorecard.
	indexCloses := loadScorecardIndex(ctx, s.index)

	for _, verdict := range verdicts {
		outcome, skip := s.settle(ctx, userID, verdict, indexCloses, seriesByCode, failedCodes)
		if skip != nil {
			result.Skipped = append(result.Skipped, *skip)
			continue
		}
		result.Outcomes = append(result.Outcomes, *outcome)
	}
	result.Scorecard = domain.SummarizeVerdicts(result.Outcomes, result.Skipped)
	// The read is capped and ordered newest first, while the window runs to two
	// years: past the cap the counts describe the rows that were read, not the
	// window that was asked for, and the page has to say so.
	if len(verdicts) >= maxScorecardVerdicts {
		result.Scorecard = result.Scorecard.NoteScanCap(maxScorecardVerdicts)
	}
	return result, nil
}

// settle returns either an outcome or the reason there isn't one, never both.
func (s *VerdictService) settle(
	ctx context.Context, userID string, verdict domain.Verdict,
	indexCloses []domain.IndexClose,
	seriesByCode map[string][]domain.FundNetValuePoint, failedCodes map[string]struct{},
) (*domain.VerdictOutcome, *domain.VerdictSkip) {
	skip := func(kind domain.VerdictSkipKind, reason string) *domain.VerdictSkip {
		return &domain.VerdictSkip{
			VerdictID: verdict.ID, Code: verdict.Code, Name: verdict.Name,
			Action: verdict.Action, Kind: kind, Reason: reason,
		}
	}
	// hold and watch are excluded before any upstream work: they are never scored,
	// so fetching a history for them would be a request spent on nothing.
	if !verdict.Action.Directional() {
		return nil, skip(domain.VerdictSkipNotDirectional,
			fmt.Sprintf("%s 没有方向，不计入准确率", verdict.Action.Label()))
	}
	// The entry bar comes from when the judgement was written, because that is the
	// only field that knows whether the market was still open: past the
	// subscription cutoff the order is confirmed at the next day's net value, and
	// scoring it at this day's grades the call on a move it already knew about.
	// verdict_date stays the day it was made — that is what the page shows, and it
	// is the fallback for rows written before the timestamp was consulted here.
	entryDate := domain.EntryBarDate(verdict.CreatedAt, marketLocation())
	if entryDate == "" {
		entryDate = verdict.VerdictDate
	}
	if entryDate == "" {
		return nil, skip(domain.VerdictSkipNoEntryNav, "判断当时未记录交易日，无法定位入场 bar")
	}

	series, cached := seriesByCode[verdict.Code]
	if !cached {
		if _, failed := failedCodes[verdict.Code]; failed {
			return nil, skip(domain.VerdictSkipNavUnavailable, "净值历史暂时取不到，本次无法评估")
		}
		fetched, err := s.nav.FundNavHistory(ctx, verdict.Code)
		if err != nil {
			failedCodes[verdict.Code] = struct{}{}
			return nil, skip(domain.VerdictSkipNavUnavailable, "净值历史暂时取不到，本次无法评估")
		}
		seriesByCode[verdict.Code] = fetched
		series = fetched
	}

	entry, eval, err := domain.EvalBarAfter(series, entryDate, verdict.HorizonDays)
	switch {
	case errors.Is(err, domain.ErrBacktestNotDue):
		return nil, skip(domain.VerdictSkipNotDue,
			fmt.Sprintf("还不到评估时点（%s 判断，需满 %d 个交易日）", verdict.VerdictDate, verdict.HorizonDays))
	case err != nil:
		return nil, skip(domain.VerdictSkipNavUnavailable,
			fmt.Sprintf("净值序列中定位不到入场日 %s，无法评估", entryDate))
	}
	returnPct, ok := domain.ReturnPctBetween(entry.NetValue, eval.NetValue)
	if !ok {
		return nil, skip(domain.VerdictSkipNavUnavailable, "净值数据异常（非正数），无法计算收益")
	}

	outcome := domain.VerdictOutcome{
		VerdictID: verdict.ID, RunID: verdict.RunID, Code: verdict.Code, Name: verdict.Name,
		Action: verdict.Action, Confidence: verdict.Confidence, HorizonDays: verdict.HorizonDays,
		EntryTradeDate: entry.Date, EntryNav: entry.NetValue,
		EvalTradeDate: eval.Date, EvalNav: eval.NetValue,
		ReturnPct: returnPct, Correct: domain.ScoreVerdict(verdict.Action, returnPct),
	}
	if market, excess, ok := domain.ExcessOver(returnPct, indexCloses, entry.Date, eval.Date); ok {
		outcome.MarketReturnPct, outcome.ExcessReturnPct = &market, &excess
	}
	if err := s.store.UpsertOutcome(ctx, repository.VerdictOutcomeRow{
		VerdictID: outcome.VerdictID, UserID: userID,
		EntryTradeDate: outcome.EntryTradeDate, EntryNav: outcome.EntryNav,
		EvalTradeDate: outcome.EvalTradeDate, EvalNav: outcome.EvalNav,
		ReturnPct: outcome.ReturnPct, Correct: outcome.Correct, ComputedAt: s.now(),
	}); err != nil {
		// The number is computed and correct; only the durable copy failed.
		// Discarding the answer over a write error would be the worse outcome.
		log.Printf("verdict outcome upsert failed: verdict=%s: %v", outcome.VerdictID, err)
	}
	return &outcome, nil
}

func normalizeScorecardWindow(windowDays int) (int, error) {
	if windowDays == 0 {
		return DefaultScorecardWindowDays, nil
	}
	if windowDays < 0 || windowDays > maxScorecardWindowDays {
		return 0, fmt.Errorf("%w：统计窗口需在 1-%d 天之间", domain.ErrInvalidBacktest, maxScorecardWindowDays)
	}
	return windowDays, nil
}

// codeScoreSampleFloor is how many settled calls it takes before an average return
// is published for a single code.
//
// One code is judged a handful of times, not a hundred. An average over two calls
// is a number that looks like a measurement and is really an anecdote; the counts
// beside it (对 2 / 错 1) carry the same information without pretending otherwise.
const codeScoreSampleFloor = 5

// maxCodeVerdicts bounds the scan. Every settled judgement is read from one shared
// net value history, so the cost here is the scan, not the upstream.
const maxCodeVerdicts = 50

// VerdictCodeScore is how this analysis has done on one code.
//
// Deliberately counts rather than a percentage: the global scorecard hides a ratio
// under five samples for good reason, and a single code almost never clears that
// bar. 对 2 / 错 3 is honest at any sample size; "40% 准确率" over five calls is not.
type VerdictCodeScore struct {
	// Total is every judgement on the code, whatever became of it — the
	// denominator the counts below have to be read against.
	Total int `json:"total"`
	// Scored is the directional judgements that could be settled.
	Scored       int `json:"scored"`
	CorrectCount int `json:"correct_count"`
	WrongCount   int `json:"wrong_count"`
	// FlatCount is settled calls where the price did not move at all, which is
	// neither right nor wrong — see domain.ScoreVerdict.
	FlatCount int `json:"flat_count"`
	// NotDirectional is 维持/观察: never scored, and not misses.
	NotDirectional int `json:"not_directional"`
	// PendingCount is judgements whose horizon has not elapsed. Reported apart so a
	// young analysis does not read as a bad one.
	PendingCount int `json:"pending_count"`
	// UnscorableCount is judgements with no usable entry or history. Neither a hit
	// nor a miss, and not the same as pending.
	UnscorableCount int `json:"unscorable_count"`
	// AvgReturnPct is nil below codeScoreSampleFloor settled calls.
	AvgReturnPct *float64 `json:"avg_return_pct,omitempty"`
	// AvgExcessReturnPct is that average with the broad index's own move over the
	// same windows taken out, and ExcessComparedCount is its denominator — which
	// is not always Scored, because the comparison needs an index bar at both
	// ends. Held to the same sample floor for the same reason.
	//
	// "有没有比直接拿着大盘更好" is the question 我在它上面判对过几次 is really being
	// asked, and a run of adds through a rising quarter answers the raw one on its
	// own.
	AvgExcessReturnPct  *float64 `json:"avg_excess_return_pct,omitempty"`
	ExcessComparedCount int      `json:"excess_compared_count"`
	// ScanTruncated reports that the read hit maxCodeVerdicts, so Total is the
	// rows that were read rather than everything ever judged about this code.
	ScanTruncated bool `json:"scan_truncated"`
	// ScanLimit is that cap, so the reader can see the size of the bite.
	ScanLimit int `json:"scan_limit,omitempty"`
	// Outcomes is the settlement per judgement, newest first as the store returns
	// them, so a timeline can label its own rows.
	Outcomes []domain.VerdictOutcome `json:"outcomes"`
}

// ScoreByCode settles every judgement this account has made about one code.
//
// The account-wide scorecard cannot answer "has this analysis been right about the
// thing I am looking at", which is the question anyone actually has while reading a
// holding's page. It reuses the same settlement path, so the two can never disagree
// about what counts as correct.
func (s *VerdictService) ScoreByCode(ctx context.Context, userID, code string) (VerdictCodeScore, error) {
	normalized := domain.NormalizeCode(code)
	if normalized == "" {
		return VerdictCodeScore{Outcomes: []domain.VerdictOutcome{}}, nil
	}
	verdicts, err := s.store.ListByCode(ctx, userID, normalized, maxCodeVerdicts)
	if err != nil {
		return VerdictCodeScore{}, err
	}

	score := VerdictCodeScore{Total: len(verdicts), Outcomes: []domain.VerdictOutcome{}}
	// Filling the scan means Total describes the rows that were read, not the
	// history — the same disclosure the account-wide card makes.
	if len(verdicts) >= maxCodeVerdicts {
		score.ScanTruncated, score.ScanLimit = true, maxCodeVerdicts
	}
	// The same market comparison the account-wide card makes: "has this analysis
	// been right about the thing I am looking at" is worth as little as the global
	// hit rate if a rising market answers it.
	indexCloses := loadScorecardIndex(ctx, s.index)
	seriesByCode := map[string][]domain.FundNetValuePoint{}
	failedCodes := map[string]struct{}{}
	var returnSum, excessSum float64

	for _, verdict := range verdicts {
		outcome, skip := s.settle(ctx, userID, verdict, indexCloses, seriesByCode, failedCodes)
		if skip != nil {
			switch skip.Kind {
			case domain.VerdictSkipNotDirectional:
				score.NotDirectional++
			case domain.VerdictSkipNotDue:
				score.PendingCount++
			default:
				score.UnscorableCount++
			}
			continue
		}
		score.Scored++
		returnSum += outcome.ReturnPct
		if outcome.ExcessReturnPct != nil {
			score.ExcessComparedCount++
			excessSum += *outcome.ExcessReturnPct
		}
		switch {
		case outcome.Correct == nil:
			score.FlatCount++
		case *outcome.Correct:
			score.CorrectCount++
		default:
			score.WrongCount++
		}
		score.Outcomes = append(score.Outcomes, *outcome)
	}
	if score.Scored >= codeScoreSampleFloor {
		avg := returnSum / float64(score.Scored)
		score.AvgReturnPct = &avg
	}
	// Its own denominator, not Scored: averaging the gaps in as zeros would drag
	// the excess toward the market exactly where the comparison is missing.
	if score.ExcessComparedCount >= codeScoreSampleFloor {
		avgExcess := excessSum / float64(score.ExcessComparedCount)
		score.AvgExcessReturnPct = &avgExcess
	}
	return score, nil
}
