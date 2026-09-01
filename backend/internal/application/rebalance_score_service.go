package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// RebalanceTargetSource reads the targets this account has been advised
// (repository.RecommendationRepository).
//
// Its own narrow interface rather than a method on RecommendationRepo: that one
// is implemented by every fake in the rebalance tests, and widening it to add a
// read nothing else needs would break all of them for no reason.
type RebalanceTargetSource interface {
	ListTargetsSince(ctx context.Context, userID string, since time.Time, limit int) ([]repository.RebalanceTargetRow, error)
}

// RebalanceNavHistory yields a fund's cumulative net value history, oldest first
// (marketdata.CachingFundNavHistory).
type RebalanceNavHistory interface {
	FundNavHistory(ctx context.Context, code string) ([]domain.FundNetValuePoint, error)
}

const (
	// DefaultRebalanceWindowDays is how far back the scorecard looks by default.
	DefaultRebalanceWindowDays = 180
	// maxRebalanceWindowDays bounds it. Every code in the window costs one net
	// value history read; past this the page stops being a page load.
	maxRebalanceWindowDays = 730
	// maxRebalanceTargets bounds the scan for the same reason.
	maxRebalanceTargets = 500
	// DefaultRebalanceHorizonDays is the evaluation window in trading bars, matching
	// the default a structured verdict gets. The two scorecards are read side by
	// side, and a different window would make them look like they disagree when
	// they are answering different questions.
	DefaultRebalanceHorizonDays = 20
	// maxRebalanceHorizonDays is about a year of trading. Past that the answer is
	// dominated by the market rather than by the advice.
	maxRebalanceHorizonDays = 250
)

type RebalanceScoreServiceArgs struct {
	Targets RebalanceTargetSource
	Nav     RebalanceNavHistory
	// Index is the broad market's daily closes, so each settled target can be read
	// against what holding the market would have done over the same days.
	// Optional: without it the excess column is absent rather than zero.
	Index IndexCloseSource // optional
	Now   func() time.Time
}

// RebalanceScoreService settles past 调仓建议 against what the prices did.
type RebalanceScoreService struct {
	targets RebalanceTargetSource
	nav     RebalanceNavHistory
	index   IndexCloseSource
	now     func() time.Time
}

func NewRebalanceScoreService(args RebalanceScoreServiceArgs) *RebalanceScoreService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &RebalanceScoreService{targets: args.Targets, nav: args.Nav, index: args.Index, now: now}
}

type RebalanceScorecardArgs struct {
	WindowDays  int
	HorizonDays int
}

// RebalanceScorecardResult is the scorecard plus the rows behind it.
type RebalanceScorecardResult struct {
	WindowDays  int                             `json:"window_days"`
	HorizonDays int                             `json:"horizon_days"`
	Scorecard   domain.RebalanceScorecard       `json:"scorecard"`
	Outcomes    []domain.RebalanceTargetOutcome `json:"outcomes"`
	// Skipped is every target that produced no outcome, each with a reason.
	// Dropping them silently would shrink the denominator without saying so.
	Skipped []domain.RebalanceTargetSkip `json:"skipped"`
}

// Scorecard settles every target in the window against what the price did.
func (s *RebalanceScoreService) Scorecard(ctx context.Context, userID string, args RebalanceScorecardArgs) (RebalanceScorecardResult, error) {
	window, err := normalizeRebalanceWindow(args.WindowDays)
	if err != nil {
		return RebalanceScorecardResult{}, err
	}
	horizon, err := normalizeRebalanceHorizon(args.HorizonDays)
	if err != nil {
		return RebalanceScorecardResult{}, err
	}
	rows, err := s.targets.ListTargetsSince(ctx, userID, s.now().AddDate(0, 0, -window), maxRebalanceTargets)
	if err != nil {
		return RebalanceScorecardResult{}, err
	}

	result := RebalanceScorecardResult{
		WindowDays: window, HorizonDays: horizon,
		Outcomes: []domain.RebalanceTargetOutcome{},
		Skipped:  []domain.RebalanceTargetSkip{},
	}
	// One net value history per code, not per target: the same fund is advised in
	// every weekly run, and each of those would otherwise be its own upstream read.
	seriesByCode := map[string][]domain.FundNetValuePoint{}
	failedCodes := map[string]struct{}{}

	// One index read for the whole card, best-effort: a comparison that cannot be
	// made leaves the excess column absent on every row, which the caveat explains,
	// rather than failing a scorecard that is otherwise complete.
	indexCloses := loadScorecardIndex(ctx, s.index)

	for _, row := range rows {
		outcome, skip := s.settle(ctx, row, horizon, indexCloses, seriesByCode, failedCodes)
		if skip != nil {
			result.Skipped = append(result.Skipped, *skip)
			continue
		}
		result.Outcomes = append(result.Outcomes, *outcome)
	}
	result.Scorecard = domain.SummarizeRebalanceTargets(result.Outcomes, result.Skipped)
	// Same disclosure as the judgement scorecard: the read is capped and ordered
	// newest first, so past the cap these counts are about the rows that were
	// read rather than the window that was asked for.
	if len(rows) >= maxRebalanceTargets {
		result.Scorecard = result.Scorecard.NoteScanCap(maxRebalanceTargets)
	}
	return result, nil
}

