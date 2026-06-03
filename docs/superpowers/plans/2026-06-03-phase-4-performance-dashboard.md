# Phase 4: Performance Analytics + Dashboard Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Turn the archived analysis history into trend analytics — a per-portfolio performance view (value curve, cumulative return, max drawdown) — and a Dashboard home page that aggregates the app's state (portfolios, recent analyses, unread notifications, active alerts, upcoming schedules). Also deliver the `portfolio_drawdown_pct` alert metric promised in the Phase 3 README, now that the value-series engine exists.

**No new tables.** Phase 4 reads existing `analysis_run` history; the dashboard reads existing repos. No migration.

**Performance model (important — documented deviation):** this app stores **invested `Amount` (cost basis) + point-in-time `Quote` prices**, NOT shares or live market value. So "市值" is computed with a **notional-shares-at-first-observed-price** model: for each code, `basePrice` = its price in the earliest completed run that has a numeric price; notional value at run *t* = `Σ_i Amount_i(t) × (Price_i(t) / basePrice_i)`. At the first run this equals total invested. Codes lacking a price at *t* (or with no base price) contribute their `Amount` unchanged (ratio = 1). This is a transparent "如果在首次分析价格买入并持有" proxy — the UI labels it as such, not as real market value. `CumulativeReturnPct(t) = value(t)/value(0) − 1`. `MaxDrawdownPct = max over t of (peak − value(t)) / peak`.

**Two UX/judgment calls (made here, documented):**
- `/` becomes the **Dashboard**; the existing quick-analyze workbench moves to `/quick-analyze` (with its own nav item). This matches the PRD's enterprise layout.
- `AllocationHistory` (PRD-listed) is **dropped** from Phase 4 — the three time-series charts + stats are the core value; per-run allocation drift is low-value under the static cost-basis model. Can be added later if wanted.

**Architecture:** A pure-ish `PerformanceService` computes the series from `analysis_run` snapshots (new repo method `ListCompletedHoldings`). A `DashboardService` aggregates read-only ports over the existing repos. New HTTP handlers `PerformanceHandler` + `DashboardHandler`. The `portfolio_drawdown_pct` alert metric is handled in `AlertService` via a new optional `PerformancePort` (the pure price engine is untouched; drawdown is computed by the service). Frontend gets a `DashboardPage` (new `/`), a `PerformancePage` (recharts), and a perf link on the portfolio detail.

**Tech Stack:** Go 1.25, sqlx, modernc.org/sqlite; React 19, react-router-dom 6, @tanstack/react-query 5, recharts (already a dep), shadcn/ui.

---

## Current State (Phase 0-3 baseline — what exists)

- **analysis_run_repo** (`backend/internal/infrastructure/repository/analysis_run_repo.go`): `Create/Complete/Fail/Get/ListByPortfolio/Delete`. `RunSummary` is the list projection (NO holdings). `Get` returns a full `domain.AnalysisRun` (with `Holdings []domain.AnalyzedHolding`, `StartedAt`, `Status`). **Task 1 ADDS `ListCompletedHoldings`.** Completed status = `domain.RunStatusCompleted` ("completed"). holdings_json column stores `[]AnalyzedHolding`.
- **domain** (`portfolio.go`, pre-existing — do NOT modify): `AnalyzedHolding{Code string, Amount float64, Allocation float64, Quote AssetQuote}`; `AssetQuote` price via `domain.QuotePrice(q) (float64, bool)` (added in Phase 3 `alert.go`). `Holding{Code, Amount}`.
- **domain alert** (`alert.go`, Phase 3): `AlertMetric` (`holding_price_abs`/`holding_price_pct`/`portfolio_price_pct`, `.Valid()`, `.RequiresCode()`), `Comparator` (`gt`/`lt`, `.Compare(observed, threshold)`), `AlertRule`, `ValidateAlertRule`. **Task 7 ADDS `MetricPortfolioDrawdownPct`.**
- **AlertService** (`alert_service.go`, Phase 3): ports `AlertRepo/PriceSource/Dispatcher/PortfolioRepo` + optional `QuoteFetcher/MarketCacheWriter/ConfigSource`. `evaluateRule` builds inputs + calls `alerteval.Evaluate`. `EvaluatePortfolio` loops enabled rules, cooldown, fire. **Task 7 ADDS an optional `PerformancePort` + a drawdown branch in `evaluateRule`.**
- **alerteval engine** (`engine.go`, Phase 3): pure `Evaluate(Inputs) Result`. Price metrics only — Task 7 does NOT change the engine (drawdown handled in AlertService).
- **repos available for dashboard:** `PortfolioRepository.List(ctx) []domain.Portfolio` (with holdings); `AnalysisRunRepository.ListByPortfolio`; `NotificationRepository.List(ctx, unreadOnly, limit)` + `UnreadCount`; `AlertRepository.ListRules(ctx)` + `ListEventsByPortfolio`; `ScheduleRepository.ListEnabled(ctx)` (each `ScheduledJob` has `NextRunAt *time.Time`, `Enabled`).
- **HTTP** (`router.go`): `RouterArgs{PortfolioUseCase, SettingsUseCase, PortfolioHandler, WatchlistHandler, ScheduleHandler, AlertHandler, NotificationHandler, AllowedOrigins}`. `handlers_portfolio.go` has `writePortfolioError` + `parseLimit`. `requireJSONContentType()` middleware. CORS allows GET/POST/PUT/DELETE/OPTIONS.
- **main.go**: builds all repos + services; `marketProvider` is a named var (Phase 3); `alertService` built before `orchestrator`; scheduler handlers registered; `NewRouter(...)`.
- **Frontend**: `router.tsx` — `/` = `QuickAnalyzePage` (index). `layouts/AppLayout.tsx` navItems: 快速分析(`/`)/组合/观察名单/调度/告警/设置 + a `NotificationBell` in the header. API clients: `axios.create({baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api'})`. `components/ui/` (button/input/label/card). **recharts** is a dependency; `SummaryCard.tsx` imports `{ Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from 'recharts'`. **Lint `react-hooks/set-state-in-effect` enforced** — seed form/derived state from props + `key`-reset, never `useEffect`+`setState`. Tests: `vi.mock` api module, `MemoryRouter`, `afterEach(cleanup)`.

**Working tree is CLEAN** (everything committed + pushed; HEAD `a823baf`). Every task `git add`s only its own files explicitly — never `git add -A` / `git add .` / `git add backend`. (A prior subagent wrongly bulk-added; do not repeat.)

---

## File Structure

### Backend — new files
| Path | Responsibility |
|------|----------------|
| `backend/internal/application/performance_service.go` | value series, cumulative return, max drawdown |
| `backend/internal/application/performance_service_test.go` | |
| `backend/internal/application/dashboard_service.go` | aggregate overview cards |
| `backend/internal/application/dashboard_service_test.go` | |
| `backend/internal/interfaces/http/handlers_performance.go` | `/portfolios/:id/performance` |
| `backend/internal/interfaces/http/handlers_dashboard.go` | `/dashboard/overview` |
| `backend/internal/interfaces/http/handlers_performance_test.go` | |

### Backend — modified files
| Path | Change |
|------|--------|
| `backend/internal/infrastructure/repository/analysis_run_repo.go` | add `HoldingsSnapshot` + `ListCompletedHoldings` |
| `backend/internal/infrastructure/repository/analysis_run_repo_test.go` | test the new method |
| `backend/internal/domain/alert.go` | add `MetricPortfolioDrawdownPct` (Task 7) |
| `backend/internal/domain/alert_test.go` | cover it (Task 7) |
| `backend/internal/application/alert_service.go` | drawdown branch + `PerformancePort` (Task 7) |
| `backend/internal/application/alert_service_test.go` | drawdown test (Task 7) |
| `backend/internal/interfaces/http/router.go` | `RouterArgs` + routes |
| `backend/main.go` | wire performance/dashboard services + handlers; inject perf into alert service |

### Frontend — new files
| Path | Responsibility |
|------|----------------|
| `frontend/src/lib/performance-api.ts` | typed client |
| `frontend/src/lib/dashboard-api.ts` | typed client |
| `frontend/src/lib/dashboard-api.test.ts` | |
| `frontend/src/pages/DashboardPage.tsx` | home overview (new `/`) |
| `frontend/src/pages/DashboardPage.test.tsx` | smoke |
| `frontend/src/pages/PerformancePage.tsx` | charts |

