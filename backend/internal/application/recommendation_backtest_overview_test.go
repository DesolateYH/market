package application

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// fakeBacktestRunsByID answers per run id, which the aggregate needs and the
// single-run fake (one fixed run) cannot express.
type fakeBacktestRunsByID struct {
	runs map[string]domain.IndustryFundRun
}

func (f *fakeBacktestRunsByID) Get(_ context.Context, _, id string) (domain.IndustryFundRun, error) {
	run, ok := f.runs[id]
	if !ok {
		return domain.IndustryFundRun{}, repository.ErrNotFound
	}
	return run, nil
}

type fakeBacktestRunLister struct {
	runs  []repository.IndustryRunSummary
	limit int
	err   error
}

func (f *fakeBacktestRunLister) ListRecent(_ context.Context, _ string, limit int) ([]repository.IndustryRunSummary, error) {
	f.limit = limit
	return f.runs, f.err
}

// navSeries builds a series where every bar moves by pctPerBar from 1.0, so an
// expected return over N bars is arithmetic rather than a magic number.
func navSeries(start string, bars int, factorPerBar float64) []domain.FundNetValuePoint {
	day, _ := time.Parse("2006-01-02", start)
	value := 1.0
	out := make([]domain.FundNetValuePoint, 0, bars)
	for i := 0; i < bars; i++ {
		out = append(out, domain.FundNetValuePoint{Date: day.Format("2006-01-02"), NetValue: value})
		value *= factorPerBar
		day = day.AddDate(0, 0, 1)
	}
	return out
}

func overviewFixture(t *testing.T) (*RecommendationBacktestService, *fakeBacktestRunLister) {
	t.Helper()
	entry := 1.0
	runs := map[string]domain.IndustryFundRun{
		// 09:00 Shanghai on the first bar of every series, so the entry bar is that
		// day. The run's own timestamp is what anchors the settlement.
		"r1": {
			ID: "r1", IndustryKey: "semi", IndustryLabel: "半导体",
			CreatedAt: time.Date(2026, 1, 5, 1, 0, 0, 0, time.UTC),
			Picks: []domain.IndustryFundPick{
				{Code: "A", Name: "甲", EntryNav: &entry, EntryNavDate: "2026-01-05"},
				{Code: "B", Name: "乙", EntryNav: &entry, EntryNavDate: "2026-01-05"},
			},
		},
		"r2": {
			ID: "r2", IndustryKey: "medical", IndustryLabel: "医药",
			CreatedAt: time.Date(2026, 1, 5, 1, 0, 0, 0, time.UTC),
			Picks: []domain.IndustryFundPick{
				{Code: "C", Name: "丙", EntryNav: &entry, EntryNavDate: "2026-01-05"},
				// No net value history at all: permanently unevaluable, and it must
				// not shrink the denominator silently.
				{Code: "D", Name: "丁"},
			},
		},
	}
	lister := &fakeBacktestRunLister{runs: []repository.IndustryRunSummary{
		{ID: "r1", IndustryKey: "semi", IndustryLabel: "半导体", Status: domain.IndustryRunCompleted, CreatedAt: time.Unix(1700000000, 0).UTC()},
		{ID: "r2", IndustryKey: "medical", IndustryLabel: "医药", Status: domain.IndustryRunCompleted, CreatedAt: time.Unix(1700000100, 0).UTC()},
	}}
	svc := NewRecommendationBacktestService(RecommendationBacktestServiceArgs{
		Runs:    &fakeBacktestRunsByID{runs: runs},
		RunList: lister,
		Nav: &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{
			"A": navSeries("2026-01-05", 40, 1.01),  // up
			"B": navSeries("2026-01-05", 40, 0.99),  // down
			"C": navSeries("2026-01-05", 40, 1.005), // up
		}},
		Outcomes: &fakeOutcomeStore{},
		Now:      func() time.Time { return time.Unix(1700000200, 0).UTC() },
	})
	return svc, lister
}

