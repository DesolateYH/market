package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeBacktestUC struct {
	result      application.RecommendationBacktest
	err         error
	gotUserID   string
	gotRunID    string
	gotHorizon  int
	callCounter int

	overview        application.RecommendationBacktestOverview
	overviewErr     error
	gotRunWindow    int
	overviewCounter int
}

func (f *fakeBacktestUC) BacktestRun(_ context.Context, userID, runID string, horizonDays int) (application.RecommendationBacktest, error) {
	f.callCounter++
	f.gotUserID, f.gotRunID, f.gotHorizon = userID, runID, horizonDays
	return f.result, f.err
}

func (f *fakeBacktestUC) BacktestRecent(_ context.Context, userID string, horizonDays, runWindow int) (application.RecommendationBacktestOverview, error) {
	f.overviewCounter++
	f.gotUserID, f.gotHorizon, f.gotRunWindow = userID, horizonDays, runWindow
	return f.overview, f.overviewErr
}

func backtestRouter(t *testing.T, uc *fakeBacktestUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		BacktestHandler: NewBacktestHandler(uc),
		AllowedOrigins:  []string{"*"},
	})
}

func sampleBacktest() application.RecommendationBacktest {
	avg, median, rising := 4.2, 3.1, 66.67
	return application.RecommendationBacktest{
		RunID: "ir1", IndustryKey: "baijiu", IndustryLabel: "食品饮料/白酒",
		RunCreatedAt: time.Unix(1_780_000_000, 0).UTC(), HorizonDays: 30,
		Summary: domain.RecommendationBacktestSummary{
			HorizonDays: 30, PicksTotal: 5, EvaluatedCount: 3, PendingCount: 1, ExcludedCount: 1,
			AvgReturnPct: &avg, MedianReturnPct: &median, RisingCount: 2, RisingRatePct: &rising,
			DenominatorNote: "3 只已到评估时点（共 5 只推荐）", MetricNote: "上涨比例 …",
		},
		Outcomes: []domain.RecommendationOutcome{{
			Code: "161725", Name: "白酒A", HorizonDays: 30,
			EntryTradeDate: "2026-06-01", EntryNav: 2.0,
			EvalTradeDate: "2026-07-14", EvalNav: 2.1, ReturnPct: 5,
			ComputedAt: time.Unix(1_785_000_000, 0).UTC(),
		}},
		Skipped: []domain.RecommendationSkip{
			{Code: "110011", Name: "基金B", Kind: domain.BacktestSkipNotDue, Reason: "还不到评估时点"},
		},
		Caveats: []string{"收益按累计净值计算"},
	}
}