### Frontend — modified files
| Path | Change |
|------|--------|
| `frontend/src/router.tsx` | `/` = Dashboard; `/quick-analyze` = QuickAnalyze; add performance route |
| `frontend/src/layouts/AppLayout.tsx` | nav: add Dashboard, move 快速分析 to `/quick-analyze` |
| `frontend/src/pages/PortfolioDetailPage.tsx` | add "绩效" link/button |
| `frontend/src/pages/AlertFormPage.tsx` | add drawdown metric option (Task 7) |
| `frontend/src/lib/alert-api.ts` | add metric to types/labels (Task 7) |

---

## HTTP API (new)

```
GET /api/portfolios/:id/performance?range=7d|30d|90d|all   -> {points:[{t,value,cumulative_return_pct,drawdown_pct}], cumulative_return_pct, max_drawdown_pct, start_value, end_value, count}
GET /api/dashboard/overview                                 -> {portfolio_count, total_invested, recent_analysis_count, unread_notifications, latest_notifications:[...], active_alert_count, recent_alert_events:[...], upcoming_jobs:[...]}
```

Existing routes unchanged.

---

## Frontend routes (changed/added)

```
/                              DashboardPage          (was QuickAnalyzePage)
/quick-analyze                 QuickAnalyzePage       (moved)
/portfolios/:id/performance    PerformancePage        (new)
```

Sidebar nav: `仪表盘 (/, LayoutDashboard)`, `快速分析 (/quick-analyze, TrendingUp)`, then 组合/观察名单/调度/告警/设置 as before.

---

## Task List (overview)
1. `ListCompletedHoldings` repo method + `PerformanceService` (Series + MaxDrawdownPct) + tests
2. `DashboardService.GetOverview` + ports + tests
3. HTTP performance + dashboard handlers + router + main wiring + smoke
4. frontend performance-api + dashboard-api clients + test
5. frontend DashboardPage (`/`) + move quick-analyze + nav + routes
6. frontend PerformancePage (recharts) + portfolio-detail perf link
7. `portfolio_drawdown_pct` alert metric (domain + AlertService PerformancePort + main wiring + frontend form)
8. verify + README

Per-task detail with complete code follows below (appended incrementally).

---

## Task 1: ListCompletedHoldings repo method + PerformanceService

**Files:**
- Modify: `backend/internal/infrastructure/repository/analysis_run_repo.go`
- Modify: `backend/internal/infrastructure/repository/analysis_run_repo_test.go`
- Create: `backend/internal/application/performance_service.go`
- Create: `backend/internal/application/performance_service_test.go`

- [ ] **Step 1: Add failing repo test**

Append to `backend/internal/infrastructure/repository/analysis_run_repo_test.go`:

```go
func TestAnalysisRunRepository_ListCompletedHoldings(t *testing.T) {
	runRepo, pRepo := newRunRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	// One running (excluded), two completed.
	r1, _ := runRepo.Create(ctx, pid, domain.TriggeredByManual)
	_ = runRepo.Complete(ctx, r1, domain.AnalysisRun{
		Holdings: []domain.AnalyzedHolding{{Code: "AAPL", Amount: 100, Quote: domain.AssetQuote{Code: "AAPL", Price: 100}}},
	})
	r2, _ := runRepo.Create(ctx, pid, domain.TriggeredByScheduled)
	_ = runRepo.Complete(ctx, r2, domain.AnalysisRun{
		Holdings: []domain.AnalyzedHolding{{Code: "AAPL", Amount: 100, Quote: domain.AssetQuote{Code: "AAPL", Price: 110}}},
	})
	rRunning, _ := runRepo.Create(ctx, pid, domain.TriggeredByManual) // stays running
	_ = rRunning

	snaps, err := runRepo.ListCompletedHoldings(ctx, pid, 0)
	if err != nil {
		t.Fatalf("ListCompletedHoldings: %v", err)
	}
	if len(snaps) != 2 {
		t.Fatalf("expected 2 completed snapshots, got %d", len(snaps))
	}
	// ascending by started_at; both have one AAPL holding
	if len(snaps[0].Holdings) != 1 || snaps[0].Holdings[0].Code != "AAPL" {
		t.Fatalf("snapshot 0 holdings wrong: %+v", snaps[0].Holdings)
	}
	if snaps[0].StartedAt.After(snaps[1].StartedAt) {
		t.Fatal("expected ascending started_at order")
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/infrastructure/repository/ -run TestAnalysisRunRepository_ListCompletedHoldings -v
```
Expected: FAIL (undefined).

- [ ] **Step 3: Implement the repo method**

Append to `backend/internal/infrastructure/repository/analysis_run_repo.go` (it already imports `time`, `json`, `domain`, etc.):

```go
// HoldingsSnapshot is one completed run's holdings at a point in time (for performance).
type HoldingsSnapshot struct {
	StartedAt time.Time
	Holdings  []domain.AnalyzedHolding
}

// ListCompletedHoldings returns completed runs' holdings ordered by started_at ASC.
// sinceUnix=0 means all history.
func (r *AnalysisRunRepository) ListCompletedHoldings(ctx context.Context, portfolioID string, sinceUnix int64) ([]HoldingsSnapshot, error) {
	type row struct {
		StartedAt    int64  `db:"started_at"`
		HoldingsJSON string `db:"holdings_json"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT started_at, holdings_json FROM analysis_run
		WHERE portfolio_id = ? AND status = ? AND started_at >= ?
		ORDER BY started_at ASC`,
		portfolioID, string(domain.RunStatusCompleted), sinceUnix); err != nil {
		return nil, fmt.Errorf("analysis run list completed holdings: %w", err)
	}
	out := make([]HoldingsSnapshot, 0, len(rows))
	for _, row := range rows {
		var holdings []domain.AnalyzedHolding
		_ = json.Unmarshal([]byte(row.HoldingsJSON), &holdings)
		out = append(out, HoldingsSnapshot{StartedAt: time.Unix(row.StartedAt, 0).UTC(), Holdings: holdings})
	}
	return out, nil
}
```

- [ ] **Step 4: Run repo tests**

```bash
cd backend && go test ./internal/infrastructure/repository/ -v -count=1
```
Expected: PASS.

- [ ] **Step 5: Write failing PerformanceService test**

Create `backend/internal/application/performance_service_test.go`:

```go
package application

import (
	"context"
	"math"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

func approxEq(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

type fakePerfSource struct {
	snaps []repository.HoldingsSnapshot
}

func (f *fakePerfSource) ListCompletedHoldings(_ context.Context, _ string, _ int64) ([]repository.HoldingsSnapshot, error) {
	return f.snaps, nil
}

func snap(tsec int64, code string, amount, price float64) repository.HoldingsSnapshot {
	return repository.HoldingsSnapshot{
		StartedAt: time.Unix(tsec, 0).UTC(),
		Holdings:  []domain.AnalyzedHolding{{Code: code, Amount: amount, Quote: domain.AssetQuote{Code: code, Price: price}}},
	}
}

func TestPerformance_Series(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		snap(1000, "AAPL", 100, 100), // base: value 100
		snap(2000, "AAPL", 100, 110), // +10% -> value 110
		snap(3000, "AAPL", 100, 99),  // -1% from base -> value 99
	}}
	svc := NewPerformanceService(src)

	perf, err := svc.Series(context.Background(), "p1", "all")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if len(perf.Points) != 3 {
		t.Fatalf("expected 3 points, got %d", len(perf.Points))
	}
	if !approxEq(perf.Points[0].Value, 100) || !approxEq(perf.Points[1].Value, 110) || !approxEq(perf.Points[2].Value, 99) {
		t.Fatalf("unexpected values: %+v", perf.Points)
	}
	// cumulative return at end = 99/100 - 1 = -1%
	if !approxEq(perf.CumulativeReturnPct, -1.0) {
		t.Fatalf("expected cumret -1%%, got %v", perf.CumulativeReturnPct)
	}
	// peak 110, trough 99 -> drawdown (110-99)/110 = 10%
	if !approxEq(perf.MaxDrawdownPct, (110.0-99.0)/110.0*100) {
		t.Fatalf("expected max drawdown ~10%%, got %v", perf.MaxDrawdownPct)
	}
	if !approxEq(perf.StartValue, 100) || !approxEq(perf.EndValue, 99) {
		t.Fatalf("start/end wrong: %+v", perf)
	}
	// point cumulative return + drawdown populated
	if !approxEq(perf.Points[1].CumulativeReturnPct, 10) {
		t.Fatalf("point1 cumret expected 10%%, got %v", perf.Points[1].CumulativeReturnPct)
	}
}

func TestPerformance_EmptyHistory(t *testing.T) {
	svc := NewPerformanceService(&fakePerfSource{})
	perf, err := svc.Series(context.Background(), "p1", "all")
	if err != nil {
		t.Fatal(err)
	}
	if len(perf.Points) != 0 || perf.CumulativeReturnPct != 0 || perf.MaxDrawdownPct != 0 {
		t.Fatalf("expected zero performance for empty history, got %+v", perf)
	}
}

func TestPerformance_MultiHoldingWeighted(t *testing.T) {
	// AAPL 100@100 base, MSFT 300@100 base. Next: AAPL 120(+20%), MSFT 100(flat).
	// value(base)=400; value(t1)= 100*1.2 + 300*1.0 = 120+300 = 420 -> +5%
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		{StartedAt: time.Unix(1000, 0).UTC(), Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 100, Quote: domain.AssetQuote{Code: "AAPL", Price: 100}},
			{Code: "MSFT", Amount: 300, Quote: domain.AssetQuote{Code: "MSFT", Price: 100}},
		}},
		{StartedAt: time.Unix(2000, 0).UTC(), Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 100, Quote: domain.AssetQuote{Code: "AAPL", Price: 120}},
			{Code: "MSFT", Amount: 300, Quote: domain.AssetQuote{Code: "MSFT", Price: 100}},
		}},
	}}
	svc := NewPerformanceService(src)
	perf, _ := svc.Series(context.Background(), "p1", "all")
	if !approxEq(perf.Points[0].Value, 400) || !approxEq(perf.Points[1].Value, 420) {
		t.Fatalf("weighted values wrong: %+v", perf.Points)
	}
	if !approxEq(perf.CumulativeReturnPct, 5.0) {
		t.Fatalf("expected +5%%, got %v", perf.CumulativeReturnPct)
	}
}

func TestPerformance_MaxDrawdownPct(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		snap(1000, "AAPL", 100, 100),
		snap(2000, "AAPL", 100, 120), // peak value 120
		snap(3000, "AAPL", 100, 90),  // trough 90 -> dd (120-90)/120 = 25%
	}}
	svc := NewPerformanceService(src)
	dd, err := svc.MaxDrawdownPct(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if !approxEq(dd, 25.0) {
		t.Fatalf("expected 25%% drawdown, got %v", dd)
	}
}
```

- [ ] **Step 6: Implement PerformanceService**

Create `backend/internal/application/performance_service.go`:

```go
package application

import (
	"context"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// PerformanceSnapshotSource yields a portfolio's completed-run holdings over time.
type PerformanceSnapshotSource interface {
	ListCompletedHoldings(ctx context.Context, portfolioID string, sinceUnix int64) ([]repository.HoldingsSnapshot, error)
}

type PerformanceService struct {
	src PerformanceSnapshotSource
}

func NewPerformanceService(src PerformanceSnapshotSource) *PerformanceService {
	return &PerformanceService{src: src}
}

// PerfPoint is one point on the performance series.
type PerfPoint struct {
	T                   time.Time `json:"t"`
	Value               float64   `json:"value"`
	CumulativeReturnPct float64   `json:"cumulative_return_pct"`
	DrawdownPct         float64   `json:"drawdown_pct"`
}

// Performance is the full series + summary stats.
type Performance struct {
	Points              []PerfPoint `json:"points"`
	CumulativeReturnPct float64     `json:"cumulative_return_pct"`
	MaxDrawdownPct      float64     `json:"max_drawdown_pct"`
	StartValue          float64     `json:"start_value"`
	EndValue            float64     `json:"end_value"`
	Count               int         `json:"count"`
}

func rangeToSince(rng string, now time.Time) int64 {
	switch rng {
	case "7d":
		return now.Add(-7 * 24 * time.Hour).Unix()
	case "30d":
		return now.Add(-30 * 24 * time.Hour).Unix()
	case "90d":
		return now.Add(-90 * 24 * time.Hour).Unix()
	default: // "all" or anything else
		return 0
	}
}

func (s *PerformanceService) Series(ctx context.Context, portfolioID, rng string) (Performance, error) {
	since := rangeToSince(rng, time.Now())
	snaps, err := s.src.ListCompletedHoldings(ctx, portfolioID, since)
	if err != nil {
		return Performance{}, err
	}
	return computePerformance(snaps), nil
}

// MaxDrawdownPct computes drawdown over ALL completed history (used by alerts).
func (s *PerformanceService) MaxDrawdownPct(ctx context.Context, portfolioID string) (float64, error) {
	snaps, err := s.src.ListCompletedHoldings(ctx, portfolioID, 0)
	if err != nil {
		return 0, err
	}
	return computePerformance(snaps).MaxDrawdownPct, nil
}

// computePerformance applies the notional-shares-at-first-observed-price model.
func computePerformance(snaps []repository.HoldingsSnapshot) Performance {
	if len(snaps) == 0 {
		return Performance{Points: []PerfPoint{}}
	}
	base := map[string]float64{} // code -> first observed price
	points := make([]PerfPoint, 0, len(snaps))
	var peak float64
	var maxDD float64

	for _, snap := range snaps {
		var value float64
		for _, h := range snap.Holdings {
			price, ok := domain.QuotePrice(h.Quote)
			if !ok {
				value += h.Amount // no price -> contribute cost basis (ratio 1)
				continue
			}
			if _, seen := base[h.Code]; !seen {
				base[h.Code] = price
			}
			b := base[h.Code]
			if b == 0 {
				value += h.Amount
				continue
			}
			value += h.Amount * (price / b)
		}
		points = append(points, PerfPoint{T: snap.StartedAt, Value: value})
		if value > peak {
			peak = value
		}
		if peak > 0 {
			dd := (peak - value) / peak * 100
			if dd > maxDD {
				maxDD = dd
			}
		}
	}

	start := points[0].Value
	end := points[len(points)-1].Value
	for i := range points {
		if start != 0 {
			points[i].CumulativeReturnPct = (points[i].Value/start - 1) * 100
		}
		// per-point drawdown vs running peak up to that point
		var p float64
		for j := 0; j <= i; j++ {
			if points[j].Value > p {
				p = points[j].Value
			}
		}
		if p > 0 {
			points[i].DrawdownPct = (p - points[i].Value) / p * 100
		}
	}

	cumRet := 0.0
	if start != 0 {
		cumRet = (end/start - 1) * 100
	}
	return Performance{
		Points:              points,
		CumulativeReturnPct: cumRet,
		MaxDrawdownPct:      maxDD,
		StartValue:          start,
		EndValue:            end,
		Count:               len(points),
	}
}
```

- [ ] **Step 7: Run tests + full suite**

```bash
cd backend && go test ./internal/application/ ./internal/infrastructure/repository/ -v -count=1
cd backend && go test ./... -count=1
```
Expected: all PASS.

- [ ] **Step 8: Commit**

```bash
git add backend/internal/infrastructure/repository/analysis_run_repo.go backend/internal/infrastructure/repository/analysis_run_repo_test.go backend/internal/application/performance_service.go backend/internal/application/performance_service_test.go
git commit -m "Phase 4: add ListCompletedHoldings + PerformanceService (value/return/drawdown)"
```

---

## Task 2: DashboardService.GetOverview

**Files:**
- Create: `backend/internal/application/dashboard_service.go`
- Create: `backend/internal/application/dashboard_service_test.go`

`DashboardService` aggregates read-only ports over existing repos into one overview struct. No new persistence.

- [ ] **Step 1: Write failing test**

Create `backend/internal/application/dashboard_service_test.go`:

```go
package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeDashPortfolios struct{ items []domain.Portfolio }

func (f *fakeDashPortfolios) List(_ context.Context) ([]domain.Portfolio, error) { return f.items, nil }

type fakeDashRuns struct{ summaries []repository.RunSummary }

func (f *fakeDashRuns) ListByPortfolio(_ context.Context, _ string, _ int) ([]repository.RunSummary, error) {
	return f.summaries, nil
}

type fakeDashNotifications struct {
	unread int
	latest []domain.Notification
}

func (f *fakeDashNotifications) UnreadCount(_ context.Context) (int, error) { return f.unread, nil }
func (f *fakeDashNotifications) List(_ context.Context, _ bool, _ int) ([]domain.Notification, error) {
	return f.latest, nil
}

type fakeDashAlerts struct {
	rules  []domain.AlertRule
	events []domain.AlertEvent
}

func (f *fakeDashAlerts) ListRules(_ context.Context) ([]domain.AlertRule, error) { return f.rules, nil }
func (f *fakeDashAlerts) ListEventsByPortfolio(_ context.Context, _ string, _ int) ([]domain.AlertEvent, error) {
	return f.events, nil
}

type fakeDashSchedules struct{ jobs []domain.ScheduledJob }

func (f *fakeDashSchedules) ListEnabled(_ context.Context) ([]domain.ScheduledJob, error) { return f.jobs, nil }

func TestDashboard_GetOverview(t *testing.T) {
	now := time.Now()
	svc := NewDashboardService(DashboardServiceArgs{
		Portfolios: &fakeDashPortfolios{items: []domain.Portfolio{
			{ID: "p1", Name: "A", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}, {Code: "MSFT", Amount: 200}}},
			{ID: "p2", Name: "B", Holdings: []domain.Holding{{Code: "TSLA", Amount: 50}}},
		}},
		Runs: &fakeDashRuns{summaries: []repository.RunSummary{
			{ID: "r1", StartedAt: now.Add(-1 * time.Hour)},
			{ID: "r2", StartedAt: now.Add(-200 * time.Hour)}, // older than 7d
		}},
		Notifications: &fakeDashNotifications{unread: 3, latest: []domain.Notification{{ID: "n1", Title: "hi"}}},
		Alerts: &fakeDashAlerts{
			rules:  []domain.AlertRule{{ID: "a1", Enabled: true}, {ID: "a2", Enabled: false}},
			events: []domain.AlertEvent{{ID: "e1", Message: "fired"}},
		},
		Schedules: &fakeDashSchedules{jobs: []domain.ScheduledJob{{ID: "s1", Name: "daily", Enabled: true}}},
	})

	ov, err := svc.GetOverview(context.Background())
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.PortfolioCount != 2 {
		t.Fatalf("expected 2 portfolios, got %d", ov.PortfolioCount)
	}
	if ov.TotalInvested != 350 {
		t.Fatalf("expected total invested 350, got %v", ov.TotalInvested)
	}
	if ov.RecentAnalysisCount != 1 {
		t.Fatalf("expected 1 recent (7d) analysis, got %d", ov.RecentAnalysisCount)
	}
	if ov.UnreadNotifications != 3 || len(ov.LatestNotifications) != 1 {
		t.Fatalf("notifications wrong: %+v", ov)
	}
	if ov.ActiveAlertCount != 1 {
		t.Fatalf("expected 1 active alert, got %d", ov.ActiveAlertCount)
	}
	if len(ov.UpcomingJobs) != 1 {
		t.Fatalf("expected 1 upcoming job, got %d", len(ov.UpcomingJobs))
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/application/ -run TestDashboard -v
```
Expected: FAIL.

- [ ] **Step 3: Implement DashboardService**

Create `backend/internal/application/dashboard_service.go`:

```go
package application

import (
	"context"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type DashPortfolioReader interface {
	List(ctx context.Context) ([]domain.Portfolio, error)
}
type DashRunReader interface {
	ListByPortfolio(ctx context.Context, portfolioID string, limit int) ([]repository.RunSummary, error)
}
type DashNotificationReader interface {
	UnreadCount(ctx context.Context) (int, error)
	List(ctx context.Context, unreadOnly bool, limit int) ([]domain.Notification, error)
}
type DashAlertReader interface {
	ListRules(ctx context.Context) ([]domain.AlertRule, error)
	ListEventsByPortfolio(ctx context.Context, portfolioID string, limit int) ([]domain.AlertEvent, error)
}
type DashScheduleReader interface {
	ListEnabled(ctx context.Context) ([]domain.ScheduledJob, error)
}

type DashboardServiceArgs struct {
	Portfolios    DashPortfolioReader
	Runs          DashRunReader
	Notifications DashNotificationReader
	Alerts        DashAlertReader
	Schedules     DashScheduleReader
}

type DashboardService struct {
	portfolios    DashPortfolioReader
	runs          DashRunReader
	notifications DashNotificationReader
	alerts        DashAlertReader
	schedules     DashScheduleReader
}

func NewDashboardService(args DashboardServiceArgs) *DashboardService {
	return &DashboardService{
		portfolios: args.Portfolios, runs: args.Runs, notifications: args.Notifications,
		alerts: args.Alerts, schedules: args.Schedules,
	}
}

type Overview struct {
	PortfolioCount      int                    `json:"portfolio_count"`
	TotalInvested       float64                `json:"total_invested"`
	RecentAnalysisCount int                    `json:"recent_analysis_count"`
	UnreadNotifications int                    `json:"unread_notifications"`
	LatestNotifications []domain.Notification  `json:"latest_notifications"`
	ActiveAlertCount    int                    `json:"active_alert_count"`
	RecentAlertEvents   []domain.AlertEvent    `json:"recent_alert_events"`
	UpcomingJobs        []domain.ScheduledJob  `json:"upcoming_jobs"`
}

func (s *DashboardService) GetOverview(ctx context.Context) (Overview, error) {
	var ov Overview

	portfolios, err := s.portfolios.List(ctx)
	if err != nil {
		return ov, err
	}
	ov.PortfolioCount = len(portfolios)
	weekAgo := time.Now().Add(-7 * 24 * time.Hour)
	for _, p := range portfolios {
		for _, h := range p.Holdings {
			ov.TotalInvested += h.Amount
		}
		runs, err := s.runs.ListByPortfolio(ctx, p.ID, 100)
		if err != nil {
			return ov, err
		}
		for _, r := range runs {
			if r.StartedAt.After(weekAgo) {
				ov.RecentAnalysisCount++
			}
		}
		events, err := s.alerts.ListEventsByPortfolio(ctx, p.ID, 5)
		if err != nil {
			return ov, err
		}
		ov.RecentAlertEvents = append(ov.RecentAlertEvents, events...)
	}

	unread, err := s.notifications.UnreadCount(ctx)
	if err != nil {
		return ov, err
	}
	ov.UnreadNotifications = unread
	latest, err := s.notifications.List(ctx, false, 3)
	if err != nil {
		return ov, err
	}
	ov.LatestNotifications = latest

	rules, err := s.alerts.ListRules(ctx)
	if err != nil {
		return ov, err
	}
	for _, r := range rules {
		if r.Enabled {
			ov.ActiveAlertCount++
		}
	}

	jobs, err := s.schedules.ListEnabled(ctx)
	if err != nil {
		return ov, err
	}
	ov.UpcomingJobs = jobs

	// trim recent alert events to most recent 5 overall (cheap: cap)
	if len(ov.RecentAlertEvents) > 5 {
		ov.RecentAlertEvents = ov.RecentAlertEvents[:5]
	}
	if ov.LatestNotifications == nil {
		ov.LatestNotifications = []domain.Notification{}
	}
	if ov.RecentAlertEvents == nil {
		ov.RecentAlertEvents = []domain.AlertEvent{}
	}
	if ov.UpcomingJobs == nil {
		ov.UpcomingJobs = []domain.ScheduledJob{}
	}
	return ov, nil
}
```

- [ ] **Step 4: Run tests + full suite**