// The unit of measurement is one recommendation (run × code), not one fund: the
// same fund recommended in three runs is three recommendations, and collapsing
// them would silently weight a repeatedly-picked fund the same as a one-off.
func TestBacktestOverviewCountsEachRecommendationOnce(t *testing.T) {
	svc, _ := overviewFixture(t)
	got, err := svc.BacktestRecent(context.Background(), "u1", 10, 0)
	if err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if got.Summary.PicksTotal != 4 {
		t.Fatalf("expected all 4 picks in the denominator, got %d", got.Summary.PicksTotal)
	}
	if got.Summary.EvaluatedCount != 3 {
		t.Fatalf("expected 3 evaluated, got %d (%+v)", got.Summary.EvaluatedCount, got.Summary)
	}
	if got.Summary.ExcludedCount != 1 {
		t.Fatalf("expected the pick with no entry nav excluded and counted, got %d", got.Summary.ExcludedCount)
	}
	if got.RunsCovered != 2 {
		t.Fatalf("expected 2 runs covered, got %d", got.RunsCovered)
	}
	if got.Summary.RisingCount != 2 {
		t.Fatalf("expected A and C up, got %d", got.Summary.RisingCount)
	}
}

// Which industries the picks are good in is the question the aggregate exists to
// answer; one number across every industry cannot be acted on.
func TestBacktestOverviewBreaksDownByIndustry(t *testing.T) {
	svc, _ := overviewFixture(t)
	got, err := svc.BacktestRecent(context.Background(), "u1", 10, 0)
	if err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if len(got.ByIndustry) != 2 {
		t.Fatalf("expected 2 industries, got %+v", got.ByIndustry)
	}
	byKey := map[string]IndustryBacktestSlice{}
	for _, slice := range got.ByIndustry {
		byKey[slice.IndustryKey] = slice
	}
	semi := byKey["semi"]
	if semi.IndustryLabel != "半导体" || semi.RunCount != 1 || semi.Summary.EvaluatedCount != 2 {
		t.Fatalf("unexpected semi slice: %+v", semi)
	}
	medical := byKey["medical"]
	if medical.Summary.EvaluatedCount != 1 || medical.Summary.ExcludedCount != 1 {
		t.Fatalf("unexpected medical slice: %+v", medical)
	}
}

// A run that failed or is still generating has no picks to judge. Counting it in
// "N 次推荐" would make the coverage figure describe the job queue, not the picks.
func TestBacktestOverviewSkipsRunsThatNeverProducedPicks(t *testing.T) {
	svc, lister := overviewFixture(t)
	lister.runs = append(lister.runs, repository.IndustryRunSummary{
		ID: "r3", IndustryKey: "semi", IndustryLabel: "半导体", Status: domain.IndustryRunFailed,
	})
	got, err := svc.BacktestRecent(context.Background(), "u1", 10, 0)
	if err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if got.RunsCovered != 2 {
		t.Fatalf("expected the failed run left out, got %d", got.RunsCovered)
	}
}

// The caveats are the accounting rules; an aggregate that drops them invites the
// reader to compare it against the fund's own published return.
func TestBacktestOverviewCarriesTheSameCaveatsAndStatesItsUnit(t *testing.T) {
	svc, _ := overviewFixture(t)
	got, err := svc.BacktestRecent(context.Background(), "u1", 10, 0)
	if err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if len(got.Caveats) < len(backtestCaveats) {
		t.Fatalf("expected the per-run caveats carried over, got %v", got.Caveats)
	}
	joined := ""
	for _, c := range got.Caveats {
		joined += c
	}
	if !strings.Contains(joined, "每次推荐算一次") {
		t.Fatalf("expected the aggregation unit stated, got %v", got.Caveats)
	}
}

func TestBacktestOverviewBoundsHowManyRunsItReads(t *testing.T) {
	svc, lister := overviewFixture(t)
	if _, err := svc.BacktestRecent(context.Background(), "u1", 10, 9999); err == nil {
		t.Fatal("expected an oversized run count rejected")
	}
	if _, err := svc.BacktestRecent(context.Background(), "u1", 10, 0); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if lister.limit != DefaultBacktestRunWindow {
		t.Fatalf("expected the default window, got %d", lister.limit)
	}
}

// countingNav records how many fetches overlap and how many happen at all.
type countingNav struct {
	series []domain.FundNetValuePoint
	delay  time.Duration

	mu        sync.Mutex
	inFlight  int
	maxParall int
	calls     map[string]int
}

func (c *countingNav) FundNavHistory(_ context.Context, code string) ([]domain.FundNetValuePoint, error) {
	c.mu.Lock()
	c.inFlight++
	if c.inFlight > c.maxParall {
		c.maxParall = c.inFlight
	}
	if c.calls == nil {
		c.calls = map[string]int{}
	}
	c.calls[code]++
	c.mu.Unlock()

	time.Sleep(c.delay)

	c.mu.Lock()
	c.inFlight--
	c.mu.Unlock()
	return c.series, nil
}

