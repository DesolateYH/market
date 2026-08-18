package application

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

const (
	// DefaultBacktestRunWindow is how many recent runs the aggregate reads when the
	// caller does not say. Every run's picks need a net value history, so this is a
	// cost knob as much as a statistical one; the cache makes a repeatedly picked
	// fund free, a broad sample of one-offs is not.
	DefaultBacktestRunWindow = 20
	// maxBacktestRunWindow bounds the same. Past this the request is doing enough
	// upstream work to be a background job rather than a page load.
	maxBacktestRunWindow = 100
	// navPrewarmConcurrency is how many net value histories are fetched at once.
	// Same shape and the same reasoning as QuoteBatchService's cap: enough to stop
	// a cold cache serialising, few enough not to look like a scrape.
	navPrewarmConcurrency = 6
)

// aggregateUnitCaveat states what the denominator counts. Without it "上涨比例
// 60%" invites being read as "6 of my 10 funds", which it is not.
const aggregateUnitCaveat = "汇总口径是「每次推荐算一次」：同一只基金在多轮推荐里出现多次，就计入多次；它衡量的是推荐这个动作，不是持有一篮子基金的收益。"

// BacktestRunLister lists the account's recent recommendation runs
// (repository.IndustryRunRepository).
type BacktestRunLister interface {
	ListRecent(ctx context.Context, userID string, limit int) ([]repository.IndustryRunSummary, error)
}

// IndustryBacktestSlice is one industry's share of the aggregate. Which
// industries the picks work in is the question worth asking; a single number
// across every industry cannot be acted on.
type IndustryBacktestSlice struct {
	IndustryKey   string                               `json:"industry_key"`
	IndustryLabel string                               `json:"industry_label"`
	RunCount      int                                  `json:"run_count"`
	Summary       domain.RecommendationBacktestSummary `json:"summary"`
}

// RecommendationBacktestOverview is many runs measured on one horizon.
//
// It is not the single-run endpoint with a wider filter: the denominator is
// different (recommendations, not picks of one run), and it has to be stated
// with the answer rather than inferred by the reader.
type RecommendationBacktestOverview struct {
	HorizonDays int `json:"horizon_days"`
	// RunsRead is how many runs were looked at; RunsCovered is how many of those
	// actually had picks to judge. A failed or still-running run has none, and
	// counting it would make the coverage figure describe the job queue.
	RunsRead    int                                  `json:"runs_read"`
	RunsCovered int                                  `json:"runs_covered"`
	Summary     domain.RecommendationBacktestSummary `json:"summary"`
	ByIndustry  []IndustryBacktestSlice              `json:"by_industry"`
	Caveats     []string                             `json:"caveats"`
}