```bash
cd backend && go test ./internal/application/ -v -count=1
cd backend && go test ./... -count=1
```
Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/dashboard_service.go backend/internal/application/dashboard_service_test.go
git commit -m "Phase 4: add DashboardService.GetOverview aggregator"
```

---

## Task 3: HTTP performance + dashboard handlers + router + main wiring

**Files:**
- Create: `backend/internal/interfaces/http/handlers_performance.go`
- Create: `backend/internal/interfaces/http/handlers_dashboard.go`
- Create: `backend/internal/interfaces/http/handlers_performance_test.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/main.go`

- [ ] **Step 1: Implement handlers**

Create `backend/internal/interfaces/http/handlers_performance.go`:

```go
package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"

	"github.com/gin-gonic/gin"
)

type PerformanceUseCase interface {
	Series(ctx context.Context, portfolioID, rng string) (application.Performance, error)
}

type PerformanceHandler struct {
	perf PerformanceUseCase
}

func NewPerformanceHandler(p PerformanceUseCase) PerformanceHandler { return PerformanceHandler{perf: p} }

func (h PerformanceHandler) Get(c *gin.Context) {
	rng := c.Query("range")
	if rng == "" {
		rng = "all"
	}
	perf, err := h.perf.Series(c.Request.Context(), c.Param("id"), rng)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, perf)
}
```

Create `backend/internal/interfaces/http/handlers_dashboard.go`:

```go
package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"

	"github.com/gin-gonic/gin"
)

type DashboardUseCase interface {
	GetOverview(ctx context.Context) (application.Overview, error)
}

type DashboardHandler struct {
	dashboard DashboardUseCase
}

func NewDashboardHandler(d DashboardUseCase) DashboardHandler { return DashboardHandler{dashboard: d} }

func (h DashboardHandler) Overview(c *gin.Context) {
	ov, err := h.dashboard.GetOverview(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, ov)
}
```

- [ ] **Step 2: Wire routes in router.go**

Edit `RouterArgs` — add:
```go
	PerformanceHandler  PerformanceHandler
	DashboardHandler    DashboardHandler
```
Inside the `api` group add:
```go
		api.GET("/portfolios/:id/performance", args.PerformanceHandler.Get)
		api.GET("/dashboard/overview", args.DashboardHandler.Overview)
```
**Gin note:** `/portfolios/:id/performance` uses param `:id` — consistent with the other `/portfolios/:id/...` routes (no wildcard conflict).

- [ ] **Step 3: Write handler test**

Create `backend/internal/interfaces/http/handlers_performance_test.go`:

```go
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
)

type fakePerfUC struct{ perf application.Performance }

func (f fakePerfUC) Series(_ context.Context, _, _ string) (application.Performance, error) {
	return f.perf, nil
}

type fakeDashUC struct{ ov application.Overview }

func (f fakeDashUC) GetOverview(_ context.Context) (application.Overview, error) { return f.ov, nil }

func newPerfRouter(t *testing.T, perf application.Performance, ov application.Overview) http.Handler {
	t.Helper()
	return NewRouter(RouterArgs{
		PortfolioUseCase:   settingsTestPortfolioUseCase{},
		SettingsUseCase:    &fakeSettings{},
		PerformanceHandler: NewPerformanceHandler(fakePerfUC{perf: perf}),
		DashboardHandler:   NewDashboardHandler(fakeDashUC{ov: ov}),
		AllowedOrigins:     []string{"*"},
	})
}

func TestGetPerformance(t *testing.T) {
	r := newPerfRouter(t, application.Performance{CumulativeReturnPct: 12.5, MaxDrawdownPct: 4.0, Count: 3}, application.Overview{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/performance?range=30d", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var perf application.Performance
	json.Unmarshal(rec.Body.Bytes(), &perf)
	if perf.CumulativeReturnPct != 12.5 || perf.Count != 3 {
		t.Fatalf("unexpected perf: %+v", perf)
	}
}

func TestGetDashboardOverview(t *testing.T) {
	r := newPerfRouter(t, application.Performance{}, application.Overview{PortfolioCount: 4, TotalInvested: 1000})
	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/overview", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var ov application.Overview
	json.Unmarshal(rec.Body.Bytes(), &ov)
	if ov.PortfolioCount != 4 || ov.TotalInvested != 1000 {
		t.Fatalf("unexpected overview: %+v", ov)
	}
}
```

- [ ] **Step 4: Run http tests + full suite**

```bash
cd backend && go test ./internal/interfaces/http/ -v -count=1
cd backend && go test ./... -count=1
```
Expected: all PASS (existing handler tests still pass — new RouterArgs fields are additive/zero-valued).

- [ ] **Step 5: Wire main.go**

After the analysis repos/services are built (and `alertService` exists), build:
```go
	performanceService := application.NewPerformanceService(runRepo)
	dashboardService := application.NewDashboardService(application.DashboardServiceArgs{
		Portfolios:    portfolioRepo,
		Runs:          runRepo,
		Notifications: notificationService,
		Alerts:        alertRepo,
		Schedules:     scheduleRepo,
	})
```
**Type checks:** `runRepo` (`*repository.AnalysisRunRepository`) satisfies `application.PerformanceSnapshotSource` (ListCompletedHoldings) AND `application.DashRunReader` (ListByPortfolio). `portfolioRepo` satisfies `DashPortfolioReader` (List). `notificationService` satisfies `DashNotificationReader` (UnreadCount + List). `alertRepo` satisfies `DashAlertReader` (ListRules + ListEventsByPortfolio). `scheduleRepo` satisfies `DashScheduleReader` (ListEnabled).

Pass into `NewRouter`:
```go
		PerformanceHandler:  httpapi.NewPerformanceHandler(performanceService),
		DashboardHandler:    httpapi.NewDashboardHandler(dashboardService),
```

- [ ] **Step 6: Build + smoke**

```bash
cd backend && go build -o /tmp/market-p4 . && echo build-ok
rm -f /tmp/p4.db /tmp/p4.db-wal /tmp/p4.db-shm
DB_PATH=/tmp/p4.db /tmp/market-p4 >/tmp/p4.log 2>&1 &
SRV=$!
sleep 2
PID=$(curl -sS -X POST http://localhost:8000/api/portfolios -H 'Content-Type: application/json' -d '{"name":"Perf","holdings":[{"code":"AAPL","amount":100}]}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "=== performance (empty history) ==="; curl -sS "http://localhost:8000/api/portfolios/$PID/performance?range=all"
echo; echo "=== dashboard overview ==="; curl -sS http://localhost:8000/api/dashboard/overview
echo; kill $SRV 2>/dev/null; wait $SRV 2>/dev/null
lsof -ti tcp:8000 >/dev/null 2>&1 && echo "PORT BOUND" || echo "port clear"
rm -f /tmp/p4.db /tmp/p4.db-wal /tmp/p4.db-shm /tmp/market-p4
```
Expected: performance returns `{"points":[],...,"count":0}`; dashboard returns `{"portfolio_count":1,"total_invested":100,...}`; port clear.

- [ ] **Step 7: Commit**

```bash
git add backend/internal/interfaces/http/handlers_performance.go backend/internal/interfaces/http/handlers_dashboard.go backend/internal/interfaces/http/handlers_performance_test.go backend/internal/interfaces/http/router.go backend/main.go
git commit -m "Phase 4: wire performance + dashboard HTTP endpoints"
```

---

## Task 4: Frontend performance-api + dashboard-api clients

**Files:**
- Create: `frontend/src/lib/performance-api.ts`
- Create: `frontend/src/lib/dashboard-api.ts`
- Create: `frontend/src/lib/dashboard-api.test.ts`

- [ ] **Step 1: performance-api.ts**

```ts
import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export type PerfPoint = {
  t: string
  value: number
  cumulative_return_pct: number
  drawdown_pct: number
}

export type Performance = {
  points: PerfPoint[]
  cumulative_return_pct: number
  max_drawdown_pct: number
  start_value: number
  end_value: number
  count: number
}

export type PerfRange = '7d' | '30d' | '90d' | 'all'

export async function getPerformance(portfolioId: string, range: PerfRange = 'all'): Promise<Performance> {
  return (await client.get<Performance>(`/portfolios/${portfolioId}/performance`, { params: { range } })).data
}
```

- [ ] **Step 2: dashboard-api.ts**

```ts
import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export type DashNotification = { id: string; title: string; severity: string; created_at: string }
export type DashAlertEvent = { id: string; message: string; severity: string; fired_at: string }
export type DashJob = { id: string; name: string; cron_expr: string; next_run_at?: string }

export type Overview = {
  portfolio_count: number
  total_invested: number
  recent_analysis_count: number
  unread_notifications: number
  latest_notifications: DashNotification[]
  active_alert_count: number
  recent_alert_events: DashAlertEvent[]
  upcoming_jobs: DashJob[]
}

export async function getOverview(): Promise<Overview> {
  return (await client.get<Overview>('/dashboard/overview')).data
}
```

- [ ] **Step 3: dashboard-api.test.ts**

```ts
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('dashboard-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('getOverview GETs /dashboard/overview', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { portfolio_count: 2, total_invested: 300 } })
    const { getOverview } = await import('./dashboard-api')
    const ov = await getOverview()
    expect(ov.portfolio_count).toBe(2)
    expect(mockedAxios.get).toHaveBeenCalledWith('/dashboard/overview')
  })
})
```

- [ ] **Step 4: Test + lint + build**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/performance-api.ts frontend/src/lib/dashboard-api.ts frontend/src/lib/dashboard-api.test.ts
git commit -m "Phase 4: frontend performance + dashboard API clients"
```