// TrackRecord is the account's settled advice, compressed to what the rebalance
// prompt can act on, or nil when there is not enough of it yet.
//
// Deliberately the same window and horizon as the scorecard page defaults: the
// two are read against each other, and a record that quietly measured a
// different period would look like the page was lying. It also means a user who
// has opened the page pays nothing extra here — both walk the same cached net
// value histories.
func (s *RebalanceScoreService) TrackRecord(ctx context.Context, userID string) (*domain.RebalanceTrackRecord, error) {
	result, err := s.Scorecard(ctx, userID, RebalanceScorecardArgs{})
	if err != nil {
		return nil, err
	}
	return domain.BuildRebalanceTrackRecord(result.WindowDays, result.HorizonDays, result.Scorecard), nil
}

// settle returns either an outcome or the reason there isn't one, never both.
func (s *RebalanceScoreService) settle(
	ctx context.Context, row repository.RebalanceTargetRow, horizon int,
	indexCloses []domain.IndexClose,
	seriesByCode map[string][]domain.FundNetValuePoint, failedCodes map[string]struct{},
) (*domain.RebalanceTargetOutcome, *domain.RebalanceTargetSkip) {
	direction := domain.RebalanceDirectionFlat
	if row.CurrentWeight != nil {
		direction = domain.RebalanceDirectionOf(*row.CurrentWeight, row.TargetWeight)
	}
	skip := func(kind domain.RebalanceSkipKind, reason string) *domain.RebalanceTargetSkip {
		return &domain.RebalanceTargetSkip{
			RunID: row.RunID, Code: row.Code, Name: row.Name,
			Direction: direction, Kind: kind, Reason: reason,
		}
	}
	if !row.Validated {
		return nil, skip(domain.RebalanceSkipNotValidated, "该标的未通过校验，已转为观察项，本次没有调仓")
	}
	if row.CurrentWeight == nil {
		return nil, skip(domain.RebalanceSkipNoCurrentWeight, "没有记录当时的持仓比例，判断不出这个目标是加仓还是减仓")
	}
	// A kept weight is excluded before any upstream work: it is never scored, so
	// fetching a history for it would be a request spent on nothing.
	if !direction.Directional() {
		return nil, skip(domain.RebalanceSkipNotDirectional, "目标仓位与当时持仓一致，没有方向，不计入准确率")
	}

	// The entry bar comes from when the run finished, not from the day the quote
	// it was built on belonged to. A fund's net value for a day publishes that
	// night, so entering on the quote's day would buy at a price nobody could
	// transact at and hand every target a free day of return — and past the
	// subscription cutoff the run's own day is that same free day, which is what
	// domain.EntryBarDate rolls forward.
	entryDate := domain.EntryBarDate(row.RunAt, marketLocation())
	if entryDate == "" {
		return nil, skip(domain.RebalanceSkipNoEntryDate, "这条建议没有记录生成日期，无法定位入场 bar")
	}

	series, cached := seriesByCode[row.Code]
	if !cached {
		if _, failed := failedCodes[row.Code]; failed {
			return nil, skip(domain.RebalanceSkipNavUnavailable, "净值历史暂时取不到，本次无法评估")
		}
		fetched, err := s.nav.FundNavHistory(ctx, row.Code)
		if err != nil {
			failedCodes[row.Code] = struct{}{}
			return nil, skip(domain.RebalanceSkipNavUnavailable, "净值历史暂时取不到，本次无法评估")
		}
		seriesByCode[row.Code] = fetched
		series = fetched
	}

	entry, eval, err := domain.EvalBarAfter(series, entryDate, horizon)
	switch {
	case errors.Is(err, domain.ErrBacktestNotDue):
		return nil, skip(domain.RebalanceSkipNotDue,
			fmt.Sprintf("还不到评估时点（%s 生成，需满 %d 个交易日）", entryDate, horizon))
	case err != nil:
		return nil, skip(domain.RebalanceSkipNavUnavailable,
			fmt.Sprintf("净值序列中定位不到生成日 %s，无法评估", entryDate))
	}
	returnPct, ok := domain.ReturnPctBetween(entry.NetValue, eval.NetValue)
	if !ok {
		return nil, skip(domain.RebalanceSkipNavUnavailable, "净值数据异常（非正数），无法计算收益")
	}

	outcome := &domain.RebalanceTargetOutcome{
		RunID: row.RunID, PortfolioID: row.PortfolioID, Code: row.Code, Name: row.Name,
		Direction: direction, CurrentWeight: *row.CurrentWeight, TargetWeight: row.TargetWeight,
		Confidence: row.Confidence, HorizonDays: horizon,
		EntryTradeDate: entry.Date, EntryNav: entry.NetValue,
		EvalTradeDate: eval.Date, EvalNav: eval.NetValue,
		ReturnPct: returnPct, Correct: domain.ScoreRebalanceTarget(direction, returnPct),
	}
	if market, excess, ok := domain.ExcessOver(returnPct, indexCloses, entry.Date, eval.Date); ok {
		outcome.MarketReturnPct, outcome.ExcessReturnPct = &market, &excess
	}
	return outcome, nil
}

func normalizeRebalanceWindow(windowDays int) (int, error) {
	if windowDays == 0 {
		return DefaultRebalanceWindowDays, nil
	}
	if windowDays < 0 || windowDays > maxRebalanceWindowDays {
		return 0, fmt.Errorf("%w：统计窗口需在 1-%d 天之间", domain.ErrInvalidBacktest, maxRebalanceWindowDays)
	}
	return windowDays, nil
}

func normalizeRebalanceHorizon(horizonDays int) (int, error) {
	if horizonDays == 0 {
		return DefaultRebalanceHorizonDays, nil
	}
	if horizonDays < 0 || horizonDays > maxRebalanceHorizonDays {
		return 0, fmt.Errorf("%w：评估周期需在 1-%d 个交易日之间", domain.ErrInvalidBacktest, maxRebalanceHorizonDays)
	}
	return horizonDays, nil
}