// BacktestRecent aggregates the account's recent runs over one horizon.
func (s *RecommendationBacktestService) BacktestRecent(ctx context.Context, userID string, horizonDays, runWindow int) (RecommendationBacktestOverview, error) {
	horizon, err := normalizeBacktestHorizon(horizonDays)
	if err != nil {
		return RecommendationBacktestOverview{}, err
	}
	window, err := normalizeBacktestRunWindow(runWindow)
	if err != nil {
		return RecommendationBacktestOverview{}, err
	}
	if s.runList == nil {
		return RecommendationBacktestOverview{}, fmt.Errorf("%w：未启用跨轮汇总", domain.ErrInvalidBacktest)
	}
	runs, err := s.runList.ListRecent(ctx, userID, window)
	if err != nil {
		return RecommendationBacktestOverview{}, err
	}
	// The run list is cheap; everything after it is one Get plus one net value
	// history per pick, per run. Clicking between horizons re-ran all of it for a
	// number that had not changed.
	key := backtestOverviewKey(userID, horizon, window, runs)
	if hit, ok := s.cachedOverview(key); ok {
		return hit, nil
	}

	out := RecommendationBacktestOverview{
		HorizonDays: horizon,
		RunsRead:    len(runs),
		ByIndustry:  []IndustryBacktestSlice{},
		Caveats:     append(append([]string{}, backtestCaveats...), aggregateUnitCaveat),
	}

	type accumulator struct {
		label    string
		runs     int
		picks    int
		outcomes []domain.RecommendationOutcome
		skipped  []domain.RecommendationSkip
	}
	byIndustry := map[string]*accumulator{}
	order := []string{}
	var allOutcomes []domain.RecommendationOutcome
	var allSkipped []domain.RecommendationSkip
	picksTotal := 0

	// Load the runs first, then warm every distinct code's net value history
	// concurrently.
	//
	// Without this the whole thing is serial: twenty runs of five picks each is a
	// hundred sequential ~400KB fetches on a cold cache, which no browser is going
	// to wait for. Measuring afterwards then hits the cache, so the per-run path
	// stays exactly as it was.
	loaded := make([]domain.IndustryFundRun, 0, len(runs))
	labels := make([]repository.IndustryRunSummary, 0, len(runs))
	for _, summary := range runs {
		if summary.Status != domain.IndustryRunCompleted {
			continue
		}
		run, err := s.runs.Get(ctx, userID, summary.ID)
		if err != nil {
			// One unreadable run must not lose the other nineteen; it simply
			// contributes nothing and is not counted as covered.
			continue
		}
		if len(run.Picks) == 0 {
			continue
		}
		loaded = append(loaded, run)
		labels = append(labels, summary)
	}
	s.prewarmNav(ctx, loaded)

	for i, run := range loaded {
		summary := labels[i]
		result := s.backtestLoadedRun(ctx, userID, run, horizon)
		if result.Summary.PicksTotal == 0 {
			continue
		}
		out.RunsCovered++
		picksTotal += result.Summary.PicksTotal
		allOutcomes = append(allOutcomes, result.Outcomes...)
		allSkipped = append(allSkipped, result.Skipped...)

		acc, ok := byIndustry[summary.IndustryKey]
		if !ok {
			acc = &accumulator{label: summary.IndustryLabel}
			byIndustry[summary.IndustryKey] = acc
			order = append(order, summary.IndustryKey)
		}
		acc.runs++
		acc.picks += result.Summary.PicksTotal
		acc.outcomes = append(acc.outcomes, result.Outcomes...)
		acc.skipped = append(acc.skipped, result.Skipped...)
	}

	out.Summary = domain.SummarizeBacktest(horizon, picksTotal, allOutcomes, allSkipped)
	for _, key := range order {
		acc := byIndustry[key]
		out.ByIndustry = append(out.ByIndustry, IndustryBacktestSlice{
			IndustryKey:   key,
			IndustryLabel: acc.label,
			RunCount:      acc.runs,
			Summary:       domain.SummarizeBacktest(horizon, acc.picks, acc.outcomes, acc.skipped),
		})
	}
	// Most-measured first: an industry with one evaluated pick is noise next to one
	// with thirty, and ordering by return would put the noisiest slice on top.
	sort.SliceStable(out.ByIndustry, func(i, j int) bool {
		return out.ByIndustry[i].Summary.EvaluatedCount > out.ByIndustry[j].Summary.EvaluatedCount
	})
	s.storeOverview(key, out)
	return out, nil
}

// backtestOverviewTTL is how long an aggregate stays fresh.
//
// It is a clock bound as well as a content one because the answer changes without
// any input changing: a pick that had not reached its horizon becomes measurable
// as trading days accumulate. Fifteen minutes is short enough that "today's
// number" is today's, long enough that clicking between four horizons costs one
// pass each rather than one per click.
const backtestOverviewTTL = 15 * time.Minute

// maxBacktestOverviewCache bounds the map. Four horizons times a couple of
// windows per account is the realistic working set; the cap only matters as a
// backstop against a caller sweeping every horizon value.
const maxBacktestOverviewCache = 64