---

## Task 5: Frontend DashboardPage (new `/`) + move quick-analyze + nav + routes

**Files:**
- Create: `frontend/src/pages/DashboardPage.tsx`
- Create: `frontend/src/pages/DashboardPage.test.tsx`
- Modify: `frontend/src/router.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`

- [ ] **Step 1: DashboardPage.tsx**

```tsx
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Bell, BellRing, Briefcase, CalendarClock, TrendingUp } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { getOverview } from '@/lib/dashboard-api'

function StatCard({ title, value, hint }: { title: string; value: string | number; hint?: string }) {
  return (
    <Card>
      <CardHeader className="pb-2"><CardTitle className="text-sm font-medium text-slate-500">{title}</CardTitle></CardHeader>
      <CardContent>
        <p className="text-2xl font-bold text-slate-950">{value}</p>
        {hint && <p className="mt-1 text-xs text-slate-400">{hint}</p>}
      </CardContent>
    </Card>
  )
}

export function DashboardPage() {
  const { data, isLoading, isError } = useQuery({ queryKey: ['dashboard'], queryFn: getOverview })

  if (isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  if (isError || !data) return <p className="text-sm text-red-600">加载失败</p>

  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold text-slate-950">仪表盘</h1>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard title="组合" value={data.portfolio_count} hint={`总投入 ${data.total_invested.toLocaleString()}`} />
        <StatCard title="近 7 天分析" value={data.recent_analysis_count} hint="次" />
        <StatCard title="未读通知" value={data.unread_notifications} />
        <StatCard title="活跃告警" value={data.active_alert_count} hint="条规则" />
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <Card>
          <CardHeader className="flex-row items-center gap-2"><Bell className="h-4 w-4 text-slate-500" /><CardTitle className="text-base">最新通知</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.latest_notifications.length === 0 && <p className="text-slate-400">暂无</p>}
            {data.latest_notifications.map((n) => (
              <div key={n.id} className="border-b border-slate-100 pb-1">
                <p className="text-slate-700">{n.title}</p>
                <p className="text-xs text-slate-400">{new Date(n.created_at).toLocaleString()}</p>
              </div>
            ))}
            <Link to="/notifications" className="text-xs text-indigo-600 hover:underline">查看全部 →</Link>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><BellRing className="h-4 w-4 text-slate-500" /><CardTitle className="text-base">最近告警</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.recent_alert_events.length === 0 && <p className="text-slate-400">暂无</p>}
            {data.recent_alert_events.map((e) => (
              <div key={e.id} className="border-b border-slate-100 pb-1">
                <p className="text-slate-700">{e.message}</p>
                <p className="text-xs text-slate-400">{new Date(e.fired_at).toLocaleString()}</p>
              </div>
            ))}
            <Link to="/alert-events" className="text-xs text-indigo-600 hover:underline">查看全部 →</Link>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><CalendarClock className="h-4 w-4 text-slate-500" /><CardTitle className="text-base">即将执行</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.upcoming_jobs.length === 0 && <p className="text-slate-400">暂无启用的调度</p>}
            {data.upcoming_jobs.map((j) => (
              <div key={j.id} className="border-b border-slate-100 pb-1">
                <p className="text-slate-700">{j.name}</p>
                <p className="text-xs text-slate-400"><code>{j.cron_expr}</code>{j.next_run_at ? ` · 下次 ${new Date(j.next_run_at).toLocaleString()}` : ''}</p>
              </div>
            ))}
            <Link to="/schedules" className="text-xs text-indigo-600 hover:underline">查看全部 →</Link>
          </CardContent>
        </Card>
      </div>

      <div className="flex gap-3">
        <Link to="/portfolios" className="inline-flex items-center gap-2 text-sm text-indigo-600 hover:underline"><Briefcase className="h-4 w-4" /> 管理组合</Link>
        <Link to="/quick-analyze" className="inline-flex items-center gap-2 text-sm text-indigo-600 hover:underline"><TrendingUp className="h-4 w-4" /> 快速分析</Link>
      </div>
    </div>
  )
}
```

- [ ] **Step 2: Update router.tsx**

Change the index route from QuickAnalyze to Dashboard, and add quick-analyze + performance routes. Add imports:
```tsx
import { DashboardPage } from '@/pages/DashboardPage'
import { PerformancePage } from '@/pages/PerformancePage'
```
Change `{ index: true, element: <QuickAnalyzePage /> }` to:
```tsx
      { index: true, element: <DashboardPage /> },
      { path: 'quick-analyze', element: <QuickAnalyzePage /> },
```
And add (near the other portfolio routes):
```tsx
      { path: 'portfolios/:id/performance', element: <PerformancePage /> },
```
**Note:** `PerformancePage` is created in Task 6. To keep this task building, create a minimal stub now and let Task 6 replace it:
Create `frontend/src/pages/PerformancePage.tsx`:
```tsx
export function PerformancePage() {
  return <div>绩效 (Task 6)</div>
}
```

- [ ] **Step 3: Update AppLayout.tsx nav**

Update lucide import to include `LayoutDashboard`. Update navItems:
```tsx
const navItems = [
  { to: '/', label: '仪表盘', icon: LayoutDashboard },
  { to: '/quick-analyze', label: '快速分析', icon: TrendingUp },
  { to: '/portfolios', label: '组合', icon: Briefcase },
  { to: '/watchlists', label: '观察名单', icon: Eye },
  { to: '/schedules', label: '调度', icon: CalendarClock },
  { to: '/alerts', label: '告警', icon: BellRing },
  { to: '/settings', label: '设置', icon: SettingsIcon },
]
```
(The `end={item.to === '/'}` logic on the NavLink already handles exact-match for `/`.)

- [ ] **Step 4: DashboardPage.test.tsx**

```tsx
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { DashboardPage } from './DashboardPage'

vi.mock('@/lib/dashboard-api', () => ({ getOverview: vi.fn() }))
import { getOverview } from '@/lib/dashboard-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><DashboardPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('DashboardPage', () => {
  beforeEach(() => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 2, total_invested: 300, recent_analysis_count: 4,
      unread_notifications: 1, latest_notifications: [{ id: 'n1', title: 'AAPL 告警', severity: 'warning', created_at: '2026-06-03T00:00:00Z' }],
      active_alert_count: 1, recent_alert_events: [], upcoming_jobs: [],
    })
  })
  afterEach(() => cleanup())

  it('renders stat cards', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('仪表盘')).toBeInTheDocument())
    expect(screen.getByText('近 7 天分析')).toBeInTheDocument()
    expect(screen.getByText('AAPL 告警')).toBeInTheDocument()
  })
})
```

- [ ] **Step 5: Test + lint + build**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS (build confirms the router + stub PerformancePage compile).

- [ ] **Step 6: Commit**

