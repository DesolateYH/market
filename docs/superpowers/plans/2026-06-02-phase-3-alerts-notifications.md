# Phase 3: Alerts + Notifications Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Let the user define price-based alert rules on a portfolio. Rules are evaluated (a) automatically after every analysis run, and (b) on a standalone `evaluate_alerts` schedule that fetches fresh quotes without an AI call. A triggered rule writes an `alert_event`, archives an in-app `notification`, and optionally emails it via SMTP. The app gets a notification center (bell + unread count + read management).

**Scope decisions (confirmed with user):**
- Channels: **in-app + SMTP email only**. Browser push (VAPID/Service Worker) is **deferred** to a later polish pass.
- Alert evaluation: **post-analysis hook + standalone `evaluate_alerts` scheduled job**.

**Metric-set deviation from PRD (important):** the PRD listed `price_pct_change`, `price_absolute`, `allocation_pct`, `days_drawdown`. This app stores **invested Amount (cost basis) + point-in-time Quote prices**, NOT shares or market value over time. Therefore `allocation_pct` is static (allocation = Amount/total, unchanged by price) and a true `days_drawdown` needs a value series that doesn't exist yet. Phase 3 ships three **sound, price-based** metrics instead:
1. `holding_price_abs` — a holding's latest price vs a threshold.
2. `holding_price_pct` — a holding's % price change vs its previous observation.
3. `portfolio_price_pct` — the Amount-weighted average of per-holding % price changes.

Drawdown alerts are deferred to **Phase 4 (绩效 + Dashboard)**, where the value-series/performance engine is built — that is their natural home.

**Architecture:** New tables (migration `004`): `alert_rule`, `alert_event`, `notification`. SMTP config lives in `app_setting` via `SettingsService` (key `smtp_config`) — no separate channel table. A pure `alerteval` engine evaluates a rule against recent prices (read from `market_data_cache`, which the orchestrator already populates). `AlertService` owns rule CRUD + evaluation + cooldown + firing. `NotificationService` archives every notification in-app and fans out to extra channels (SMTP) via a `Channel` interface. The orchestrator gets an optional nil-safe `AlertEvaluator` hook; the scheduler gets an `evaluate_alerts` job kind that refreshes quotes then evaluates. Frontend adds `/alerts`, `/alert-events`, `/notifications`, a sidebar bell with unread badge, and an SMTP settings panel.

**Tech Stack:** Go 1.25, wneessen/go-mail (SMTP), sqlx, modernc.org/sqlite, robfig/cron, google/uuid; React 19, react-router-dom 6, @tanstack/react-query 5, shadcn/ui.

---

## Current State (Phase 0-2 baseline — what exists)

- **DB/migrations:** `backend/internal/infrastructure/db/` — `Open`, `Migrate` (embeds `migrations/*.sql`, lexical order, per-migration tx, idempotent). `001`/`002`/`003` exist. `PRAGMA foreign_keys` ON.
- **Repository pattern:** `repository/errors.go` exports `ErrNotFound`; repos follow `New<X>Repository(conn *sqlx.DB) *<X>Repository`, ctx methods, `fmt.Errorf("...: %w", err)`, `uuid.NewString()`, Unix-seconds INTEGER, JSON-in-TEXT, `sql.NullInt64` for nullable timestamps.
- **MarketCacheRepository** (`market_cache_repo.go`): `Put(ctx, quote domain.AssetQuote, observedAt int64) error` (INSERT OR IGNORE keyed by code+observed_at). **Task 2 ADDS `RecentByCode`.**
- **AssetQuote** (`domain/portfolio.go`, pre-existing-M — do NOT modify): fields `Source, Code, Name, NetValue(string), EstimateValue(string), EstimateGrowth(string), Date, Price(float64), Currency, Type, Summary, Close(float64), TradeDate, PctChg(float64), Error`. The numeric "price" must be derived: prefer `Price`, else `Close`, else parse `NetValue`/`EstimateValue` strings.
- **AnalysisOrchestrator** (`application/analysis_orchestrator.go`): `RunAndPersist(ctx, portfolioID, trigger) (runID, error)`. Already writes quotes to MarketCache at `observedAt := time.Now().Unix()` and calls `runs.Complete`. **Task 6 adds a nil-safe `AlertEvaluator` hook after Complete.** Constructor uses `AnalysisOrchestratorArgs{Portfolios, Runs, MarketCache, Analyzer, Config}`.
- **SettingsService** (`application/settings_service.go`): key-value JSON over `app_setting`. Keys `ai_config`, `source_config`. `GetAIConfig` returns `domain.AIConfig{BaseURL, APIKey, ModelName, TushareToken}`. `View()` returns `SettingsView{AIConfig AIConfigView, SourceConfig}`. Partial-update + mask-secret pattern (see `AIConfigUpdate`: nil=skip, empty-string-secret=preserve). **Task 4 adds `smtp_config`.**
- **marketdata.Provider** (`infrastructure/marketdata/provider.go`): value type, `Quote(ctx, code, tushareToken string) (domain.AssetQuote, error)`. Satisfies a `QuoteFetcher` port.
- **Scheduler** (Phase 2): `domain.JobKind` (currently only `JobKindRunPortfolioAnalysis`, `.Valid()`); `ScheduleService.RegisterHandler(kind, fn)`; handler closure decodes payload + does work. **Task 6 adds `JobKindEvaluateAlerts`.**
- **HTTP:** `interfaces/http/router.go` `RouterArgs{PortfolioUseCase, SettingsUseCase, PortfolioHandler, WatchlistHandler, ScheduleHandler, AllowedOrigins}`; CORS allows GET/POST/PUT/DELETE/OPTIONS. `errors.go` (pre-existing-M, do NOT touch) has `writeError(c, status, code, msg)`. `handlers_portfolio.go` has `writePortfolioError` + `parseLimit`. `requireJSONContentType()` middleware exists.
- **main.go:** opens DB → migrate → builds repos/services/orchestrator/scheduler → `NewRouter` → goroutine ListenAndServe → `<-quit` → `server.Shutdown` → bounded `cronManager.Stop()` drain → deferred `conn.Close`.
- **Frontend:** `router.tsx` (`/`, `/portfolios*`, `/watchlists`, `/schedules*`, `/settings`); `layouts/AppLayout.tsx` (`navItems` array, sidebar with 快速分析/组合/观察名单/调度/设置); api clients follow `axios.create({baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api'})`; `components/ui/` (button/button-variants/input/label/card); pages use TanStack Query. **Lint `react-hooks/set-state-in-effect` is enforced** — seed form state from props + `key`-reset, never `useEffect`+`setState`. Form-page pattern: outer page loads via `useQuery`, renders inner form with `key={existing?.id ?? 'new'}`. Tests: `vi.mock` the api module, `MemoryRouter`, `afterEach(cleanup)`.

**Pre-existing uncommitted working-tree files (NOT ours — leave untouched):** `backend/internal/application/portfolio_service.go` (M), `portfolio_service_test.go` (M), `domain/portfolio.go` (M), `interfaces/http/errors.go` (M), `router_test.go` (M), `frontend/src/lib/config.ts` (M), `config.test.ts` (M), `types.ts` (M); `??`: `domain/source.go`, `source_test.go`, `ai/web_searcher.go`, `infrastructure/source/`, `components/SourceConfigPanel.tsx`, `SourceResultsPanel.tsx`, `lib/api.test.ts`. **Every task `git add`s only its own files explicitly — never `git add -A`/`.`/`git add backend`.**

---

## Data Model (migration `004_alerts_notifications.sql`)

```sql
CREATE TABLE IF NOT EXISTS alert_rule (
  id TEXT PRIMARY KEY,
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  metric TEXT NOT NULL,                 -- holding_price_abs | holding_price_pct | portfolio_price_pct
  comparator TEXT NOT NULL,             -- gt | lt
  threshold REAL NOT NULL,
  code TEXT NOT NULL DEFAULT '',        -- required for holding_* metrics; '' for portfolio_*
  severity TEXT NOT NULL DEFAULT 'warning',
  channels_json TEXT NOT NULL DEFAULT '["inapp"]',
  cooldown_minutes INTEGER NOT NULL DEFAULT 60,
  enabled INTEGER NOT NULL DEFAULT 1,
  last_triggered_at INTEGER,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_alert_rule_portfolio ON alert_rule(portfolio_id);

CREATE TABLE IF NOT EXISTS alert_event (
  id TEXT PRIMARY KEY,
  rule_id TEXT NOT NULL REFERENCES alert_rule(id) ON DELETE CASCADE,
  portfolio_id TEXT NOT NULL,
  fired_at INTEGER NOT NULL,
  severity TEXT NOT NULL,
  message TEXT NOT NULL,
  observed_value REAL NOT NULL,
  threshold REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_alert_event_portfolio_fired ON alert_event(portfolio_id, fired_at DESC);

CREATE TABLE IF NOT EXISTS notification (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL,                   -- alert | system
  severity TEXT NOT NULL,
  title TEXT NOT NULL,
  body_md TEXT NOT NULL,
  payload_json TEXT NOT NULL DEFAULT '{}',
  read_at INTEGER,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notification_created ON notification(created_at DESC);
```

Conventions: Unix-seconds INTEGER; `comparator ∈ {gt, lt}`; `severity ∈ {info, warning, critical}`; `channels_json` is a JSON string array (e.g. `["inapp","smtp"]`); `read_at` NULL = unread.

---

## HTTP API (new)

```
# alert rules
GET    /api/alerts[?portfolio_id=]    -> [AlertRule]
POST   /api/alerts                    {portfolio_id,name,metric,comparator,threshold,code,severity,channels,cooldown_minutes,enabled} -> 201 {id}
GET    /api/alerts/:id                -> AlertRule
PUT    /api/alerts/:id                {...} -> 200
DELETE /api/alerts/:id                -> 204
POST   /api/alerts/:id/test           -> 200 {would_trigger, observed_value, message}

# alert events
GET    /api/alert-events?portfolio_id=&limit=  -> [AlertEvent]

# notifications
GET    /api/notifications?unread=&limit=   -> [Notification]
GET    /api/notifications/unread-count      -> {count}
POST   /api/notifications/:id/read          -> 200
POST   /api/notifications/mark-all-read     -> 200
DELETE /api/notifications/:id               -> 204
```

Existing routes unchanged. Settings PUT gains an optional `smtp_config` field; settings GET returns a masked `smtp_config`.

---

## Frontend routes (added)

```
/alerts            AlertsPage (list + enable/disable/delete + test)
/alerts/new        AlertFormPage (create)
/alerts/:id/edit   AlertFormPage (edit)
/alert-events      AlertEventsPage (recent fired events)
/notifications     NotificationsPage (list + read + mark-all + delete)
```

Sidebar: add 告警 (`/alerts`, icon `BellRing`) nav item, and a bell button in the sidebar header showing unread count → links to `/notifications`.

---

## Task List (overview)

1. Migration 004 + domain (alert.go, notification.go, quote-price helper, SMTPConfig) + go-mail dep
2. AlertRepository + NotificationRepository + MarketCache.RecentByCode
3. alerteval engine (pure, 3 metrics) + tests
4. notifier (Channel + SMTP) + NotificationService + SettingsService SMTP extension
5. AlertService (CRUD + Test + EvaluatePortfolio + RefreshAndEvaluate + cooldown) + tests
6. orchestrator hook + scheduler evaluate_alerts kind + HTTP handlers + router + main wiring + smoke
7. frontend api clients (alert-api, notification-api)
8. frontend /alerts pages (list + form + events)
9. frontend notifications page + bell + SMTP settings panel + nav + routes
10. verify + README

The full per-task detail (code for every file) follows. Each task is added incrementally to this plan file — see the per-task sections below.

---

## Task 1: Migration 004 + domain entities + go-mail dep

**Files:**
- Modify: `backend/go.mod` (+ `go.sum`)
- Create: `backend/internal/infrastructure/db/migrations/004_alerts_notifications.sql`
- Create: `backend/internal/domain/alert.go`
- Create: `backend/internal/domain/alert_test.go`
- Create: `backend/internal/domain/notification.go`

- [ ] **Step 1: Add the SMTP dependency**

```bash
cd backend && go get github.com/wneessen/go-mail@v0.6.2
```

Do NOT run `go mod tidy` yet (nothing imports it until Task 4). The dep stays as `// indirect` in go.mod/go.sum — that is fine; Task 4 promotes it.

- [ ] **Step 2: Write the migration**

Create `backend/internal/infrastructure/db/migrations/004_alerts_notifications.sql` with the full DDL from the "Data Model" section above (3 tables + 3 indexes, verbatim).

- [ ] **Step 3: Write failing domain tests**

Create `backend/internal/domain/alert_test.go`:

```go
package domain

import "testing"

func TestAlertMetricValid(t *testing.T) {
	for _, m := range []AlertMetric{MetricHoldingPriceAbs, MetricHoldingPricePct, MetricPortfolioPricePct} {
		if !m.Valid() {
			t.Fatalf("expected %q valid", m)
		}
	}
	if AlertMetric("bogus").Valid() {
		t.Fatal("bogus metric should be invalid")
	}
}

func TestAlertMetricRequiresCode(t *testing.T) {
	if !MetricHoldingPriceAbs.RequiresCode() || !MetricHoldingPricePct.RequiresCode() {
		t.Fatal("holding metrics require a code")
	}
	if MetricPortfolioPricePct.RequiresCode() {
		t.Fatal("portfolio metric must not require a code")
	}
}

func TestComparatorValidAndCompare(t *testing.T) {
	if !ComparatorGT.Valid() || !ComparatorLT.Valid() || Comparator("x").Valid() {
		t.Fatal("comparator validity wrong")
	}
	if !ComparatorGT.Compare(5, 3) || ComparatorGT.Compare(3, 5) {
		t.Fatal("gt compare wrong")
	}
	if !ComparatorLT.Compare(3, 5) || ComparatorLT.Compare(5, 3) {
		t.Fatal("lt compare wrong")
	}
}

func TestValidateAlertRule(t *testing.T) {
	base := AlertRule{Name: "r", Metric: MetricHoldingPriceAbs, Comparator: ComparatorLT, Code: "AAPL"}
	if err := ValidateAlertRule(base); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
	if err := ValidateAlertRule(AlertRule{Name: "", Metric: MetricHoldingPriceAbs, Comparator: ComparatorLT, Code: "AAPL"}); err == nil {
		t.Fatal("blank name should fail")
	}
	if err := ValidateAlertRule(AlertRule{Name: "r", Metric: "bogus", Comparator: ComparatorLT}); err == nil {
		t.Fatal("bad metric should fail")
	}
	if err := ValidateAlertRule(AlertRule{Name: "r", Metric: MetricHoldingPriceAbs, Comparator: "x", Code: "AAPL"}); err == nil {
		t.Fatal("bad comparator should fail")
	}
	if err := ValidateAlertRule(AlertRule{Name: "r", Metric: MetricHoldingPriceAbs, Comparator: ComparatorLT, Code: ""}); err == nil {
		t.Fatal("holding metric without code should fail")
	}
}

func TestQuotePrice(t *testing.T) {
	if p, ok := QuotePrice(AssetQuote{Price: 190.5}); !ok || p != 190.5 {
		t.Fatalf("expected Price preferred, got %v %v", p, ok)
	}
	if p, ok := QuotePrice(AssetQuote{Close: 12.3}); !ok || p != 12.3 {
		t.Fatalf("expected Close fallback, got %v %v", p, ok)
	}
	if p, ok := QuotePrice(AssetQuote{NetValue: "1.2345"}); !ok || p != 1.2345 {
		t.Fatalf("expected NetValue parse, got %v %v", p, ok)
	}
	if _, ok := QuotePrice(AssetQuote{}); ok {
		t.Fatal("empty quote should have no price")
	}
}
```

- [ ] **Step 4: Run to confirm fail**

```bash
cd backend && go test ./internal/domain/ -run 'TestAlert|TestComparator|TestValidateAlertRule|TestQuotePrice' -v
```

Expected: FAIL (undefined symbols).

- [ ] **Step 5: Implement `domain/alert.go`**

