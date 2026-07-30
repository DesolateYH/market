package httpapi

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"market-backend/internal/application"
)

// bom is the UTF-8 byte order mark Excel needs to read the file as UTF-8.
const bom = "\ufeff"

func perfWithSeries() application.Performance {
	pct := func(v float64) *float64 { return &v }
	return application.Performance{
		Points: []application.PerfPoint{
			{T: time.Date(2026, 3, 2, 7, 0, 0, 0, time.UTC), Value: 1000, CumulativeReturnPct: 0, DrawdownPct: 0},
			{T: time.Date(2026, 3, 3, 7, 0, 0, 0, time.UTC), Value: 1100, CumulativeReturnPct: 10, DrawdownPct: 0},
			{T: time.Date(2026, 3, 4, 7, 0, 0, 0, time.UTC), Value: 1045, CumulativeReturnPct: 4.5, DrawdownPct: 5},
		},
		CumulativeReturnPct: 4.5,
		MaxDrawdownPct:      5,
		StartValue:          1000,
		EndValue:            1045,
		Count:               3,
		Source:              application.PerfSourceDaily,
		MonthlyReturns:      []application.MonthlyReturn{{Month: "2026-03", ReturnPct: 4.5}},
		Benchmark: &application.BenchmarkSeries{
			Code: "sh000300", Name: "沪深300", CumulativeReturnPct: 2, ExcessReturnPct: 2.5,
			Points: []application.BenchPoint{
				{T: time.Date(2026, 3, 2, 7, 0, 0, 0, time.UTC), ReturnPct: pct(0)},
				{T: time.Date(2026, 3, 3, 7, 0, 0, 0, time.UTC), ReturnPct: pct(3)},
				// No index close for the last observation yet.
				{T: time.Date(2026, 3, 4, 7, 0, 0, 0, time.UTC)},
			},
		},
	}
}

func exportRouter(t *testing.T, perf application.Performance) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		PerformanceHandler: NewPerformanceHandler(fakePerfUC{perf: perf}, existingPortfolio{}),
		AllowedOrigins:     []string{"*"},
	})
}

func TestPerformanceCSVExportCarriesTheWholeSeries(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/performance/export?benchmark=sh000300", nil)
	exportRouter(t, perfWithSeries()).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content-type = %q", ct)
	}
	if rec.Header().Get("Content-Disposition") == "" {
		t.Fatal("no attachment disposition, so the browser would render it inline")
	}
	body := rec.Body.String()
	// Excel reads the system codepage without a BOM, which garbles Chinese.
	if !strings.HasPrefix(body, bom) {
		t.Fatal("missing UTF-8 BOM")
	}

	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, bom))).ReadAll()
	if err != nil {
		t.Fatalf("not valid CSV: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("expected a header and 3 rows, got %d: %+v", len(rows), rows)
	}
	header := strings.Join(rows[0], ",")
	for _, col := range []string{"date", "value", "cumulative_return_pct", "drawdown_pct", "benchmark_return_pct"} {
		if !strings.Contains(header, col) {
			t.Fatalf("header %q missing %q", header, col)
		}
	}
	// Dates are trading days in market time, matching what the UI shows.
	if rows[1][0] != "2026-03-02" {
		t.Fatalf("first date = %q", rows[1][0])
	}
	if rows[2][4] != "3.0000" {
		t.Fatalf("benchmark column = %q, want 3.0000", rows[2][4])
	}
	// Fixed decimals, not float64's shortest round-trip form: the chained return
	// index accumulates error and prints as "1.0000000000000009" otherwise.
	for _, cell := range rows[1][1:] {
		if strings.Contains(cell, "e") || len(cell) > 16 {
			t.Fatalf("unformatted float in the file: %q", cell)
		}
	}
	// The last observation has no index close: blank, not 0, which would read as
	// the index being flat.
	if rows[3][4] != "" {
		t.Fatalf("uncovered benchmark point should be blank, got %q", rows[3][4])
	}
}

func TestPerformanceCSVExportWithoutABenchmark(t *testing.T) {
	perf := perfWithSeries()
	perf.Benchmark = nil
	rec := httptest.NewRecorder()
	exportRouter(t, perf).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/performance/export", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(rec.Body.String(), bom))).ReadAll()
	if err != nil {
		t.Fatalf("not valid CSV: %v", err)
	}
	if strings.Contains(strings.Join(rows[0], ","), "benchmark") {
		t.Fatalf("no comparison was made, so there should be no benchmark column: %v", rows[0])
	}
}

func TestPerformanceExportIs404ForAnUnknownPortfolio(t *testing.T) {
	r := newTestRouter(RouterArgs{
		PerformanceHandler: NewPerformanceHandler(fakePerfUC{}, missingPortfolios{}),
		AllowedOrigins:     []string{"*"},
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/portfolios/missing/performance/export", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", rec.Code)
	}
}

func TestPerformanceExportOfAnEmptySeriesIsAHeaderOnly(t *testing.T) {
	rec := httptest.NewRecorder()
	exportRouter(t, application.Performance{Points: []application.PerfPoint{}}).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/performance/export", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	rows, _ := csv.NewReader(strings.NewReader(strings.TrimPrefix(rec.Body.String(), bom))).ReadAll()
	if len(rows) != 1 {
		t.Fatalf("expected only a header, got %d rows", len(rows))
	}
}
