package application

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeBacktestRuns struct {
	run domain.IndustryFundRun
	err error
}

func (f *fakeBacktestRuns) Get(_ context.Context, _, _ string) (domain.IndustryFundRun, error) {
	return f.run, f.err
}

// The cross-run aggregate warms histories concurrently, so this stand-in has to
// be safe under -race the way the real CachingFundNavHistory is.
type fakeNavHistory struct {
	byCode map[string][]domain.FundNetValuePoint
	errs   map[string]error

	mu    sync.Mutex
	calls int
}

func (f *fakeNavHistory) FundNavHistory(_ context.Context, code string) ([]domain.FundNetValuePoint, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	if err := f.errs[code]; err != nil {
		return nil, err
	}
	series, ok := f.byCode[code]
	if !ok {
		return nil, errors.New("no such fund")
	}
	return series, nil
}

type fakeOutcomeStore struct {
	saved []repository.RecommendationOutcome
	err   error
}

func (f *fakeOutcomeStore) Upsert(_ context.Context, o repository.RecommendationOutcome) error {
	if f.err != nil {
		return f.err
	}
	f.saved = append(f.saved, o)
	return nil
}

// A 6-bar series: entry at bar 0, so a 5-bar horizon is exactly due.
func sixBars(code string) []domain.FundNetValuePoint {
	base := map[string]float64{"161725": 2.0, "110011": 3.0}[code]
	dates := []string{"2026-06-01", "2026-06-02", "2026-06-03", "2026-06-08", "2026-06-09", "2026-06-10"}
	out := make([]domain.FundNetValuePoint, 0, len(dates))
	for i, d := range dates {
		out = append(out, domain.FundNetValuePoint{Date: d, NetValue: base * (1 + float64(i)/100)})
	}
	return out
}

func pick(code, name string, nav float64, date string) domain.IndustryFundPick {
	entry := nav
	return domain.IndustryFundPick{Code: code, Name: name, EntryNav: &entry, EntryNavDate: date}
}

func newBacktestService(run domain.IndustryFundRun, nav *fakeNavHistory, store *fakeOutcomeStore) *RecommendationBacktestService {
	return NewRecommendationBacktestService(RecommendationBacktestServiceArgs{
		Runs:     &fakeBacktestRuns{run: run},
		Nav:      nav,
		Outcomes: store,
		Now:      func() time.Time { return time.Unix(1_785_000_000, 0).UTC() },
	})
}

func completedRun(picks ...domain.IndustryFundPick) domain.IndustryFundRun {
	return domain.IndustryFundRun{
		ID: "ir1", IndustryKey: "baijiu", IndustryLabel: "食品饮料/白酒",
		Status: domain.IndustryRunCompleted, Picks: picks,
		CreatedAt: time.Unix(1_780_000_000, 0).UTC(),
	}
}

func TestBacktestRunMeasuresTheHorizonBarAndPersistsIt(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	store := &fakeOutcomeStore{}
	svc := newBacktestService(completedRun(pick("161725", "白酒A", 2.0, "2026-06-01")), nav, store)

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 5)
	if err != nil {
		t.Fatalf("BacktestRun: %v", err)
	}
	if len(got.Outcomes) != 1 || len(got.Skipped) != 0 {
		t.Fatalf("outcomes=%+v skipped=%+v", got.Outcomes, got.Skipped)
	}
	o := got.Outcomes[0]
	// 5 bars after 2026-06-01 is 2026-06-10 — the weekend between the 3rd and the
	// 8th is not two trading days.
	if o.EntryTradeDate != "2026-06-01" || o.EvalTradeDate != "2026-06-10" {
		t.Fatalf("window = %s → %s, want 2026-06-01 → 2026-06-10", o.EntryTradeDate, o.EvalTradeDate)
	}
	if o.EntryNav != 2.0 || o.EvalNav != 2.1 {
		t.Fatalf("navs = %v → %v, want 2.0 → 2.1", o.EntryNav, o.EvalNav)
	}
	if o.ReturnPct != 5 {
		t.Fatalf("return = %v, want 5", o.ReturnPct)
	}
	if o.HorizonDays != 5 || o.Name != "白酒A" || !o.ComputedAt.Equal(time.Unix(1_785_000_000, 0).UTC()) {
		t.Fatalf("outcome = %+v", o)
	}

	if len(store.saved) != 1 {
		t.Fatalf("persisted %d rows, want 1", len(store.saved))
	}
	saved := store.saved[0]
	if saved.UserID != "u1" || saved.RunID != "ir1" || saved.Code != "161725" || saved.HorizonDays != 5 {
		t.Fatalf("persisted row = %+v", saved)
	}
	// The stored row has to be self-verifiable: eval/entry - 1 == return_pct.
	if want := (saved.EvalNav/saved.EntryNav - 1) * 100; saved.ReturnPct-want > 0.005 {
		t.Fatalf("stored return %v does not follow from its own net values (%v)", saved.ReturnPct, want)
	}
}