```bash
git add frontend/src/pages/DashboardPage.tsx frontend/src/pages/DashboardPage.test.tsx frontend/src/pages/PerformancePage.tsx frontend/src/router.tsx frontend/src/layouts/AppLayout.tsx
git commit -m "Phase 4: Dashboard home page + move quick-analyze to /quick-analyze + nav"
```

---

## Task 6: Frontend PerformancePage (recharts) + portfolio-detail perf link

**Files:**
- Modify: `frontend/src/pages/PerformancePage.tsx` (replace stub)
- Modify: `frontend/src/pages/PortfolioDetailPage.tsx` (add 绩效 link)

- [ ] **Step 1: PerformancePage.tsx**

```tsx
import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Area, AreaChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { getPerformance, type PerfRange } from '@/lib/performance-api'

const RANGES: { label: string; value: PerfRange }[] = [
  { label: '7天', value: '7d' },
  { label: '30天', value: '30d' },
  { label: '90天', value: '90d' },
  { label: '全部', value: 'all' },
]

export function PerformancePage() {
  const { id } = useParams()
  const [range, setRange] = useState<PerfRange>('all')
  const { data, isLoading, isError } = useQuery({
    queryKey: ['performance', id, range],
    queryFn: () => getPerformance(id!, range),
    enabled: !!id,
  })

  const chartData = (data?.points ?? []).map((p) => ({
    t: new Date(p.t).toLocaleDateString(),
    value: Number(p.value.toFixed(2)),
    ret: Number(p.cumulative_return_pct.toFixed(2)),
    dd: Number(p.drawdown_pct.toFixed(2)),
  }))

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-bold text-slate-950">绩效</h1>
        <div className="flex gap-2">
          {RANGES.map((r) => (
            <Button key={r.value} size="sm" variant={range === r.value ? 'secondary' : 'outline'} onClick={() => setRange(r.value)}>{r.label}</Button>
          ))}
          <Button asChild variant="outline" size="sm"><Link to={`/portfolios/${id}`}>返回</Link></Button>
        </div>
      </div>

      <p className="text-xs text-slate-400">
        基于「首次分析价格买入并持有」的名义模型（非真实市值）。需要该组合有 ≥2 次已完成分析才有曲线。
      </p>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {isError && <p className="text-sm text-red-600">加载失败</p>}
      {data && data.count === 0 && <p className="text-sm text-slate-500">暂无足够的分析历史。先对该组合多跑几次分析。</p>}

      {data && data.count > 0 && (
        <>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Card><CardHeader className="pb-2"><CardTitle className="text-sm text-slate-500">累计收益</CardTitle></CardHeader><CardContent><p className={`text-2xl font-bold ${data.cumulative_return_pct >= 0 ? 'text-emerald-600' : 'text-red-600'}`}>{data.cumulative_return_pct.toFixed(2)}%</p></CardContent></Card>
            <Card><CardHeader className="pb-2"><CardTitle className="text-sm text-slate-500">最大回撤</CardTitle></CardHeader><CardContent><p className="text-2xl font-bold text-amber-600">{data.max_drawdown_pct.toFixed(2)}%</p></CardContent></Card>
            <Card><CardHeader className="pb-2"><CardTitle className="text-sm text-slate-500">观测点</CardTitle></CardHeader><CardContent><p className="text-2xl font-bold text-slate-950">{data.count}</p></CardContent></Card>
          </div>

          <Card>
            <CardHeader><CardTitle className="text-base">名义价值曲线</CardTitle></CardHeader>
            <CardContent>
              <ResponsiveContainer width="100%" height={240}>
                <AreaChart data={chartData}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#eee" />
                  <XAxis dataKey="t" tick={{ fontSize: 11 }} />
                  <YAxis tick={{ fontSize: 11 }} domain={['auto', 'auto']} />
                  <Tooltip />
                  <Area type="monotone" dataKey="value" stroke="#6366f1" fill="#c7d2fe" />
                </AreaChart>
              </ResponsiveContainer>
            </CardContent>
          </Card>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <Card>
              <CardHeader><CardTitle className="text-base">累计收益率 (%)</CardTitle></CardHeader>
              <CardContent>
                <ResponsiveContainer width="100%" height={200}>
                  <LineChart data={chartData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#eee" />
                    <XAxis dataKey="t" tick={{ fontSize: 11 }} />
                    <YAxis tick={{ fontSize: 11 }} />
                    <Tooltip />
                    <Line type="monotone" dataKey="ret" stroke="#10b981" dot={false} />
                  </LineChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>
            <Card>
              <CardHeader><CardTitle className="text-base">回撤 (%)</CardTitle></CardHeader>
              <CardContent>
                <ResponsiveContainer width="100%" height={200}>
                  <AreaChart data={chartData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#eee" />
                    <XAxis dataKey="t" tick={{ fontSize: 11 }} />
                    <YAxis tick={{ fontSize: 11 }} />
                    <Tooltip />
                    <Area type="monotone" dataKey="dd" stroke="#f59e0b" fill="#fde68a" />
                  </AreaChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>
          </div>
        </>
      )}
    </div>
  )
}
```

- [ ] **Step 2: Add 绩效 link on PortfolioDetailPage**

Edit `frontend/src/pages/PortfolioDetailPage.tsx`. In the action buttons row (where 立即分析 / 历史 / 编辑 / 删除 are), add a 绩效 button. Find the `<Button asChild variant="outline"><Link to={`/portfolios/${id}/history`}>历史</Link></Button>` and add right after it:
```tsx
          <Button asChild variant="outline">
            <Link to={`/portfolios/${id}/performance`}>绩效</Link>
          </Button>
```

- [ ] **Step 3: Test + lint + build**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS. (recharts `AreaChart`/`LineChart`/`Area`/`Line` are part of the same recharts package already used by SummaryCard.)

- [ ] **Step 4: Commit**

```bash
git add frontend/src/pages/PerformancePage.tsx frontend/src/pages/PortfolioDetailPage.tsx
git commit -m "Phase 4: performance charts page + portfolio-detail link"
```

---

## Task 7: portfolio_drawdown_pct alert metric

**Files:**
- Modify: `backend/internal/domain/alert.go`
- Modify: `backend/internal/domain/alert_test.go`
- Modify: `backend/internal/application/alert_service.go`
- Modify: `backend/internal/application/alert_service_test.go`
- Modify: `backend/main.go`
- Modify: `frontend/src/lib/alert-api.ts`
- Modify: `frontend/src/pages/AlertFormPage.tsx`

This adds a portfolio-scope drawdown metric. The pure price engine is untouched; AlertService computes drawdown via a new optional `PerformancePort` and builds the Result directly. Drawdown uses ALL completed history (no window param — avoids a schema change).

- [ ] **Step 1: domain — add the metric**

Edit `backend/internal/domain/alert.go`:
- Add constant: `MetricPortfolioDrawdownPct AlertMetric = "portfolio_drawdown_pct"`
- Extend `Valid()` switch to include it.
- `RequiresCode()` stays false for it (portfolio-scope) — it already returns false for non-holding metrics, so no change needed there.

Edit `backend/internal/domain/alert_test.go` `TestAlertMetricValid`: add `MetricPortfolioDrawdownPct` to the valid list; assert `MetricPortfolioDrawdownPct.RequiresCode()` is false.

- [ ] **Step 2: AlertService — drawdown branch + PerformancePort**

Edit `backend/internal/application/alert_service.go`:

Add the optional port:
```go
// PerformancePort computes portfolio drawdown for drawdown-metric alerts (optional).
type PerformancePort interface {
	MaxDrawdownPct(ctx context.Context, portfolioID string) (float64, error)
}
```
Add `Performance PerformancePort` to `AlertServiceArgs`, a `performance PerformancePort` field, and assign it in `NewAlertService`.