func TestBacktestEndpointReturnsTheSummaryOutcomesAndSkips(t *testing.T) {
	uc := &fakeBacktestUC{result: sampleBacktest()}
	rec := do(t, backtestRouter(t, uc), http.MethodGet, "/api/industry-recommendation-runs/ir1/backtest", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.gotRunID != "ir1" || uc.gotUserID != "u-test" {
		t.Fatalf("handler forwarded user=%q run=%q", uc.gotUserID, uc.gotRunID)
	}

	// Assert on the wire shape: a frontend is written against these names.
	var got struct {
		RunID         string `json:"run_id"`
		IndustryLabel string `json:"industry_label"`
		HorizonDays   int    `json:"horizon_days"`
		Summary       struct {
			PicksTotal      int      `json:"picks_total"`
			EvaluatedCount  int      `json:"evaluated_count"`
			PendingCount    int      `json:"pending_count"`
			ExcludedCount   int      `json:"excluded_count"`
			AvgReturnPct    *float64 `json:"avg_return_pct"`
			MedianReturnPct *float64 `json:"median_return_pct"`
			RisingCount     int      `json:"rising_count"`
			RisingRatePct   *float64 `json:"rising_rate_pct"`
			DenominatorNote string   `json:"denominator_note"`
			MetricNote      string   `json:"metric_note"`
		} `json:"summary"`
		Outcomes []struct {
			Code           string  `json:"code"`
			Name           string  `json:"name"`
			EntryTradeDate string  `json:"entry_trade_date"`
			EntryNav       float64 `json:"entry_nav"`
			EvalTradeDate  string  `json:"eval_trade_date"`
			EvalNav        float64 `json:"eval_nav"`
			ReturnPct      float64 `json:"return_pct"`
		} `json:"outcomes"`
		Skipped []struct {
			Code   string `json:"code"`
			Kind   string `json:"kind"`
			Reason string `json:"reason"`
		} `json:"skipped"`
		Caveats []string `json:"caveats"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.RunID != "ir1" || got.IndustryLabel != "食品饮料/白酒" || got.HorizonDays != 30 {
		t.Fatalf("identity = %+v", got)
	}
	if got.Summary.PicksTotal != 5 || got.Summary.EvaluatedCount != 3 {
		t.Fatalf("the denominator must reach the client: %+v", got.Summary)
	}
	if got.Summary.PendingCount != 1 || got.Summary.ExcludedCount != 1 || got.Summary.RisingCount != 2 {
		t.Fatalf("summary counts = %+v", got.Summary)
	}
	if got.Summary.AvgReturnPct == nil || *got.Summary.AvgReturnPct != 4.2 {
		t.Fatalf("avg = %+v", got.Summary.AvgReturnPct)
	}
	if got.Summary.DenominatorNote == "" || got.Summary.MetricNote == "" {
		t.Fatalf("both notes must be serialized: %+v", got.Summary)
	}
	if len(got.Outcomes) != 1 || got.Outcomes[0].Code != "161725" || got.Outcomes[0].ReturnPct != 5 {
		t.Fatalf("outcomes = %+v", got.Outcomes)
	}
	if got.Outcomes[0].EvalTradeDate != "2026-07-14" || got.Outcomes[0].EvalNav != 2.1 {
		t.Fatalf("the window has to be visible for the number to be checkable: %+v", got.Outcomes[0])
	}
	if len(got.Skipped) != 1 || got.Skipped[0].Kind != "not_due" || got.Skipped[0].Reason == "" {
		t.Fatalf("skipped = %+v", got.Skipped)
	}
	if len(got.Caveats) == 0 {
		t.Fatal("caveats must reach the client — one of them contradicts the 净值 shown elsewhere")
	}
}

// An unknown ratio must serialize as null, not be omitted and not be 0: a chart
// reading a missing field as 0 would draw a flat 0% return.
func TestBacktestEndpointSerializesAnEmptySampleAsNull(t *testing.T) {
	uc := &fakeBacktestUC{result: application.RecommendationBacktest{
		RunID: "ir1", HorizonDays: 30,
		Summary:  domain.RecommendationBacktestSummary{HorizonDays: 30, PicksTotal: 2, PendingCount: 2},
		Outcomes: []domain.RecommendationOutcome{},
		Skipped:  []domain.RecommendationSkip{},
	}}
	rec := do(t, backtestRouter(t, uc), http.MethodGet, "/api/industry-recommendation-runs/ir1/backtest", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, field := range []string{`"avg_return_pct":null`, `"median_return_pct":null`, `"rising_rate_pct":null`} {
		if !strings.Contains(body, field) {
			t.Fatalf("body must carry %s explicitly: %s", field, body)
		}
	}
}

func TestBacktestEndpointReadsTheHorizonFromTheQuery(t *testing.T) {
	uc := &fakeBacktestUC{result: sampleBacktest()}
	r := backtestRouter(t, uc)

	if rec := do(t, r, http.MethodGet, "/api/industry-recommendation-runs/ir1/backtest?horizon=90", ""); rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.gotHorizon != 90 {
		t.Fatalf("horizon = %d, want 90", uc.gotHorizon)
	}

	// Absent means "let the service choose its default", not zero bars.
	if rec := do(t, r, http.MethodGet, "/api/industry-recommendation-runs/ir1/backtest", ""); rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.gotHorizon != 0 {
		t.Fatalf("horizon = %d, want 0 (unspecified)", uc.gotHorizon)
	}
}

func TestBacktestEndpointRejectsAHorizonThatIsNotANumber(t *testing.T) {
	uc := &fakeBacktestUC{result: sampleBacktest()}
	rec := do(t, backtestRouter(t, uc), http.MethodGet, "/api/industry-recommendation-runs/ir1/backtest?horizon=abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	// Silently substituting the default would answer a different question than the
	// one asked, under the label of the one asked.
	if uc.callCounter != 0 {
		t.Fatal("a malformed horizon must not reach the service")
	}
}

func TestBacktestEndpointMapsItsErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want int
	}{
		"unknown or foreign run": {repository.ErrNotFound, http.StatusNotFound},
		"nonsense horizon":       {domain.ErrInvalidBacktest, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			rec := do(t, backtestRouter(t, &fakeBacktestUC{err: tc.err}), http.MethodGet,
				"/api/industry-recommendation-runs/ir1/backtest?horizon=30", "")
			if rec.Code != tc.want {
				t.Fatalf("status=%d body=%s, want %d", rec.Code, rec.Body.String(), tc.want)
			}
		})
	}
}

// The aggregate is its own route, not the per-run one with a filter, because the
// denominator differs. The router has to keep them apart: a static segment and a
// :id sibling are easy to register in an order where one shadows the other.
func TestBacktestOverviewRouteIsNotShadowedByTheRunRoute(t *testing.T) {
	uc := &fakeBacktestUC{overview: application.RecommendationBacktestOverview{
		HorizonDays: 30, RunsRead: 5, RunsCovered: 4,
		ByIndustry: []application.IndustryBacktestSlice{{IndustryKey: "semi", IndustryLabel: "半导体", RunCount: 2}},
		Caveats:    []string{"每次推荐算一次"},
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/industry-recommendation-runs/backtest?horizon=45&runs=7", nil)
	rec := httptest.NewRecorder()
	backtestRouter(t, uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.overviewCounter != 1 || uc.callCounter != 0 {
		t.Fatalf("expected the aggregate handler, got overview=%d run=%d", uc.overviewCounter, uc.callCounter)
	}
	if uc.gotHorizon != 45 || uc.gotRunWindow != 7 {
		t.Fatalf("expected horizon 45 and window 7, got %d/%d", uc.gotHorizon, uc.gotRunWindow)
	}
	var body struct {
		RunsCovered int      `json:"runs_covered"`
		Caveats     []string `json:"caveats"`
		ByIndustry  []struct {
			IndustryLabel string `json:"industry_label"`
		} `json:"by_industry"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if body.RunsCovered != 4 || len(body.ByIndustry) != 1 || body.ByIndustry[0].IndustryLabel != "半导体" {
		t.Fatalf("unexpected body: %+v", body)
	}
	if len(body.Caveats) == 0 {
		t.Fatal("the aggregate must ship its accounting caveats")
	}
}

func TestBacktestOverviewRejectsAGarbageRunWindow(t *testing.T) {
	uc := &fakeBacktestUC{}
	req := httptest.NewRequest(http.MethodGet, "/api/industry-recommendation-runs/backtest?runs=abc", nil)
	rec := httptest.NewRecorder()
	backtestRouter(t, uc).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
	if uc.overviewCounter != 0 {
		t.Fatal("a rejected request must not reach the service")
	}
}
