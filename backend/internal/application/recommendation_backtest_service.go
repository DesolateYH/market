package application

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// BacktestRunSource reads one industry recommendation run with its picks
// (repository.IndustryRunRepository).
type BacktestRunSource interface {
	Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error)
}

// BacktestNavHistory yields a fund's whole daily net value history, oldest
// first, on the 累计净值 basis (marketdata.CachingFundNavHistory).
type BacktestNavHistory interface {
	FundNavHistory(ctx context.Context, code string) ([]domain.FundNetValuePoint, error)
}

// BacktestOutcomeStore keeps the computed measurements
// (repository.RecommendationOutcomeRepository).
type BacktestOutcomeStore interface {
	Upsert(ctx context.Context, o repository.RecommendationOutcome) error
}

const (
	// DefaultBacktestHorizonDays is the window asked for when none is given:
	// roughly six weeks of trading, long enough that a single day's noise does not
	// decide the verdict.
	DefaultBacktestHorizonDays = 30
	// maxBacktestHorizonDays is about a year of trading days. Beyond that the
	// question stops being "was this recommendation any good" and the answer is
	// dominated by the market, not the pick.
	maxBacktestHorizonDays = 250
)

// backtestCaveats are the accounting choices a reader has to know to interpret
// the numbers. They ship with every answer rather than living in a doc, because
// the first one contradicts what the fund's own page shows.
var backtestCaveats = []string{
	"收益按累计净值（含分红再投）计算，与推荐列表中展示的单位净值不是同一口径：分红当日单位净值会下跌，用它算收益会把一次分红读成一次亏损。",
	"入场取推荐生成当天的净值；生成于当日 15:00 之后的，按次日净值入场（开放式基金的申购确认时点）。评估时点是入场那一天之后的第 N 根真实 bar，不做日期加减，因此节假日与停牌日不会被当成交易日。",
	"回测只衡量推荐之后的净值变化，不含申购赎回费、也不假设任何调仓；它衡量的是选基方向，不是一份可执行的收益。",
}

// RecommendationBacktest is one run's picks measured against what actually
// happened to them.
type RecommendationBacktest struct {
	RunID         string    `json:"run_id"`
	IndustryKey   string    `json:"industry_key"`
	IndustryLabel string    `json:"industry_label"`
	RunCreatedAt  time.Time `json:"run_created_at"`
	HorizonDays   int       `json:"horizon_days"`
	// Summary always carries its own denominator; see domain.SummarizeBacktest.
	Summary  domain.RecommendationBacktestSummary `json:"summary"`
	Outcomes []domain.RecommendationOutcome       `json:"outcomes"`
	// Skipped is every pick that produced no outcome, each with a reason. Dropping
	// them silently would shrink the denominator without saying so.
	Skipped []domain.RecommendationSkip `json:"skipped"`
	Caveats []string                    `json:"caveats"`
}

type RecommendationBacktestServiceArgs struct {
	Runs     BacktestRunSource
	Nav      BacktestNavHistory
	Outcomes BacktestOutcomeStore
	// RunList is only needed by the cross-run aggregate; without it BacktestRun
	// still works and BacktestRecent answers a 400.
	RunList BacktestRunLister
	Now     func() time.Time
}

type RecommendationBacktestService struct {
	runs     BacktestRunSource
	nav      BacktestNavHistory
	outcomes BacktestOutcomeStore
	runList  BacktestRunLister
	now      func() time.Time

	// The cross-run aggregate only; the single-run endpoint reads one run and is
	// already cheap. See backtestOverviewKey for what makes an entry stale.
	overviewMu    sync.Mutex
	overviewCache map[string]backtestOverviewEntry
}

func NewRecommendationBacktestService(args RecommendationBacktestServiceArgs) *RecommendationBacktestService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &RecommendationBacktestService{
		runs: args.Runs, nav: args.Nav, outcomes: args.Outcomes, runList: args.RunList, now: now,
	}
}

// BacktestRun measures every pick of one run over horizonDays trading bars.
//
// Picks that cannot be measured are returned in Skipped with a reason rather
// than being dropped or defaulted: a pick too fresh to judge, one recommended
// before entry prices were recorded, and one whose history is briefly
// unavailable are three different things, and none of them is a 0% result.
func (s *RecommendationBacktestService) BacktestRun(ctx context.Context, userID, runID string, horizonDays int) (RecommendationBacktest, error) {
	horizon, err := normalizeBacktestHorizon(horizonDays)
	if err != nil {
		return RecommendationBacktest{}, err
	}
	run, err := s.runs.Get(ctx, userID, runID)
	if err != nil {
		return RecommendationBacktest{}, err
	}
	return s.backtestLoadedRun(ctx, userID, run, horizon), nil
}