In `evaluateRule`, BEFORE the existing price-engine path, special-case the drawdown metric:
```go
	if rule.Metric == domain.MetricPortfolioDrawdownPct {
		if s.performance == nil {
			return alerteval.Result{Message: "回撤评估未启用"}, nil
		}
		dd, err := s.performance.MaxDrawdownPct(ctx, rule.PortfolioID)
		if err != nil {
			return alerteval.Result{}, fmt.Errorf("alert eval: drawdown for %s: %w", rule.PortfolioID, err)
		}
		triggered := rule.Comparator.Compare(dd, rule.Threshold)
		return alerteval.Result{
			Triggered: triggered,
			Observed:  dd,
			Message:   fmt.Sprintf("组合最大回撤 %.2f%% %s 阈值 %.2f%%", dd, comparatorWordForRule(rule.Comparator), rule.Threshold),
		}, nil
	}
```
Add a small local helper (AlertService can't import the engine's unexported `comparatorWord`):
```go
func comparatorWordForRule(c domain.Comparator) string {
	if c == domain.ComparatorLT {
		return "低于"
	}
	return "高于"
}
```
(The rest of `evaluateRule` — the price-engine path — is unchanged.)

- [ ] **Step 3: AlertService test — drawdown fires**

Append to `backend/internal/application/alert_service_test.go`:
```go
type fakePerformancePort struct{ dd float64 }

func (f fakePerformancePort) MaxDrawdownPct(_ context.Context, _ string) (float64, error) {
	return f.dd, nil
}

func TestAlertService_DrawdownMetricFires(t *testing.T) {
	alerts := newFakeAlertRepo()
	prices := &fakePriceSource{recent: map[string][]repository.CachedQuote{}}
	disp := &fakeDispatcher{}
	pRepo := newFakePortfolioRepo()
	svc := NewAlertService(AlertServiceArgs{
		Alerts: alerts, Prices: prices, Notifications: disp, Portfolios: pRepo,
		Performance: fakePerformancePort{dd: 15.0}, // 15% drawdown
	})
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	_, _ = svc.CreateRule(ctx, domain.AlertRule{
		PortfolioID: pid, Name: "dd", Metric: domain.MetricPortfolioDrawdownPct,
		Comparator: domain.ComparatorGT, Threshold: 10, Channels: []string{"inapp"}, CooldownMinutes: 60, Enabled: true,
	})
	if err := svc.EvaluatePortfolio(ctx, pid); err != nil {
		t.Fatalf("EvaluatePortfolio: %v", err)
	}
	if len(alerts.events) != 1 || len(disp.dispatched) != 1 {
		t.Fatalf("expected drawdown alert to fire (15%% > 10%%), events=%d notifs=%d", len(alerts.events), len(disp.dispatched))
	}
}
```

- [ ] **Step 4: Wire main.go**

In `main.go`, the `performanceService` is built in Task 3. Pass it into the alert service args:
```go
		Performance:   performanceService,
```
**Ordering:** `performanceService` must be constructed BEFORE `alertService` now (Task 3 built it after alertService — reorder so `performanceService` comes first, then `alertService` with `Performance: performanceService`). Both only depend on repos, so reordering is safe. Verify the build.

- [ ] **Step 5: Backend tests + full suite**

```bash
cd backend && go test ./... -count=1 && go vet ./...
```
Expected: all PASS (incl. the new drawdown test + existing alert tests with nil Performance still passing).

- [ ] **Step 6: Frontend — add metric to alert-api + form**

Edit `frontend/src/lib/alert-api.ts`:
- Add `'portfolio_drawdown_pct'` to the `AlertMetric` union.
- Add to `METRIC_LABELS`: `portfolio_drawdown_pct: '组合最大回撤'`.
- `metricRequiresCode` already returns false for it (only the two holding metrics return true) — no change.

Edit `frontend/src/pages/AlertFormPage.tsx`:
- Add `'portfolio_drawdown_pct'` to the `METRICS` array so it appears in the metric dropdown.
(The form already hides the code field for non-holding metrics via `metricRequiresCode`, and the threshold label already shows "（%）" for non-abs metrics — drawdown is a percent, so that's correct.)

- [ ] **Step 7: Frontend test + lint + build**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS.

- [ ] **Step 8: Commit**

```bash
git add backend/internal/domain/alert.go backend/internal/domain/alert_test.go backend/internal/application/alert_service.go backend/internal/application/alert_service_test.go backend/main.go frontend/src/lib/alert-api.ts frontend/src/pages/AlertFormPage.tsx
git commit -m "Phase 4: add portfolio_drawdown_pct alert metric (uses PerformanceService)"
```

---

## Task 8: End-to-end verification + README

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Full sweeps**

```bash
cd backend && go test ./... -count=1 && go vet ./...
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS.

- [ ] **Step 2: End-to-end smoke (dashboard + performance)**

```bash
cd backend && go build -o /tmp/market-p4 . && echo build-ok
rm -f /tmp/p4.db /tmp/p4.db-wal /tmp/p4.db-shm
DB_PATH=/tmp/p4.db /tmp/market-p4 >/tmp/p4.log 2>&1 &
SRV=$!
sleep 2
PID=$(curl -sS -X POST http://localhost:8000/api/portfolios -H 'Content-Type: application/json' -d '{"name":"Perf","holdings":[{"code":"AAPL","amount":100}]}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "=== dashboard overview (1 portfolio, total 100) ==="; curl -sS http://localhost:8000/api/dashboard/overview
echo; echo "=== performance empty ==="; curl -sS "http://localhost:8000/api/portfolios/$PID/performance?range=all"
echo; echo "=== seed 2 completed runs via evaluate_alerts? no — performance needs analysis_run; we verify the empty + shape only here ==="
kill $SRV 2>/dev/null; wait $SRV 2>/dev/null
lsof -ti tcp:8000 >/dev/null 2>&1 && echo "PORT BOUND" || echo "port clear"
rm -f /tmp/p4.db /tmp/p4.db-wal /tmp/p4.db-shm /tmp/market-p4
```
Expected: dashboard shows `portfolio_count:1, total_invested:100`; performance returns `count:0` with empty points; port clear. (A full value-curve needs ≥2 completed analyses, which requires a real AI key — that path is covered by PerformanceService unit tests; note this.)

- [ ] **Step 3: README**

Append after the "## 告警与通知 (Phase 3)" section:
```markdown
## 绩效与仪表盘 (Phase 4)

- 首页改为「仪表盘」：组合数/总投入、近 7 天分析次数、未读通知、活跃告警，以及最新通知/最近告警/即将执行的调度三栏。原「快速分析」移至 `/quick-analyze`。
- 组合详情新增「绩效」页：名义价值曲线、累计收益率、最大回撤三张图 + 区间切换（7/30/90天/全部）。
- 绩效采用「按首次分析价格买入并持有」的**名义模型**（本应用记录的是投入金额成本 + 各时点行情价，不含份额/真实市值），UI 已注明，仅供趋势参考。
- 新增告警指标 `portfolio_drawdown_pct`（组合最大回撤），兑现 Phase 3 的承诺。
- 新增接口：`GET /api/portfolios/:id/performance?range=`、`GET /api/dashboard/overview`。
```

- [ ] **Step 4: Final commit**

```bash
git add README.md
git commit -m "Phase 4: README (performance & dashboard)"
```

- [ ] **Step 5: Verify Phase 4 history**

```bash
git log --oneline | head -10
git status --short
```
Expected: ~8 Phase 4 commits; working tree clean (Phase 4 started from a clean tree).

---

## Self-Review Notes

- **Spec coverage:** PerformanceService (value/return/drawdown), DashboardService (overview cards), `/portfolios/:id/performance` + `/dashboard/overview` endpoints, Dashboard home + Performance charts pages, and the deferred `portfolio_drawdown_pct` alert metric.
- **No new tables / migration** — reads existing `analysis_run`.
- **Documented deviations:** notional-shares performance model (no shares in data model); AllocationHistory dropped; `/` → Dashboard with quick-analyze moved.
- **Type consistency:** `runRepo` satisfies both `PerformanceSnapshotSource` and `DashRunReader`; `notificationService` satisfies `DashNotificationReader`; `performanceService` satisfies `httpapi.PerformanceUseCase` AND `application.PerformancePort` (MaxDrawdownPct). `dashboardService` satisfies `httpapi.DashboardUseCase`.
- **Additive HTTP:** `RouterArgs` extended; existing handler tests keep compiling (new fields zero-valued, never hit).
- **Engine untouched:** drawdown handled in AlertService, pure price engine unchanged.
- **Clean-tree start:** working tree is clean; every task stages only its own files explicitly (no bulk add).
