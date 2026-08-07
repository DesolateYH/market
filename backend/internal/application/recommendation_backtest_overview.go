package application

import (
	"context"
	"fmt"
	"sort"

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

	for _, summary := range runs {
		if summary.Status != domain.IndustryRunCompleted {
			continue
		}
		result, err := s.BacktestRun(ctx, userID, summary.ID, horizon)
		if err != nil {
			// One unreadable run must not lose the other nineteen; it simply
			// contributes nothing and is not counted as covered.
			continue
		}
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
	return out, nil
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