// backtestOverviewKey identifies one aggregate.
//
// The newest run's id and the run count are part of it, so a run that finishes
// while an entry is warm misses immediately instead of waiting out the TTL —
// which is the case a user notices, because they just pressed the button that
// created it. Both are needed: an id alone would not notice a deletion.
func backtestOverviewKey(userID string, horizon, window int, runs []repository.IndustryRunSummary) string {
	newest := ""
	if len(runs) > 0 {
		newest = runs[0].ID
	}
	return fmt.Sprintf("%s|%d|%d|%d|%s", userID, horizon, window, len(runs), newest)
}

type backtestOverviewEntry struct {
	value    RecommendationBacktestOverview
	cachedAt time.Time
}

func (s *RecommendationBacktestService) cachedOverview(key string) (RecommendationBacktestOverview, bool) {
	s.overviewMu.Lock()
	defer s.overviewMu.Unlock()
	entry, ok := s.overviewCache[key]
	if !ok || s.now().Sub(entry.cachedAt) > backtestOverviewTTL {
		return RecommendationBacktestOverview{}, false
	}
	return cloneOverview(entry.value), true
}

func (s *RecommendationBacktestService) storeOverview(key string, value RecommendationBacktestOverview) {
	s.overviewMu.Lock()
	defer s.overviewMu.Unlock()
	if s.overviewCache == nil {
		s.overviewCache = map[string]backtestOverviewEntry{}
	}
	// Dropped wholesale rather than by age: the entries are equivalent in cost and
	// tracking an LRU here would be more machinery than the win is worth.
	if len(s.overviewCache) >= maxBacktestOverviewCache {
		s.overviewCache = map[string]backtestOverviewEntry{}
	}
	s.overviewCache[key] = backtestOverviewEntry{value: cloneOverview(value), cachedAt: s.now()}
}

// cloneOverview copies the slices on the way in and out. Handing the caller the
// cached value itself would let one response's ByIndustry or Caveats be mutated
// under the next one.
func cloneOverview(in RecommendationBacktestOverview) RecommendationBacktestOverview {
	out := in
	out.ByIndustry = append([]IndustryBacktestSlice{}, in.ByIndustry...)
	out.Caveats = append([]string{}, in.Caveats...)
	return out
}

func normalizeBacktestRunWindow(runWindow int) (int, error) {
	if runWindow == 0 {
		return DefaultBacktestRunWindow, nil
	}
	if runWindow < 0 || runWindow > maxBacktestRunWindow {
		return 0, fmt.Errorf("%w：一次最多汇总 %d 轮推荐", domain.ErrInvalidBacktest, maxBacktestRunWindow)
	}
	return runWindow, nil
}

// prewarmNav fetches each distinct code's history once, concurrently. Errors are
// ignored here: the measurement pass calls the same source and turns a failure
// into a named skip with a reason, which is the only place that reporting
// belongs.
func (s *RecommendationBacktestService) prewarmNav(ctx context.Context, runs []domain.IndustryFundRun) {
	seen := map[string]bool{}
	codes := []string{}
	for _, run := range runs {
		for _, pick := range run.Picks {
			// A pick with no entry anchor is never fetched by the measurement
			// pass either, so warming it would be a request for nothing.
			if pick.EntryNav == nil || pick.EntryNavDate == "" || seen[pick.Code] {
				continue
			}
			seen[pick.Code] = true
			codes = append(codes, pick.Code)
		}
	}

	sem := make(chan struct{}, navPrewarmConcurrency)
	var wg sync.WaitGroup
	for _, code := range codes {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			// Out of budget; the measurement pass will report what it cannot get.
			wg.Wait()
			return
		}
		wg.Add(1)
		go func(code string) {
			defer wg.Done()
			defer func() { <-sem }()
			_, _ = s.nav.FundNavHistory(ctx, code)
		}(code)
	}
	wg.Wait()
}