// The one thing this feature must never do: report a 3-day move as a 30-day one.
func TestBacktestRunWillNotReportAPartialWindow(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	store := &fakeOutcomeStore{}
	svc := newBacktestService(completedRun(pick("161725", "白酒A", 2.0, "2026-06-01")), nav, store)

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 30)
	if err != nil {
		t.Fatalf("BacktestRun: %v", err)
	}
	if len(got.Outcomes) != 0 {
		t.Fatalf("a pick that has not aged 30 bars produced an outcome: %+v", got.Outcomes)
	}
	if len(got.Skipped) != 1 || got.Skipped[0].Kind != domain.BacktestSkipNotDue {
		t.Fatalf("skipped = %+v, want one not_due", got.Skipped)
	}
	if got.Skipped[0].Reason == "" {
		t.Fatal("the reason must say why, in Chinese — the row is shown to the user")
	}
	// Nothing durable either: a partial window must not be written down where a
	// later read would find it and trust it.
	if len(store.saved) != 0 {
		t.Fatalf("persisted %+v for a pick that is not due", store.saved)
	}
	if got.Summary.PendingCount != 1 || got.Summary.EvaluatedCount != 0 || got.Summary.PicksTotal != 1 {
		t.Fatalf("summary = %+v", got.Summary)
	}
}

func TestBacktestRunExcludesAPickWithNoRecordedEntryPrice(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	store := &fakeOutcomeStore{}
	// A run generated before entry prices were captured: no net value, no date.
	historical := domain.IndustryFundPick{Code: "161725", Name: "白酒A"}
	svc := newBacktestService(completedRun(historical), nav, store)

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 5)
	if err != nil {
		t.Fatalf("BacktestRun: %v", err)
	}
	if len(got.Outcomes) != 0 {
		t.Fatalf("a pick with no entry price was scored anyway: %+v", got.Outcomes)
	}
	if len(got.Skipped) != 1 || got.Skipped[0].Kind != domain.BacktestSkipNoEntryNav || got.Skipped[0].Reason == "" {
		t.Fatalf("skipped = %+v, want one explained no_entry_nav", got.Skipped)
	}
	// Excluded, never defaulted: it must not be counted as a 0% result, and it
	// must not be quietly dropped from the denominator either.
	if got.Summary.ExcludedCount != 1 || got.Summary.PicksTotal != 1 || got.Summary.AvgReturnPct != nil {
		t.Fatalf("summary = %+v", got.Summary)
	}
	// And we must not have gone to the network for a pick we cannot anchor.
	if nav.calls != 0 {
		t.Fatalf("fetched net value history %d times for an unanchorable pick", nav.calls)
	}
}

func TestBacktestRunExcludesAFundWhoseHistoryCannotBeRead(t *testing.T) {
	nav := &fakeNavHistory{
		byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")},
		errs:   map[string]error{"110011": errors.New("upstream down")},
	}
	store := &fakeOutcomeStore{}
	svc := newBacktestService(completedRun(
		pick("161725", "白酒A", 2.0, "2026-06-01"),
		pick("110011", "基金B", 3.0, "2026-06-01"),
	), nav, store)

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 5)
	if err != nil {
		t.Fatalf("one unreadable fund must not fail the whole backtest: %v", err)
	}
	if len(got.Outcomes) != 1 || got.Outcomes[0].Code != "161725" {
		t.Fatalf("outcomes = %+v", got.Outcomes)
	}
	if len(got.Skipped) != 1 || got.Skipped[0].Kind != domain.BacktestSkipNavUnavailable {
		t.Fatalf("skipped = %+v", got.Skipped)
	}
	// 1 of 2, and the summary has to say so rather than presenting 1 as the whole.
	if got.Summary.EvaluatedCount != 1 || got.Summary.PicksTotal != 2 {
		t.Fatalf("summary = %+v", got.Summary)
	}
	if got.Summary.DenominatorNote == "" {
		t.Fatal("the denominator note is what stops the average being read as the whole run")
	}
}