```go
package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidAlert = errors.New("invalid alert")

type AlertMetric string

const (
	MetricHoldingPriceAbs   AlertMetric = "holding_price_abs"
	MetricHoldingPricePct   AlertMetric = "holding_price_pct"
	MetricPortfolioPricePct AlertMetric = "portfolio_price_pct"
)

func (m AlertMetric) Valid() bool {
	switch m {
	case MetricHoldingPriceAbs, MetricHoldingPricePct, MetricPortfolioPricePct:
		return true
	}
	return false
}

// RequiresCode reports whether the metric targets a single holding (needs a code).
func (m AlertMetric) RequiresCode() bool {
	return m == MetricHoldingPriceAbs || m == MetricHoldingPricePct
}

type Comparator string

const (
	ComparatorGT Comparator = "gt"
	ComparatorLT Comparator = "lt"
)

func (c Comparator) Valid() bool { return c == ComparatorGT || c == ComparatorLT }

// Compare reports whether observed satisfies the comparator against threshold.
func (c Comparator) Compare(observed, threshold float64) bool {
	switch c {
	case ComparatorGT:
		return observed > threshold
	case ComparatorLT:
		return observed < threshold
	}
	return false
}

type AlertSeverity string

const (
	SeverityInfo     AlertSeverity = "info"
	SeverityWarning  AlertSeverity = "warning"
	SeverityCritical AlertSeverity = "critical"
)

func (s AlertSeverity) Valid() bool {
	switch s {
	case SeverityInfo, SeverityWarning, SeverityCritical:
		return true
	}
	return false
}

// AlertRule is a price-based condition on a portfolio (or one of its holdings).
type AlertRule struct {
	ID              string        `json:"id"`
	PortfolioID     string        `json:"portfolio_id"`
	Name            string        `json:"name"`
	Metric          AlertMetric   `json:"metric"`
	Comparator      Comparator    `json:"comparator"`
	Threshold       float64       `json:"threshold"`
	Code            string        `json:"code"`
	Severity        AlertSeverity `json:"severity"`
	Channels        []string      `json:"channels"`
	CooldownMinutes int           `json:"cooldown_minutes"`
	Enabled         bool          `json:"enabled"`
	LastTriggeredAt *time.Time    `json:"last_triggered_at,omitempty"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
}

// AlertEvent is a record of a rule firing.
type AlertEvent struct {
	ID            string        `json:"id"`
	RuleID        string        `json:"rule_id"`
	PortfolioID   string        `json:"portfolio_id"`
	FiredAt       time.Time     `json:"fired_at"`
	Severity      AlertSeverity `json:"severity"`
	Message       string        `json:"message"`
	ObservedValue float64       `json:"observed_value"`
	Threshold     float64       `json:"threshold"`
}

func ValidateAlertRule(r AlertRule) error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidAlert)
	}
	if !r.Metric.Valid() {
		return fmt.Errorf("%w: unknown metric %q", ErrInvalidAlert, r.Metric)
	}
	if !r.Comparator.Valid() {
		return fmt.Errorf("%w: unknown comparator %q", ErrInvalidAlert, r.Comparator)
	}
	if r.Metric.RequiresCode() && strings.TrimSpace(r.Code) == "" {
		return fmt.Errorf("%w: metric %q requires a code", ErrInvalidAlert, r.Metric)
	}
	if r.Severity != "" && !r.Severity.Valid() {
		return fmt.Errorf("%w: unknown severity %q", ErrInvalidAlert, r.Severity)
	}
	return nil
}

// QuotePrice extracts a numeric price from a quote: Price, else Close, else a
// parseable NetValue / EstimateValue string. ok=false if none is usable.
func QuotePrice(q AssetQuote) (float64, bool) {
	if q.Price != 0 {
		return q.Price, true
	}
	if q.Close != 0 {
		return q.Close, true
	}
	for _, s := range []string{q.NetValue, q.EstimateValue} {
		if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && v != 0 {
			return v, true
		}
	}
	return 0, false
}
```

- [ ] **Step 6: Implement `domain/notification.go`**

```go
package domain

import (
	"encoding/json"
	"time"
)

type NotificationKind string

const (
	NotificationKindAlert  NotificationKind = "alert"
	NotificationKindSystem NotificationKind = "system"
)

// Notification is an in-app message; it is also the archive that other channels mirror.
type Notification struct {
	ID        string           `json:"id"`
	Kind      NotificationKind `json:"kind"`
	Severity  AlertSeverity    `json:"severity"`
	Title     string           `json:"title"`
	BodyMD    string           `json:"body_md"`
	Payload   json.RawMessage  `json:"payload"`
	ReadAt    *time.Time       `json:"read_at,omitempty"`
	CreatedAt time.Time        `json:"created_at"`
}
```

- [ ] **Step 7: Run tests + full domain suite**

```bash
cd backend && go test ./internal/domain/ -v -count=1
```

Expected: new tests pass; pre-existing domain tests still pass.

- [ ] **Step 8: Commit**

```bash
git add backend/go.mod backend/go.sum backend/internal/infrastructure/db/migrations/004_alerts_notifications.sql backend/internal/domain/alert.go backend/internal/domain/alert_test.go backend/internal/domain/notification.go
git commit -m "Phase 3: add migration 004 + alert/notification domain entities + go-mail dep"
```

---

## Task 2: AlertRepository + NotificationRepository + MarketCache.RecentByCode

**Files:**
- Create: `backend/internal/infrastructure/repository/alert_repo.go`
- Create: `backend/internal/infrastructure/repository/alert_repo_test.go`
- Create: `backend/internal/infrastructure/repository/notification_repo.go`
- Create: `backend/internal/infrastructure/repository/notification_repo_test.go`
- Modify: `backend/internal/infrastructure/repository/market_cache_repo.go`
- Modify: `backend/internal/infrastructure/repository/market_cache_repo_test.go`

- [ ] **Step 1: Write failing tests**

Create `backend/internal/infrastructure/repository/alert_repo_test.go`:

```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newAlertRepoForTest(t *testing.T) (*AlertRepository, *PortfolioRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewAlertRepository(conn), NewPortfolioRepository(conn)
}