// backtestLoadedRun is BacktestRun with the run already in hand, so the
// cross-run aggregate does not read each run from the database twice.
func (s *RecommendationBacktestService) backtestLoadedRun(ctx context.Context, userID string, run domain.IndustryFundRun, horizon int) RecommendationBacktest {
	out := RecommendationBacktest{
		RunID: run.ID, IndustryKey: run.IndustryKey, IndustryLabel: run.IndustryLabel,
		RunCreatedAt: run.CreatedAt, HorizonDays: horizon,
		Outcomes: []domain.RecommendationOutcome{},
		Skipped:  []domain.RecommendationSkip{},
		Caveats:  backtestCaveats,
	}
	// One entry bar for the whole run: every pick in it was written at the same
	// moment, and the day the advice could first be acted on is a property of that
	// moment, not of whichever quote each pick happened to carry.
	entryDate := domain.EntryBarDate(run.CreatedAt, marketLocation())
	for _, p := range run.Picks {
		outcome, skip := s.measure(ctx, userID, run.ID, entryDate, p, horizon)
		if skip != nil {
			out.Skipped = append(out.Skipped, *skip)
			continue
		}
		out.Outcomes = append(out.Outcomes, *outcome)
	}
	out.Summary = domain.SummarizeBacktest(horizon, len(run.Picks), out.Outcomes, out.Skipped)
	return out
}

// measure returns either an outcome or the reason there isn't one, never both.
func (s *RecommendationBacktestService) measure(ctx context.Context, userID, runID, entryDate string, p domain.IndustryFundPick, horizon int) (*domain.RecommendationOutcome, *domain.RecommendationSkip) {
	skip := func(kind domain.BacktestSkipKind, reason string) *domain.RecommendationSkip {
		return &domain.RecommendationSkip{Code: p.Code, Name: p.Name, Kind: kind, Reason: reason}
	}
	// No anchor, no measurement — and no upstream fetch either, since there would
	// be nothing to locate in what came back. The pick's own captured net value is
	// deliberately not the anchor: it is the last figure published when the run
	// went out, so it was already history by the time anyone read the
	// recommendation, and entering there hands every pick the move it was made
	// after. That also means a run from before net values were captured is
	// perfectly measurable — its date is all this needs.
	if entryDate == "" {
		return nil, skip(domain.BacktestSkipNoEntryNav, "这一轮推荐没有记录生成时间，无法定位入场 bar")
	}
	series, err := s.nav.FundNavHistory(ctx, p.Code)
	if err != nil {
		return nil, skip(domain.BacktestSkipNavUnavailable, "净值历史暂时取不到，本次无法评估")
	}
	entry, eval, err := domain.EvalBarAfter(series, entryDate, horizon)
	switch {
	case errors.Is(err, domain.ErrBacktestNotDue):
		return nil, skip(domain.BacktestSkipNotDue,
			fmt.Sprintf("还不到评估时点（%s 推荐，需满 %d 个交易日）", entryDate, horizon))
	case err != nil:
		return nil, skip(domain.BacktestSkipNavUnavailable,
			fmt.Sprintf("净值序列中定位不到入场交易日 %s，无法评估", entryDate))
	}
	returnPct, ok := domain.ReturnPctBetween(entry.NetValue, eval.NetValue)
	if !ok {
		return nil, skip(domain.BacktestSkipNavUnavailable, "净值数据异常（非正数），无法计算收益")
	}

	outcome := domain.RecommendationOutcome{
		Code: p.Code, Name: p.Name, HorizonDays: horizon,
		EntryTradeDate: entry.Date, EntryNav: entry.NetValue,
		EvalTradeDate: eval.Date, EvalNav: eval.NetValue,
		ReturnPct: returnPct, ComputedAt: s.now(),
	}
	if err := s.outcomes.Upsert(ctx, repository.RecommendationOutcome{
		UserID: userID, RunID: runID, Code: outcome.Code, HorizonDays: horizon,
		EntryTradeDate: outcome.EntryTradeDate, EntryNav: outcome.EntryNav,
		EvalTradeDate: outcome.EvalTradeDate, EvalNav: outcome.EvalNav,
		ReturnPct: outcome.ReturnPct, ComputedAt: outcome.ComputedAt,
	}); err != nil {
		// The number is computed and correct; only the durable copy failed. Throwing
		// the answer away over a write error would be the worse outcome.
		log.Printf("recommendation outcome upsert failed: run=%s code=%s: %v", runID, outcome.Code, err)
	}
	return &outcome, nil
}

func normalizeBacktestHorizon(horizonDays int) (int, error) {
	if horizonDays == 0 {
		return DefaultBacktestHorizonDays, nil
	}
	if horizonDays < 0 || horizonDays > maxBacktestHorizonDays {
		return 0, fmt.Errorf("%w：评估周期需在 1-%d 个交易日之间", domain.ErrInvalidBacktest, maxBacktestHorizonDays)
	}
	return horizonDays, nil
}