// An entry day that is after everything the fund has published cannot be
// anchored, and must not silently become "the first bar we do have".
func TestBacktestRunExcludesAnEntryDayOutsideTheSeries(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	svc := newBacktestService(completedRun(pick("161725", "白酒A", 2.0, "2027-01-01")), nav, &fakeOutcomeStore{})

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 5)
	if err != nil {
		t.Fatalf("BacktestRun: %v", err)
	}
	if len(got.Outcomes) != 0 || len(got.Skipped) != 1 {
		t.Fatalf("outcomes=%+v skipped=%+v", got.Outcomes, got.Skipped)
	}
	if got.Skipped[0].Kind != domain.BacktestSkipNavUnavailable || got.Skipped[0].Reason == "" {
		t.Fatalf("skip = %+v", got.Skipped[0])
	}
}

func TestBacktestRunHorizonValidation(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	svc := newBacktestService(completedRun(pick("161725", "白酒A", 2.0, "2026-06-01")), nav, &fakeOutcomeStore{})
	ctx := context.Background()

	// Unspecified means the default, not zero bars.
	got, err := svc.BacktestRun(ctx, "u1", "ir1", 0)
	if err != nil {
		t.Fatalf("default horizon: %v", err)
	}
	if got.HorizonDays != DefaultBacktestHorizonDays || got.Summary.HorizonDays != DefaultBacktestHorizonDays {
		t.Fatalf("horizon = %d, want %d", got.HorizonDays, DefaultBacktestHorizonDays)
	}

	for _, horizon := range []int{-1, maxBacktestHorizonDays + 1} {
		if _, err := svc.BacktestRun(ctx, "u1", "ir1", horizon); !errors.Is(err, domain.ErrInvalidBacktest) {
			t.Fatalf("horizon %d: err = %v, want ErrInvalidBacktest", horizon, err)
		}
	}
}

func TestBacktestRunPassesThroughAnUnknownRun(t *testing.T) {
	svc := NewRecommendationBacktestService(RecommendationBacktestServiceArgs{
		Runs:     &fakeBacktestRuns{err: repository.ErrNotFound},
		Nav:      &fakeNavHistory{},
		Outcomes: &fakeOutcomeStore{},
	})

	if _, err := svc.BacktestRun(context.Background(), "u1", "missing", 30); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound — a stale link must not read as an empty backtest", err)
	}
}

// A failure to write the durable copy must not throw away a correct answer.
func TestBacktestRunStillAnswersWhenPersistingFails(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	store := &fakeOutcomeStore{err: errors.New("disk full")}
	svc := newBacktestService(completedRun(pick("161725", "白酒A", 2.0, "2026-06-01")), nav, store)

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 5)
	if err != nil {
		t.Fatalf("BacktestRun: %v", err)
	}
	if len(got.Outcomes) != 1 || got.Outcomes[0].ReturnPct != 5 {
		t.Fatalf("outcomes = %+v", got.Outcomes)
	}
}

func TestBacktestRunCarriesTheRunItMeasured(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	svc := newBacktestService(completedRun(pick("161725", "白酒A", 2.0, "2026-06-01")), nav, &fakeOutcomeStore{})

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 5)
	if err != nil {
		t.Fatalf("BacktestRun: %v", err)
	}
	if got.RunID != "ir1" || got.IndustryKey != "baijiu" || got.IndustryLabel != "食品饮料/白酒" {
		t.Fatalf("run identity lost: %+v", got)
	}
	if got.RunCreatedAt.IsZero() {
		t.Fatal("the run's date is what tells the reader how old the measurement is")
	}
	// The basis mismatch against the 单位净值 shown elsewhere has to be stated.
	if len(got.Caveats) == 0 {
		t.Fatal("expected the accounting caveats to be spelled out")
	}
}