// A cold cache over twenty runs of five picks is a hundred ~400KB fetches. Done
// one at a time nothing answers inside a browser's timeout, so the aggregate
// warms the distinct codes concurrently before it measures anything.
func TestBacktestOverviewFetchesNetValueHistoriesConcurrently(t *testing.T) {
	entry := 1.0
	runs := map[string]domain.IndustryFundRun{}
	summaries := []repository.IndustryRunSummary{}
	for i := 0; i < 4; i++ {
		id := string(rune('a' + i))
		picks := []domain.IndustryFundPick{}
		for j := 0; j < 3; j++ {
			picks = append(picks, domain.IndustryFundPick{
				Code: id + string(rune('0'+j)), EntryNav: &entry, EntryNavDate: "2026-01-05",
			})
		}
		runs[id] = domain.IndustryFundRun{ID: id, IndustryKey: "semi", IndustryLabel: "半导体", Picks: picks}
		summaries = append(summaries, repository.IndustryRunSummary{
			ID: id, IndustryKey: "semi", IndustryLabel: "半导体", Status: domain.IndustryRunCompleted,
		})
	}
	nav := &countingNav{series: navSeries("2026-01-05", 40, 1.01), delay: 20 * time.Millisecond}
	svc := NewRecommendationBacktestService(RecommendationBacktestServiceArgs{
		Runs:     &fakeBacktestRunsByID{runs: runs},
		RunList:  &fakeBacktestRunLister{runs: summaries},
		Nav:      nav,
		Outcomes: &fakeOutcomeStore{},
		Now:      func() time.Time { return time.Unix(1700000200, 0).UTC() },
	})

	if _, err := svc.BacktestRecent(context.Background(), "u1", 10, 0); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if nav.maxParall < 2 {
		t.Fatalf("expected the warm-up to overlap fetches, peak concurrency was %d", nav.maxParall)
	}
	if nav.maxParall > navPrewarmConcurrency {
		t.Fatalf("expected at most %d at once, saw %d", navPrewarmConcurrency, nav.maxParall)
	}
}

// The warm-up must not double the upstream load it exists to reduce: the
// measurement pass has to be served from cache, not fetch a second time.
func TestBacktestOverviewDoesNotFetchTheSameCodeTwice(t *testing.T) {
	entry := 1.0
	shared := []domain.IndustryFundPick{{Code: "A", EntryNav: &entry, EntryNavDate: "2026-01-05"}}
	runs := map[string]domain.IndustryFundRun{
		"r1": {ID: "r1", IndustryKey: "semi", Picks: shared},
		"r2": {ID: "r2", IndustryKey: "semi", Picks: shared},
	}
	nav := &countingNav{series: navSeries("2026-01-05", 40, 1.01)}
	cached := &cachingNavOnce{inner: nav}
	svc := NewRecommendationBacktestService(RecommendationBacktestServiceArgs{
		Runs: &fakeBacktestRunsByID{runs: runs},
		RunList: &fakeBacktestRunLister{runs: []repository.IndustryRunSummary{
			{ID: "r1", IndustryKey: "semi", Status: domain.IndustryRunCompleted},
			{ID: "r2", IndustryKey: "semi", Status: domain.IndustryRunCompleted},
		}},
		Nav:      cached,
		Outcomes: &fakeOutcomeStore{},
		Now:      func() time.Time { return time.Unix(1700000200, 0).UTC() },
	})
	if _, err := svc.BacktestRecent(context.Background(), "u1", 10, 0); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if nav.calls["A"] != 1 {
		t.Fatalf("expected one upstream fetch for the shared code, got %d", nav.calls["A"])
	}
}

// Stands in for marketdata.CachingFundNavHistory, which is what production wires
// in — without a cache behind it the warm-up is pointless, so the test needs one.
type cachingNavOnce struct {
	inner *countingNav
	mu    sync.Mutex
	held  map[string][]domain.FundNetValuePoint
}

func (c *cachingNavOnce) FundNavHistory(ctx context.Context, code string) ([]domain.FundNetValuePoint, error) {
	c.mu.Lock()
	if series, ok := c.held[code]; ok {
		c.mu.Unlock()
		return series, nil
	}
	c.mu.Unlock()
	series, err := c.inner.FundNavHistory(ctx, code)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.held == nil {
		c.held = map[string][]domain.FundNetValuePoint{}
	}
	c.held[code] = series
	c.mu.Unlock()
	return series, nil
}