func TestAlertRepository_RuleCRUD(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	id, err := repo.CreateRule(ctx, domain.AlertRule{
		PortfolioID: pid, Name: "drop", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL",
		Severity: domain.SeverityWarning, Channels: []string{"inapp", "smtp"}, CooldownMinutes: 30, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}

	got, err := repo.GetRule(ctx, id)
	if err != nil {
		t.Fatalf("GetRule: %v", err)
	}
	if got.Name != "drop" || got.Code != "AAPL" || got.CooldownMinutes != 30 {
		t.Fatalf("unexpected: %+v", got)
	}
	if len(got.Channels) != 2 || got.Channels[0] != "inapp" {
		t.Fatalf("channels roundtrip wrong: %+v", got.Channels)
	}

	all, _ := repo.ListRules(ctx)
	if len(all) != 1 {
		t.Fatalf("ListRules expected 1, got %d", len(all))
	}
	byP, _ := repo.ListRulesByPortfolio(ctx, pid)
	if len(byP) != 1 {
		t.Fatalf("ListRulesByPortfolio expected 1, got %d", len(byP))
	}

	got.Name = "drop v2"
	got.Enabled = false
	if err := repo.UpdateRule(ctx, got); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}
	enabled, _ := repo.ListEnabledByPortfolio(ctx, pid)
	if len(enabled) != 0 {
		t.Fatalf("expected 0 enabled after disable, got %d", len(enabled))
	}

	if err := repo.MarkTriggered(ctx, id, 1717200000); err != nil {
		t.Fatalf("MarkTriggered: %v", err)
	}
	reloaded, _ := repo.GetRule(ctx, id)
	if reloaded.LastTriggeredAt == nil {
		t.Fatal("expected last_triggered_at set")
	}

	if err := repo.DeleteRule(ctx, id); err != nil {
		t.Fatalf("DeleteRule: %v", err)
	}
	if _, err := repo.GetRule(ctx, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestAlertRepository_Events(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := repo.CreateRule(ctx, domain.AlertRule{PortfolioID: pid, Name: "r", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true})

	if err := repo.CreateEvent(ctx, domain.AlertEvent{
		RuleID: rid, PortfolioID: pid, Severity: domain.SeverityWarning,
		Message: "AAPL below 150", ObservedValue: 148.2, Threshold: 150,
	}); err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	events, err := repo.ListEventsByPortfolio(ctx, pid, 10)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 1 || events[0].Message != "AAPL below 150" || events[0].ObservedValue != 148.2 {
		t.Fatalf("unexpected events: %+v", events)
	}
	if events[0].FiredAt.IsZero() {
		t.Fatal("expected fired_at set")
	}
}
```

Create `backend/internal/infrastructure/repository/notification_repo_test.go`:

```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newNotificationRepoForTest(t *testing.T) *NotificationRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewNotificationRepository(conn)
}

func TestNotificationRepository_Lifecycle(t *testing.T) {
	repo := newNotificationRepoForTest(t)
	ctx := context.Background()

	id1, err := repo.Create(ctx, domain.Notification{
		Kind: domain.NotificationKindAlert, Severity: domain.SeverityWarning,
		Title: "AAPL alert", BodyMD: "price dropped",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, _ = repo.Create(ctx, domain.Notification{Kind: domain.NotificationKindSystem, Severity: domain.SeverityInfo, Title: "hi", BodyMD: "x"})

	all, _ := repo.List(ctx, false, 50)
	if len(all) != 2 {
		t.Fatalf("expected 2 notifications, got %d", len(all))
	}
	// newest first
	if all[0].CreatedAt.Before(all[1].CreatedAt) {
		t.Fatal("expected newest-first ordering")
	}

	n, _ := repo.UnreadCount(ctx)
	if n != 2 {
		t.Fatalf("expected 2 unread, got %d", n)
	}

	if err := repo.MarkRead(ctx, id1); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	n, _ = repo.UnreadCount(ctx)
	if n != 1 {
		t.Fatalf("expected 1 unread after mark, got %d", n)
	}
	unread, _ := repo.List(ctx, true, 50)
	if len(unread) != 1 {
		t.Fatalf("expected 1 unread in filtered list, got %d", len(unread))
	}

	if err := repo.MarkAllRead(ctx); err != nil {
		t.Fatalf("MarkAllRead: %v", err)
	}
	n, _ = repo.UnreadCount(ctx)
	if n != 0 {
		t.Fatalf("expected 0 unread after mark-all, got %d", n)
	}

	if err := repo.Delete(ctx, id1); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	all, _ = repo.List(ctx, false, 50)
	if len(all) != 1 {
		t.Fatalf("expected 1 after delete, got %d", len(all))
	}
}
```

Append to `backend/internal/infrastructure/repository/market_cache_repo_test.go` (it already has `TestMarketCacheRepository_Put` and the `db` import):

```go
func TestMarketCacheRepository_RecentByCode(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewMarketCacheRepository(conn)
	ctx := context.Background()

	_ = repo.Put(ctx, domain.AssetQuote{Code: "AAPL", Price: 100}, 1000)
	_ = repo.Put(ctx, domain.AssetQuote{Code: "AAPL", Price: 110}, 2000)
	_ = repo.Put(ctx, domain.AssetQuote{Code: "AAPL", Price: 120}, 3000)
	_ = repo.Put(ctx, domain.AssetQuote{Code: "MSFT", Price: 50}, 2500)

	recent, err := repo.RecentByCode(ctx, "AAPL", 2)
	if err != nil {
		t.Fatalf("RecentByCode: %v", err)
	}
	if len(recent) != 2 {
		t.Fatalf("expected 2 recent, got %d", len(recent))
	}
	// newest first
	if recent[0].Price != 120 || recent[1].Price != 110 {
		t.Fatalf("unexpected recent prices: %+v", recent)
	}
	if recent[0].ObservedAt != 3000 {
		t.Fatalf("expected newest observed_at 3000, got %d", recent[0].ObservedAt)
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/infrastructure/repository/ -run 'TestAlertRepository|TestNotificationRepository|TestMarketCacheRepository_RecentByCode' -v
```

Expected: FAIL (undefined symbols).

- [ ] **Step 3: Add `RecentByCode` to `market_cache_repo.go`**

Append to `backend/internal/infrastructure/repository/market_cache_repo.go` (keep the existing `Put`; add the import of `domain` is already present):

```go
// CachedQuote is a single price observation read back from the cache.
type CachedQuote struct {
	ObservedAt int64
	Price      float64
	Quote      domain.AssetQuote
}

// RecentByCode returns up to limit most-recent observations for code, newest first.
// Rows whose stored quote has no usable numeric price are skipped.
func (r *MarketCacheRepository) RecentByCode(ctx context.Context, code string, limit int) ([]CachedQuote, error) {
	if limit <= 0 {
		limit = 10
	}
	type row struct {
		ObservedAt int64  `db:"observed_at"`
		QuoteJSON  string `db:"quote_json"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT observed_at, quote_json FROM market_data_cache WHERE code = ? ORDER BY observed_at DESC LIMIT ?`,
		code, limit); err != nil {
		return nil, fmt.Errorf("market cache recent: %w", err)
	}
	out := make([]CachedQuote, 0, len(rows))
	for _, row := range rows {
		var q domain.AssetQuote
		if err := json.Unmarshal([]byte(row.QuoteJSON), &q); err != nil {
			continue
		}
		price, ok := domain.QuotePrice(q)
		if !ok {
			continue
		}
		out = append(out, CachedQuote{ObservedAt: row.ObservedAt, Price: price, Quote: q})
	}
	return out, nil
}
```

- [ ] **Step 4: Implement `alert_repo.go`**

```go
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type AlertRepository struct {
	db *sqlx.DB
}

func NewAlertRepository(conn *sqlx.DB) *AlertRepository {
	return &AlertRepository{db: conn}
}

func (r *AlertRepository) CreateRule(ctx context.Context, rule domain.AlertRule) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	channels, _ := json.Marshal(orEmptySlice(rule.Channels))
	severity := rule.Severity
	if severity == "" {
		severity = domain.SeverityWarning
	}
	enabled := 0
	if rule.Enabled {
		enabled = 1
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO alert_rule (id, portfolio_id, name, metric, comparator, threshold, code, severity, channels_json, cooldown_minutes, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, rule.PortfolioID, rule.Name, string(rule.Metric), string(rule.Comparator), rule.Threshold,
		rule.Code, string(severity), string(channels), rule.CooldownMinutes, enabled, now, now,
	); err != nil {
		return "", fmt.Errorf("alert create rule: %w", err)
	}
	return id, nil
}

type alertRuleRow struct {
	ID              string        `db:"id"`
	PortfolioID     string        `db:"portfolio_id"`
	Name            string        `db:"name"`
	Metric          string        `db:"metric"`
	Comparator      string        `db:"comparator"`
	Threshold       float64       `db:"threshold"`
	Code            string        `db:"code"`
	Severity        string        `db:"severity"`
	ChannelsJSON    string        `db:"channels_json"`
	CooldownMinutes int           `db:"cooldown_minutes"`
	Enabled         int           `db:"enabled"`
	LastTriggeredAt sql.NullInt64 `db:"last_triggered_at"`
	CreatedAt       int64         `db:"created_at"`
	UpdatedAt       int64         `db:"updated_at"`
}

const alertRuleCols = `id, portfolio_id, name, metric, comparator, threshold, code, severity, channels_json, cooldown_minutes, enabled, last_triggered_at, created_at, updated_at`

func (r *AlertRepository) GetRule(ctx context.Context, id string) (domain.AlertRule, error) {
	var row alertRuleRow
	err := r.db.GetContext(ctx, &row, `SELECT `+alertRuleCols+` FROM alert_rule WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AlertRule{}, ErrNotFound
	}
	if err != nil {
		return domain.AlertRule{}, fmt.Errorf("alert get rule: %w", err)
	}
	return rowToAlertRule(row), nil
}

func (r *AlertRepository) ListRules(ctx context.Context) ([]domain.AlertRule, error) {
	return r.queryRules(ctx, `SELECT `+alertRuleCols+` FROM alert_rule ORDER BY created_at DESC`)
}

func (r *AlertRepository) ListRulesByPortfolio(ctx context.Context, portfolioID string) ([]domain.AlertRule, error) {
	return r.queryRules(ctx, `SELECT `+alertRuleCols+` FROM alert_rule WHERE portfolio_id = ? ORDER BY created_at DESC`, portfolioID)
}

func (r *AlertRepository) ListEnabledByPortfolio(ctx context.Context, portfolioID string) ([]domain.AlertRule, error) {
	return r.queryRules(ctx, `SELECT `+alertRuleCols+` FROM alert_rule WHERE portfolio_id = ? AND enabled = 1 ORDER BY created_at DESC`, portfolioID)
}

func (r *AlertRepository) queryRules(ctx context.Context, sqlStr string, args ...any) ([]domain.AlertRule, error) {
	var rows []alertRuleRow
	if err := r.db.SelectContext(ctx, &rows, sqlStr, args...); err != nil {
		return nil, fmt.Errorf("alert list rules: %w", err)
	}
	out := make([]domain.AlertRule, 0, len(rows))
	for _, row := range rows {
		out = append(out, rowToAlertRule(row))
	}
	return out, nil
}

func (r *AlertRepository) UpdateRule(ctx context.Context, rule domain.AlertRule) error {
	now := time.Now().Unix()
	channels, _ := json.Marshal(orEmptySlice(rule.Channels))
	severity := rule.Severity
	if severity == "" {
		severity = domain.SeverityWarning
	}
	enabled := 0
	if rule.Enabled {
		enabled = 1
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE alert_rule SET name = ?, metric = ?, comparator = ?, threshold = ?, code = ?, severity = ?, channels_json = ?, cooldown_minutes = ?, enabled = ?, updated_at = ?
		WHERE id = ?`,
		rule.Name, string(rule.Metric), string(rule.Comparator), rule.Threshold, rule.Code,
		string(severity), string(channels), rule.CooldownMinutes, enabled, now, rule.ID,
	)
	if err != nil {
		return fmt.Errorf("alert update rule: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AlertRepository) MarkTriggered(ctx context.Context, id string, firedAt int64) error {
	res, err := r.db.ExecContext(ctx, `UPDATE alert_rule SET last_triggered_at = ? WHERE id = ?`, firedAt, id)
	if err != nil {
		return fmt.Errorf("alert mark triggered: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AlertRepository) DeleteRule(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM alert_rule WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("alert delete rule: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AlertRepository) CreateEvent(ctx context.Context, ev domain.AlertEvent) error {
	id := uuid.NewString()
	severity := ev.Severity
	if severity == "" {
		severity = domain.SeverityWarning
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO alert_event (id, rule_id, portfolio_id, fired_at, severity, message, observed_value, threshold)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, ev.RuleID, ev.PortfolioID, time.Now().Unix(), string(severity), ev.Message, ev.ObservedValue, ev.Threshold,
	); err != nil {
		return fmt.Errorf("alert create event: %w", err)
	}
	return nil
}

func (r *AlertRepository) ListEventsByPortfolio(ctx context.Context, portfolioID string, limit int) ([]domain.AlertEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	type eventRow struct {
		ID            string  `db:"id"`
		RuleID        string  `db:"rule_id"`
		PortfolioID   string  `db:"portfolio_id"`
		FiredAt       int64   `db:"fired_at"`
		Severity      string  `db:"severity"`
		Message       string  `db:"message"`
		ObservedValue float64 `db:"observed_value"`
		Threshold     float64 `db:"threshold"`
	}
	var rows []eventRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, rule_id, portfolio_id, fired_at, severity, message, observed_value, threshold
		 FROM alert_event WHERE portfolio_id = ? ORDER BY fired_at DESC, rowid DESC LIMIT ?`, portfolioID, limit); err != nil {
		return nil, fmt.Errorf("alert list events: %w", err)
	}
	out := make([]domain.AlertEvent, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.AlertEvent{
			ID: row.ID, RuleID: row.RuleID, PortfolioID: row.PortfolioID,
			FiredAt: time.Unix(row.FiredAt, 0).UTC(), Severity: domain.AlertSeverity(row.Severity),
			Message: row.Message, ObservedValue: row.ObservedValue, Threshold: row.Threshold,
		})
	}
	return out, nil
}

func rowToAlertRule(row alertRuleRow) domain.AlertRule {
	rule := domain.AlertRule{
		ID: row.ID, PortfolioID: row.PortfolioID, Name: row.Name,
		Metric: domain.AlertMetric(row.Metric), Comparator: domain.Comparator(row.Comparator),
		Threshold: row.Threshold, Code: row.Code, Severity: domain.AlertSeverity(row.Severity),
		CooldownMinutes: row.CooldownMinutes, Enabled: row.Enabled == 1,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(), UpdatedAt: time.Unix(row.UpdatedAt, 0).UTC(),
	}
	_ = json.Unmarshal([]byte(row.ChannelsJSON), &rule.Channels)
	if rule.Channels == nil {
		rule.Channels = []string{}
	}
	if row.LastTriggeredAt.Valid {
		t := time.Unix(row.LastTriggeredAt.Int64, 0).UTC()
		rule.LastTriggeredAt = &t
	}
	return rule
}
```

(`orEmptySlice` already exists in the repository package from Phase 1's `analysis_run_repo.go`.)

- [ ] **Step 5: Implement `notification_repo.go`**

```go
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type NotificationRepository struct {
	db *sqlx.DB
}

func NewNotificationRepository(conn *sqlx.DB) *NotificationRepository {
	return &NotificationRepository{db: conn}
}

func (r *NotificationRepository) Create(ctx context.Context, n domain.Notification) (string, error) {
	id := uuid.NewString()
	payload := n.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	severity := n.Severity
	if severity == "" {
		severity = domain.SeverityInfo
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO notification (id, kind, severity, title, body_md, payload_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, string(n.Kind), string(severity), n.Title, n.BodyMD, string(payload), time.Now().Unix(),
	); err != nil {
		return "", fmt.Errorf("notification create: %w", err)
	}
	return id, nil
}

type notificationRow struct {
	ID          string        `db:"id"`
	Kind        string        `db:"kind"`
	Severity    string        `db:"severity"`
	Title       string        `db:"title"`
	BodyMD      string        `db:"body_md"`
	PayloadJSON string        `db:"payload_json"`
	ReadAt      sql.NullInt64 `db:"read_at"`
	CreatedAt   int64         `db:"created_at"`
}

func (r *NotificationRepository) List(ctx context.Context, unreadOnly bool, limit int) ([]domain.Notification, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT id, kind, severity, title, body_md, payload_json, read_at, created_at FROM notification`
	if unreadOnly {
		q += ` WHERE read_at IS NULL`
	}
	q += ` ORDER BY created_at DESC, rowid DESC LIMIT ?`
	var rows []notificationRow
	if err := r.db.SelectContext(ctx, &rows, q, limit); err != nil {
		return nil, fmt.Errorf("notification list: %w", err)
	}
	out := make([]domain.Notification, 0, len(rows))
	for _, row := range rows {
		n := domain.Notification{
			ID: row.ID, Kind: domain.NotificationKind(row.Kind), Severity: domain.AlertSeverity(row.Severity),
			Title: row.Title, BodyMD: row.BodyMD, Payload: json.RawMessage(row.PayloadJSON),
			CreatedAt: time.Unix(row.CreatedAt, 0).UTC(),
		}
		if row.ReadAt.Valid {
			t := time.Unix(row.ReadAt.Int64, 0).UTC()
			n.ReadAt = &t
		}
		out = append(out, n)
	}
	return out, nil
}

func (r *NotificationRepository) UnreadCount(ctx context.Context) (int, error) {
	var n int
	if err := r.db.GetContext(ctx, &n, `SELECT COUNT(*) FROM notification WHERE read_at IS NULL`); err != nil {
		return 0, fmt.Errorf("notification unread count: %w", err)
	}
	return n, nil
}

func (r *NotificationRepository) MarkRead(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE notification SET read_at = ? WHERE id = ? AND read_at IS NULL`, time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("notification mark read: %w", err)
	}
	// Not an error if already read; only ErrNotFound when the row is absent.
	if n, _ := res.RowsAffected(); n == 0 {
		var exists int
		if err := r.db.GetContext(ctx, &exists, `SELECT COUNT(*) FROM notification WHERE id = ?`, id); err != nil {
			return fmt.Errorf("notification mark read check: %w", err)
		}
		if exists == 0 {
			return ErrNotFound
		}
	}
	return nil
}

func (r *NotificationRepository) MarkAllRead(ctx context.Context) error {
	if _, err := r.db.ExecContext(ctx, `UPDATE notification SET read_at = ? WHERE read_at IS NULL`, time.Now().Unix()); err != nil {
		return fmt.Errorf("notification mark all read: %w", err)
	}
	return nil
}

func (r *NotificationRepository) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM notification WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("notification delete: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
```

- [ ] **Step 6: Run tests + full suite**

```bash
cd backend && go test ./internal/infrastructure/repository/ -v -count=1
cd backend && go test ./... -count=1
```

Expected: all PASS.

- [ ] **Step 7: Commit**

```bash
git add backend/internal/infrastructure/repository/alert_repo.go backend/internal/infrastructure/repository/alert_repo_test.go backend/internal/infrastructure/repository/notification_repo.go backend/internal/infrastructure/repository/notification_repo_test.go backend/internal/infrastructure/repository/market_cache_repo.go backend/internal/infrastructure/repository/market_cache_repo_test.go
git commit -m "Phase 3: add AlertRepository + NotificationRepository + MarketCache.RecentByCode"
```

---

## Task 3: alerteval engine (pure, 3 metrics)

**Files:**
- Create: `backend/internal/infrastructure/alerteval/engine.go`
- Create: `backend/internal/infrastructure/alerteval/engine_test.go`

The engine is **pure** (no ctx, no IO): it takes a rule, the portfolio holdings (amounts, for weighting), and a `map[code][]float64` of recent prices (newest-first), and returns whether the rule triggers plus the observed value and a human message.

- [ ] **Step 1: Write failing test**

Create `backend/internal/infrastructure/alerteval/engine_test.go`:

```go
package alerteval

import (
	"math"
	"testing"

	"market-backend/internal/domain"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestEvaluate_HoldingPriceAbs(t *testing.T) {
	rule := domain.AlertRule{Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL"}
	in := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {148.0, 152.0}}}

	res := Evaluate(in)
	if !res.Triggered {
		t.Fatalf("expected trigger (148 < 150), got %+v", res)
	}
	if !approx(res.Observed, 148.0) {
		t.Fatalf("expected observed 148, got %v", res.Observed)
	}

	// Not triggered when price above threshold
	in2 := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {155.0}}}
	if Evaluate(in2).Triggered {
		t.Fatal("expected no trigger when price above threshold")
	}
}

func TestEvaluate_HoldingPricePct(t *testing.T) {
	// dropped from 100 to 95 => -5%
	rule := domain.AlertRule{Metric: domain.MetricHoldingPricePct, Comparator: domain.ComparatorLT, Threshold: -2, Code: "AAPL"}
	in := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {95.0, 100.0}}}
	res := Evaluate(in)
	if !res.Triggered {
		t.Fatalf("expected trigger (-5%% < -2%%), got %+v", res)
	}
	if !approx(res.Observed, -5.0) {
		t.Fatalf("expected observed -5, got %v", res.Observed)
	}

	// rose 3% => not triggered for lt -2
	in2 := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {103.0, 100.0}}}
	if Evaluate(in2).Triggered {
		t.Fatal("expected no trigger on +3% with lt -2")
	}

	// insufficient data => not triggered
	in3 := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {100.0}}}
	if Evaluate(in3).Triggered {
		t.Fatal("expected no trigger with a single observation")
	}
}

func TestEvaluate_PortfolioPricePct(t *testing.T) {
	// AAPL weight 100, -10% ; MSFT weight 300, +2% => weighted = (100*-10 + 300*2)/400 = (-1000+600)/400 = -1
	rule := domain.AlertRule{Metric: domain.MetricPortfolioPricePct, Comparator: domain.ComparatorLT, Threshold: -0.5}
	in := Inputs{
		Rule:     rule,
		Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}, {Code: "MSFT", Amount: 300}},
		Recent: map[string][]float64{
			"AAPL": {90.0, 100.0},
			"MSFT": {102.0, 100.0},
		},
	}
	res := Evaluate(in)
	if !res.Triggered {
		t.Fatalf("expected trigger (-1%% < -0.5%%), got %+v", res)
	}
	if !approx(res.Observed, -1.0) {
		t.Fatalf("expected weighted -1.0, got %v", res.Observed)
	}
}

func TestEvaluate_PortfolioPricePct_NoData(t *testing.T) {
	rule := domain.AlertRule{Metric: domain.MetricPortfolioPricePct, Comparator: domain.ComparatorLT, Threshold: -0.5}
	in := Inputs{Rule: rule, Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}, Recent: map[string][]float64{"AAPL": {100.0}}}
	if Evaluate(in).Triggered {
		t.Fatal("expected no trigger when no holding has two observations")
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/infrastructure/alerteval/ -v
```

Expected: FAIL (no Go files / undefined `Evaluate`).

- [ ] **Step 3: Implement `engine.go`**

```go
package alerteval

import (
	"fmt"

	"market-backend/internal/domain"
)

// Inputs is everything the pure engine needs to evaluate one rule.
//   - Recent maps a code to its recent prices, NEWEST FIRST (index 0 = latest).
//   - Holdings carries portfolio amounts for weighting portfolio-scope metrics.
type Inputs struct {
	Rule     domain.AlertRule
	Holdings []domain.Holding
	Recent   map[string][]float64
}

// Result is the outcome of evaluating a rule.
type Result struct {
	Triggered bool
	Observed  float64
	Message   string
}

// Evaluate applies the rule's metric to the inputs and reports whether it fires.
// Insufficient data (missing prices / too few observations) yields Triggered=false.
func Evaluate(in Inputs) Result {
	switch in.Rule.Metric {
	case domain.MetricHoldingPriceAbs:
		return evalHoldingAbs(in)
	case domain.MetricHoldingPricePct:
		return evalHoldingPct(in)
	case domain.MetricPortfolioPricePct:
		return evalPortfolioPct(in)
	default:
		return Result{}
	}
}

func evalHoldingAbs(in Inputs) Result {
	prices := in.Recent[in.Rule.Code]
	if len(prices) < 1 {
		return Result{Message: fmt.Sprintf("%s 暂无行情数据", in.Rule.Code)}
	}
	now := prices[0]
	triggered := in.Rule.Comparator.Compare(now, in.Rule.Threshold)
	return Result{
		Triggered: triggered,
		Observed:  now,
		Message:   fmt.Sprintf("%s 现价 %.4g %s 阈值 %.4g", in.Rule.Code, now, comparatorWord(in.Rule.Comparator), in.Rule.Threshold),
	}
}

func evalHoldingPct(in Inputs) Result {
	prices := in.Recent[in.Rule.Code]
	if len(prices) < 2 {
		return Result{Message: fmt.Sprintf("%s 数据不足（需要至少两次观测）", in.Rule.Code)}
	}
	pct, ok := pctChange(prices[0], prices[1])
	if !ok {
		return Result{Message: fmt.Sprintf("%s 上一次价格为 0，无法计算涨跌幅", in.Rule.Code)}
	}
	triggered := in.Rule.Comparator.Compare(pct, in.Rule.Threshold)
	return Result{
		Triggered: triggered,
		Observed:  pct,
		Message:   fmt.Sprintf("%s 涨跌幅 %.2f%% %s 阈值 %.2f%%", in.Rule.Code, pct, comparatorWord(in.Rule.Comparator), in.Rule.Threshold),
	}
}

func evalPortfolioPct(in Inputs) Result {
	var weightedSum, totalWeight float64
	for _, h := range in.Holdings {
		prices := in.Recent[h.Code]
		if len(prices) < 2 {
			continue
		}
		pct, ok := pctChange(prices[0], prices[1])
		if !ok {
			continue
		}
		weightedSum += h.Amount * pct
		totalWeight += h.Amount
	}
	if totalWeight == 0 {
		return Result{Message: "组合内暂无可比较的两次行情观测"}
	}
	observed := weightedSum / totalWeight
	triggered := in.Rule.Comparator.Compare(observed, in.Rule.Threshold)
	return Result{
		Triggered: triggered,
		Observed:  observed,
		Message:   fmt.Sprintf("组合加权涨跌幅 %.2f%% %s 阈值 %.2f%%", observed, comparatorWord(in.Rule.Comparator), in.Rule.Threshold),
	}
}

func pctChange(now, prev float64) (float64, bool) {
	if prev == 0 {
		return 0, false
	}
	return (now - prev) / prev * 100, true
}

func comparatorWord(c domain.Comparator) string {
	if c == domain.ComparatorLT {
		return "低于"
	}
	return "高于"
}
```

- [ ] **Step 4: Run tests + full suite**

```bash
cd backend && go test ./internal/infrastructure/alerteval/ -v -count=1
cd backend && go test ./... -count=1
```

Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/alerteval/engine.go backend/internal/infrastructure/alerteval/engine_test.go
git commit -m "Phase 3: add pure alerteval engine (3 price-based metrics)"
```

---

## Task 4: notifier (Channel + SMTP) + NotificationService + SettingsService SMTP extension

**Files:**
- Modify: `backend/go.mod` / `go.sum` (promote go-mail to direct via `go mod tidy`)
- Create: `backend/internal/infrastructure/notifier/notifier.go`
- Create: `backend/internal/infrastructure/notifier/smtp.go`
- Create: `backend/internal/infrastructure/notifier/smtp_test.go`
- Create: `backend/internal/application/notification_service.go`
- Create: `backend/internal/application/notification_service_test.go`
- Create: `backend/internal/domain/smtp.go`
- Modify: `backend/internal/application/settings_service.go`
- Modify: `backend/internal/application/settings_service_test.go`

- [ ] **Step 1: Add `domain/smtp.go`**

```go
package domain

import "strings"

// SMTPConfig holds outbound email settings (single-user: To is the recipient).
type SMTPConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	To       string `json:"to"`
	Enabled  bool   `json:"enabled"`
}

// Ready reports whether enough is configured to attempt a send.
func (c SMTPConfig) Ready() bool {
	return c.Enabled &&
		strings.TrimSpace(c.Host) != "" &&
		c.Port > 0 &&
		strings.TrimSpace(c.From) != "" &&
		strings.TrimSpace(c.To) != ""
}
```

- [ ] **Step 2: Extend SettingsService with SMTP config**

Edit `backend/internal/application/settings_service.go`:

Add the key constant to the existing `const(...)` block:
```go
	settingKeySMTPConfig = "smtp_config"
```

Add types + getters/setters + extend `View`. Append these to the file:
```go
// SMTPConfigUpdate is a partial update; nil = leave field untouched, and an empty
// Password is treated as "leave existing" (same secret-preserve rule as AIConfig).
type SMTPConfigUpdate struct {
	Host     *string `json:"host,omitempty"`
	Port     *int    `json:"port,omitempty"`
	Username *string `json:"username,omitempty"`
	Password *string `json:"password,omitempty"`
	From     *string `json:"from,omitempty"`
	To       *string `json:"to,omitempty"`
	Enabled  *bool   `json:"enabled,omitempty"`
}

// SMTPConfigView masks the password on read.
type SMTPConfigView struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Password    string `json:"password"` // always ""
	PasswordSet bool   `json:"password_set"`
	From        string `json:"from"`
	To          string `json:"to"`
	Enabled     bool   `json:"enabled"`
}

func (s *SettingsService) GetSMTPConfig(ctx context.Context) (domain.SMTPConfig, error) {
	raw, ok, err := s.repo.Get(ctx, settingKeySMTPConfig)
	if err != nil {
		return domain.SMTPConfig{}, err
	}
	if !ok {
		return domain.SMTPConfig{Port: 587}, nil
	}
	var cfg domain.SMTPConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return domain.SMTPConfig{}, fmt.Errorf("settings: unmarshal smtp_config: %w", err)
	}
	return cfg, nil
}

func (s *SettingsService) UpdateSMTPConfig(ctx context.Context, patch SMTPConfigUpdate) error {
	current, err := s.GetSMTPConfig(ctx)
	if err != nil {
		return err
	}
	if patch.Host != nil {
		current.Host = *patch.Host
	}
	if patch.Port != nil {
		current.Port = *patch.Port
	}
	if patch.Username != nil {
		current.Username = *patch.Username
	}
	if patch.Password != nil && *patch.Password != "" {
		current.Password = *patch.Password
	}
	if patch.From != nil {
		current.From = *patch.From
	}
	if patch.To != nil {
		current.To = *patch.To
	}
	if patch.Enabled != nil {
		current.Enabled = *patch.Enabled
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return fmt.Errorf("settings: marshal smtp_config: %w", err)
	}
	return s.repo.Set(ctx, settingKeySMTPConfig, raw)
}

func (s *SettingsService) smtpView(ctx context.Context) (SMTPConfigView, error) {
	cfg, err := s.GetSMTPConfig(ctx)
	if err != nil {
		return SMTPConfigView{}, err
	}
	return SMTPConfigView{
		Host: cfg.Host, Port: cfg.Port, Username: cfg.Username,
		Password: "", PasswordSet: cfg.Password != "",
		From: cfg.From, To: cfg.To, Enabled: cfg.Enabled,
	}, nil
}
```

Extend the `SettingsView` struct to add the SMTP view field:
```go
type SettingsView struct {
	AIConfig     AIConfigView        `json:"ai_config"`
	SourceConfig domain.SourceConfig `json:"source_config"`
	SMTPConfig   SMTPConfigView      `json:"smtp_config"`
}
```
And in the `View` method, before the final `return`, compute the smtp view and include it:
```go
	smtp, err := s.smtpView(ctx)
	if err != nil {
		return SettingsView{}, err
	}
```
then add `SMTPConfig: smtp,` to the returned `SettingsView{...}` literal.

- [ ] **Step 3: Extend settings_service_test.go**

Append to `backend/internal/application/settings_service_test.go`:
```go
func TestSettingsService_SMTPConfigPartialUpdateAndMask(t *testing.T) {
	svc := NewSettingsService(newFakeRepo())
	ctx := context.Background()

	if err := svc.UpdateSMTPConfig(ctx, SMTPConfigUpdate{
		Host: strPtr("smtp.example.com"), Port: intPtr(465),
		Username: strPtr("u"), Password: strPtr("secret"),
		From: strPtr("a@x.com"), To: strPtr("me@x.com"), Enabled: boolPtr(true),
	}); err != nil {
		t.Fatalf("UpdateSMTPConfig: %v", err)
	}

	cfg, _ := svc.GetSMTPConfig(ctx)
	if cfg.Password != "secret" || cfg.Host != "smtp.example.com" || cfg.Port != 465 {
		t.Fatalf("raw smtp not stored: %+v", cfg)
	}

	// partial update keeps password when empty
	if err := svc.UpdateSMTPConfig(ctx, SMTPConfigUpdate{Password: strPtr("")}); err != nil {
		t.Fatal(err)
	}
	cfg, _ = svc.GetSMTPConfig(ctx)
	if cfg.Password != "secret" {
		t.Fatalf("expected password preserved, got %q", cfg.Password)
	}

	view, _ := svc.View(ctx)
	if view.SMTPConfig.Password != "" || !view.SMTPConfig.PasswordSet {
		t.Fatalf("expected masked password with PasswordSet=true, got %+v", view.SMTPConfig)
	}
	if view.SMTPConfig.Host != "smtp.example.com" || view.SMTPConfig.To != "me@x.com" {
		t.Fatalf("expected non-secret smtp fields visible, got %+v", view.SMTPConfig)
	}
}

func intPtr(i int) *int    { return &i }
func boolPtr(b bool) *bool { return &b }
```
(`strPtr` already exists in this test file from Phase 0.)

- [ ] **Step 4: Implement notifier interface + SMTP**

Create `backend/internal/infrastructure/notifier/notifier.go`:
```go
package notifier

import (
	"context"

	"market-backend/internal/domain"
)

// Channel delivers a notification over one transport (e.g. smtp). In-app delivery
// is handled directly by the notification repository, not via a Channel.
type Channel interface {
	Name() string
	Send(ctx context.Context, n domain.Notification) error
}
```

Create `backend/internal/infrastructure/notifier/smtp.go`:
```go
package notifier

import (
	"context"
	"fmt"

	"github.com/wneessen/go-mail"

	"market-backend/internal/domain"
)

// SMTPConfigSource provides the current SMTP settings at send time (so config
// changes take effect without rebuilding the channel).
type SMTPConfigSource interface {
	GetSMTPConfig(ctx context.Context) (domain.SMTPConfig, error)
}

// sendFunc abstracts the actual transmission so tests can inject a fake.
type sendFunc func(cfg domain.SMTPConfig, n domain.Notification) error

type SMTPChannel struct {
	source SMTPConfigSource
	send   sendFunc
}

func NewSMTPChannel(source SMTPConfigSource) *SMTPChannel {
	return &SMTPChannel{source: source, send: liveSend}
}

func (c *SMTPChannel) Name() string { return "smtp" }

func (c *SMTPChannel) Send(ctx context.Context, n domain.Notification) error {
	cfg, err := c.source.GetSMTPConfig(ctx)
	if err != nil {
		return fmt.Errorf("smtp: load config: %w", err)
	}
	if !cfg.Ready() {
		return fmt.Errorf("smtp: not configured")
	}
	return c.send(cfg, n)
}

func liveSend(cfg domain.SMTPConfig, n domain.Notification) error {
	m := mail.NewMsg()
	if err := m.From(cfg.From); err != nil {
		return fmt.Errorf("smtp: from: %w", err)
	}
	if err := m.To(cfg.To); err != nil {
		return fmt.Errorf("smtp: to: %w", err)
	}
	m.Subject(n.Title)
	m.SetBodyString(mail.TypeTextPlain, n.BodyMD)

	opts := []mail.Option{mail.WithPort(cfg.Port), mail.WithTimeout(15_000_000_000)}
	if cfg.Username != "" {
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthPlain), mail.WithUsername(cfg.Username), mail.WithPassword(cfg.Password))
	}
	client, err := mail.NewClient(cfg.Host, opts...)
	if err != nil {
		return fmt.Errorf("smtp: client: %w", err)
	}
	return client.DialAndSend(m)
}
```

Create `backend/internal/infrastructure/notifier/smtp_test.go`:
```go
package notifier

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakeSMTPSource struct{ cfg domain.SMTPConfig }

func (f fakeSMTPSource) GetSMTPConfig(_ context.Context) (domain.SMTPConfig, error) {
	return f.cfg, nil
}

func TestSMTPChannel_NotConfigured(t *testing.T) {
	ch := NewSMTPChannel(fakeSMTPSource{cfg: domain.SMTPConfig{Enabled: false}})
	if err := ch.Send(context.Background(), domain.Notification{Title: "x"}); err == nil {
		t.Fatal("expected error when SMTP not configured")
	}
	if ch.Name() != "smtp" {
		t.Fatalf("expected channel name smtp, got %q", ch.Name())
	}
}

func TestSMTPChannel_SendsWhenReady(t *testing.T) {
	ch := NewSMTPChannel(fakeSMTPSource{cfg: domain.SMTPConfig{
		Host: "smtp.example.com", Port: 587, From: "a@x.com", To: "me@x.com", Enabled: true,
	}})
	var gotTitle, gotTo string
	ch.send = func(cfg domain.SMTPConfig, n domain.Notification) error {
		gotTitle = n.Title
		gotTo = cfg.To
		return nil
	}
	if err := ch.Send(context.Background(), domain.Notification{Title: "AAPL alert", BodyMD: "body"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotTitle != "AAPL alert" || gotTo != "me@x.com" {
		t.Fatalf("send got title=%q to=%q", gotTitle, gotTo)
	}
}
```

- [ ] **Step 5: Implement NotificationService**

Create `backend/internal/application/notification_service.go`:
```go
package application

import (
	"context"
	"fmt"

	"market-backend/internal/domain"
)

// NotificationStore persists in-app notifications and read state.
type NotificationStore interface {
	Create(ctx context.Context, n domain.Notification) (string, error)
	List(ctx context.Context, unreadOnly bool, limit int) ([]domain.Notification, error)
	UnreadCount(ctx context.Context) (int, error)
	MarkRead(ctx context.Context, id string) error
	MarkAllRead(ctx context.Context) error
	Delete(ctx context.Context, id string) error
}

// NotificationChannel delivers over an extra transport (e.g. smtp).
type NotificationChannel interface {
	Name() string
	Send(ctx context.Context, n domain.Notification) error
}

type NotificationService struct {
	store    NotificationStore
	channels map[string]NotificationChannel
}

func NewNotificationService(store NotificationStore, channels ...NotificationChannel) *NotificationService {
	m := make(map[string]NotificationChannel, len(channels))
	for _, ch := range channels {
		m[ch.Name()] = ch
	}
	return &NotificationService{store: store, channels: m}
}

// Dispatch always archives the notification in-app, then attempts delivery over
// each requested extra channel (best-effort: a channel error never blocks the
// archive or the other channels). Returns the in-app notification id.
func (s *NotificationService) Dispatch(ctx context.Context, n domain.Notification, channels []string) (string, error) {
	id, err := s.store.Create(ctx, n)
	if err != nil {
		return "", fmt.Errorf("notification dispatch: archive: %w", err)
	}
	for _, name := range channels {
		if name == "inapp" {
			continue // in-app is the archive itself
		}
		if ch, ok := s.channels[name]; ok {
			_ = ch.Send(ctx, n) // best-effort
		}
	}
	return id, nil
}

func (s *NotificationService) List(ctx context.Context, unreadOnly bool, limit int) ([]domain.Notification, error) {
	return s.store.List(ctx, unreadOnly, limit)
}
func (s *NotificationService) UnreadCount(ctx context.Context) (int, error) {
	return s.store.UnreadCount(ctx)
}
func (s *NotificationService) MarkRead(ctx context.Context, id string) error {
	return s.store.MarkRead(ctx, id)
}
func (s *NotificationService) MarkAllRead(ctx context.Context) error {
	return s.store.MarkAllRead(ctx)
}
func (s *NotificationService) Delete(ctx context.Context, id string) error {
	return s.store.Delete(ctx, id)
}
```

Create `backend/internal/application/notification_service_test.go`:
```go
package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

type fakeNotifStore struct {
	created  []domain.Notification
	unread   int
	markedAll bool
}

func (f *fakeNotifStore) Create(_ context.Context, n domain.Notification) (string, error) {
	f.created = append(f.created, n)
	return "n1", nil
}
func (f *fakeNotifStore) List(_ context.Context, _ bool, _ int) ([]domain.Notification, error) {
	return f.created, nil
}
func (f *fakeNotifStore) UnreadCount(_ context.Context) (int, error) { return f.unread, nil }
func (f *fakeNotifStore) MarkRead(_ context.Context, _ string) error { return nil }
func (f *fakeNotifStore) MarkAllRead(_ context.Context) error        { f.markedAll = true; return nil }
func (f *fakeNotifStore) Delete(_ context.Context, _ string) error   { return nil }

type fakeChannel struct {
	name  string
	sent  int
	err   error
}

func (f *fakeChannel) Name() string { return f.name }
func (f *fakeChannel) Send(_ context.Context, _ domain.Notification) error {
	f.sent++
	return f.err
}

func TestNotificationService_DispatchArchivesAndFansOut(t *testing.T) {
	store := &fakeNotifStore{}
	smtp := &fakeChannel{name: "smtp"}
	svc := NewNotificationService(store, smtp)

	id, err := svc.Dispatch(context.Background(), domain.Notification{Title: "t"}, []string{"inapp", "smtp"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if id != "n1" {
		t.Fatalf("expected archive id n1, got %q", id)
	}
	if len(store.created) != 1 {
		t.Fatalf("expected 1 archived, got %d", len(store.created))
	}
	if smtp.sent != 1 {
		t.Fatalf("expected smtp sent once, got %d", smtp.sent)
	}
}

func TestNotificationService_DispatchChannelErrorDoesNotBlock(t *testing.T) {
	store := &fakeNotifStore{}
	smtp := &fakeChannel{name: "smtp", err: errors.New("smtp down")}
	svc := NewNotificationService(store, smtp)

	if _, err := svc.Dispatch(context.Background(), domain.Notification{Title: "t"}, []string{"smtp"}); err != nil {
		t.Fatalf("dispatch should not fail on channel error: %v", err)
	}
	if len(store.created) != 1 {
		t.Fatal("archive must still happen when a channel errors")
	}
}

func TestNotificationService_MarkAllRead(t *testing.T) {
	store := &fakeNotifStore{}
	svc := NewNotificationService(store)
	if err := svc.MarkAllRead(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !store.markedAll {
		t.Fatal("expected MarkAllRead forwarded")
	}
}
```

- [ ] **Step 6: Promote go-mail to direct dep**

```bash
cd backend && go mod tidy
```
Verify it only promotes `github.com/wneessen/go-mail` from indirect to direct (and pulls its own indirect deps into go.sum). If it churns unrelated deps, report it.

- [ ] **Step 7: Run tests + full suite**

```bash
cd backend && go test ./internal/infrastructure/notifier/ ./internal/application/ -v -count=1
cd backend && go test ./... -count=1
cd backend && go vet ./...
```
Expected: all PASS, vet clean.

- [ ] **Step 8: Commit**

```bash
git add backend/go.mod backend/go.sum backend/internal/domain/smtp.go backend/internal/infrastructure/notifier/ backend/internal/application/notification_service.go backend/internal/application/notification_service_test.go backend/internal/application/settings_service.go backend/internal/application/settings_service_test.go
git commit -m "Phase 3: add SMTP notifier + NotificationService + settings SMTP config"
```

---

## Task 5: AlertService (CRUD + Test + EvaluatePortfolio + RefreshAndEvaluate + cooldown)

**Files:**
- Create: `backend/internal/application/alert_service.go`
- Create: `backend/internal/application/alert_service_test.go`

`AlertService` owns rule CRUD, a dry-run `TestRule`, and evaluation. `EvaluatePortfolio` reads recent prices from the market cache (populated by the orchestrator or by `RefreshAndEvaluate`), evaluates each enabled rule via the pure engine, and for triggered+cooldown-ok rules writes an `alert_event`, dispatches a notification, and marks the rule triggered. `RefreshAndEvaluate` first fetches fresh quotes via the provider and writes them to the cache, then evaluates — this is the standalone `evaluate_alerts` path.

- [ ] **Step 1: Write failing test**

Create `backend/internal/application/alert_service_test.go`:
```go
package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// --- fakes ---

type fakeAlertRepo struct {
	rules     map[string]domain.AlertRule
	events    []domain.AlertEvent
	triggered map[string]int64
	counter   int
}

func newFakeAlertRepo() *fakeAlertRepo {
	return &fakeAlertRepo{rules: map[string]domain.AlertRule{}, triggered: map[string]int64{}}
}
func (f *fakeAlertRepo) CreateRule(_ context.Context, r domain.AlertRule) (string, error) {
	f.counter++
	id := "a" + string(rune('0'+f.counter))
	r.ID = id
	f.rules[id] = r
	return id, nil
}
func (f *fakeAlertRepo) GetRule(_ context.Context, id string) (domain.AlertRule, error) {
	r, ok := f.rules[id]
	if !ok {
		return domain.AlertRule{}, ErrAlertNotFound
	}
	return r, nil
}
func (f *fakeAlertRepo) ListRules(_ context.Context) ([]domain.AlertRule, error) {
	out := []domain.AlertRule{}
	for _, r := range f.rules {
		out = append(out, r)
	}
	return out, nil
}
func (f *fakeAlertRepo) ListRulesByPortfolio(_ context.Context, pid string) ([]domain.AlertRule, error) {
	out := []domain.AlertRule{}
	for _, r := range f.rules {
		if r.PortfolioID == pid {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeAlertRepo) ListEnabledByPortfolio(_ context.Context, pid string) ([]domain.AlertRule, error) {
	out := []domain.AlertRule{}
	for _, r := range f.rules {
		if r.PortfolioID == pid && r.Enabled {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeAlertRepo) UpdateRule(_ context.Context, r domain.AlertRule) error {
	if _, ok := f.rules[r.ID]; !ok {
		return ErrAlertNotFound
	}
	f.rules[r.ID] = r
	return nil
}
func (f *fakeAlertRepo) MarkTriggered(_ context.Context, id string, firedAt int64) error {
	f.triggered[id] = firedAt
	r := f.rules[id]
	t := time.Unix(firedAt, 0).UTC()
	r.LastTriggeredAt = &t
	f.rules[id] = r
	return nil
}
func (f *fakeAlertRepo) DeleteRule(_ context.Context, id string) error {
	if _, ok := f.rules[id]; !ok {
		return ErrAlertNotFound
	}
	delete(f.rules, id)
	return nil
}
func (f *fakeAlertRepo) CreateEvent(_ context.Context, ev domain.AlertEvent) error {
	f.events = append(f.events, ev)
	return nil
}
func (f *fakeAlertRepo) ListEventsByPortfolio(_ context.Context, pid string, _ int) ([]domain.AlertEvent, error) {
	out := []domain.AlertEvent{}
	for _, ev := range f.events {
		if ev.PortfolioID == pid {
			out = append(out, ev)
		}
	}
	return out, nil
}

type fakePriceSource struct {
	recent map[string][]repository.CachedQuote
}

func (f *fakePriceSource) RecentByCode(_ context.Context, code string, _ int) ([]repository.CachedQuote, error) {
	return f.recent[code], nil
}

type fakeDispatcher struct {
	dispatched []domain.Notification
}

func (f *fakeDispatcher) Dispatch(_ context.Context, n domain.Notification, _ []string) (string, error) {
	f.dispatched = append(f.dispatched, n)
	return "n1", nil
}

func newAlertServiceForTest() (*AlertService, *fakeAlertRepo, *fakePriceSource, *fakeDispatcher, *fakePortfolioRepo) {
	alerts := newFakeAlertRepo()
	prices := &fakePriceSource{recent: map[string][]repository.CachedQuote{}}
	disp := &fakeDispatcher{}
	pRepo := newFakePortfolioRepo()
	svc := NewAlertService(AlertServiceArgs{
		Alerts:        alerts,
		Prices:        prices,
		Notifications: disp,
		Portfolios:    pRepo,
	})
	return svc, alerts, prices, disp, pRepo
}

func TestAlertService_CreateValidates(t *testing.T) {
	svc, _, _, _, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	if _, err := svc.CreateRule(ctx, domain.AlertRule{PortfolioID: pid, Name: "", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Code: "AAPL"}); err == nil {
		t.Fatal("blank name should fail")
	}
	if _, err := svc.CreateRule(ctx, domain.AlertRule{PortfolioID: pid, Name: "r", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Code: ""}); err == nil {
		t.Fatal("holding metric without code should fail")
	}
	id, err := svc.CreateRule(ctx, domain.AlertRule{PortfolioID: pid, Name: "r", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true})
	if err != nil {
		t.Fatalf("valid create: %v", err)
	}
	if id == "" {
		t.Fatal("expected id")
	}
}

func TestAlertService_EvaluateFiresAndRespectsCooldown(t *testing.T) {
	svc, alerts, prices, disp, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := svc.CreateRule(ctx, domain.AlertRule{
		PortfolioID: pid, Name: "drop", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL",
		Channels: []string{"inapp"}, CooldownMinutes: 60, Enabled: true,
	})
	prices.recent["AAPL"] = []repository.CachedQuote{{ObservedAt: 2000, Price: 148}, {ObservedAt: 1000, Price: 160}}

	if err := svc.EvaluatePortfolio(ctx, pid); err != nil {
		t.Fatalf("EvaluatePortfolio: %v", err)
	}
	if len(alerts.events) != 1 {
		t.Fatalf("expected 1 event fired, got %d", len(alerts.events))
	}
	if len(disp.dispatched) != 1 {
		t.Fatalf("expected 1 notification dispatched, got %d", len(disp.dispatched))
	}
	if _, ok := alerts.triggered[rid]; !ok {
		t.Fatal("rule should be marked triggered")
	}

	// Second immediate evaluation is suppressed by cooldown.
	if err := svc.EvaluatePortfolio(ctx, pid); err != nil {
		t.Fatalf("second eval: %v", err)
	}
	if len(alerts.events) != 1 {
		t.Fatalf("cooldown should suppress refire, got %d events", len(alerts.events))
	}
}

func TestAlertService_NoTriggerNoNotification(t *testing.T) {
	svc, alerts, prices, disp, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	_, _ = svc.CreateRule(ctx, domain.AlertRule{
		PortfolioID: pid, Name: "drop", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Channels: []string{"inapp"}, Enabled: true,
	})
	prices.recent["AAPL"] = []repository.CachedQuote{{ObservedAt: 2000, Price: 200}}

	if err := svc.EvaluatePortfolio(ctx, pid); err != nil {
		t.Fatalf("EvaluatePortfolio: %v", err)
	}
	if len(alerts.events) != 0 || len(disp.dispatched) != 0 {
		t.Fatalf("expected no fire (200 > 150), got %d events %d notifs", len(alerts.events), len(disp.dispatched))
	}
}

func TestAlertService_TestRuleDryRun(t *testing.T) {
	svc, alerts, prices, disp, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := svc.CreateRule(ctx, domain.AlertRule{
		PortfolioID: pid, Name: "drop", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	})
	prices.recent["AAPL"] = []repository.CachedQuote{{ObservedAt: 2000, Price: 148}}

	res, err := svc.TestRule(ctx, rid)
	if err != nil {
		t.Fatalf("TestRule: %v", err)
	}
	if !res.WouldTrigger || res.ObservedValue != 148 {
		t.Fatalf("expected would-trigger with observed 148, got %+v", res)
	}
	// Dry run must NOT fire events or notifications.
	if len(alerts.events) != 0 || len(disp.dispatched) != 0 {
		t.Fatal("TestRule must not fire events/notifications")
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/application/ -run TestAlertService -v
```
Expected: FAIL (undefined symbols).

- [ ] **Step 3: Implement `alert_service.go`**

```go
package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/alerteval"
	"market-backend/internal/infrastructure/repository"
)

// ErrAlertNotFound mirrors the repository not-found at the application layer.
var ErrAlertNotFound = errors.New("alert not found")

type AlertRepo interface {
	CreateRule(ctx context.Context, r domain.AlertRule) (string, error)
	GetRule(ctx context.Context, id string) (domain.AlertRule, error)
	ListRules(ctx context.Context) ([]domain.AlertRule, error)
	ListRulesByPortfolio(ctx context.Context, portfolioID string) ([]domain.AlertRule, error)
	ListEnabledByPortfolio(ctx context.Context, portfolioID string) ([]domain.AlertRule, error)
	UpdateRule(ctx context.Context, r domain.AlertRule) error
	MarkTriggered(ctx context.Context, id string, firedAt int64) error
	DeleteRule(ctx context.Context, id string) error
	CreateEvent(ctx context.Context, ev domain.AlertEvent) error
	ListEventsByPortfolio(ctx context.Context, portfolioID string, limit int) ([]domain.AlertEvent, error)
}

// PriceSource reads recent observations from the market cache.
type PriceSource interface {
	RecentByCode(ctx context.Context, code string, limit int) ([]repository.CachedQuote, error)
}

// Dispatcher archives + fans out a notification (NotificationService satisfies it).
type Dispatcher interface {
	Dispatch(ctx context.Context, n domain.Notification, channels []string) (string, error)
}

// QuoteFetcher fetches a live quote (marketdata.Provider satisfies it).
type QuoteFetcher interface {
	Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error)
}

// MarketCacheWriter persists a fetched quote (MarketCacheRepository satisfies it).
type MarketCacheWriter interface {
	Put(ctx context.Context, quote domain.AssetQuote, observedAt int64) error
}

type AlertServiceArgs struct {
	Alerts        AlertRepo
	Prices        PriceSource
	Notifications Dispatcher
	Portfolios    PortfolioRepo
	// Optional: only needed for the standalone evaluate_alerts (live refresh) path.
	Quotes      QuoteFetcher
	CacheWriter MarketCacheWriter
	Config      ConfigSource
}

type AlertService struct {
	alerts        AlertRepo
	prices        PriceSource
	notifications Dispatcher
	portfolios    PortfolioRepo
	quotes        QuoteFetcher
	cacheWriter   MarketCacheWriter
	config        ConfigSource
}

func NewAlertService(args AlertServiceArgs) *AlertService {
	return &AlertService{
		alerts: args.Alerts, prices: args.Prices, notifications: args.Notifications,
		portfolios: args.Portfolios, quotes: args.Quotes, cacheWriter: args.CacheWriter, config: args.Config,
	}
}

func defaultChannels(ch []string) []string {
	if len(ch) == 0 {
		return []string{"inapp"}
	}
	return ch
}

func defaultSeverity(s domain.AlertSeverity) domain.AlertSeverity {
	if s == "" {
		return domain.SeverityWarning
	}
	return s
}

func (s *AlertService) CreateRule(ctx context.Context, rule domain.AlertRule) (string, error) {
	if err := domain.ValidateAlertRule(rule); err != nil {
		return "", err
	}
	rule.Channels = defaultChannels(rule.Channels)
	rule.Severity = defaultSeverity(rule.Severity)
	if rule.CooldownMinutes <= 0 {
		rule.CooldownMinutes = 60
	}
	return s.alerts.CreateRule(ctx, rule)
}

func (s *AlertService) GetRule(ctx context.Context, id string) (domain.AlertRule, error) {
	return s.alerts.GetRule(ctx, id)
}

func (s *AlertService) ListRules(ctx context.Context, portfolioID string) ([]domain.AlertRule, error) {
	if portfolioID != "" {
		return s.alerts.ListRulesByPortfolio(ctx, portfolioID)
	}
	return s.alerts.ListRules(ctx)
}

func (s *AlertService) UpdateRule(ctx context.Context, id string, rule domain.AlertRule) error {
	rule.ID = id
	if err := domain.ValidateAlertRule(rule); err != nil {
		return err
	}
	rule.Channels = defaultChannels(rule.Channels)
	rule.Severity = defaultSeverity(rule.Severity)
	if rule.CooldownMinutes <= 0 {
		rule.CooldownMinutes = 60
	}
	return s.alerts.UpdateRule(ctx, rule)
}

func (s *AlertService) DeleteRule(ctx context.Context, id string) error {
	return s.alerts.DeleteRule(ctx, id)
}

func (s *AlertService) ListEvents(ctx context.Context, portfolioID string, limit int) ([]domain.AlertEvent, error) {
	return s.alerts.ListEventsByPortfolio(ctx, portfolioID, limit)
}

// TestResult is the dry-run outcome for the UI "试跑" button.
type TestResult struct {
	WouldTrigger  bool    `json:"would_trigger"`
	ObservedValue float64 `json:"observed_value"`
	Message       string  `json:"message"`
}

func (s *AlertService) TestRule(ctx context.Context, id string) (TestResult, error) {
	rule, err := s.alerts.GetRule(ctx, id)
	if err != nil {
		return TestResult{}, err
	}
	res, err := s.evaluateRule(ctx, rule)
	if err != nil {
		return TestResult{}, err
	}
	return TestResult{WouldTrigger: res.Triggered, ObservedValue: res.Observed, Message: res.Message}, nil
}

// EvaluatePortfolio evaluates all enabled rules for a portfolio against cached
// prices, firing (with cooldown) any that trigger. Best-effort per rule.
func (s *AlertService) EvaluatePortfolio(ctx context.Context, portfolioID string) error {
	rules, err := s.alerts.ListEnabledByPortfolio(ctx, portfolioID)
	if err != nil {
		return fmt.Errorf("alert eval: list rules: %w", err)
	}
	now := time.Now()
	for _, rule := range rules {
		res, err := s.evaluateRule(ctx, rule)
		if err != nil || !res.Triggered {
			continue
		}
		if inCooldown(rule, now) {
			continue
		}
		s.fire(ctx, rule, res, now)
	}
	return nil
}

// RefreshAndEvaluate fetches fresh quotes for the portfolio's holdings, writes
// them to the cache, then evaluates. Used by the standalone evaluate_alerts job.
func (s *AlertService) RefreshAndEvaluate(ctx context.Context, portfolioID string) error {
	if s.quotes == nil || s.cacheWriter == nil {
		return fmt.Errorf("alert refresh: quote fetcher/cache not configured")
	}
	portfolio, err := s.portfolios.Get(ctx, portfolioID)
	if err != nil {
		return err
	}
	var tushareToken string
	if s.config != nil {
		if ai, err := s.config.GetAIConfig(ctx); err == nil {
			tushareToken = ai.TushareToken
		}
	}
	observedAt := time.Now().Unix()
	for _, h := range portfolio.Holdings {
		quote, err := s.quotes.Quote(ctx, h.Code, tushareToken)
		if err != nil || quote.Code == "" {
			continue // best-effort; skip codes we couldn't fetch
		}
		_ = s.cacheWriter.Put(ctx, quote, observedAt)
	}
	return s.EvaluatePortfolio(ctx, portfolioID)
}

func (s *AlertService) evaluateRule(ctx context.Context, rule domain.AlertRule) (alerteval.Result, error) {
	holdings, codes := s.codesFor(ctx, rule)
	recent := make(map[string][]float64, len(codes))
	for _, code := range codes {
		cached, err := s.prices.RecentByCode(ctx, code, 2)
		if err != nil {
			return alerteval.Result{}, fmt.Errorf("alert eval: prices for %s: %w", code, err)
		}
		series := make([]float64, 0, len(cached))
		for _, c := range cached {
			series = append(series, c.Price)
		}
		recent[code] = series
	}
	return alerteval.Evaluate(alerteval.Inputs{Rule: rule, Holdings: holdings, Recent: recent}), nil
}

// codesFor returns the holdings (for weighting) and the set of codes a rule needs.
func (s *AlertService) codesFor(ctx context.Context, rule domain.AlertRule) ([]domain.Holding, []string) {
	if rule.Metric.RequiresCode() {
		return nil, []string{rule.Code}
	}
	// portfolio-scope: need all the portfolio's holdings
	portfolio, err := s.portfolios.Get(ctx, rule.PortfolioID)
	if err != nil {
		return nil, nil
	}
	codes := make([]string, 0, len(portfolio.Holdings))
	for _, h := range portfolio.Holdings {
		codes = append(codes, h.Code)
	}
	return portfolio.Holdings, codes
}

func inCooldown(rule domain.AlertRule, now time.Time) bool {
	if rule.LastTriggeredAt == nil || rule.CooldownMinutes <= 0 {
		return false
	}
	return now.Sub(*rule.LastTriggeredAt) < time.Duration(rule.CooldownMinutes)*time.Minute
}

func (s *AlertService) fire(ctx context.Context, rule domain.AlertRule, res alerteval.Result, now time.Time) {
	severity := defaultSeverity(rule.Severity)
	_ = s.alerts.CreateEvent(ctx, domain.AlertEvent{
		RuleID: rule.ID, PortfolioID: rule.PortfolioID, Severity: severity,
		Message: res.Message, ObservedValue: res.Observed, Threshold: rule.Threshold,
	})
	payload, _ := json.Marshal(map[string]string{"rule_id": rule.ID, "portfolio_id": rule.PortfolioID})
	_, _ = s.notifications.Dispatch(ctx, domain.Notification{
		Kind: domain.NotificationKindAlert, Severity: severity,
		Title: fmt.Sprintf("告警：%s", rule.Name), BodyMD: res.Message, Payload: payload,
	}, defaultChannels(rule.Channels))
	_ = s.alerts.MarkTriggered(ctx, rule.ID, now.Unix())
}
```

- [ ] **Step 4: Run tests + full suite**

```bash
cd backend && go test ./internal/application/ -v -count=1
cd backend && go test ./... -count=1
cd backend && go vet ./...
```
Expected: all PASS, vet clean.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/alert_service.go backend/internal/application/alert_service_test.go
git commit -m "Phase 3: add AlertService (rule CRUD + dry-run test + evaluate + cooldown)"
```

---

## Task 6: orchestrator hook + scheduler evaluate_alerts kind + HTTP + router + main wiring

**Files:**
- Modify: `backend/internal/application/analysis_orchestrator.go` (nil-safe AlertEvaluator hook)
- Modify: `backend/internal/domain/schedule.go` (add JobKindEvaluateAlerts)
- Modify: `backend/internal/domain/schedule_test.go` (cover new kind)
- Create: `backend/internal/interfaces/http/handlers_alert.go`
- Create: `backend/internal/interfaces/http/handlers_alert_test.go`
- Create: `backend/internal/interfaces/http/handlers_notification.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/main.go`

- [ ] **Step 1: Add the orchestrator hook**

Edit `backend/internal/application/analysis_orchestrator.go`:

Add an optional evaluator port + field. Add to the interfaces block:
```go
// AlertEvaluator evaluates a portfolio's alert rules after a run. Optional (may be nil).
type AlertEvaluator interface {
	EvaluatePortfolio(ctx context.Context, portfolioID string) error
}
```
Add `AlertEvaluator AlertEvaluator` to `AnalysisOrchestratorArgs`, and `alertEvaluator AlertEvaluator` to the struct + constructor assignment (`alertEvaluator: args.AlertEvaluator`).

At the end of `RunAndPersist`, after `runs.Complete` succeeds and before `return runID, nil`, add the best-effort hook:
```go
	if o.alertEvaluator != nil {
		// Alerts are best-effort; a failure here must not fail the analysis run.
		_ = o.alertEvaluator.EvaluatePortfolio(ctx, portfolioID)
	}
```

This is additive and nil-safe — the orchestrator's existing tests (which pass no AlertEvaluator) keep passing because the field is nil.

- [ ] **Step 2: Add the evaluate_alerts job kind**

Edit `backend/internal/domain/schedule.go`: add the constant and extend `Valid()`:
```go
const (
	JobKindRunPortfolioAnalysis JobKind = "run_portfolio_analysis"
	JobKindEvaluateAlerts       JobKind = "evaluate_alerts"
)
```
```go
func (k JobKind) Valid() bool {
	switch k {
	case JobKindRunPortfolioAnalysis, JobKindEvaluateAlerts:
		return true
	}
	return false
}
```
The `evaluate_alerts` payload reuses `RunPortfolioAnalysisPayload` (`{portfolio_id}`). Add to `schedule_test.go` `TestJobKindValid`: assert `JobKindEvaluateAlerts.Valid()` is true.

- [ ] **Step 3: Implement alert HTTP handlers**

Create `backend/internal/interfaces/http/handlers_alert.go`:
```go
package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type AlertUseCase interface {
	CreateRule(ctx context.Context, rule domain.AlertRule) (string, error)
	GetRule(ctx context.Context, id string) (domain.AlertRule, error)
	ListRules(ctx context.Context, portfolioID string) ([]domain.AlertRule, error)
	UpdateRule(ctx context.Context, id string, rule domain.AlertRule) error
	DeleteRule(ctx context.Context, id string) error
	TestRule(ctx context.Context, id string) (application.TestResult, error)
	ListEvents(ctx context.Context, portfolioID string, limit int) ([]domain.AlertEvent, error)
}

type AlertHandler struct {
	alerts AlertUseCase
}

func NewAlertHandler(a AlertUseCase) AlertHandler { return AlertHandler{alerts: a} }

type alertPayload struct {
	PortfolioID     string   `json:"portfolio_id"`
	Name            string   `json:"name"`
	Metric          string   `json:"metric"`
	Comparator      string   `json:"comparator"`
	Threshold       float64  `json:"threshold"`
	Code            string   `json:"code"`
	Severity        string   `json:"severity"`
	Channels        []string `json:"channels"`
	CooldownMinutes int      `json:"cooldown_minutes"`
	Enabled         bool     `json:"enabled"`
}

func (p alertPayload) toDomain() domain.AlertRule {
	return domain.AlertRule{
		PortfolioID: p.PortfolioID, Name: p.Name, Metric: domain.AlertMetric(p.Metric),
		Comparator: domain.Comparator(p.Comparator), Threshold: p.Threshold, Code: p.Code,
		Severity: domain.AlertSeverity(p.Severity), Channels: p.Channels,
		CooldownMinutes: p.CooldownMinutes, Enabled: p.Enabled,
	}
}

func (h AlertHandler) List(c *gin.Context) {
	rules, err := h.alerts.ListRules(c.Request.Context(), c.Query("portfolio_id"))
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, rules)
}

func (h AlertHandler) Create(c *gin.Context) {
	var req alertPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	id, err := h.alerts.CreateRule(c.Request.Context(), req.toDomain())
	if err != nil {
		writeAlertError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h AlertHandler) Get(c *gin.Context) {
	rule, err := h.alerts.GetRule(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeAlertError(c, err)
		return
	}
	c.JSON(http.StatusOK, rule)
}

func (h AlertHandler) Update(c *gin.Context) {
	var req alertPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := h.alerts.UpdateRule(c.Request.Context(), c.Param("id"), req.toDomain()); err != nil {
		writeAlertError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h AlertHandler) Delete(c *gin.Context) {
	if err := h.alerts.DeleteRule(c.Request.Context(), c.Param("id")); err != nil {
		writeAlertError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h AlertHandler) Test(c *gin.Context) {
	res, err := h.alerts.TestRule(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeAlertError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h AlertHandler) ListEvents(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	events, err := h.alerts.ListEvents(c.Request.Context(), c.Query("portfolio_id"), limit)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, events)
}

func writeAlertError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrAlertNotFound), errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidAlert):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}
```

- [ ] **Step 4: Implement notification HTTP handlers**

Create `backend/internal/interfaces/http/handlers_notification.go`:
```go
package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type NotificationUseCase interface {
	List(ctx context.Context, unreadOnly bool, limit int) ([]domain.Notification, error)
	UnreadCount(ctx context.Context) (int, error)
	MarkRead(ctx context.Context, id string) error
	MarkAllRead(ctx context.Context) error
	Delete(ctx context.Context, id string) error
}

type NotificationHandler struct {
	notifications NotificationUseCase
}

func NewNotificationHandler(n NotificationUseCase) NotificationHandler {
	return NotificationHandler{notifications: n}
}

func (h NotificationHandler) List(c *gin.Context) {
	unreadOnly := c.Query("unread") == "true"
	limit := parseLimit(c.Query("limit"), 50)
	items, err := h.notifications.List(c.Request.Context(), unreadOnly, limit)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h NotificationHandler) UnreadCount(c *gin.Context) {
	n, err := h.notifications.UnreadCount(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": n})
}

func (h NotificationHandler) MarkRead(c *gin.Context) {
	if err := h.notifications.MarkRead(c.Request.Context(), c.Param("id")); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.Status(http.StatusOK)
}

func (h NotificationHandler) MarkAllRead(c *gin.Context) {
	if err := h.notifications.MarkAllRead(c.Request.Context()); err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.Status(http.StatusOK)
}

func (h NotificationHandler) Delete(c *gin.Context) {
	if err := h.notifications.Delete(c.Request.Context(), c.Param("id")); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
```

- [ ] **Step 5: Wire routes in router.go**

Edit `backend/internal/interfaces/http/router.go`. Extend `RouterArgs`:
```go
	AlertHandler        AlertHandler
	NotificationHandler NotificationHandler
```
(add these two fields; keep the existing ones). Inside the `api` group add:
```go
		api.GET("/alerts", args.AlertHandler.List)
		api.POST("/alerts", requireJSONContentType(), args.AlertHandler.Create)
		api.GET("/alerts/:id", args.AlertHandler.Get)
		api.PUT("/alerts/:id", requireJSONContentType(), args.AlertHandler.Update)
		api.DELETE("/alerts/:id", args.AlertHandler.Delete)
		api.POST("/alerts/:id/test", args.AlertHandler.Test)
		api.GET("/alert-events", args.AlertHandler.ListEvents)

		api.GET("/notifications", args.NotificationHandler.List)
		api.GET("/notifications/unread-count", args.NotificationHandler.UnreadCount)
		api.POST("/notifications/mark-all-read", args.NotificationHandler.MarkAllRead)
		api.POST("/notifications/:id/read", args.NotificationHandler.MarkRead)
		api.DELETE("/notifications/:id", args.NotificationHandler.Delete)
```

**Gin route ordering caveat:** register the static `/notifications/unread-count` and `/notifications/mark-all-read` BEFORE the param routes `/notifications/:id/read` and `/notifications/:id` (as ordered above). Gin's tree handles static-vs-param at the same level, but keep this order to avoid `:id` capturing `unread-count`. Also note `/notifications/mark-all-read` (POST) vs `/notifications/:id/read` (POST) — different second segments, no conflict. If Gin panics on registration, the test in Step 6 will catch it.

- [ ] **Step 6: Write alert handler tests**

Create `backend/internal/interfaces/http/handlers_alert_test.go`:
```go
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeAlertUC struct {
	created  domain.AlertRule
	createErr error
	testRes  application.TestResult
}

func (f *fakeAlertUC) CreateRule(_ context.Context, rule domain.AlertRule) (string, error) {
	f.created = rule
	if f.createErr != nil {
		return "", f.createErr
	}
	return "alert-1", nil
}
func (f *fakeAlertUC) GetRule(_ context.Context, _ string) (domain.AlertRule, error) {
	return domain.AlertRule{ID: "a1", Name: "r"}, nil
}
func (f *fakeAlertUC) ListRules(_ context.Context, _ string) ([]domain.AlertRule, error) {
	return []domain.AlertRule{{ID: "a1", Name: "r"}}, nil
}
func (f *fakeAlertUC) UpdateRule(_ context.Context, _ string, _ domain.AlertRule) error { return nil }
func (f *fakeAlertUC) DeleteRule(_ context.Context, _ string) error                     { return nil }
func (f *fakeAlertUC) TestRule(_ context.Context, _ string) (application.TestResult, error) {
	return f.testRes, nil
}
func (f *fakeAlertUC) ListEvents(_ context.Context, _ string, _ int) ([]domain.AlertEvent, error) {
	return []domain.AlertEvent{{ID: "e1", Message: "fired"}}, nil
}

type fakeNotificationUC struct{}

func (fakeNotificationUC) List(_ context.Context, _ bool, _ int) ([]domain.Notification, error) {
	return []domain.Notification{{ID: "n1", Title: "t"}}, nil
}
func (fakeNotificationUC) UnreadCount(_ context.Context) (int, error)   { return 3, nil }
func (fakeNotificationUC) MarkRead(_ context.Context, _ string) error   { return nil }
func (fakeNotificationUC) MarkAllRead(_ context.Context) error          { return nil }
func (fakeNotificationUC) Delete(_ context.Context, _ string) error     { return nil }

func newAlertRouter(t *testing.T, auc *fakeAlertUC) http.Handler {
	t.Helper()
	return NewRouter(RouterArgs{
		PortfolioUseCase:    settingsTestPortfolioUseCase{},
		SettingsUseCase:     &fakeSettings{},
		AlertHandler:        NewAlertHandler(auc),
		NotificationHandler: NewNotificationHandler(fakeNotificationUC{}),
		AllowedOrigins:      []string{"*"},
	})
}

func TestCreateAlert(t *testing.T) {
	auc := &fakeAlertUC{}
	r := newAlertRouter(t, auc)
	body, _ := json.Marshal(map[string]any{
		"portfolio_id": "p1", "name": "drop", "metric": "holding_price_abs",
		"comparator": "lt", "threshold": 150, "code": "AAPL", "channels": []string{"inapp"}, "enabled": true,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/alerts", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if auc.created.Name != "drop" || auc.created.Metric != domain.MetricHoldingPriceAbs || auc.created.Code != "AAPL" {
		t.Fatalf("create not forwarded: %+v", auc.created)
	}
}

func TestCreateAlertInvalid(t *testing.T) {
	auc := &fakeAlertUC{createErr: domain.ErrInvalidAlert}
	r := newAlertRouter(t, auc)
	body, _ := json.Marshal(map[string]any{"portfolio_id": "p1", "name": "", "metric": "holding_price_abs", "comparator": "lt"})
	req := httptest.NewRequest(http.MethodPost, "/api/alerts", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestAlertTest(t *testing.T) {
	auc := &fakeAlertUC{testRes: application.TestResult{WouldTrigger: true, ObservedValue: 148, Message: "x"}}
	r := newAlertRouter(t, auc)
	req := httptest.NewRequest(http.MethodPost, "/api/alerts/a1/test", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var res application.TestResult
	json.Unmarshal(rec.Body.Bytes(), &res)
	if !res.WouldTrigger || res.ObservedValue != 148 {
		t.Fatalf("unexpected test result: %+v", res)
	}
}

func TestNotificationsUnreadCount(t *testing.T) {
	r := newAlertRouter(t, &fakeAlertUC{})
	req := httptest.NewRequest(http.MethodGet, "/api/notifications/unread-count", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var resp map[string]int
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["count"] != 3 {
		t.Fatalf("expected count 3, got %v", resp)
	}
}

func TestNotificationsMarkAllRead(t *testing.T) {
	r := newAlertRouter(t, &fakeAlertUC{})
	req := httptest.NewRequest(http.MethodPost, "/api/notifications/mark-all-read", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}
```

- [ ] **Step 7: Run backend tests**

```bash
cd backend && go test ./internal/interfaces/http/ -v -count=1
cd backend && go test ./... -count=1
```
Expected: all PASS (incl. pre-existing router/portfolio/watchlist/schedule tests and orchestrator tests).

- [ ] **Step 8: Wire main.go**

Edit `backend/main.go`. After the existing repos/services and BEFORE the orchestrator is constructed, build the notification + alert pieces. Concretely:

Add imports: `"market-backend/internal/infrastructure/notifier"`.

After `marketCacheRepo := repository.NewMarketCacheRepository(conn)` and the other repos, add:
```go
	alertRepo := repository.NewAlertRepository(conn)
	notificationRepo := repository.NewNotificationRepository(conn)

	smtpChannel := notifier.NewSMTPChannel(settingsService)
	notificationService := application.NewNotificationService(notificationRepo, smtpChannel)
	marketProvider := marketdata.NewProvider(marketdata.ProviderArgs{Timeout: 10 * time.Second})
```
**Note:** `main.go` currently constructs `marketdata.NewProvider(...)` inline inside the `PortfolioService` args. Refactor to a named `marketProvider` variable and reuse it both for the `PortfolioService` and the `AlertService` (so alerts' live refresh shares one provider). Update the `PortfolioService` construction to use `MarketDataProvider: marketProvider`.

Construct the alert service (needs orchestrator? no — orchestrator needs alert service). Build alert service first:
```go
	alertService := application.NewAlertService(application.AlertServiceArgs{
		Alerts:        alertRepo,
		Prices:        marketCacheRepo,
		Notifications: notificationService,
		Portfolios:    portfolioRepo,
		Quotes:        marketProvider,
		CacheWriter:   marketCacheRepo,
		Config:        settingsService,
	})
```
Then pass it into the orchestrator via the new arg:
```go
	orchestrator := application.NewAnalysisOrchestrator(application.AnalysisOrchestratorArgs{
		Portfolios:     portfolioRepo,
		Runs:           runRepo,
		MarketCache:    marketCacheRepo,
		Analyzer:       portfolioService,
		Config:         settingsService,
		AlertEvaluator: alertService,
	})
```

Register the `evaluate_alerts` scheduler handler (alongside the existing `run_portfolio_analysis` registration):
```go
	scheduleService.RegisterHandler(domain.JobKindEvaluateAlerts, func(ctx context.Context, job domain.ScheduledJob) error {
		var p domain.RunPortfolioAnalysisPayload
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return fmt.Errorf("bad payload: %w", err)
		}
		if p.PortfolioID == "" {
			return fmt.Errorf("payload missing portfolio_id")
		}
		return alertService.RefreshAndEvaluate(ctx, p.PortfolioID)
	})
```

Pass the new handlers to `NewRouter`:
```go
		AlertHandler:        httpapi.NewAlertHandler(alertService),
		NotificationHandler: httpapi.NewNotificationHandler(notificationService),
```

**Ordering:** build `alertService` BEFORE `orchestrator` (orchestrator depends on it) and BEFORE the `scheduleService.RegisterHandler(evaluate_alerts...)` call. `scheduleService` itself is built in Phase 2's section; keep its construction where it is and just add the second `RegisterHandler` after the existing one. Make sure `alertService` is in scope at both the orchestrator construction and the scheduler registration.

**Type checks:** `alertService` satisfies `application.AlertEvaluator` (has `EvaluatePortfolio`); `marketCacheRepo` satisfies both `application.PriceSource` (RecentByCode) and `application.MarketCacheWriter` (Put); `marketProvider` (`marketdata.Provider` value) satisfies `application.QuoteFetcher` (Quote); `settingsService` satisfies `notifier.SMTPConfigSource` (GetSMTPConfig) and `application.ConfigSource`; `alertService` satisfies `httpapi.AlertUseCase`; `notificationService` satisfies `httpapi.NotificationUseCase`.

- [ ] **Step 9: Build + smoke**

```bash
cd backend && go build -o /tmp/market-p3 . && echo build-ok
rm -f /tmp/p3.db /tmp/p3.db-wal /tmp/p3.db-shm
DB_PATH=/tmp/p3.db /tmp/market-p3 >/tmp/p3.log 2>&1 &
SRV=$!
sleep 2
PID=$(curl -sS -X POST http://localhost:8000/api/portfolios -H 'Content-Type: application/json' -d '{"name":"Alerts","holdings":[{"code":"AAPL","amount":100}]}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "=== create alert rule ==="
AID=$(curl -sS -X POST http://localhost:8000/api/alerts -H 'Content-Type: application/json' -d "{\"portfolio_id\":\"$PID\",\"name\":\"drop\",\"metric\":\"holding_price_abs\",\"comparator\":\"lt\",\"threshold\":150,\"code\":\"AAPL\",\"channels\":[\"inapp\"],\"enabled\":true}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "alert=$AID"
echo "=== list alerts ==="; curl -sS "http://localhost:8000/api/alerts?portfolio_id=$PID"
echo; echo "=== invalid alert (no code) -> 400 ==="; curl -sS -o /dev/null -w '%{http_code}\n' -X POST http://localhost:8000/api/alerts -H 'Content-Type: application/json' -d "{\"portfolio_id\":\"$PID\",\"name\":\"x\",\"metric\":\"holding_price_abs\",\"comparator\":\"lt\",\"threshold\":1}"
echo "=== test rule (no cached prices yet -> would_trigger false) ==="; curl -sS -X POST http://localhost:8000/api/alerts/$AID/test
echo; echo "=== notifications unread-count ==="; curl -sS http://localhost:8000/api/notifications/unread-count
echo; echo "=== alert-events (empty) ==="; curl -sS "http://localhost:8000/api/alert-events?portfolio_id=$PID"
echo; echo "=== settings shows smtp_config (masked) ==="; curl -sS http://localhost:8000/api/settings | python3 -c 'import sys,json; d=json.load(sys.stdin); print("smtp in view:", "smtp_config" in d, "| password:", repr(d.get("smtp_config",{}).get("password")))'
kill $SRV 2>/dev/null; wait $SRV 2>/dev/null
lsof -ti tcp:8000 >/dev/null 2>&1 && echo "PORT OPEN" || echo "port clear"
rm -f /tmp/p3.db /tmp/p3.db-wal /tmp/p3.db-shm /tmp/market-p3
```
Expected: alert created; list shows it; invalid → 400; test returns JSON `{would_trigger,...}`; unread-count `{"count":0}`; alert-events `[]`; settings view includes `smtp_config` with empty (masked) password; port clear.

- [ ] **Step 10: Commit**

```bash
git add backend/internal/application/analysis_orchestrator.go backend/internal/domain/schedule.go backend/internal/domain/schedule_test.go backend/internal/interfaces/http/handlers_alert.go backend/internal/interfaces/http/handlers_alert_test.go backend/internal/interfaces/http/handlers_notification.go backend/internal/interfaces/http/router.go backend/main.go
git commit -m "Phase 3: wire alert/notification HTTP + orchestrator hook + evaluate_alerts job"
```

---

## Task 7: Frontend — alert + notification API clients

**Files:**
- Create: `frontend/src/lib/alert-api.ts`
- Create: `frontend/src/lib/alert-api.test.ts`
- Create: `frontend/src/lib/notification-api.ts`

- [ ] **Step 1: alert-api.ts**

```ts
import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export type AlertMetric = 'holding_price_abs' | 'holding_price_pct' | 'portfolio_price_pct'
export type Comparator = 'gt' | 'lt'
export type AlertSeverity = 'info' | 'warning' | 'critical'

export type AlertRule = {
  id: string
  portfolio_id: string
  name: string
  metric: AlertMetric
  comparator: Comparator
  threshold: number
  code: string
  severity: AlertSeverity
  channels: string[]
  cooldown_minutes: number
  enabled: boolean
  last_triggered_at?: string
  created_at: string
  updated_at: string
}

export type AlertRuleInput = {
  portfolio_id: string
  name: string
  metric: AlertMetric
  comparator: Comparator
  threshold: number
  code: string
  severity: AlertSeverity
  channels: string[]
  cooldown_minutes: number
  enabled: boolean
}

export type AlertEvent = {
  id: string
  rule_id: string
  portfolio_id: string
  fired_at: string
  severity: AlertSeverity
  message: string
  observed_value: number
  threshold: number
}

export type TestResult = {
  would_trigger: boolean
  observed_value: number
  message: string
}

export const METRIC_LABELS: Record<AlertMetric, string> = {
  holding_price_abs: '持仓价格阈值',
  holding_price_pct: '持仓涨跌幅',
  portfolio_price_pct: '组合加权涨跌幅',
}

export function metricRequiresCode(m: AlertMetric): boolean {
  return m === 'holding_price_abs' || m === 'holding_price_pct'
}

export async function listAlerts(portfolioId?: string): Promise<AlertRule[]> {
  return (await client.get<AlertRule[]>('/alerts', { params: portfolioId ? { portfolio_id: portfolioId } : {} })).data
}
export async function getAlert(id: string): Promise<AlertRule> {
  return (await client.get<AlertRule>(`/alerts/${id}`)).data
}
export async function createAlert(input: AlertRuleInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>('/alerts', input)).data
}
export async function updateAlert(id: string, input: AlertRuleInput): Promise<void> {
  await client.put(`/alerts/${id}`, input)
}
export async function deleteAlert(id: string): Promise<void> {
  await client.delete(`/alerts/${id}`)
}
export async function testAlert(id: string): Promise<TestResult> {
  return (await client.post<TestResult>(`/alerts/${id}/test`)).data
}
export async function listAlertEvents(portfolioId?: string, limit = 50): Promise<AlertEvent[]> {
  return (await client.get<AlertEvent[]>('/alert-events', { params: { portfolio_id: portfolioId, limit } })).data
}
```

- [ ] **Step 2: notification-api.ts**

```ts
import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export type Notification = {
  id: string
  kind: 'alert' | 'system'
  severity: 'info' | 'warning' | 'critical'
  title: string
  body_md: string
  read_at?: string
  created_at: string
}

export async function listNotifications(unreadOnly = false, limit = 50): Promise<Notification[]> {
  return (await client.get<Notification[]>('/notifications', { params: { unread: unreadOnly, limit } })).data
}
export async function unreadCount(): Promise<number> {
  return (await client.get<{ count: number }>('/notifications/unread-count')).data.count
}
export async function markRead(id: string): Promise<void> {
  await client.post(`/notifications/${id}/read`)
}
export async function markAllRead(): Promise<void> {
  await client.post('/notifications/mark-all-read')
}
export async function deleteNotification(id: string): Promise<void> {
  await client.delete(`/notifications/${id}`)
}
```

- [ ] **Step 3: alert-api.test.ts**

```ts
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('alert-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('listAlerts passes portfolio_id', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: [{ id: 'a1' }] })
    const { listAlerts } = await import('./alert-api')
    const res = await listAlerts('p1')
    expect(res[0].id).toBe('a1')
    expect(mockedAxios.get).toHaveBeenCalledWith('/alerts', { params: { portfolio_id: 'p1' } })
  })

  it('createAlert POSTs the input', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'new' } })
    const { createAlert } = await import('./alert-api')
    const res = await createAlert({
      portfolio_id: 'p1', name: 'drop', metric: 'holding_price_abs', comparator: 'lt',
      threshold: 150, code: 'AAPL', severity: 'warning', channels: ['inapp'], cooldown_minutes: 60, enabled: true,
    })
    expect(res.id).toBe('new')
    expect(mockedAxios.post).toHaveBeenCalledWith('/alerts', expect.objectContaining({ name: 'drop', code: 'AAPL' }))
  })

  it('testAlert POSTs the test endpoint', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { would_trigger: true, observed_value: 148, message: 'x' } })
    const { testAlert } = await import('./alert-api')
    const res = await testAlert('a1')
    expect(res.would_trigger).toBe(true)
    expect(mockedAxios.post).toHaveBeenCalledWith('/alerts/a1/test')
  })

  it('metricRequiresCode is true only for holding metrics', async () => {
    const { metricRequiresCode } = await import('./alert-api')
    expect(metricRequiresCode('holding_price_abs')).toBe(true)
    expect(metricRequiresCode('portfolio_price_pct')).toBe(false)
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
git add frontend/src/lib/alert-api.ts frontend/src/lib/alert-api.test.ts frontend/src/lib/notification-api.ts
git commit -m "Phase 3: frontend alert + notification API clients"
```

---

## Task 8: Frontend — /alerts pages (list + form + events)

**Files:**
- Create: `frontend/src/pages/AlertsPage.tsx`
- Create: `frontend/src/pages/AlertFormPage.tsx`
- Create: `frontend/src/pages/AlertEventsPage.tsx`
- Create: `frontend/src/pages/AlertsPage.test.tsx`

Follow the established page patterns (TanStack Query; form = prop-driven inner form + `key`-reset; NO `useEffect`+`setState`).

- [ ] **Step 1: AlertsPage.tsx (list + enable toggle + delete + test)**

```tsx
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BellRing, Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  METRIC_LABELS,
  deleteAlert,
  listAlerts,
  testAlert,
  updateAlert,
  type AlertRule,
} from '@/lib/alert-api'

export function AlertsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError } = useQuery({ queryKey: ['alerts'], queryFn: () => listAlerts() })
  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['alerts'] })

  const toggle = useMutation({
    mutationFn: (rule: AlertRule) => updateAlert(rule.id, { ...rule, enabled: !rule.enabled }),
    onSuccess: invalidate,
  })
  const del = useMutation({ mutationFn: (id: string) => deleteAlert(id), onSuccess: invalidate })
  const test = useMutation({
    mutationFn: (id: string) => testAlert(id),
    onSuccess: (res) => alert(`${res.would_trigger ? '会触发' : '不会触发'}\n${res.message}`),
  })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">告警</h1>
        <Button asChild><Link to="/alerts/new"><Plus className="h-4 w-4" /> 新建告警</Link></Button>
      </div>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {isError && <p className="text-sm text-red-600">加载失败</p>}
      {data && data.length === 0 && (
        <Card>
          <CardContent className="flex flex-col items-center gap-3 py-12 text-center text-slate-500">
            <BellRing className="h-8 w-8" />
            <p>还没有告警规则。点击「新建告警」创建。</p>
          </CardContent>
        </Card>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((rule) => (
          <Card key={rule.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle>
                <Link to={`/alerts/${rule.id}/edit`} className="hover:underline">{rule.name}</Link>
              </CardTitle>
              <Button variant="ghost" size="icon" onClick={() => del.mutate(rule.id)}>
                <Trash2 className="h-4 w-4" />
              </Button>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <p className="text-slate-500">
                {METRIC_LABELS[rule.metric]}{rule.code ? ` · ${rule.code}` : ''} · {rule.comparator === 'lt' ? '低于' : '高于'} {rule.threshold}
              </p>
              <p className="text-xs text-slate-400">渠道：{rule.channels.join(', ')} · 冷却 {rule.cooldown_minutes} 分钟</p>
              <div className="flex gap-2">
                <Button variant={rule.enabled ? 'secondary' : 'outline'} size="sm" onClick={() => toggle.mutate(rule)}>
                  {rule.enabled ? '已启用 · 停用' : '已停用 · 启用'}
                </Button>
                <Button variant="outline" size="sm" onClick={() => test.mutate(rule.id)} disabled={test.isPending}>试跑</Button>
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
```

- [ ] **Step 2: AlertFormPage.tsx (create + edit, dynamic by metric)**

```tsx
import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { listPortfolios } from '@/lib/portfolio-api'
import {
  METRIC_LABELS,
  createAlert,
  getAlert,
  metricRequiresCode,
  updateAlert,
  type AlertMetric,
  type AlertRule,
  type Comparator,
} from '@/lib/alert-api'

const METRICS: AlertMetric[] = ['holding_price_abs', 'holding_price_pct', 'portfolio_price_pct']

type FormProps = { initial?: AlertRule; onDone: (id: string) => void }

function AlertForm({ initial, onDone }: FormProps) {
  const isEdit = !!initial
  const [portfolioId, setPortfolioId] = useState(initial?.portfolio_id ?? '')
  const [name, setName] = useState(initial?.name ?? '')
  const [metric, setMetric] = useState<AlertMetric>(initial?.metric ?? 'holding_price_abs')
  const [comparator, setComparator] = useState<Comparator>(initial?.comparator ?? 'lt')
  const [threshold, setThreshold] = useState(String(initial?.threshold ?? ''))
  const [code, setCode] = useState(initial?.code ?? '')
  const [channels, setChannels] = useState<string[]>(initial?.channels ?? ['inapp'])
  const [cooldown, setCooldown] = useState(String(initial?.cooldown_minutes ?? 60))
  const [enabled, setEnabled] = useState(initial?.enabled ?? true)
  const [error, setError] = useState('')

  const { data: portfolios } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })

  const toggleChannel = (ch: string) =>
    setChannels((cur) => (cur.includes(ch) ? cur.filter((c) => c !== ch) : [...cur, ch]))

  const mutation = useMutation({
    mutationFn: async () => {
      if (!portfolioId) throw new Error('请选择组合')
      if (!name.trim()) throw new Error('请填写名称')
      const thr = Number(threshold)
      if (!Number.isFinite(thr)) throw new Error('阈值必须是数字')
      if (metricRequiresCode(metric) && !code.trim()) throw new Error('该指标需要填写标的代码')
      const input = {
        portfolio_id: portfolioId, name: name.trim(), metric, comparator, threshold: thr,
        code: metricRequiresCode(metric) ? code.trim() : '',
        severity: 'warning' as const, channels: channels.length ? channels : ['inapp'],
        cooldown_minutes: Number(cooldown) || 60, enabled,
      }
      if (isEdit) {
        await updateAlert(initial!.id, input)
        return initial!.id
      }
      return (await createAlert(input)).id
    },
    onSuccess: onDone,
    onError: (err) => setError(err instanceof Error ? err.message : '保存失败'),
  })

  return (
    <Card className="max-w-2xl">
      <CardHeader><CardTitle>{isEdit ? '编辑告警' : '新建告警'}</CardTitle></CardHeader>
      <CardContent>
        <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); setError(''); mutation.mutate() }}>
          <div className="space-y-2">
            <Label htmlFor="portfolio">组合</Label>
            <select id="portfolio" className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm" value={portfolioId} onChange={(e) => setPortfolioId(e.target.value)}>
              <option value="">— 选择组合 —</option>
              {portfolios?.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          </div>
          <div className="space-y-2">
            <Label htmlFor="name">名称</Label>
            <Input id="name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="metric">指标</Label>
            <select id="metric" className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm" value={metric} onChange={(e) => setMetric(e.target.value as AlertMetric)}>
              {METRICS.map((m) => <option key={m} value={m}>{METRIC_LABELS[m]}</option>)}
            </select>
          </div>
          {metricRequiresCode(metric) && (
            <div className="space-y-2">
              <Label htmlFor="code">标的代码</Label>
              <Input id="code" placeholder="如 AAPL / 000001" value={code} onChange={(e) => setCode(e.target.value)} />
            </div>
          )}
          <div className="flex gap-3">
            <div className="flex-1 space-y-2">
              <Label htmlFor="comparator">条件</Label>
              <select id="comparator" className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm" value={comparator} onChange={(e) => setComparator(e.target.value as Comparator)}>
                <option value="lt">低于</option>
                <option value="gt">高于</option>
              </select>
            </div>
            <div className="flex-1 space-y-2">
              <Label htmlFor="threshold">阈值{metric !== 'holding_price_abs' ? '（%）' : ''}</Label>
              <Input id="threshold" value={threshold} onChange={(e) => setThreshold(e.target.value)} />
            </div>
          </div>
          <div className="space-y-2">
            <Label>通知渠道</Label>
            <div className="flex gap-4 text-sm">
              <label className="flex items-center gap-2"><input type="checkbox" checked={channels.includes('inapp')} onChange={() => toggleChannel('inapp')} /> 站内</label>
              <label className="flex items-center gap-2"><input type="checkbox" checked={channels.includes('smtp')} onChange={() => toggleChannel('smtp')} /> 邮件</label>
            </div>
          </div>
          <div className="space-y-2">
            <Label htmlFor="cooldown">冷却时间（分钟）</Label>
            <Input id="cooldown" value={cooldown} onChange={(e) => setCooldown(e.target.value)} />
          </div>
          <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} /> 启用</label>
          {error && <p className="text-sm text-red-600">{error}</p>}
          <Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? '保存中…' : '保存'}</Button>
        </form>
      </CardContent>
    </Card>
  )
}

export function AlertFormPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const isEdit = !!id

  const { data: existing, isLoading } = useQuery({
    queryKey: ['alert', id],
    queryFn: () => getAlert(id!),
    enabled: isEdit,
  })

  const onDone = (savedId: string) => {
    queryClient.invalidateQueries({ queryKey: ['alerts'] })
    queryClient.invalidateQueries({ queryKey: ['alert', savedId] })
    navigate('/alerts')
  }

  if (isEdit && isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  return <AlertForm key={existing?.id ?? 'new'} initial={existing} onDone={onDone} />
}
```

- [ ] **Step 3: AlertEventsPage.tsx**

```tsx
import { useQuery } from '@tanstack/react-query'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { listAlertEvents } from '@/lib/alert-api'

const severityLabels: Record<string, string> = { info: '信息', warning: '警告', critical: '严重' }

export function AlertEventsPage() {
  const { data, isLoading } = useQuery({ queryKey: ['alert-events'], queryFn: () => listAlertEvents() })

  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold text-slate-950">告警事件</h1>
      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {data && data.length === 0 && <p className="text-sm text-slate-500">还没有触发记录。</p>}
      <Card>
        <CardHeader><CardTitle>最近触发</CardTitle></CardHeader>
        <CardContent>
          <table className="w-full text-sm">
            <tbody>
              {data?.map((ev) => (
                <tr key={ev.id} className="border-t border-slate-100">
                  <td className="py-1.5 whitespace-nowrap">{new Date(ev.fired_at).toLocaleString()}</td>
                  <td className="py-1.5">{severityLabels[ev.severity] ?? ev.severity}</td>
                  <td className="py-1.5 text-slate-600">{ev.message}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>
    </div>
  )
}
```

- [ ] **Step 4: AlertsPage.test.tsx**

```tsx
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { AlertsPage } from './AlertsPage'

vi.mock('@/lib/alert-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/alert-api')>('@/lib/alert-api')
  return { ...actual, listAlerts: vi.fn(), updateAlert: vi.fn(), deleteAlert: vi.fn(), testAlert: vi.fn() }
})
import { listAlerts } from '@/lib/alert-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><AlertsPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('AlertsPage', () => {
  beforeEach(() => {
    vi.mocked(listAlerts).mockResolvedValue([
      {
        id: 'a1', portfolio_id: 'p1', name: 'drop', metric: 'holding_price_abs', comparator: 'lt',
        threshold: 150, code: 'AAPL', severity: 'warning', channels: ['inapp'], cooldown_minutes: 60,
        enabled: true, created_at: '', updated_at: '',
      },
    ])
  })
  afterEach(() => cleanup())

  it('renders alert rule cards', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('drop')).toBeInTheDocument())
    expect(screen.getByText(/持仓价格阈值/)).toBeInTheDocument()
  })

  it('shows enabled toggle + test button', async () => {
    renderPage()
    await waitFor(() => screen.getByText('drop'))
    expect(screen.getByText(/已启用/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '试跑' })).toBeInTheDocument()
  })
})
```

- [ ] **Step 5: Test + lint + build**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS. (Routes for these pages are added in Task 9; until then they're not yet reachable, but the test imports them directly.)

- [ ] **Step 6: Commit**

```bash
git add frontend/src/pages/AlertsPage.tsx frontend/src/pages/AlertFormPage.tsx frontend/src/pages/AlertEventsPage.tsx frontend/src/pages/AlertsPage.test.tsx
git commit -m "Phase 3: alerts pages (list/form/events)"
```

---

## Task 9: Frontend — notifications page + bell + SMTP settings panel + nav + routes

**Files:**
- Create: `frontend/src/pages/NotificationsPage.tsx`
- Create: `frontend/src/components/NotificationBell.tsx`
- Create: `frontend/src/pages/NotificationsPage.test.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx` (nav items + bell)
- Modify: `frontend/src/router.tsx` (routes)
- Modify: `frontend/src/pages/SettingsPage.tsx` (SMTP panel)

- [ ] **Step 1: NotificationsPage.tsx**

```tsx
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  deleteNotification,
  listNotifications,
  markAllRead,
  markRead,
} from '@/lib/notification-api'

export function NotificationsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading } = useQuery({ queryKey: ['notifications'], queryFn: () => listNotifications() })
  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['notifications'] })
    queryClient.invalidateQueries({ queryKey: ['unread-count'] })
  }
  const read = useMutation({ mutationFn: (id: string) => markRead(id), onSuccess: invalidate })
  const allRead = useMutation({ mutationFn: () => markAllRead(), onSuccess: invalidate })
  const del = useMutation({ mutationFn: (id: string) => deleteNotification(id), onSuccess: invalidate })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">通知</h1>
        <Button variant="outline" onClick={() => allRead.mutate()}>全部已读</Button>
      </div>
      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {data && data.length === 0 && <p className="text-sm text-slate-500">暂无通知。</p>}
      <div className="space-y-3">
        {data?.map((n) => (
          <Card key={n.id} className={n.read_at ? 'opacity-60' : ''}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle className="text-base">{n.title}{!n.read_at && <span className="ml-2 inline-block h-2 w-2 rounded-full bg-indigo-500 align-middle" />}</CardTitle>
              <div className="flex gap-2">
                {!n.read_at && <Button variant="ghost" size="sm" onClick={() => read.mutate(n.id)}>标记已读</Button>}
                <Button variant="ghost" size="icon" onClick={() => del.mutate(n.id)}><Trash2 className="h-4 w-4" /></Button>
              </div>
            </CardHeader>
            <CardContent>
              <p className="text-sm text-slate-600">{n.body_md}</p>
              <p className="mt-1 text-xs text-slate-400">{new Date(n.created_at).toLocaleString()}</p>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
```

- [ ] **Step 2: NotificationBell.tsx**

```tsx
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Bell } from 'lucide-react'
import { unreadCount } from '@/lib/notification-api'

export function NotificationBell() {
  const { data: count } = useQuery({
    queryKey: ['unread-count'],
    queryFn: unreadCount,
    refetchInterval: 30_000,
  })
  return (
    <Link to="/notifications" className="relative inline-flex h-9 w-9 items-center justify-center rounded-md hover:bg-slate-100" aria-label="通知">
      <Bell className="h-5 w-5 text-slate-600" />
      {!!count && count > 0 && (
        <span className="absolute -right-0.5 -top-0.5 inline-flex min-w-4 items-center justify-center rounded-full bg-red-500 px-1 text-[10px] font-medium text-white">
          {count > 99 ? '99+' : count}
        </span>
      )}
    </Link>
  )
}
```

- [ ] **Step 3: Add nav items + bell to AppLayout.tsx**

Edit `frontend/src/layouts/AppLayout.tsx`:

Update the lucide import to add `BellRing`, and import the bell:
```tsx
import { BellRing, Briefcase, CalendarClock, Eye, Settings as SettingsIcon, TrendingUp } from 'lucide-react'
import { NotificationBell } from '@/components/NotificationBell'
```
Add a 告警 nav entry (after 调度):
```tsx
  { to: '/alerts', label: '告警', icon: BellRing },
```
Place the bell in the sidebar header. Change the header `div` that holds the title to a flex row containing the title and `<NotificationBell />`:
```tsx
        <div className="mb-6 flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-base font-semibold">
            <TrendingUp className="h-5 w-5 text-indigo-600" />
            AI 基金分析
          </div>
          <NotificationBell />
        </div>
```
(Replace the existing header `<div className="mb-6 flex items-center gap-2 ...">` block accordingly; keep the `<nav>` below unchanged aside from the new nav item.)

- [ ] **Step 4: Add routes in router.tsx**

Edit `frontend/src/router.tsx` — add imports and routes (place after the schedules routes, before settings):
```tsx
import { AlertsPage } from '@/pages/AlertsPage'
import { AlertFormPage } from '@/pages/AlertFormPage'
import { AlertEventsPage } from '@/pages/AlertEventsPage'
import { NotificationsPage } from '@/pages/NotificationsPage'
```
```tsx
      { path: 'alerts', element: <AlertsPage /> },
      { path: 'alerts/new', element: <AlertFormPage /> },
      { path: 'alerts/:id/edit', element: <AlertFormPage /> },
      { path: 'alert-events', element: <AlertEventsPage /> },
      { path: 'notifications', element: <NotificationsPage /> },
```

- [ ] **Step 5: Add SMTP panel to SettingsPage.tsx**

Edit `frontend/src/pages/SettingsPage.tsx`. The existing page reads `fetchSettings()`/`updateSettings()` and renders an AI-config form. Add a second card for SMTP below the AI card. The settings view now includes `smtp_config: {host, port, username, password (""), password_set, from, to, enabled}`.

Add the SMTP types to `@/lib/settings-api.ts` first (extend that file):
```ts
export type SMTPConfigView = {
  host: string
  port: number
  username: string
  password: string
  password_set: boolean
  from: string
  to: string
  enabled: boolean
}
// extend SettingsView:
//   smtp_config: SMTPConfigView
// extend SettingsUpdate:
//   smtp_config?: Partial<{ host: string; port: number; username: string; password: string; from: string; to: string; enabled: boolean }>
```
Apply those two additions to the existing `SettingsView` and `SettingsUpdate` types in `settings-api.ts` (add `smtp_config` fields).

In `SettingsPage.tsx`, add an SMTP form section. Use local `useState` seeded from the loaded settings via the same pattern the page already uses for AI config (the page already has the loaded `data`); render an SMTP `<Card>` with host/port/username/password(placeholder if password_set)/from/to/enabled and a save button that calls `updateSettings({ smtp_config: {...} })` with `password` omitted when left blank. Keep it consistent with the existing AI card's controlled-input + mutation approach. Reuse the existing `useMutation`/`queryClient.invalidateQueries(['settings'])` wiring (add a second mutation or extend the existing one to send both `ai_config` and `smtp_config`).

**Lint note:** if the page uses the seed-from-props pattern, keep SMTP state seeded the same way the AI fields are (the existing SettingsPage already solved this for AI config — mirror it exactly to stay clear of `react-hooks/set-state-in-effect`).

- [ ] **Step 6: NotificationsPage.test.tsx**

```tsx
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { NotificationsPage } from './NotificationsPage'

vi.mock('@/lib/notification-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/notification-api')>('@/lib/notification-api')
  return { ...actual, listNotifications: vi.fn(), markRead: vi.fn(), markAllRead: vi.fn(), deleteNotification: vi.fn() }
})
import { listNotifications } from '@/lib/notification-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><NotificationsPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('NotificationsPage', () => {
  beforeEach(() => {
    vi.mocked(listNotifications).mockResolvedValue([
      { id: 'n1', kind: 'alert', severity: 'warning', title: 'AAPL 告警', body_md: '价格跌破阈值', created_at: '2026-06-02T00:00:00Z' },
    ])
  })
  afterEach(() => cleanup())

  it('renders notifications', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 告警')).toBeInTheDocument())
    expect(screen.getByText('价格跌破阈值')).toBeInTheDocument()
  })

  it('shows mark-all-read button', async () => {
    renderPage()
    await waitFor(() => screen.getByText('AAPL 告警'))
    expect(screen.getByRole('button', { name: '全部已读' })).toBeInTheDocument()
  })
})
```

- [ ] **Step 7: Test + lint + build**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS.

- [ ] **Step 8: Commit**

```bash
git add frontend/src/pages/NotificationsPage.tsx frontend/src/components/NotificationBell.tsx frontend/src/pages/NotificationsPage.test.tsx frontend/src/layouts/AppLayout.tsx frontend/src/router.tsx frontend/src/pages/SettingsPage.tsx frontend/src/lib/settings-api.ts
git commit -m "Phase 3: notifications page + bell + SMTP settings panel + nav + routes"
```

---

## Task 10: End-to-end verification + README

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Full test sweeps**

```bash
cd backend && go test ./... -count=1 && go vet ./...
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS.

- [ ] **Step 2: End-to-end alert-fires smoke (no AI key needed)**

This proves the full chain: cache two price observations → evaluate → fire event → archive in-app notification. We drive the cache via two scheduled-analysis-free `evaluate_alerts`-style inserts by using a `holding_price_abs` rule (one observation suffices) so we don't need price history.

```bash
cd backend && go build -o /tmp/market-p3 . && echo build-ok
rm -f /tmp/p3.db /tmp/p3.db-wal /tmp/p3.db-shm
DB_PATH=/tmp/p3.db /tmp/market-p3 >/tmp/p3.log 2>&1 &
SRV=$!
sleep 2
PID=$(curl -sS -X POST http://localhost:8000/api/portfolios -H 'Content-Type: application/json' -d '{"name":"AlertSmoke","holdings":[{"code":"AAPL","amount":100}]}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
# Rule: AAPL price < 999999 (always true once we have one observation)
AID=$(curl -sS -X POST http://localhost:8000/api/alerts -H 'Content-Type: application/json' -d "{\"portfolio_id\":\"$PID\",\"name\":\"always\",\"metric\":\"holding_price_abs\",\"comparator\":\"lt\",\"threshold\":999999,\"code\":\"AAPL\",\"channels\":[\"inapp\"],\"cooldown_minutes\":1,\"enabled\":true}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
# Schedule an evaluate_alerts job every minute (it will fetch a live AAPL quote, cache it, then evaluate).
SID=$(curl -sS -X POST http://localhost:8000/api/schedules -H 'Content-Type: application/json' -d "{\"name\":\"evalalerts\",\"kind\":\"evaluate_alerts\",\"cron_expr\":\"* * * * *\",\"payload\":{\"portfolio_id\":\"$PID\"},\"enabled\":true}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "portfolio=$PID alert=$AID schedule=$SID; waiting up to 80s for an alert event…"
FIRED=0
for i in $(seq 1 80); do
  sleep 1
  N=$(curl -sS "http://localhost:8000/api/alert-events?portfolio_id=$PID" | python3 -c 'import sys,json;print(len(json.load(sys.stdin)))')
  if [ "$N" -ge 1 ]; then echo "alert event appeared after ${i}s"; FIRED=1; break; fi
done
echo "--- alert events ---"; curl -sS "http://localhost:8000/api/alert-events?portfolio_id=$PID"
echo; echo "--- notifications ---"; curl -sS http://localhost:8000/api/notifications
echo; echo "--- unread count ---"; curl -sS http://localhost:8000/api/notifications/unread-count
kill $SRV 2>/dev/null; wait $SRV 2>/dev/null
lsof -ti tcp:8000 >/dev/null 2>&1 && echo "PORT OPEN" || echo "port clear"
rm -f /tmp/p3.db /tmp/p3.db-wal /tmp/p3.db-shm /tmp/market-p3
echo "FIRED=$FIRED"
```
Expected: within ~80s an `alert_event` appears AND a `notification` is archived (unread-count ≥ 1). This proves the standalone `evaluate_alerts` job fetched a live quote, cached it, evaluated the rule, fired the event, and dispatched an in-app notification.

**If the live quote fetch fails** (no network / provider down), the cache stays empty and no event fires — `holding_price_abs` needs one real observation. In that case, note it and fall back to confirming the AlertService unit tests cover the fire path. Report exactly what you observed (FIRED=1 or 0 + logs).

Also test the **post-analysis hook** path only if a real AI key is configured (it needs an analysis run); otherwise note that the hook is covered by the orchestrator + AlertService unit tests.

- [ ] **Step 3: Update README**

Append after the "## 定时调度 (Phase 2)" section:
```markdown
## 告警与通知 (Phase 3)

- 支持为组合创建价格告警规则，三种指标：持仓价格阈值（`holding_price_abs`）、持仓涨跌幅（`holding_price_pct`）、组合加权涨跌幅（`portfolio_price_pct`）。
- 告警在两个时机评估：每次分析完成后（钩子），以及独立的 `evaluate_alerts` 定时任务（拉取实时行情、不调用 AI）。
- 触发后写入告警事件、生成站内通知；若配置了 SMTP 并在规则中勾选「邮件」渠道，则同时发送邮件。冷却时间内不重复触发。
- 通知中心：侧边栏铃铛显示未读数，`/notifications` 支持标记已读/全部已读/删除。
- 新增接口：`/api/alerts`（CRUD + `/test` 试跑）、`/api/alert-events`、`/api/notifications`（列表/未读数/已读/删除）。SMTP 配置在「设置」页填写，密钥仅存后端、读取时脱敏。
- 说明：本期未实现浏览器桌面推送（Web Push），留待后续；组合回撤类告警将在 Phase 4（绩效）随价值序列引擎一起提供。
```

- [ ] **Step 4: Final commit**

```bash
git add README.md
git commit -m "Phase 3: README (alerts & notifications)"
```

- [ ] **Step 5: Verify Phase 3 history**

```bash
git log --oneline | head -12
git status --short
```
Expected: ~10 Phase 3 commits; the original pre-existing M/?? files (NOT in our scope) remain untouched.

---

## Self-Review Notes

- **Scope honors user decisions:** in-app + SMTP only (browser push deferred); alerts via post-analysis hook + standalone `evaluate_alerts` job.
- **Documented PRD deviation:** 3 sound price-based metrics instead of the PRD's 4; `allocation_pct` dropped (static under cost-basis model), `days_drawdown` deferred to Phase 4 (needs the value-series engine). Stated in the header and README.
- **No placeholders:** every backend code block is complete. The SettingsPage SMTP panel (Task 9 Step 5) is described as an extension of the existing page rather than a full rewrite, to avoid clobbering the working AI-config form — the implementer mirrors the existing controlled-input + mutation pattern.
- **Type consistency:** engine `Inputs{Rule, Holdings, Recent}` ↔ AlertService builds `Recent` from `MarketCacheRepository.RecentByCode` (returns `[]CachedQuote{ObservedAt, Price, Quote}`). AlertService ports (`AlertRepo`, `PriceSource`, `Dispatcher`, `QuoteFetcher`, `MarketCacheWriter`, `PortfolioRepo`, `ConfigSource`) ↔ concrete repos/services. `NotificationService` satisfies `application.Dispatcher` (Dispatch) and `httpapi.NotificationUseCase`. Orchestrator's new `AlertEvaluator` ↔ `AlertService.EvaluatePortfolio`.
- **Existing contracts preserved:** `RouterArgs` extended additively (router_test.go + earlier handler tests keep compiling with zero-valued handlers); `PortfolioService`, `AnalysisOrchestrator` (hook is nil-safe), `SettingsService` (additive SMTP), scheduler all unchanged for existing callers. `domain/portfolio.go` (AssetQuote) untouched — `QuotePrice` lives in the new `alert.go`.
- **Cooldown + best-effort:** firing respects `cooldown_minutes` vs `last_triggered_at`; notification channel errors never block the archive; alert eval never fails an analysis run.
