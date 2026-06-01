# Phase 1: Portfolios + Watchlists + Analysis History Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the app "memory": named portfolios, watchlists, and a persisted analysis history. Every analysis run for a portfolio is archived (input + output + data sources) and reviewable. This is the prerequisite foundation for Phase 2 (scheduler) and Phase 4 (performance).

**Architecture:** Add 6 SQLite tables (migration `002`). Follow the established Phase 0 repository pattern (`*sqlx.DB`, context methods, error wrapping). Add an `AnalysisOrchestrator` application service that wraps the existing pure `PortfolioService.AnalyzePortfolio` with persistence hooks (load holdings → fetch config from settings → write `analysis_run(running)` → analyze → cache quotes → update `analysis_run(completed/failed)`). The existing `PortfolioService` interface and `POST /api/portfolio/analyze` route are **untouched**. New REST resources are added under `/api/portfolios`, `/api/watchlists`, `/api/analysis-runs`. Frontend gains a sidebar + 7 routes built on the Phase 0 router/Query/shadcn stack.

**Tech Stack:** Go 1.25, sqlx, modernc.org/sqlite, google/uuid (promote from indirect dep); React 19, react-router-dom 6, @tanstack/react-query 5, react-hook-form 7, zod 3, shadcn/ui.

---

## Current State (Phase 0 baseline — what exists)

- `backend/internal/infrastructure/db/`: `Open(path) (*sqlx.DB, error)`, `Migrate(ctx, db) error` (embeds `migrations/*.sql`, lexical order, per-migration tx). Migration `001_init.sql` creates `schema_migration` + `app_setting`.
- `backend/internal/infrastructure/repository/settings_repo.go`: pattern to copy — `New<X>Repository(conn *sqlx.DB) *<X>Repository`, context methods, `fmt.Errorf("...: %w", err)`.
- `backend/internal/application/settings_service.go`: `SettingsService` with `GetAIConfig(ctx) (domain.AIConfig, error)` and `GetSourceConfig(ctx) (domain.SourceConfig, error)` — the orchestrator will call these.
- `backend/internal/application/portfolio_service.go`: `PortfolioService.AnalyzePortfolio(ctx, AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error)`. Command = `{Holdings []domain.Holding, AIConfig domain.AIConfig, SourceConfig domain.SourceConfig}`. **Do not modify.**
- `backend/internal/domain/portfolio.go`: `Holding{Code string, Amount float64}`, `NewHolding(code, amount)`, `AssetQuote`, `AnalyzedHolding`, `PortfolioSummary`, `PortfolioAnalysis{Report, Summary, Holdings, Warnings, DataSources, SourceResults, GeneratedAt}`.
- `backend/internal/interfaces/http/router.go`: `RouterArgs{PortfolioUseCase, SettingsUseCase, AllowedOrigins}`, routes under `/api`. `errors.go` has `writeError(c, status, code, msg)` and `writeMappedError(c, err)`. `requireJSONContentType()` middleware exists.
- `backend/main.go`: opens DB, migrates, builds repos+services, wires router, graceful shutdown.
- `frontend/src/router.tsx`: `createBrowserRouter` with `AppLayout` + index (`QuickAnalyzePage`) + `settings`.
- `frontend/src/layouts/AppLayout.tsx`: sidebar with `navItems` array.
- `frontend/src/lib/settings-api.ts`: axios client pattern (`baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api'`).
- `frontend/src/components/ui/`: `button`, `button-variants`, `input`, `label`, `card`.
- Reusable workbench components: `HoldingsEditor`, `ReportPanel`, `SummaryCard`, `SourceResultsPanel` (props per `QuickAnalyzePage.tsx`).
- `frontend/src/types.ts`: `AIConfig`, `SourceConfig`, `Holding`/`HoldingDraft`/`HoldingInput`, `AssetQuote`, `AnalyzedHolding`, `PortfolioSummary`, `PortfolioAnalysis`, `SourceResult`.

**Pre-existing uncommitted working-tree files (NOT ours — leave untouched):** `backend/internal/application/portfolio_service.go` (M), `portfolio_service_test.go` (M), `domain/portfolio.go` (M), `interfaces/http/errors.go` (M), `router_test.go` (M), `frontend/src/lib/config.ts` (M), `config.test.ts` (M), `types.ts` (M), and `??` files (`domain/source.go`, `source_test.go`, `ai/web_searcher.go`, `infrastructure/source/`, `components/SourceConfigPanel.tsx`, `SourceResultsPanel.tsx`, `lib/api.test.ts`). **Every task must `git add` only its own files explicitly — never `git add -A` / `git add .`.**

---

## File Structure

### Backend — new files

| Path | Responsibility |
|------|----------------|
| `backend/internal/infrastructure/db/migrations/002_portfolios_and_runs.sql` | 6 tables |
| `backend/internal/domain/portfolio_entity.go` | `Portfolio`, `Watchlist`, `AnalysisRun` entities + validation |
| `backend/internal/domain/portfolio_entity_test.go` | entity validation tests |
| `backend/internal/infrastructure/repository/portfolio_repo.go` | portfolio + holdings CRUD |
| `backend/internal/infrastructure/repository/portfolio_repo_test.go` | |
| `backend/internal/infrastructure/repository/watchlist_repo.go` | watchlist + items CRUD |
| `backend/internal/infrastructure/repository/watchlist_repo_test.go` | |
| `backend/internal/infrastructure/repository/analysis_run_repo.go` | analysis_run create/update/list/get |
| `backend/internal/infrastructure/repository/analysis_run_repo_test.go` | |
| `backend/internal/infrastructure/repository/market_cache_repo.go` | market_data_cache insert |
| `backend/internal/infrastructure/repository/market_cache_repo_test.go` | |
| `backend/internal/application/portfolio_management_service.go` | portfolio CRUD use case |
| `backend/internal/application/portfolio_management_service_test.go` | |
| `backend/internal/application/watchlist_service.go` | watchlist CRUD use case |
| `backend/internal/application/watchlist_service_test.go` | |
| `backend/internal/application/analysis_orchestrator.go` | `RunAndPersist` + history queries |
| `backend/internal/application/analysis_orchestrator_test.go` | |
| `backend/internal/interfaces/http/handlers_portfolio.go` | portfolio + analyze + history HTTP |
| `backend/internal/interfaces/http/handlers_portfolio_test.go` | |
| `backend/internal/interfaces/http/handlers_watchlist.go` | watchlist HTTP |
| `backend/internal/interfaces/http/handlers_watchlist_test.go` | |

### Backend — modified files

| Path | Change |
|------|--------|
| `backend/go.mod` | promote `github.com/google/uuid` to direct dep |
| `backend/internal/interfaces/http/router.go` | extend `RouterArgs`, register routes |
| `backend/main.go` | build new repos/services, inject into router |

### Frontend — new files

| Path | Responsibility |
|------|----------------|
| `frontend/src/lib/portfolio-api.ts` | typed client for portfolios + analysis + history |
| `frontend/src/lib/portfolio-api.test.ts` | |
| `frontend/src/lib/watchlist-api.ts` | typed client for watchlists |
| `frontend/src/pages/PortfoliosPage.tsx` | list |
| `frontend/src/pages/PortfolioFormPage.tsx` | create/edit form |
| `frontend/src/pages/PortfolioDetailPage.tsx` | detail + latest run + analyze button |
| `frontend/src/pages/PortfolioAnalyzePage.tsx` | run analysis workbench (persisted) |
| `frontend/src/pages/PortfolioHistoryPage.tsx` | run list |
| `frontend/src/pages/AnalysisRunDetailPage.tsx` | single run detail |
| `frontend/src/pages/WatchlistsPage.tsx` | watchlists list + items |
| `frontend/src/pages/PortfoliosPage.test.tsx` | smoke |

### Frontend — modified files

| Path | Change |
|------|--------|
| `frontend/src/layouts/AppLayout.tsx` | add nav items |
| `frontend/src/router.tsx` | add 7 routes |

---

## Data Model (migration `002_portfolios_and_runs.sql`)

```sql
CREATE TABLE IF NOT EXISTS portfolio (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS portfolio_holding (
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  code TEXT NOT NULL,
  amount REAL NOT NULL,
  position INTEGER NOT NULL,
  PRIMARY KEY (portfolio_id, code)
);

CREATE TABLE IF NOT EXISTS watchlist (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS watchlist_item (
  watchlist_id TEXT NOT NULL REFERENCES watchlist(id) ON DELETE CASCADE,
  code TEXT NOT NULL,
  note TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL,
  PRIMARY KEY (watchlist_id, code)
);

CREATE TABLE IF NOT EXISTS analysis_run (
  id TEXT PRIMARY KEY,
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  triggered_by TEXT NOT NULL,
  status TEXT NOT NULL,
  started_at INTEGER NOT NULL,
  completed_at INTEGER,
  source_config_json TEXT NOT NULL DEFAULT '{}',
  holdings_json TEXT NOT NULL DEFAULT '[]',
  summary_json TEXT NOT NULL DEFAULT '{}',
  report_md TEXT NOT NULL DEFAULT '',
  warnings_json TEXT NOT NULL DEFAULT '[]',
  source_results_json TEXT NOT NULL DEFAULT '[]',
  data_sources_json TEXT NOT NULL DEFAULT '[]',
  error_message TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_analysis_run_portfolio_started
  ON analysis_run(portfolio_id, started_at DESC);

CREATE TABLE IF NOT EXISTS market_data_cache (
  code TEXT NOT NULL,
  observed_at INTEGER NOT NULL,
  source TEXT NOT NULL DEFAULT '',
  quote_json TEXT NOT NULL,
  PRIMARY KEY (code, observed_at)
);
CREATE INDEX IF NOT EXISTS idx_market_cache_code_time
  ON market_data_cache(code, observed_at DESC);
```

Conventions: timestamps are Unix seconds (`INTEGER`); JSON blobs are `TEXT`; `triggered_by ∈ {manual, scheduled, alert_check}`; `status ∈ {running, completed, failed}`. **`PRAGMA foreign_keys` is ON** (set in `db.Open`), so `ON DELETE CASCADE` works — deleting a portfolio removes its holdings and runs.

---

## HTTP API (new)

```
# portfolios
GET    /api/portfolios                  -> [{id,name,description,holdings_count,created_at,updated_at}]
POST   /api/portfolios                  {name, description, holdings:[{code,amount}]} -> 201 {id,...}
GET    /api/portfolios/:id              -> {id,name,description,holdings:[{code,amount}],created_at,updated_at}
PUT    /api/portfolios/:id              {name, description, holdings:[...]} -> 200 {id,...}
DELETE /api/portfolios/:id              -> 204

# analysis (persisted)
POST   /api/portfolios/:id/analyze      -> 201 {run_id}
GET    /api/portfolios/:id/runs?limit=  -> [{id,status,triggered_by,started_at,completed_at,warnings_count,holdings_count,error_message}]
GET    /api/analysis-runs/:id           -> full run (report_md, summary, holdings, warnings, source_results, data_sources)
DELETE /api/analysis-runs/:id           -> 204

# watchlists
GET    /api/watchlists                  -> [{id,name,items:[{code,note}],created_at,updated_at}]
POST   /api/watchlists                  {name, items:[{code,note}]} -> 201
GET    /api/watchlists/:id              -> {id,name,items,...}
PUT    /api/watchlists/:id              {name, items} -> 200
DELETE /api/watchlists/:id              -> 204
```

Existing routes (`/api/portfolio/analyze`, `/api/settings`, ...) are unchanged.

---

## Frontend routes (added to `router.tsx`)

```
/portfolios                    PortfoliosPage
/portfolios/new                PortfolioFormPage (create)
/portfolios/:id                PortfolioDetailPage
/portfolios/:id/edit           PortfolioFormPage (edit)
/portfolios/:id/analyze        PortfolioAnalyzePage
/portfolios/:id/history        PortfolioHistoryPage
/portfolios/:id/runs/:runId    AnalysisRunDetailPage
/watchlists                    WatchlistsPage
```

Sidebar nav additions: 组合 (`/portfolios`, icon `Briefcase`), 观察名单 (`/watchlists`, icon `Eye`).

---

## Task 1: Migration 002 + domain entities

**Files:**
- Create: `backend/internal/infrastructure/db/migrations/002_portfolios_and_runs.sql`
- Create: `backend/internal/domain/portfolio_entity.go`
- Create: `backend/internal/domain/portfolio_entity_test.go`

- [ ] **Step 1: Write the migration**

Create `backend/internal/infrastructure/db/migrations/002_portfolios_and_runs.sql` with the full DDL from the "Data Model" section above (all 6 tables + 2 indexes, verbatim).

- [ ] **Step 2: Write failing entity tests**

Create `backend/internal/domain/portfolio_entity_test.go`:

```go
package domain

import "testing"

func TestValidatePortfolioName(t *testing.T) {
	if err := ValidatePortfolioName("  "); err == nil {
		t.Fatal("expected error for blank name")
	}
	if err := ValidatePortfolioName("My Portfolio"); err != nil {
		t.Fatalf("expected valid name, got %v", err)
	}
}

func TestParseAnalysisRunStatus(t *testing.T) {
	for _, s := range []AnalysisRunStatus{RunStatusRunning, RunStatusCompleted, RunStatusFailed} {
		if !s.Valid() {
			t.Fatalf("expected %q valid", s)
		}
	}
	if AnalysisRunStatus("bogus").Valid() {
		t.Fatal("expected bogus status invalid")
	}
}

func TestParseTriggeredBy(t *testing.T) {
	if !TriggeredByManual.Valid() {
		t.Fatal("manual should be valid")
	}
	if TriggeredBy("nope").Valid() {
		t.Fatal("nope should be invalid")
	}
}
```

- [ ] **Step 3: Run to confirm fail**

```bash
cd backend && go test ./internal/domain/ -run 'TestValidatePortfolioName|TestParseAnalysisRunStatus|TestParseTriggeredBy' -v
```

Expected: FAIL (undefined symbols).

- [ ] **Step 4: Implement entities**

Create `backend/internal/domain/portfolio_entity.go`:

```go
package domain

import (
	"fmt"
	"strings"
	"time"
)

// Portfolio is a named, persisted set of holdings.
type Portfolio struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Holdings    []Holding `json:"holdings"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Watchlist is a named set of tracked codes (not necessarily held).
type Watchlist struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Items     []WatchlistItem `json:"items"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type WatchlistItem struct {
	Code string `json:"code"`
	Note string `json:"note"`
}

type AnalysisRunStatus string

const (
	RunStatusRunning   AnalysisRunStatus = "running"
	RunStatusCompleted AnalysisRunStatus = "completed"
	RunStatusFailed    AnalysisRunStatus = "failed"
)

func (s AnalysisRunStatus) Valid() bool {
	switch s {
	case RunStatusRunning, RunStatusCompleted, RunStatusFailed:
		return true
	}
	return false
}

type TriggeredBy string

const (
	TriggeredByManual     TriggeredBy = "manual"
	TriggeredByScheduled  TriggeredBy = "scheduled"
	TriggeredByAlertCheck TriggeredBy = "alert_check"
)

func (t TriggeredBy) Valid() bool {
	switch t {
	case TriggeredByManual, TriggeredByScheduled, TriggeredByAlertCheck:
		return true
	}
	return false
}

// AnalysisRun is a persisted record of one portfolio analysis.
type AnalysisRun struct {
	ID            string            `json:"id"`
	PortfolioID   string            `json:"portfolio_id"`
	TriggeredBy   TriggeredBy       `json:"triggered_by"`
	Status        AnalysisRunStatus `json:"status"`
	StartedAt     time.Time         `json:"started_at"`
	CompletedAt   *time.Time        `json:"completed_at,omitempty"`
	SourceConfig  SourceConfig      `json:"source_config"`
	Holdings      []AnalyzedHolding `json:"holdings"`
	Summary       PortfolioSummary  `json:"summary"`
	Report        string            `json:"report"`
	Warnings      []string          `json:"warnings"`
	SourceResults []SourceResult    `json:"source_results"`
	DataSources   []string          `json:"data_sources"`
	ErrorMessage  string            `json:"error_message"`
}

func ValidatePortfolioName(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidPortfolio)
	}
	return nil
}
```

Add the sentinel error. Append to `backend/internal/domain/portfolio_entity.go` is fine, but the existing `portfolio.go` already declares `ErrInvalidHolding`/`ErrInvalidAIConfig` in a `var (...)` block. To avoid touching the pre-existing-M `portfolio.go`, declare the new sentinel in this new file:

```go
import "errors"

var ErrInvalidPortfolio = errors.New("invalid portfolio")
```

Place the `import "errors"` together with the other imports (merge into one import block). Final import block:

```go
import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidPortfolio = errors.New("invalid portfolio")
```

- [ ] **Step 5: Run tests + full domain suite**

```bash
cd backend && go test ./internal/domain/ -v -count=1
```

Expected: new tests PASS; pre-existing domain tests still PASS.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/infrastructure/db/migrations/002_portfolios_and_runs.sql backend/internal/domain/portfolio_entity.go backend/internal/domain/portfolio_entity_test.go
git commit -m "Phase 1: add migration 002 + portfolio/watchlist/run domain entities"
```

---

## Task 2: Portfolio repository

**Files:**
- Modify: `backend/go.mod` (promote uuid)
- Create: `backend/internal/infrastructure/repository/portfolio_repo.go`
- Create: `backend/internal/infrastructure/repository/portfolio_repo_test.go`

- [ ] **Step 1: Promote uuid to direct dependency**

```bash
cd backend && go get github.com/google/uuid@v1.6.0 && go mod tidy
```

Expected: `github.com/google/uuid v1.6.0` moves from the indirect `require` block to a direct one (the `// indirect` comment is dropped). No new download (already in go.sum).

- [ ] **Step 2: Write failing test**

Create `backend/internal/infrastructure/repository/portfolio_repo_test.go`:

```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newPortfolioRepoForTest(t *testing.T) *PortfolioRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewPortfolioRepository(conn)
}

func TestPortfolioRepository_CreateGetListUpdateDelete(t *testing.T) {
	repo := newPortfolioRepoForTest(t)
	ctx := context.Background()

	p := domain.Portfolio{
		Name:        "Growth",
		Description: "tech heavy",
		Holdings:    []domain.Holding{{Code: "AAPL", Amount: 1000}, {Code: "MSFT", Amount: 500}},
	}
	id, err := repo.Create(ctx, p)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id == "" {
		t.Fatal("expected non-empty id")
	}

	got, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Growth" || got.Description != "tech heavy" {
		t.Fatalf("unexpected fields: %+v", got)
	}
	if len(got.Holdings) != 2 {
		t.Fatalf("expected 2 holdings, got %d", len(got.Holdings))
	}
	// holdings preserve insertion order via position
	if got.Holdings[0].Code != "AAPL" || got.Holdings[1].Code != "MSFT" {
		t.Fatalf("holdings order wrong: %+v", got.Holdings)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("expected created_at set")
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].ID != id {
		t.Fatalf("unexpected list: %+v", list)
	}
	if len(list[0].Holdings) != 2 {
		t.Fatalf("list should hydrate holdings, got %d", len(list[0].Holdings))
	}

	// Update replaces holdings wholesale
	got.Name = "Growth v2"
	got.Holdings = []domain.Holding{{Code: "NVDA", Amount: 2000}}
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	reloaded, _ := repo.Get(ctx, id)
	if reloaded.Name != "Growth v2" {
		t.Fatalf("name not updated: %q", reloaded.Name)
	}
	if len(reloaded.Holdings) != 1 || reloaded.Holdings[0].Code != "NVDA" {
		t.Fatalf("holdings not replaced: %+v", reloaded.Holdings)
	}

	if err := repo.Delete(ctx, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestPortfolioRepository_GetMissing(t *testing.T) {
	repo := newPortfolioRepoForTest(t)
	if _, err := repo.Get(context.Background(), "nope"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
```

- [ ] **Step 3: Run to confirm fail**

```bash
cd backend && go test ./internal/infrastructure/repository/ -run TestPortfolioRepository -v
```

Expected: FAIL (undefined `NewPortfolioRepository`, `ErrNotFound`).

- [ ] **Step 4: Implement the shared ErrNotFound + repository**

Create `backend/internal/infrastructure/repository/errors.go`:

```go
package repository

import "errors"

// ErrNotFound is returned when a row lookup by id finds nothing.
var ErrNotFound = errors.New("not found")
```

Create `backend/internal/infrastructure/repository/portfolio_repo.go`:

```go
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type PortfolioRepository struct {
	db *sqlx.DB
}

func NewPortfolioRepository(conn *sqlx.DB) *PortfolioRepository {
	return &PortfolioRepository{db: conn}
}

// Create inserts a portfolio + its holdings in one transaction and returns the new id.
func (r *PortfolioRepository) Create(ctx context.Context, p domain.Portfolio) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("portfolio create: begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO portfolio (id, name, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		id, p.Name, p.Description, now, now,
	); err != nil {
		return "", fmt.Errorf("portfolio create: insert: %w", err)
	}
	if err := insertHoldings(ctx, tx, id, p.Holdings); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("portfolio create: commit: %w", err)
	}
	return id, nil
}

func insertHoldings(ctx context.Context, tx *sqlx.Tx, portfolioID string, holdings []domain.Holding) error {
	for i, h := range holdings {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO portfolio_holding (portfolio_id, code, amount, position) VALUES (?, ?, ?, ?)`,
			portfolioID, h.Code, h.Amount, i,
		); err != nil {
			return fmt.Errorf("portfolio holdings insert: %w", err)
		}
	}
	return nil
}

type portfolioRow struct {
	ID          string `db:"id"`
	Name        string `db:"name"`
	Description string `db:"description"`
	CreatedAt   int64  `db:"created_at"`
	UpdatedAt   int64  `db:"updated_at"`
}

func (r *PortfolioRepository) Get(ctx context.Context, id string) (domain.Portfolio, error) {
	var row portfolioRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, name, description, created_at, updated_at FROM portfolio WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Portfolio{}, ErrNotFound
	}
	if err != nil {
		return domain.Portfolio{}, fmt.Errorf("portfolio get: %w", err)
	}
	holdings, err := r.holdingsFor(ctx, id)
	if err != nil {
		return domain.Portfolio{}, err
	}
	return rowToPortfolio(row, holdings), nil
}

func (r *PortfolioRepository) holdingsFor(ctx context.Context, portfolioID string) ([]domain.Holding, error) {
	type hRow struct {
		Code   string  `db:"code"`
		Amount float64 `db:"amount"`
	}
	var rows []hRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT code, amount FROM portfolio_holding WHERE portfolio_id = ? ORDER BY position`, portfolioID); err != nil {
		return nil, fmt.Errorf("portfolio holdings: %w", err)
	}
	out := make([]domain.Holding, 0, len(rows))
	for _, h := range rows {
		out = append(out, domain.Holding{Code: h.Code, Amount: h.Amount})
	}
	return out, nil
}

func (r *PortfolioRepository) List(ctx context.Context) ([]domain.Portfolio, error) {
	var rows []portfolioRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, name, description, created_at, updated_at FROM portfolio ORDER BY created_at DESC`); err != nil {
		return nil, fmt.Errorf("portfolio list: %w", err)
	}
	out := make([]domain.Portfolio, 0, len(rows))
	for _, row := range rows {
		holdings, err := r.holdingsFor(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, rowToPortfolio(row, holdings))
	}
	return out, nil
}

// Update replaces the portfolio metadata and holdings (delete-then-insert) in one tx.
func (r *PortfolioRepository) Update(ctx context.Context, p domain.Portfolio) error {
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("portfolio update: begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE portfolio SET name = ?, description = ?, updated_at = ? WHERE id = ?`,
		p.Name, p.Description, now, p.ID)
	if err != nil {
		return fmt.Errorf("portfolio update: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM portfolio_holding WHERE portfolio_id = ?`, p.ID); err != nil {
		return fmt.Errorf("portfolio update: clear holdings: %w", err)
	}
	if err := insertHoldings(ctx, tx, p.ID, p.Holdings); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("portfolio update: commit: %w", err)
	}
	return nil
}

func (r *PortfolioRepository) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM portfolio WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("portfolio delete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func rowToPortfolio(row portfolioRow, holdings []domain.Holding) domain.Portfolio {
	return domain.Portfolio{
		ID:          row.ID,
		Name:        row.Name,
		Description: row.Description,
		Holdings:    holdings,
		CreatedAt:   time.Unix(row.CreatedAt, 0).UTC(),
		UpdatedAt:   time.Unix(row.UpdatedAt, 0).UTC(),
	}
}
```

- [ ] **Step 5: Run tests**

```bash
cd backend && go test ./internal/infrastructure/repository/ -v -count=1
```

Expected: all repository tests PASS (settings + portfolio).

- [ ] **Step 6: Commit**

```bash
git add backend/go.mod backend/go.sum backend/internal/infrastructure/repository/errors.go backend/internal/infrastructure/repository/portfolio_repo.go backend/internal/infrastructure/repository/portfolio_repo_test.go
git commit -m "Phase 1: add PortfolioRepository + shared ErrNotFound"
```

---

## Task 3: Watchlist repository

**Files:**
- Create: `backend/internal/infrastructure/repository/watchlist_repo.go`
- Create: `backend/internal/infrastructure/repository/watchlist_repo_test.go`

- [ ] **Step 1: Write failing test**

Create `backend/internal/infrastructure/repository/watchlist_repo_test.go`:

```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newWatchlistRepoForTest(t *testing.T) *WatchlistRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewWatchlistRepository(conn)
}

func TestWatchlistRepository_CRUD(t *testing.T) {
	repo := newWatchlistRepoForTest(t)
	ctx := context.Background()

	id, err := repo.Create(ctx, domain.Watchlist{
		Name:  "Semis",
		Items: []domain.WatchlistItem{{Code: "NVDA", Note: "ai"}, {Code: "TSM", Note: ""}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Semis" || len(got.Items) != 2 {
		t.Fatalf("unexpected: %+v", got)
	}
	if got.Items[0].Code != "NVDA" || got.Items[0].Note != "ai" {
		t.Fatalf("item order/content wrong: %+v", got.Items)
	}

	list, err := repo.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v len=%d", err, len(list))
	}

	got.Name = "Semiconductors"
	got.Items = []domain.WatchlistItem{{Code: "AMD", Note: ""}}
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	reloaded, _ := repo.Get(ctx, id)
	if reloaded.Name != "Semiconductors" || len(reloaded.Items) != 1 || reloaded.Items[0].Code != "AMD" {
		t.Fatalf("update wrong: %+v", reloaded)
	}

	if err := repo.Delete(ctx, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/infrastructure/repository/ -run TestWatchlistRepository -v
```

Expected: FAIL (undefined `NewWatchlistRepository`).

- [ ] **Step 3: Implement**

Create `backend/internal/infrastructure/repository/watchlist_repo.go`:

```go
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type WatchlistRepository struct {
	db *sqlx.DB
}

func NewWatchlistRepository(conn *sqlx.DB) *WatchlistRepository {
	return &WatchlistRepository{db: conn}
}

func (r *WatchlistRepository) Create(ctx context.Context, w domain.Watchlist) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("watchlist create: begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO watchlist (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		id, w.Name, now, now,
	); err != nil {
		return "", fmt.Errorf("watchlist create: insert: %w", err)
	}
	if err := insertWatchlistItems(ctx, tx, id, w.Items); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("watchlist create: commit: %w", err)
	}
	return id, nil
}

func insertWatchlistItems(ctx context.Context, tx *sqlx.Tx, watchlistID string, items []domain.WatchlistItem) error {
	for i, item := range items {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO watchlist_item (watchlist_id, code, note, position) VALUES (?, ?, ?, ?)`,
			watchlistID, item.Code, item.Note, i,
		); err != nil {
			return fmt.Errorf("watchlist items insert: %w", err)
		}
	}
	return nil
}

type watchlistRow struct {
	ID        string `db:"id"`
	Name      string `db:"name"`
	CreatedAt int64  `db:"created_at"`
	UpdatedAt int64  `db:"updated_at"`
}

func (r *WatchlistRepository) Get(ctx context.Context, id string) (domain.Watchlist, error) {
	var row watchlistRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, name, created_at, updated_at FROM watchlist WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Watchlist{}, ErrNotFound
	}
	if err != nil {
		return domain.Watchlist{}, fmt.Errorf("watchlist get: %w", err)
	}
	items, err := r.itemsFor(ctx, id)
	if err != nil {
		return domain.Watchlist{}, err
	}
	return rowToWatchlist(row, items), nil
}

func (r *WatchlistRepository) itemsFor(ctx context.Context, watchlistID string) ([]domain.WatchlistItem, error) {
	type iRow struct {
		Code string `db:"code"`
		Note string `db:"note"`
	}
	var rows []iRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT code, note FROM watchlist_item WHERE watchlist_id = ? ORDER BY position`, watchlistID); err != nil {
		return nil, fmt.Errorf("watchlist items: %w", err)
	}
	out := make([]domain.WatchlistItem, 0, len(rows))
	for _, it := range rows {
		out = append(out, domain.WatchlistItem{Code: it.Code, Note: it.Note})
	}
	return out, nil
}

func (r *WatchlistRepository) List(ctx context.Context) ([]domain.Watchlist, error) {
	var rows []watchlistRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, name, created_at, updated_at FROM watchlist ORDER BY created_at DESC`); err != nil {
		return nil, fmt.Errorf("watchlist list: %w", err)
	}
	out := make([]domain.Watchlist, 0, len(rows))
	for _, row := range rows {
		items, err := r.itemsFor(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, rowToWatchlist(row, items))
	}
	return out, nil
}

func (r *WatchlistRepository) Update(ctx context.Context, w domain.Watchlist) error {
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("watchlist update: begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE watchlist SET name = ?, updated_at = ? WHERE id = ?`, w.Name, now, w.ID)
	if err != nil {
		return fmt.Errorf("watchlist update: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM watchlist_item WHERE watchlist_id = ?`, w.ID); err != nil {
		return fmt.Errorf("watchlist update: clear items: %w", err)
	}
	if err := insertWatchlistItems(ctx, tx, w.ID, w.Items); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("watchlist update: commit: %w", err)
	}
	return nil
}

func (r *WatchlistRepository) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM watchlist WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("watchlist delete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func rowToWatchlist(row watchlistRow, items []domain.WatchlistItem) domain.Watchlist {
	return domain.Watchlist{
		ID:        row.ID,
		Name:      row.Name,
		Items:     items,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(),
		UpdatedAt: time.Unix(row.UpdatedAt, 0).UTC(),
	}
}
```

- [ ] **Step 4: Run tests**

```bash
cd backend && go test ./internal/infrastructure/repository/ -v -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/repository/watchlist_repo.go backend/internal/infrastructure/repository/watchlist_repo_test.go
git commit -m "Phase 1: add WatchlistRepository"
```

---

## Task 4: Analysis-run + market-cache repositories

**Files:**
- Create: `backend/internal/infrastructure/repository/analysis_run_repo.go`
- Create: `backend/internal/infrastructure/repository/analysis_run_repo_test.go`
- Create: `backend/internal/infrastructure/repository/market_cache_repo.go`
- Create: `backend/internal/infrastructure/repository/market_cache_repo_test.go`

The analysis_run repo serializes the rich `domain.AnalysisRun` to/from JSON columns. It exposes: `Create` (status=running), `Complete` (fill result + status), `Fail` (status=failed + error), `Get`, `ListByPortfolio`, `Delete`. `RunSummary` is the list projection.

- [ ] **Step 1: Write failing test**

Create `backend/internal/infrastructure/repository/analysis_run_repo_test.go`:

```go
package repository

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newRunRepoForTest(t *testing.T) (*AnalysisRunRepository, *PortfolioRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewAnalysisRunRepository(conn), NewPortfolioRepository(conn)
}

func TestAnalysisRunRepository_Lifecycle(t *testing.T) {
	runRepo, pRepo := newRunRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	runID, err := runRepo.Create(ctx, pid, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	running, err := runRepo.Get(ctx, runID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if running.Status != domain.RunStatusRunning {
		t.Fatalf("expected running, got %q", running.Status)
	}
	if running.PortfolioID != pid {
		t.Fatalf("portfolio id mismatch")
	}

	// Complete with a result
	result := domain.AnalysisRun{
		Summary:       domain.PortfolioSummary{TotalAmount: 100, HoldingsCount: 1},
		Holdings:      []domain.AnalyzedHolding{{Code: "AAPL", Amount: 100, Allocation: 1.0}},
		Report:        "# Report",
		Warnings:      []string{"w1"},
		SourceResults: []domain.SourceResult{},
		DataSources:   []string{"eastmoney"},
	}
	if err := runRepo.Complete(ctx, runID, result); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	done, _ := runRepo.Get(ctx, runID)
	if done.Status != domain.RunStatusCompleted {
		t.Fatalf("expected completed, got %q", done.Status)
	}
	if done.Report != "# Report" || len(done.Warnings) != 1 || done.Summary.TotalAmount != 100 {
		t.Fatalf("result not persisted: %+v", done)
	}
	if done.CompletedAt == nil {
		t.Fatal("expected completed_at set")
	}

	// List projection
	summaries, err := runRepo.ListByPortfolio(ctx, pid, 10)
	if err != nil {
		t.Fatalf("ListByPortfolio: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("expected 1 summary, got %d", len(summaries))
	}
	if summaries[0].WarningsCount != 1 || summaries[0].HoldingsCount != 1 {
		t.Fatalf("summary counts wrong: %+v", summaries[0])
	}

	// Fail path on a second run
	runID2, _ := runRepo.Create(ctx, pid, domain.TriggeredByScheduled)
	if err := runRepo.Fail(ctx, runID2, "boom"); err != nil {
		t.Fatalf("Fail: %v", err)
	}
	failed, _ := runRepo.Get(ctx, runID2)
	if failed.Status != domain.RunStatusFailed || failed.ErrorMessage != "boom" {
		t.Fatalf("fail not persisted: %+v", failed)
	}

	if err := runRepo.Delete(ctx, runID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := runRepo.Get(ctx, runID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
```

Create `backend/internal/infrastructure/repository/market_cache_repo_test.go`:

```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func TestMarketCacheRepository_Put(t *testing.T) {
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

	q := domain.AssetQuote{Code: "AAPL", Name: "Apple", Source: "yahoo", Price: 190.5}
	if err := repo.Put(ctx, q, 1717200000); err != nil {
		t.Fatalf("Put: %v", err)
	}
	// idempotent on same (code, observed_at)
	if err := repo.Put(ctx, q, 1717200000); err != nil {
		t.Fatalf("Put idempotent: %v", err)
	}

	var count int
	if err := conn.GetContext(ctx, &count, `SELECT COUNT(*) FROM market_data_cache WHERE code = ?`, "AAPL"); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 cached row, got %d", count)
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/infrastructure/repository/ -run 'TestAnalysisRunRepository|TestMarketCacheRepository' -v
```

Expected: FAIL (undefined symbols).

- [ ] **Step 3: Implement market_cache_repo.go**

Create `backend/internal/infrastructure/repository/market_cache_repo.go`:

```go
package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type MarketCacheRepository struct {
	db *sqlx.DB
}

func NewMarketCacheRepository(conn *sqlx.DB) *MarketCacheRepository {
	return &MarketCacheRepository{db: conn}
}

// Put stores a quote snapshot keyed by (code, observedAt). Re-inserting the same
// key is a no-op (INSERT OR IGNORE) so repeated runs in the same second don't error.
func (r *MarketCacheRepository) Put(ctx context.Context, quote domain.AssetQuote, observedAt int64) error {
	raw, err := json.Marshal(quote)
	if err != nil {
		return fmt.Errorf("market cache: marshal: %w", err)
	}
	if _, err := r.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO market_data_cache (code, observed_at, source, quote_json) VALUES (?, ?, ?, ?)`,
		quote.Code, observedAt, quote.Source, string(raw),
	); err != nil {
		return fmt.Errorf("market cache: insert: %w", err)
	}
	return nil
}
```

- [ ] **Step 4: Implement analysis_run_repo.go**

Create `backend/internal/infrastructure/repository/analysis_run_repo.go`:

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

type AnalysisRunRepository struct {
	db *sqlx.DB
}

func NewAnalysisRunRepository(conn *sqlx.DB) *AnalysisRunRepository {
	return &AnalysisRunRepository{db: conn}
}

// RunSummary is the list projection (no heavy JSON bodies).
type RunSummary struct {
	ID            string                   `json:"id"`
	PortfolioID   string                   `json:"portfolio_id"`
	TriggeredBy   domain.TriggeredBy       `json:"triggered_by"`
	Status        domain.AnalysisRunStatus `json:"status"`
	StartedAt     time.Time                `json:"started_at"`
	CompletedAt   *time.Time               `json:"completed_at,omitempty"`
	HoldingsCount int                      `json:"holdings_count"`
	WarningsCount int                      `json:"warnings_count"`
	ErrorMessage  string                   `json:"error_message"`
}

// Create inserts a new run in the "running" state and returns its id.
func (r *AnalysisRunRepository) Create(ctx context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO analysis_run (id, portfolio_id, triggered_by, status, started_at) VALUES (?, ?, ?, ?, ?)`,
		id, portfolioID, string(trigger), string(domain.RunStatusRunning), now,
	); err != nil {
		return "", fmt.Errorf("analysis run create: %w", err)
	}
	return id, nil
}

// Complete fills in the result columns and marks the run completed.
func (r *AnalysisRunRepository) Complete(ctx context.Context, id string, result domain.AnalysisRun) error {
	holdings, _ := json.Marshal(result.Holdings)
	summary, _ := json.Marshal(result.Summary)
	warnings, _ := json.Marshal(orEmptySlice(result.Warnings))
	sourceResults, _ := json.Marshal(orEmptySourceResults(result.SourceResults))
	dataSources, _ := json.Marshal(orEmptySlice(result.DataSources))
	sourceConfig, _ := json.Marshal(result.SourceConfig)
	now := time.Now().Unix()

	res, err := r.db.ExecContext(ctx, `
		UPDATE analysis_run SET
			status = ?, completed_at = ?, source_config_json = ?, holdings_json = ?,
			summary_json = ?, report_md = ?, warnings_json = ?, source_results_json = ?, data_sources_json = ?
		WHERE id = ?`,
		string(domain.RunStatusCompleted), now, string(sourceConfig), string(holdings),
		string(summary), result.Report, string(warnings), string(sourceResults), string(dataSources),
		id,
	)
	if err != nil {
		return fmt.Errorf("analysis run complete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AnalysisRunRepository) Fail(ctx context.Context, id string, message string) error {
	now := time.Now().Unix()
	res, err := r.db.ExecContext(ctx,
		`UPDATE analysis_run SET status = ?, completed_at = ?, error_message = ? WHERE id = ?`,
		string(domain.RunStatusFailed), now, message, id)
	if err != nil {
		return fmt.Errorf("analysis run fail: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

type runRow struct {
	ID                string        `db:"id"`
	PortfolioID       string        `db:"portfolio_id"`
	TriggeredBy       string        `db:"triggered_by"`
	Status            string        `db:"status"`
	StartedAt         int64         `db:"started_at"`
	CompletedAt       sql.NullInt64 `db:"completed_at"`
	SourceConfigJSON  string        `db:"source_config_json"`
	HoldingsJSON      string        `db:"holdings_json"`
	SummaryJSON       string        `db:"summary_json"`
	ReportMD          string        `db:"report_md"`
	WarningsJSON      string        `db:"warnings_json"`
	SourceResultsJSON string        `db:"source_results_json"`
	DataSourcesJSON   string        `db:"data_sources_json"`
	ErrorMessage      string        `db:"error_message"`
}

func (r *AnalysisRunRepository) Get(ctx context.Context, id string) (domain.AnalysisRun, error) {
	var row runRow
	err := r.db.GetContext(ctx, &row, `
		SELECT id, portfolio_id, triggered_by, status, started_at, completed_at,
		       source_config_json, holdings_json, summary_json, report_md,
		       warnings_json, source_results_json, data_sources_json, error_message
		FROM analysis_run WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AnalysisRun{}, ErrNotFound
	}
	if err != nil {
		return domain.AnalysisRun{}, fmt.Errorf("analysis run get: %w", err)
	}
	return rowToRun(row), nil
}

func (r *AnalysisRunRepository) ListByPortfolio(ctx context.Context, portfolioID string, limit int) ([]RunSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []runRow
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT id, portfolio_id, triggered_by, status, started_at, completed_at,
		       source_config_json, holdings_json, summary_json, report_md,
		       warnings_json, source_results_json, data_sources_json, error_message
		FROM analysis_run WHERE portfolio_id = ? ORDER BY started_at DESC LIMIT ?`, portfolioID, limit); err != nil {
		return nil, fmt.Errorf("analysis run list: %w", err)
	}
	out := make([]RunSummary, 0, len(rows))
	for _, row := range rows {
		run := rowToRun(row)
		out = append(out, RunSummary{
			ID:            run.ID,
			PortfolioID:   run.PortfolioID,
			TriggeredBy:   run.TriggeredBy,
			Status:        run.Status,
			StartedAt:     run.StartedAt,
			CompletedAt:   run.CompletedAt,
			HoldingsCount: len(run.Holdings),
			WarningsCount: len(run.Warnings),
			ErrorMessage:  run.ErrorMessage,
		})
	}
	return out, nil
}

func (r *AnalysisRunRepository) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM analysis_run WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("analysis run delete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func rowToRun(row runRow) domain.AnalysisRun {
	run := domain.AnalysisRun{
		ID:           row.ID,
		PortfolioID:  row.PortfolioID,
		TriggeredBy:  domain.TriggeredBy(row.TriggeredBy),
		Status:       domain.AnalysisRunStatus(row.Status),
		StartedAt:    time.Unix(row.StartedAt, 0).UTC(),
		Report:       row.ReportMD,
		ErrorMessage: row.ErrorMessage,
	}
	if row.CompletedAt.Valid {
		t := time.Unix(row.CompletedAt.Int64, 0).UTC()
		run.CompletedAt = &t
	}
	_ = json.Unmarshal([]byte(row.SourceConfigJSON), &run.SourceConfig)
	_ = json.Unmarshal([]byte(row.HoldingsJSON), &run.Holdings)
	_ = json.Unmarshal([]byte(row.SummaryJSON), &run.Summary)
	_ = json.Unmarshal([]byte(row.WarningsJSON), &run.Warnings)
	_ = json.Unmarshal([]byte(row.SourceResultsJSON), &run.SourceResults)
	_ = json.Unmarshal([]byte(row.DataSourcesJSON), &run.DataSources)
	return run
}

func orEmptySlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func orEmptySourceResults(s []domain.SourceResult) []domain.SourceResult {
	if s == nil {
		return []domain.SourceResult{}
	}
	return s
}
```

- [ ] **Step 5: Run tests**

```bash
cd backend && go test ./internal/infrastructure/repository/ -v -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/infrastructure/repository/analysis_run_repo.go backend/internal/infrastructure/repository/analysis_run_repo_test.go backend/internal/infrastructure/repository/market_cache_repo.go backend/internal/infrastructure/repository/market_cache_repo_test.go
git commit -m "Phase 1: add AnalysisRunRepository + MarketCacheRepository"
```

---

## Task 5: Portfolio management + watchlist services

**Files:**
- Create: `backend/internal/application/portfolio_management_service.go`
- Create: `backend/internal/application/portfolio_management_service_test.go`
- Create: `backend/internal/application/watchlist_service.go`
- Create: `backend/internal/application/watchlist_service_test.go`

These services define consumer-side repository interfaces (so handlers/tests can fake them) and add validation (name required, holdings validated through `domain.NewHolding`).

- [ ] **Step 1: Write failing tests**

Create `backend/internal/application/portfolio_management_service_test.go`:

```go
package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakePortfolioRepo struct {
	store   map[string]domain.Portfolio
	counter int
}

func newFakePortfolioRepo() *fakePortfolioRepo {
	return &fakePortfolioRepo{store: map[string]domain.Portfolio{}}
}
func (f *fakePortfolioRepo) Create(_ context.Context, p domain.Portfolio) (string, error) {
	f.counter++
	id := "p" + string(rune('0'+f.counter))
	p.ID = id
	f.store[id] = p
	return id, nil
}
func (f *fakePortfolioRepo) Get(_ context.Context, id string) (domain.Portfolio, error) {
	p, ok := f.store[id]
	if !ok {
		return domain.Portfolio{}, ErrPortfolioNotFound
	}
	return p, nil
}
func (f *fakePortfolioRepo) List(_ context.Context) ([]domain.Portfolio, error) {
	out := make([]domain.Portfolio, 0, len(f.store))
	for _, p := range f.store {
		out = append(out, p)
	}
	return out, nil
}
func (f *fakePortfolioRepo) Update(_ context.Context, p domain.Portfolio) error {
	if _, ok := f.store[p.ID]; !ok {
		return ErrPortfolioNotFound
	}
	f.store[p.ID] = p
	return nil
}
func (f *fakePortfolioRepo) Delete(_ context.Context, id string) error {
	if _, ok := f.store[id]; !ok {
		return ErrPortfolioNotFound
	}
	delete(f.store, id)
	return nil
}

func TestPortfolioManagement_CreateValidates(t *testing.T) {
	svc := NewPortfolioManagementService(newFakePortfolioRepo())
	ctx := context.Background()

	if _, err := svc.Create(ctx, CreatePortfolioCommand{Name: "  "}); err == nil {
		t.Fatal("expected error for blank name")
	}
	if _, err := svc.Create(ctx, CreatePortfolioCommand{
		Name:     "P",
		Holdings: []domain.Holding{{Code: "", Amount: 10}},
	}); err == nil {
		t.Fatal("expected error for invalid holding code")
	}
	if _, err := svc.Create(ctx, CreatePortfolioCommand{
		Name:     "P",
		Holdings: []domain.Holding{{Code: "AAPL", Amount: -5}},
	}); err == nil {
		t.Fatal("expected error for non-positive amount")
	}

	id, err := svc.Create(ctx, CreatePortfolioCommand{
		Name:     "Good",
		Holdings: []domain.Holding{{Code: "aapl", Amount: 100}},
	})
	if err != nil {
		t.Fatalf("Create valid: %v", err)
	}
	got, _ := svc.Get(ctx, id)
	if got.Holdings[0].Code != "AAPL" {
		t.Fatalf("expected normalized code AAPL, got %q", got.Holdings[0].Code)
	}
}

func TestPortfolioManagement_UpdateAndDelete(t *testing.T) {
	repo := newFakePortfolioRepo()
	svc := NewPortfolioManagementService(repo)
	ctx := context.Background()
	id, _ := svc.Create(ctx, CreatePortfolioCommand{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})

	err := svc.Update(ctx, id, UpdatePortfolioCommand{Name: "P2", Holdings: []domain.Holding{{Code: "MSFT", Amount: 2}}})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, _ := svc.Get(ctx, id)
	if got.Name != "P2" || got.Holdings[0].Code != "MSFT" {
		t.Fatalf("update wrong: %+v", got)
	}

	if err := svc.Delete(ctx, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := svc.Get(ctx, id); err != ErrPortfolioNotFound {
		t.Fatalf("expected ErrPortfolioNotFound, got %v", err)
	}
}
```

Create `backend/internal/application/watchlist_service_test.go`:

```go
package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakeWatchlistRepo struct {
	store   map[string]domain.Watchlist
	counter int
}

func newFakeWatchlistRepo() *fakeWatchlistRepo {
	return &fakeWatchlistRepo{store: map[string]domain.Watchlist{}}
}
func (f *fakeWatchlistRepo) Create(_ context.Context, w domain.Watchlist) (string, error) {
	f.counter++
	id := "w" + string(rune('0'+f.counter))
	w.ID = id
	f.store[id] = w
	return id, nil
}
func (f *fakeWatchlistRepo) Get(_ context.Context, id string) (domain.Watchlist, error) {
	w, ok := f.store[id]
	if !ok {
		return domain.Watchlist{}, ErrWatchlistNotFound
	}
	return w, nil
}
func (f *fakeWatchlistRepo) List(_ context.Context) ([]domain.Watchlist, error) {
	out := make([]domain.Watchlist, 0, len(f.store))
	for _, w := range f.store {
		out = append(out, w)
	}
	return out, nil
}
func (f *fakeWatchlistRepo) Update(_ context.Context, w domain.Watchlist) error {
	if _, ok := f.store[w.ID]; !ok {
		return ErrWatchlistNotFound
	}
	f.store[w.ID] = w
	return nil
}
func (f *fakeWatchlistRepo) Delete(_ context.Context, id string) error {
	if _, ok := f.store[id]; !ok {
		return ErrWatchlistNotFound
	}
	delete(f.store, id)
	return nil
}

func TestWatchlistService_CreateValidatesAndNormalizes(t *testing.T) {
	svc := NewWatchlistService(newFakeWatchlistRepo())
	ctx := context.Background()

	if _, err := svc.Create(ctx, WatchlistCommand{Name: ""}); err == nil {
		t.Fatal("expected blank-name error")
	}
	if _, err := svc.Create(ctx, WatchlistCommand{Name: "W", Items: []domain.WatchlistItem{{Code: "  "}}}); err == nil {
		t.Fatal("expected blank-code error")
	}
	id, err := svc.Create(ctx, WatchlistCommand{Name: "W", Items: []domain.WatchlistItem{{Code: "nvda", Note: "x"}}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, _ := svc.Get(ctx, id)
	if got.Items[0].Code != "NVDA" {
		t.Fatalf("expected normalized NVDA, got %q", got.Items[0].Code)
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/application/ -run 'TestPortfolioManagement|TestWatchlistService' -v
```

Expected: FAIL.

- [ ] **Step 3: Implement portfolio_management_service.go**

Create `backend/internal/application/portfolio_management_service.go`:

```go
package application

import (
	"context"
	"errors"
	"fmt"

	"market-backend/internal/domain"
)

// ErrPortfolioNotFound mirrors the repository's not-found at the application layer
// so handlers can map it to 404 without importing the repository package.
var ErrPortfolioNotFound = errors.New("portfolio not found")

type PortfolioRepo interface {
	Create(ctx context.Context, p domain.Portfolio) (string, error)
	Get(ctx context.Context, id string) (domain.Portfolio, error)
	List(ctx context.Context) ([]domain.Portfolio, error)
	Update(ctx context.Context, p domain.Portfolio) error
	Delete(ctx context.Context, id string) error
}

type PortfolioManagementService struct {
	repo PortfolioRepo
}

func NewPortfolioManagementService(repo PortfolioRepo) *PortfolioManagementService {
	return &PortfolioManagementService{repo: repo}
}

type CreatePortfolioCommand struct {
	Name        string
	Description string
	Holdings    []domain.Holding
}

type UpdatePortfolioCommand struct {
	Name        string
	Description string
	Holdings    []domain.Holding
}

func validateHoldings(in []domain.Holding) ([]domain.Holding, error) {
	out := make([]domain.Holding, 0, len(in))
	for _, h := range in {
		nh, err := domain.NewHolding(h.Code, h.Amount)
		if err != nil {
			return nil, err
		}
		out = append(out, nh)
	}
	return out, nil
}

func (s *PortfolioManagementService) Create(ctx context.Context, cmd CreatePortfolioCommand) (string, error) {
	if err := domain.ValidatePortfolioName(cmd.Name); err != nil {
		return "", err
	}
	holdings, err := validateHoldings(cmd.Holdings)
	if err != nil {
		return "", err
	}
	return s.repo.Create(ctx, domain.Portfolio{
		Name:        cmd.Name,
		Description: cmd.Description,
		Holdings:    holdings,
	})
}

func (s *PortfolioManagementService) Get(ctx context.Context, id string) (domain.Portfolio, error) {
	return s.repo.Get(ctx, id)
}

func (s *PortfolioManagementService) List(ctx context.Context) ([]domain.Portfolio, error) {
	return s.repo.List(ctx)
}

func (s *PortfolioManagementService) Update(ctx context.Context, id string, cmd UpdatePortfolioCommand) error {
	if err := domain.ValidatePortfolioName(cmd.Name); err != nil {
		return err
	}
	holdings, err := validateHoldings(cmd.Holdings)
	if err != nil {
		return err
	}
	return s.repo.Update(ctx, domain.Portfolio{
		ID:          id,
		Name:        cmd.Name,
		Description: cmd.Description,
		Holdings:    holdings,
	})
}

func (s *PortfolioManagementService) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}
```

**Note on error mapping:** the service passes repository errors through unchanged. In production the real repository returns `repository.ErrNotFound`; in tests the fake returns `application.ErrPortfolioNotFound`. The HTTP handler (Task 7) maps BOTH sentinels to 404 via `writePortfolioError`, so callers get the right status regardless of which layer produced the error. The `ErrPortfolioNotFound` sentinel exists so the application-layer tests have something to assert against without importing the repository package.

Create `backend/internal/application/watchlist_service.go`:

```go
package application

import (
	"context"
	"errors"

	"market-backend/internal/domain"
)

var ErrWatchlistNotFound = errors.New("watchlist not found")

type WatchlistRepo interface {
	Create(ctx context.Context, w domain.Watchlist) (string, error)
	Get(ctx context.Context, id string) (domain.Watchlist, error)
	List(ctx context.Context) ([]domain.Watchlist, error)
	Update(ctx context.Context, w domain.Watchlist) error
	Delete(ctx context.Context, id string) error
}

type WatchlistService struct {
	repo WatchlistRepo
}

func NewWatchlistService(repo WatchlistRepo) *WatchlistService {
	return &WatchlistService{repo: repo}
}

type WatchlistCommand struct {
	Name  string
	Items []domain.WatchlistItem
}

func normalizeItems(in []domain.WatchlistItem) ([]domain.WatchlistItem, error) {
	out := make([]domain.WatchlistItem, 0, len(in))
	for _, it := range in {
		code := domain.NormalizeCode(it.Code)
		if code == "" {
			return nil, errors.New("watchlist item code is required")
		}
		out = append(out, domain.WatchlistItem{Code: code, Note: it.Note})
	}
	return out, nil
}

func (s *WatchlistService) Create(ctx context.Context, cmd WatchlistCommand) (string, error) {
	if err := domain.ValidatePortfolioName(cmd.Name); err != nil {
		return "", err
	}
	items, err := normalizeItems(cmd.Items)
	if err != nil {
		return "", err
	}
	return s.repo.Create(ctx, domain.Watchlist{Name: cmd.Name, Items: items})
}

func (s *WatchlistService) Get(ctx context.Context, id string) (domain.Watchlist, error) {
	return s.repo.Get(ctx, id)
}

func (s *WatchlistService) List(ctx context.Context) ([]domain.Watchlist, error) {
	return s.repo.List(ctx)
}

func (s *WatchlistService) Update(ctx context.Context, id string, cmd WatchlistCommand) error {
	if err := domain.ValidatePortfolioName(cmd.Name); err != nil {
		return err
	}
	items, err := normalizeItems(cmd.Items)
	if err != nil {
		return err
	}
	return s.repo.Update(ctx, domain.Watchlist{ID: id, Name: cmd.Name, Items: items})
}

func (s *WatchlistService) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}
```

(Reusing `domain.ValidatePortfolioName` for the watchlist name is intentional — it's a generic non-blank-name check. If you prefer a distinct error, that's fine, but don't add a new validator just for this.)

- [ ] **Step 4: Run tests**

```bash
cd backend && go test ./internal/application/ -v -count=1
```

Expected: PASS (new + existing settings/portfolio service tests).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/portfolio_management_service.go backend/internal/application/portfolio_management_service_test.go backend/internal/application/watchlist_service.go backend/internal/application/watchlist_service_test.go
git commit -m "Phase 1: add PortfolioManagementService + WatchlistService"
```

---

## Task 6: AnalysisOrchestrator

**Files:**
- Create: `backend/internal/application/analysis_orchestrator.go`
- Create: `backend/internal/application/analysis_orchestrator_test.go`

The orchestrator wraps the pure `PortfolioService.AnalyzePortfolio`. It loads the portfolio's holdings, pulls AI + source config from settings, records a `running` run, executes the analysis, caches each quote, then completes (or fails) the run. It also exposes history reads (`ListRuns`, `GetRun`, `DeleteRun`).

- [ ] **Step 1: Write failing test**

Create `backend/internal/application/analysis_orchestrator_test.go`:

```go
package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

// --- fakes ---

type fakeRunRepo struct {
	created   []string
	completed map[string]domain.AnalysisRun
	failed    map[string]string
	counter   int
	runs      map[string]domain.AnalysisRun
}

func newFakeRunRepo() *fakeRunRepo {
	return &fakeRunRepo{completed: map[string]domain.AnalysisRun{}, failed: map[string]string{}, runs: map[string]domain.AnalysisRun{}}
}
func (f *fakeRunRepo) Create(_ context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error) {
	f.counter++
	id := "r" + string(rune('0'+f.counter))
	f.created = append(f.created, id)
	f.runs[id] = domain.AnalysisRun{ID: id, PortfolioID: portfolioID, TriggeredBy: trigger, Status: domain.RunStatusRunning}
	return id, nil
}
func (f *fakeRunRepo) Complete(_ context.Context, id string, result domain.AnalysisRun) error {
	result.ID = id
	result.Status = domain.RunStatusCompleted
	f.completed[id] = result
	f.runs[id] = result
	return nil
}
func (f *fakeRunRepo) Fail(_ context.Context, id, msg string) error {
	f.failed[id] = msg
	r := f.runs[id]
	r.Status = domain.RunStatusFailed
	r.ErrorMessage = msg
	f.runs[id] = r
	return nil
}

type fakeMarketCache struct {
	puts int
}

func (f *fakeMarketCache) Put(_ context.Context, _ domain.AssetQuote, _ int64) error {
	f.puts++
	return nil
}

type fakeAnalyzer struct {
	result domain.PortfolioAnalysis
	err    error
	gotCmd AnalyzePortfolioCommand
}

func (f *fakeAnalyzer) AnalyzePortfolio(_ context.Context, cmd AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error) {
	f.gotCmd = cmd
	return f.result, f.err
}

type fakeConfigSource struct {
	ai  domain.AIConfig
	src domain.SourceConfig
}

func (f *fakeConfigSource) GetAIConfig(_ context.Context) (domain.AIConfig, error) {
	return f.ai, nil
}
func (f *fakeConfigSource) GetSourceConfig(_ context.Context) (domain.SourceConfig, error) {
	return f.src, nil
}

func orchestratorWithPortfolio(t *testing.T, holdings []domain.Holding) (*AnalysisOrchestrator, *fakeRunRepo, *fakeMarketCache, *fakeAnalyzer, string) {
	t.Helper()
	pRepo := newFakePortfolioRepo()
	pid, _ := pRepo.Create(context.Background(), domain.Portfolio{Name: "P", Holdings: holdings})
	runRepo := newFakeRunRepo()
	cache := &fakeMarketCache{}
	analyzer := &fakeAnalyzer{result: domain.PortfolioAnalysis{
		Report:  "# r",
		Summary: domain.PortfolioSummary{TotalAmount: 100, HoldingsCount: 1},
		Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 100, Allocation: 1, Quote: domain.AssetQuote{Code: "AAPL", Source: "yahoo"}},
		},
	}}
	cfg := &fakeConfigSource{ai: domain.AIConfig{BaseURL: "https://x", APIKey: "k", ModelName: "m"}}
	orch := NewAnalysisOrchestrator(AnalysisOrchestratorArgs{
		Portfolios:  pRepo,
		Runs:        runRepo,
		MarketCache: cache,
		Analyzer:    analyzer,
		Config:      cfg,
	})
	return orch, runRepo, cache, analyzer, pid
}

func TestOrchestrator_RunAndPersist_Success(t *testing.T) {
	orch, runRepo, cache, analyzer, pid := orchestratorWithPortfolio(t, []domain.Holding{{Code: "AAPL", Amount: 100}})
	ctx := context.Background()

	runID, err := orch.RunAndPersist(ctx, pid, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("RunAndPersist: %v", err)
	}
	if len(runRepo.created) != 1 || runRepo.created[0] != runID {
		t.Fatalf("expected one created run = %s, got %v", runID, runRepo.created)
	}
	if _, ok := runRepo.completed[runID]; !ok {
		t.Fatalf("expected run %s completed", runID)
	}
	// Quotes cached (1 holding with a non-empty quote)
	if cache.puts != 1 {
		t.Fatalf("expected 1 cache put, got %d", cache.puts)
	}
	// Analyzer received the portfolio holdings + config from settings
	if len(analyzer.gotCmd.Holdings) != 1 || analyzer.gotCmd.Holdings[0].Code != "AAPL" {
		t.Fatalf("analyzer got wrong holdings: %+v", analyzer.gotCmd.Holdings)
	}
	if analyzer.gotCmd.AIConfig.APIKey != "k" {
		t.Fatalf("analyzer did not get AI config from settings: %+v", analyzer.gotCmd.AIConfig)
	}
}

func TestOrchestrator_RunAndPersist_AnalyzerErrorMarksFailed(t *testing.T) {
	orch, runRepo, _, analyzer, pid := orchestratorWithPortfolio(t, []domain.Holding{{Code: "AAPL", Amount: 100}})
	analyzer.err = errors.New("openai down")
	ctx := context.Background()

	_, err := orch.RunAndPersist(ctx, pid, domain.TriggeredByManual)
	if err == nil {
		t.Fatal("expected error bubbled up")
	}
	if len(runRepo.failed) != 1 {
		t.Fatalf("expected one failed run, got %v", runRepo.failed)
	}
}

func TestOrchestrator_RunAndPersist_UnknownPortfolio(t *testing.T) {
	orch, _, _, _, _ := orchestratorWithPortfolio(t, []domain.Holding{{Code: "AAPL", Amount: 100}})
	if _, err := orch.RunAndPersist(context.Background(), "missing", domain.TriggeredByManual); err == nil {
		t.Fatal("expected error for unknown portfolio")
	}
}

func TestOrchestrator_RunAndPersist_EmptyPortfolio(t *testing.T) {
	orch, _, _, _, pid := orchestratorWithPortfolio(t, nil)
	if _, err := orch.RunAndPersist(context.Background(), pid, domain.TriggeredByManual); err == nil {
		t.Fatal("expected error for portfolio with no holdings")
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/application/ -run TestOrchestrator -v
```

Expected: FAIL (undefined `NewAnalysisOrchestrator`).

- [ ] **Step 3: Implement orchestrator**

Create `backend/internal/application/analysis_orchestrator.go`:

```go
package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"
)

// AnalysisRunRepo is the persistence port for analysis runs.
type AnalysisRunRepo interface {
	Create(ctx context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error)
	Complete(ctx context.Context, id string, result domain.AnalysisRun) error
	Fail(ctx context.Context, id string, message string) error
}

// MarketCache stores quote snapshots for later performance reconstruction.
type MarketCache interface {
	Put(ctx context.Context, quote domain.AssetQuote, observedAt int64) error
}

// PortfolioAnalyzer is the analysis engine. The concrete PortfolioService satisfies this.
type PortfolioAnalyzer interface {
	AnalyzePortfolio(ctx context.Context, command AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error)
}

// ConfigSource provides the stored AI + source configuration (SettingsService satisfies this).
type ConfigSource interface {
	GetAIConfig(ctx context.Context) (domain.AIConfig, error)
	GetSourceConfig(ctx context.Context) (domain.SourceConfig, error)
}

type AnalysisOrchestratorArgs struct {
	Portfolios  PortfolioRepo
	Runs        AnalysisRunRepo
	MarketCache MarketCache
	Analyzer    PortfolioAnalyzer
	Config      ConfigSource
}

type AnalysisOrchestrator struct {
	portfolios  PortfolioRepo
	runs        AnalysisRunRepo
	marketCache MarketCache
	analyzer    PortfolioAnalyzer
	config      ConfigSource
}

func NewAnalysisOrchestrator(args AnalysisOrchestratorArgs) *AnalysisOrchestrator {
	return &AnalysisOrchestrator{
		portfolios:  args.Portfolios,
		runs:        args.Runs,
		marketCache: args.MarketCache,
		analyzer:    args.Analyzer,
		config:      args.Config,
	}
}

// RunAndPersist loads a portfolio, runs an analysis using stored config, persists the
// run record, and caches the observed quotes. Returns the run id. On analysis failure
// the run is marked failed and the error is returned.
func (o *AnalysisOrchestrator) RunAndPersist(ctx context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error) {
	portfolio, err := o.portfolios.Get(ctx, portfolioID)
	if err != nil {
		return "", err
	}
	if len(portfolio.Holdings) == 0 {
		return "", fmt.Errorf("%w: portfolio has no holdings", domain.ErrInvalidPortfolio)
	}

	aiConfig, err := o.config.GetAIConfig(ctx)
	if err != nil {
		return "", fmt.Errorf("orchestrator: load ai config: %w", err)
	}
	sourceConfig, err := o.config.GetSourceConfig(ctx)
	if err != nil {
		return "", fmt.Errorf("orchestrator: load source config: %w", err)
	}

	runID, err := o.runs.Create(ctx, portfolioID, trigger)
	if err != nil {
		return "", fmt.Errorf("orchestrator: create run: %w", err)
	}

	analysis, err := o.analyzer.AnalyzePortfolio(ctx, AnalyzePortfolioCommand{
		Holdings:     portfolio.Holdings,
		AIConfig:     aiConfig,
		SourceConfig: sourceConfig,
	})
	if err != nil {
		if failErr := o.runs.Fail(ctx, runID, err.Error()); failErr != nil {
			return runID, errors.Join(err, failErr)
		}
		return runID, err
	}

	observedAt := time.Now().Unix()
	for _, h := range analysis.Holdings {
		if h.Quote.Code == "" {
			continue
		}
		if err := o.marketCache.Put(ctx, h.Quote, observedAt); err != nil {
			// Caching is best-effort; do not fail the run on a cache error.
			continue
		}
	}

	result := domain.AnalysisRun{
		SourceConfig:  sourceConfig,
		Holdings:      analysis.Holdings,
		Summary:       analysis.Summary,
		Report:        analysis.Report,
		Warnings:      analysis.Warnings,
		SourceResults: analysis.SourceResults,
		DataSources:   analysis.DataSources,
	}
	if err := o.runs.Complete(ctx, runID, result); err != nil {
		return runID, fmt.Errorf("orchestrator: complete run: %w", err)
	}
	return runID, nil
}
```

**Note:** `RunAndPersist` only needs `Create/Complete/Fail` from the run repo, so it uses the minimal `AnalysisRunRepo` port. History reads (`ListRuns`, `GetRun`, `DeleteRun`) are handled directly by the concrete `AnalysisRunRepository` in the HTTP layer (Task 7) — no need to widen this interface. The `PortfolioService` (concrete, from Phase 0) satisfies `PortfolioAnalyzer`, and `SettingsService` satisfies `ConfigSource`.

- [ ] **Step 4: Run tests**

```bash
cd backend && go test ./internal/application/ -v -count=1
```

Expected: PASS (orchestrator tests + all pre-existing application tests).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/analysis_orchestrator.go backend/internal/application/analysis_orchestrator_test.go
git commit -m "Phase 1: add AnalysisOrchestrator (persist + cache hooks around PortfolioService)"
```

---

## Task 7: HTTP handlers + router + main.go wiring

**Files:**
- Create: `backend/internal/interfaces/http/handlers_portfolio.go`
- Create: `backend/internal/interfaces/http/handlers_portfolio_test.go`
- Create: `backend/internal/interfaces/http/handlers_watchlist.go`
- Create: `backend/internal/interfaces/http/handlers_watchlist_test.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/main.go`

The handlers define their own consumer interfaces (`PortfolioManagementUseCase`, `WatchlistUseCase`, `AnalysisUseCase`, `AnalysisHistoryReader`) and map `repository.ErrNotFound` / `application.ErrPortfolioNotFound` / `application.ErrWatchlistNotFound` to 404.

- [ ] **Step 1: Implement portfolio handlers**

Create `backend/internal/interfaces/http/handlers_portfolio.go`:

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

type PortfolioManagementUseCase interface {
	Create(ctx context.Context, cmd application.CreatePortfolioCommand) (string, error)
	Get(ctx context.Context, id string) (domain.Portfolio, error)
	List(ctx context.Context) ([]domain.Portfolio, error)
	Update(ctx context.Context, id string, cmd application.UpdatePortfolioCommand) error
	Delete(ctx context.Context, id string) error
}

// AnalysisUseCase triggers a persisted analysis run.
type AnalysisUseCase interface {
	RunAndPersist(ctx context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error)
}

// AnalysisHistoryReader reads persisted runs.
type AnalysisHistoryReader interface {
	ListByPortfolio(ctx context.Context, portfolioID string, limit int) ([]repository.RunSummary, error)
	Get(ctx context.Context, id string) (domain.AnalysisRun, error)
	Delete(ctx context.Context, id string) error
}

type PortfolioHandler struct {
	portfolios PortfolioManagementUseCase
	analysis   AnalysisUseCase
	history    AnalysisHistoryReader
}

func NewPortfolioHandler(p PortfolioManagementUseCase, a AnalysisUseCase, h AnalysisHistoryReader) PortfolioHandler {
	return PortfolioHandler{portfolios: p, analysis: a, history: h}
}

type holdingPayload struct {
	Code   string  `json:"code"`
	Amount float64 `json:"amount"`
}

type portfolioPayload struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Holdings    []holdingPayload `json:"holdings"`
}

func toDomainHoldings(in []holdingPayload) []domain.Holding {
	out := make([]domain.Holding, 0, len(in))
	for _, h := range in {
		out = append(out, domain.Holding{Code: h.Code, Amount: h.Amount})
	}
	return out
}

type portfolioListItem struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	HoldingsCount int    `json:"holdings_count"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
}

func (h PortfolioHandler) List(c *gin.Context) {
	items, err := h.portfolios.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	out := make([]portfolioListItem, 0, len(items))
	for _, p := range items {
		out = append(out, portfolioListItem{
			ID: p.ID, Name: p.Name, Description: p.Description,
			HoldingsCount: len(p.Holdings),
			CreatedAt:     p.CreatedAt.Unix(), UpdatedAt: p.UpdatedAt.Unix(),
		})
	}
	c.JSON(http.StatusOK, out)
}

func (h PortfolioHandler) Create(c *gin.Context) {
	var req portfolioPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	id, err := h.portfolios.Create(c.Request.Context(), application.CreatePortfolioCommand{
		Name: req.Name, Description: req.Description, Holdings: toDomainHoldings(req.Holdings),
	})
	if err != nil {
		writeMappedError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h PortfolioHandler) Get(c *gin.Context) {
	p, err := h.portfolios.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h PortfolioHandler) Update(c *gin.Context) {
	var req portfolioPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	err := h.portfolios.Update(c.Request.Context(), c.Param("id"), application.UpdatePortfolioCommand{
		Name: req.Name, Description: req.Description, Holdings: toDomainHoldings(req.Holdings),
	})
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h PortfolioHandler) Delete(c *gin.Context) {
	if err := h.portfolios.Delete(c.Request.Context(), c.Param("id")); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h PortfolioHandler) Analyze(c *gin.Context) {
	runID, err := h.analysis.RunAndPersist(c.Request.Context(), c.Param("id"), domain.TriggeredByManual)
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"run_id": runID})
}

func (h PortfolioHandler) ListRuns(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.history.ListByPortfolio(c.Request.Context(), c.Param("id"), limit)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, runs)
}

func (h PortfolioHandler) GetRun(c *gin.Context) {
	run, err := h.history.Get(c.Request.Context(), c.Param("runId"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (h PortfolioHandler) DeleteRun(c *gin.Context) {
	if err := h.history.Delete(c.Request.Context(), c.Param("runId")); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// writePortfolioError maps not-found sentinels to 404, validation to 400, else 500.
func writePortfolioError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound),
		errors.Is(err, application.ErrPortfolioNotFound),
		errors.Is(err, application.ErrWatchlistNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidHolding),
		errors.Is(err, domain.ErrInvalidPortfolio):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}

func parseLimit(raw string, def int) int {
	if raw == "" {
		return def
	}
	n := 0
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			return def
		}
		n = n*10 + int(ch-'0')
	}
	if n <= 0 {
		return def
	}
	return n
}
```

- [ ] **Step 2: Implement watchlist handlers**

Create `backend/internal/interfaces/http/handlers_watchlist.go`:

```go
package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type WatchlistUseCase interface {
	Create(ctx context.Context, cmd application.WatchlistCommand) (string, error)
	Get(ctx context.Context, id string) (domain.Watchlist, error)
	List(ctx context.Context) ([]domain.Watchlist, error)
	Update(ctx context.Context, id string, cmd application.WatchlistCommand) error
	Delete(ctx context.Context, id string) error
}

type WatchlistHandler struct {
	watchlists WatchlistUseCase
}

func NewWatchlistHandler(w WatchlistUseCase) WatchlistHandler {
	return WatchlistHandler{watchlists: w}
}

type watchlistItemPayload struct {
	Code string `json:"code"`
	Note string `json:"note"`
}

type watchlistPayload struct {
	Name  string                 `json:"name"`
	Items []watchlistItemPayload `json:"items"`
}

func toDomainItems(in []watchlistItemPayload) []domain.WatchlistItem {
	out := make([]domain.WatchlistItem, 0, len(in))
	for _, it := range in {
		out = append(out, domain.WatchlistItem{Code: it.Code, Note: it.Note})
	}
	return out
}

func (h WatchlistHandler) List(c *gin.Context) {
	items, err := h.watchlists.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h WatchlistHandler) Create(c *gin.Context) {
	var req watchlistPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	id, err := h.watchlists.Create(c.Request.Context(), application.WatchlistCommand{
		Name: req.Name, Items: toDomainItems(req.Items),
	})
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h WatchlistHandler) Get(c *gin.Context) {
	w, err := h.watchlists.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, w)
}

func (h WatchlistHandler) Update(c *gin.Context) {
	var req watchlistPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	err := h.watchlists.Update(c.Request.Context(), c.Param("id"), application.WatchlistCommand{
		Name: req.Name, Items: toDomainItems(req.Items),
	})
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h WatchlistHandler) Delete(c *gin.Context) {
	if err := h.watchlists.Delete(c.Request.Context(), c.Param("id")); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
```

- [ ] **Step 3: Wire routes in router.go**

Edit `backend/internal/interfaces/http/router.go`. Extend `RouterArgs`:

```go
type RouterArgs struct {
	PortfolioUseCase PortfolioUseCase
	SettingsUseCase  SettingsUseCase
	PortfolioHandler PortfolioHandler
	WatchlistHandler WatchlistHandler
	AllowedOrigins   []string
}
```

Inside `NewRouter`, after the `settings := SettingsHandler{...}` line, reference the passed handlers (they're values on `args`). Inside the `api := router.Group("/api")` block add:

```go
		api.GET("/portfolios", args.PortfolioHandler.List)
		api.POST("/portfolios", requireJSONContentType(), args.PortfolioHandler.Create)
		api.GET("/portfolios/:id", args.PortfolioHandler.Get)
		api.PUT("/portfolios/:id", requireJSONContentType(), args.PortfolioHandler.Update)
		api.DELETE("/portfolios/:id", args.PortfolioHandler.Delete)
		api.POST("/portfolios/:id/analyze", args.PortfolioHandler.Analyze)
		api.GET("/portfolios/:id/runs", args.PortfolioHandler.ListRuns)
		api.GET("/analysis-runs/:runId", args.PortfolioHandler.GetRun)
		api.DELETE("/analysis-runs/:runId", args.PortfolioHandler.DeleteRun)

		api.GET("/watchlists", args.WatchlistHandler.List)
		api.POST("/watchlists", requireJSONContentType(), args.WatchlistHandler.Create)
		api.GET("/watchlists/:id", args.WatchlistHandler.Get)
		api.PUT("/watchlists/:id", requireJSONContentType(), args.WatchlistHandler.Update)
		api.DELETE("/watchlists/:id", args.WatchlistHandler.Delete)
```

**Gin wildcard caveat:** Gin cannot have two different param names at the same path position. `/portfolios/:id/...` uses `:id`; `/analysis-runs/:runId` is a separate top-level path so there is no conflict. Verify `go test ./internal/interfaces/http/` does not panic with "wildcard conflict". If it does, rename so the same position uses the same name.

- [ ] **Step 4: Write handler tests**

Create `backend/internal/interfaces/http/handlers_portfolio_test.go`:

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
	"market-backend/internal/infrastructure/repository"
)

type fakePortfolioMgmt struct {
	created   domain.Portfolio
	getResult domain.Portfolio
	getErr    error
	deleted   string
}

func (f *fakePortfolioMgmt) Create(_ context.Context, cmd application.CreatePortfolioCommand) (string, error) {
	f.created = domain.Portfolio{Name: cmd.Name, Description: cmd.Description, Holdings: cmd.Holdings}
	return "new-id", nil
}
func (f *fakePortfolioMgmt) Get(_ context.Context, id string) (domain.Portfolio, error) {
	if f.getErr != nil {
		return domain.Portfolio{}, f.getErr
	}
	return f.getResult, nil
}
func (f *fakePortfolioMgmt) List(_ context.Context) ([]domain.Portfolio, error) {
	return []domain.Portfolio{{ID: "p1", Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}}}, nil
}
func (f *fakePortfolioMgmt) Update(_ context.Context, _ string, _ application.UpdatePortfolioCommand) error {
	return nil
}
func (f *fakePortfolioMgmt) Delete(_ context.Context, id string) error { f.deleted = id; return nil }

type fakeAnalysisUC struct {
	runID string
	err   error
}

func (f *fakeAnalysisUC) RunAndPersist(_ context.Context, _ string, _ domain.TriggeredBy) (string, error) {
	return f.runID, f.err
}

type fakeHistory struct {
	summaries []repository.RunSummary
	run       domain.AnalysisRun
	getErr    error
}

func (f *fakeHistory) ListByPortfolio(_ context.Context, _ string, _ int) ([]repository.RunSummary, error) {
	return f.summaries, nil
}
func (f *fakeHistory) Get(_ context.Context, _ string) (domain.AnalysisRun, error) {
	return f.run, f.getErr
}
func (f *fakeHistory) Delete(_ context.Context, _ string) error { return nil }

func newPortfolioRouter(t *testing.T, mgmt *fakePortfolioMgmt, an *fakeAnalysisUC, hist *fakeHistory) http.Handler {
	t.Helper()
	return NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		PortfolioHandler: NewPortfolioHandler(mgmt, an, hist),
		WatchlistHandler: NewWatchlistHandler(&fakeWatchlistUC{}),
		AllowedOrigins:   []string{"*"},
	})
}

func TestCreatePortfolio(t *testing.T) {
	mgmt := &fakePortfolioMgmt{}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})

	body, _ := json.Marshal(map[string]any{
		"name": "Growth", "description": "x",
		"holdings": []map[string]any{{"code": "AAPL", "amount": 1000}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if mgmt.created.Name != "Growth" || len(mgmt.created.Holdings) != 1 {
		t.Fatalf("create not forwarded: %+v", mgmt.created)
	}
}

func TestGetPortfolioNotFound(t *testing.T) {
	mgmt := &fakePortfolioMgmt{getErr: repository.ErrNotFound}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})

	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/missing", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestAnalyzePortfolioReturnsRunID(t *testing.T) {
	r := newPortfolioRouter(t, &fakePortfolioMgmt{}, &fakeAnalysisUC{runID: "run-123"}, &fakeHistory{})

	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/analyze", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]string
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["run_id"] != "run-123" {
		t.Fatalf("expected run_id run-123, got %v", resp)
	}
}

func TestListRuns(t *testing.T) {
	hist := &fakeHistory{summaries: []repository.RunSummary{{ID: "r1", Status: domain.RunStatusCompleted}}}
	r := newPortfolioRouter(t, &fakePortfolioMgmt{}, &fakeAnalysisUC{}, hist)

	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/runs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var runs []repository.RunSummary
	json.Unmarshal(rec.Body.Bytes(), &runs)
	if len(runs) != 1 || runs[0].ID != "r1" {
		t.Fatalf("unexpected runs: %+v", runs)
	}
}
```

Create `backend/internal/interfaces/http/handlers_watchlist_test.go`:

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

type fakeWatchlistUC struct {
	created domain.Watchlist
}

func (f *fakeWatchlistUC) Create(_ context.Context, cmd application.WatchlistCommand) (string, error) {
	f.created = domain.Watchlist{Name: cmd.Name, Items: cmd.Items}
	return "w-id", nil
}
func (f *fakeWatchlistUC) Get(_ context.Context, _ string) (domain.Watchlist, error) {
	return domain.Watchlist{ID: "w1", Name: "W"}, nil
}
func (f *fakeWatchlistUC) List(_ context.Context) ([]domain.Watchlist, error) {
	return []domain.Watchlist{{ID: "w1", Name: "W"}}, nil
}
func (f *fakeWatchlistUC) Update(_ context.Context, _ string, _ application.WatchlistCommand) error {
	return nil
}
func (f *fakeWatchlistUC) Delete(_ context.Context, _ string) error { return nil }

func TestCreateWatchlist(t *testing.T) {
	wuc := &fakeWatchlistUC{}
	r := NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		PortfolioHandler: NewPortfolioHandler(&fakePortfolioMgmt{}, &fakeAnalysisUC{}, &fakeHistory{}),
		WatchlistHandler: NewWatchlistHandler(wuc),
		AllowedOrigins:   []string{"*"},
	})

	body, _ := json.Marshal(map[string]any{"name": "Semis", "items": []map[string]any{{"code": "NVDA", "note": "ai"}}})
	req := httptest.NewRequest(http.MethodPost, "/api/watchlists", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if wuc.created.Name != "Semis" || len(wuc.created.Items) != 1 {
		t.Fatalf("create not forwarded: %+v", wuc.created)
	}
}
```

**Note:** existing `router_test.go` constructs `RouterArgs` without the new handler fields. Go zero-values them to empty `PortfolioHandler{}` / `WatchlistHandler{}` structs (with nil interface fields). Those existing tests only hit `/api/portfolio/analyze`, `/api/settings`, `/api/health`, `/api/assets/quote` — they never call the new routes, so the nil interfaces are never invoked. Verify existing tests still pass. If Gin route registration itself panics on a nil handler method value, it won't — method values on a zero struct are non-nil funcs; they'd only nil-panic when called.

- [ ] **Step 5: Run backend tests**

```bash
cd backend && go test ./internal/interfaces/http/ -v -count=1
cd backend && go test ./... -count=1
```

Expected: all PASS including pre-existing `router_test.go`.

- [ ] **Step 6: Wire main.go**

Edit `backend/main.go`. After the existing `settingsService := application.NewSettingsService(settingsRepo)` line and after `portfolioService := ...`, add the new repos, services, and handlers. Insert before the `router := httpapi.NewRouter(...)` call:

```go
	portfolioRepo := repository.NewPortfolioRepository(conn)
	watchlistRepo := repository.NewWatchlistRepository(conn)
	runRepo := repository.NewAnalysisRunRepository(conn)
	marketCacheRepo := repository.NewMarketCacheRepository(conn)

	portfolioMgmt := application.NewPortfolioManagementService(portfolioRepo)
	watchlistService := application.NewWatchlistService(watchlistRepo)
	orchestrator := application.NewAnalysisOrchestrator(application.AnalysisOrchestratorArgs{
		Portfolios:  portfolioRepo,
		Runs:        runRepo,
		MarketCache: marketCacheRepo,
		Analyzer:    portfolioService,
		Config:      settingsService,
	})
```

Then change the `NewRouter` call to pass the new handlers:

```go
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: portfolioService,
		SettingsUseCase:  settingsService,
		PortfolioHandler: httpapi.NewPortfolioHandler(portfolioMgmt, orchestrator, runRepo),
		WatchlistHandler: httpapi.NewWatchlistHandler(watchlistService),
		AllowedOrigins:   allowedOrigins,
	})
```

**Type check:** `runRepo` (concrete `*repository.AnalysisRunRepository`) must satisfy `httpapi.AnalysisHistoryReader` (has `ListByPortfolio`, `Get`, `Delete`) — it does. `orchestrator` satisfies `httpapi.AnalysisUseCase` (has `RunAndPersist`) — it does. `portfolioService` satisfies `application.PortfolioAnalyzer` — it does.

- [ ] **Step 7: Build + smoke test the full stack**

```bash
cd backend && go build ./... && rm -rf data && DB_PATH=./data/app.db go run . &
sleep 3
# create portfolio
curl -sS -X POST http://localhost:8000/api/portfolios -H 'Content-Type: application/json' \
  -d '{"name":"Test","description":"d","holdings":[{"code":"AAPL","amount":1000}]}'
echo
# list
curl -sS http://localhost:8000/api/portfolios
echo
# create watchlist
curl -sS -X POST http://localhost:8000/api/watchlists -H 'Content-Type: application/json' \
  -d '{"name":"Semis","items":[{"code":"NVDA","note":"ai"}]}'
echo
kill %1 || true
wait || true
```

Expected:
- POST portfolios → `{"id":"..."}` (201)
- GET portfolios → array with 1 item, `holdings_count:1`
- POST watchlists → `{"id":"..."}` (201)
- No panics in logs.

(We do NOT smoke `POST /portfolios/:id/analyze` here because it requires a real AI key; that path is covered by the orchestrator unit tests. Manual end-to-end analysis is verified in Task 11.)

- [ ] **Step 8: Commit**

```bash
git add backend/internal/interfaces/http/handlers_portfolio.go backend/internal/interfaces/http/handlers_portfolio_test.go backend/internal/interfaces/http/handlers_watchlist.go backend/internal/interfaces/http/handlers_watchlist_test.go backend/internal/interfaces/http/router.go backend/main.go
git commit -m "Phase 1: wire portfolio/watchlist/analysis HTTP endpoints"
```

---

## Task 8: Frontend API clients

**Files:**
- Create: `frontend/src/lib/portfolio-api.ts`
- Create: `frontend/src/lib/portfolio-api.test.ts`
- Create: `frontend/src/lib/watchlist-api.ts`

- [ ] **Step 1: Implement portfolio-api.ts**

Create `frontend/src/lib/portfolio-api.ts`:

```ts
import axios from 'axios'
import type { PortfolioAnalysis } from '@/types'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 120_000,
})

export type HoldingInput = { code: string; amount: number }

export type PortfolioListItem = {
  id: string
  name: string
  description: string
  holdings_count: number
  created_at: number
  updated_at: number
}

export type Portfolio = {
  id: string
  name: string
  description: string
  holdings: HoldingInput[]
  created_at: string
  updated_at: string
}

export type PortfolioInput = {
  name: string
  description: string
  holdings: HoldingInput[]
}

export type RunSummary = {
  id: string
  portfolio_id: string
  triggered_by: string
  status: 'running' | 'completed' | 'failed'
  started_at: string
  completed_at?: string
  holdings_count: number
  warnings_count: number
  error_message: string
}

export type AnalysisRun = {
  id: string
  portfolio_id: string
  triggered_by: string
  status: 'running' | 'completed' | 'failed'
  started_at: string
  completed_at?: string
  holdings: PortfolioAnalysis['holdings']
  summary: PortfolioAnalysis['summary']
  report: string
  warnings: string[]
  source_results: PortfolioAnalysis['source_results']
  data_sources: string[]
  error_message: string
}

export async function listPortfolios(): Promise<PortfolioListItem[]> {
  return (await client.get<PortfolioListItem[]>('/portfolios')).data
}
export async function getPortfolio(id: string): Promise<Portfolio> {
  return (await client.get<Portfolio>(`/portfolios/${id}`)).data
}
export async function createPortfolio(input: PortfolioInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>('/portfolios', input)).data
}
export async function updatePortfolio(id: string, input: PortfolioInput): Promise<void> {
  await client.put(`/portfolios/${id}`, input)
}
export async function deletePortfolio(id: string): Promise<void> {
  await client.delete(`/portfolios/${id}`)
}
export async function analyzePortfolioById(id: string): Promise<{ run_id: string }> {
  return (await client.post<{ run_id: string }>(`/portfolios/${id}/analyze`)).data
}
export async function listRuns(id: string, limit = 50): Promise<RunSummary[]> {
  return (await client.get<RunSummary[]>(`/portfolios/${id}/runs`, { params: { limit } })).data
}
export async function getRun(runId: string): Promise<AnalysisRun> {
  return (await client.get<AnalysisRun>(`/analysis-runs/${runId}`)).data
}
export async function deleteRun(runId: string): Promise<void> {
  await client.delete(`/analysis-runs/${runId}`)
}
```

- [ ] **Step 2: Implement watchlist-api.ts**

Create `frontend/src/lib/watchlist-api.ts`:

```ts
import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export type WatchlistItem = { code: string; note: string }
export type Watchlist = {
  id: string
  name: string
  items: WatchlistItem[]
  created_at: string
  updated_at: string
}
export type WatchlistInput = { name: string; items: WatchlistItem[] }

export async function listWatchlists(): Promise<Watchlist[]> {
  return (await client.get<Watchlist[]>('/watchlists')).data
}
export async function createWatchlist(input: WatchlistInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>('/watchlists', input)).data
}
export async function updateWatchlist(id: string, input: WatchlistInput): Promise<void> {
  await client.put(`/watchlists/${id}`, input)
}
export async function deleteWatchlist(id: string): Promise<void> {
  await client.delete(`/watchlists/${id}`)
}
```

- [ ] **Step 3: Write portfolio-api test**

Create `frontend/src/lib/portfolio-api.test.ts`:

```ts
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('portfolio-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('listPortfolios GETs /portfolios', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: [{ id: 'p1', name: 'P', holdings_count: 2 }] })
    const { listPortfolios } = await import('./portfolio-api')
    const result = await listPortfolios()
    expect(result[0].id).toBe('p1')
    expect(mockedAxios.get).toHaveBeenCalledWith('/portfolios')
  })

  it('createPortfolio POSTs the input', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'new' } })
    const { createPortfolio } = await import('./portfolio-api')
    const res = await createPortfolio({ name: 'X', description: '', holdings: [{ code: 'AAPL', amount: 1 }] })
    expect(res.id).toBe('new')
    expect(mockedAxios.post).toHaveBeenCalledWith('/portfolios', {
      name: 'X', description: '', holdings: [{ code: 'AAPL', amount: 1 }],
    })
  })

  it('analyzePortfolioById POSTs the analyze endpoint', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { run_id: 'r1' } })
    const { analyzePortfolioById } = await import('./portfolio-api')
    const res = await analyzePortfolioById('p1')
    expect(res.run_id).toBe('r1')
    expect(mockedAxios.post).toHaveBeenCalledWith('/portfolios/p1/analyze')
  })
})
```

- [ ] **Step 4: Run tests**

```bash
cd frontend && npm run test -- --run
```

Expected: all PASS (new + existing).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/portfolio-api.ts frontend/src/lib/portfolio-api.test.ts frontend/src/lib/watchlist-api.ts
git commit -m "Phase 1: frontend portfolio + watchlist API clients"
```

---

## Task 9: Portfolios list, form, detail pages + routing + nav

**Files:**
- Create: `frontend/src/pages/PortfoliosPage.tsx`
- Create: `frontend/src/pages/PortfolioFormPage.tsx`
- Create: `frontend/src/pages/PortfolioDetailPage.tsx`
- Create: `frontend/src/pages/PortfoliosPage.test.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`
- Modify: `frontend/src/router.tsx`

- [ ] **Step 1: Add nav items**

Edit `frontend/src/layouts/AppLayout.tsx`. Update imports and `navItems`:

```tsx
import { NavLink, Outlet } from 'react-router-dom'
import { Briefcase, Eye, Settings as SettingsIcon, TrendingUp } from 'lucide-react'
import { cn } from '@/lib/utils'

const navItems = [
  { to: '/', label: '快速分析', icon: TrendingUp },
  { to: '/portfolios', label: '组合', icon: Briefcase },
  { to: '/watchlists', label: '观察名单', icon: Eye },
  { to: '/settings', label: '设置', icon: SettingsIcon },
]
```

Leave the rest of the file unchanged.

- [ ] **Step 2: PortfoliosPage (list)**

Create `frontend/src/pages/PortfoliosPage.tsx`:

```tsx
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Briefcase, Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { listPortfolios } from '@/lib/portfolio-api'

export function PortfoliosPage() {
  const { data, isLoading, isError } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">组合</h1>
        <Button asChild>
          <Link to="/portfolios/new">
            <Plus className="h-4 w-4" /> 新建组合
          </Link>
        </Button>
      </div>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {isError && <p className="text-sm text-red-600">加载失败</p>}

      {data && data.length === 0 && (
        <Card>
          <CardContent className="flex flex-col items-center gap-3 py-12 text-center text-slate-500">
            <Briefcase className="h-8 w-8" />
            <p>还没有组合。点击「新建组合」开始。</p>
          </CardContent>
        </Card>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
        {data?.map((p) => (
          <Link key={p.id} to={`/portfolios/${p.id}`}>
            <Card className="transition-colors hover:border-slate-400">
              <CardHeader>
                <CardTitle>{p.name}</CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-sm text-slate-500">{p.description || '无描述'}</p>
                <p className="mt-2 text-xs text-slate-400">{p.holdings_count} 个持仓</p>
              </CardContent>
            </Card>
          </Link>
        ))}
      </div>
    </div>
  )
}
```

- [ ] **Step 3: PortfolioFormPage (create + edit)**

Create `frontend/src/pages/PortfolioFormPage.tsx`:

```tsx
import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  createPortfolio,
  getPortfolio,
  updatePortfolio,
  type HoldingInput,
} from '@/lib/portfolio-api'

type HoldingDraft = { code: string; amount: string }

export function PortfolioFormPage() {
  const { id } = useParams()
  const isEdit = !!id
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [holdings, setHoldings] = useState<HoldingDraft[]>([{ code: '', amount: '' }])
  const [error, setError] = useState('')

  const { data: existing } = useQuery({
    queryKey: ['portfolio', id],
    queryFn: () => getPortfolio(id!),
    enabled: isEdit,
  })

  useEffect(() => {
    if (existing) {
      setName(existing.name)
      setDescription(existing.description)
      setHoldings(
        existing.holdings.length
          ? existing.holdings.map((h) => ({ code: h.code, amount: String(h.amount) }))
          : [{ code: '', amount: '' }],
      )
    }
  }, [existing])

  const mutation = useMutation({
    mutationFn: async () => {
      const parsed: HoldingInput[] = []
      for (const h of holdings) {
        const code = h.code.trim()
        const amount = Number(h.amount)
        if (!code) continue
        if (!Number.isFinite(amount) || amount <= 0) {
          throw new Error(`持仓 ${code} 的金额必须为正数`)
        }
        parsed.push({ code, amount })
      }
      if (!name.trim()) throw new Error('请填写组合名称')
      if (parsed.length === 0) throw new Error('至少添加一个持仓')
      const input = { name: name.trim(), description: description.trim(), holdings: parsed }
      if (isEdit) {
        await updatePortfolio(id!, input)
        return id!
      }
      const res = await createPortfolio(input)
      return res.id
    },
    onSuccess: (savedId) => {
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      queryClient.invalidateQueries({ queryKey: ['portfolio', savedId] })
      navigate(`/portfolios/${savedId}`)
    },
    onError: (err) => setError(err instanceof Error ? err.message : '保存失败'),
  })

  const updateHolding = (idx: number, patch: Partial<HoldingDraft>) =>
    setHoldings((hs) => hs.map((h, i) => (i === idx ? { ...h, ...patch } : h)))

  return (
    <Card className="max-w-2xl">
      <CardHeader>
        <CardTitle>{isEdit ? '编辑组合' : '新建组合'}</CardTitle>
      </CardHeader>
      <CardContent>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault()
            setError('')
            mutation.mutate()
          }}
        >
          <div className="space-y-2">
            <Label htmlFor="name">名称</Label>
            <Input id="name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="desc">描述</Label>
            <Input id="desc" value={description} onChange={(e) => setDescription(e.target.value)} />
          </div>

          <div className="space-y-2">
            <Label>持仓</Label>
            {holdings.map((h, idx) => (
              <div key={idx} className="flex gap-2">
                <Input
                  placeholder="代码 (如 AAPL / 000001)"
                  value={h.code}
                  onChange={(e) => updateHolding(idx, { code: e.target.value })}
                />
                <Input
                  placeholder="金额"
                  value={h.amount}
                  onChange={(e) => updateHolding(idx, { amount: e.target.value })}
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  onClick={() => setHoldings((hs) => hs.filter((_, i) => i !== idx))}
                >
                  <Trash2 className="h-4 w-4" />
                </Button>
              </div>
            ))}
            <Button type="button" variant="outline" size="sm" onClick={() => setHoldings((hs) => [...hs, { code: '', amount: '' }])}>
              <Plus className="h-4 w-4" /> 添加持仓
            </Button>
          </div>

          {error && <p className="text-sm text-red-600">{error}</p>}

          <div className="flex gap-3">
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : '保存'}
            </Button>
            <Button type="button" variant="outline" onClick={() => navigate(-1)}>
              取消
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}
```

- [ ] **Step 4: PortfolioDetailPage**

Create `frontend/src/pages/PortfolioDetailPage.tsx`:

```tsx
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { deletePortfolio, getPortfolio } from '@/lib/portfolio-api'

export function PortfolioDetailPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { data, isLoading, isError } = useQuery({
    queryKey: ['portfolio', id],
    queryFn: () => getPortfolio(id!),
    enabled: !!id,
  })

  const del = useMutation({
    mutationFn: () => deletePortfolio(id!),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      navigate('/portfolios')
    },
  })

  if (isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  if (isError || !data) return <p className="text-sm text-red-600">加载失败</p>

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-slate-950">{data.name}</h1>
          <p className="mt-1 text-sm text-slate-500">{data.description || '无描述'}</p>
        </div>
        <div className="flex gap-2">
          <Button asChild>
            <Link to={`/portfolios/${id}/analyze`}>立即分析</Link>
          </Button>
          <Button asChild variant="outline">
            <Link to={`/portfolios/${id}/history`}>历史</Link>
          </Button>
          <Button asChild variant="outline">
            <Link to={`/portfolios/${id}/edit`}>编辑</Link>
          </Button>
          <Button
            variant="destructive"
            onClick={() => {
              if (confirm('确认删除该组合及其所有历史？')) del.mutate()
            }}
          >
            删除
          </Button>
        </div>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>持仓 ({data.holdings.length})</CardTitle>
        </CardHeader>
        <CardContent>
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-slate-500">
                <th className="py-1">代码</th>
                <th className="py-1">金额</th>
              </tr>
            </thead>
            <tbody>
              {data.holdings.map((h) => (
                <tr key={h.code} className="border-t border-slate-100">
                  <td className="py-1.5 font-medium">{h.code}</td>
                  <td className="py-1.5">{h.amount}</td>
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

- [ ] **Step 5: Register routes**

Edit `frontend/src/router.tsx`:

```tsx
import { createBrowserRouter } from 'react-router-dom'
import { AppLayout } from '@/layouts/AppLayout'
import { QuickAnalyzePage } from '@/pages/QuickAnalyzePage'
import { SettingsPage } from '@/pages/SettingsPage'
import { PortfoliosPage } from '@/pages/PortfoliosPage'
import { PortfolioFormPage } from '@/pages/PortfolioFormPage'
import { PortfolioDetailPage } from '@/pages/PortfolioDetailPage'
import { PortfolioAnalyzePage } from '@/pages/PortfolioAnalyzePage'
import { PortfolioHistoryPage } from '@/pages/PortfolioHistoryPage'
import { AnalysisRunDetailPage } from '@/pages/AnalysisRunDetailPage'
import { WatchlistsPage } from '@/pages/WatchlistsPage'

export const router = createBrowserRouter([
  {
    path: '/',
    element: <AppLayout />,
    children: [
      { index: true, element: <QuickAnalyzePage /> },
      { path: 'portfolios', element: <PortfoliosPage /> },
      { path: 'portfolios/new', element: <PortfolioFormPage /> },
      { path: 'portfolios/:id', element: <PortfolioDetailPage /> },
      { path: 'portfolios/:id/edit', element: <PortfolioFormPage /> },
      { path: 'portfolios/:id/analyze', element: <PortfolioAnalyzePage /> },
      { path: 'portfolios/:id/history', element: <PortfolioHistoryPage /> },
      { path: 'portfolios/:id/runs/:runId', element: <AnalysisRunDetailPage /> },
      { path: 'watchlists', element: <WatchlistsPage /> },
      { path: 'settings', element: <SettingsPage /> },
    ],
  },
])
```

**This imports pages created in Task 10 (`PortfolioAnalyzePage`, `PortfolioHistoryPage`, `AnalysisRunDetailPage`, `WatchlistsPage`).** To keep this task building independently, create minimal placeholder stubs for those four now, which Task 10 will replace:

Create `frontend/src/pages/PortfolioAnalyzePage.tsx`:
```tsx
export function PortfolioAnalyzePage() {
  return <div>分析 (Task 10)</div>
}
```
Create `frontend/src/pages/PortfolioHistoryPage.tsx`:
```tsx
export function PortfolioHistoryPage() {
  return <div>历史 (Task 10)</div>
}
```
Create `frontend/src/pages/AnalysisRunDetailPage.tsx`:
```tsx
export function AnalysisRunDetailPage() {
  return <div>运行详情 (Task 10)</div>
}
```
Create `frontend/src/pages/WatchlistsPage.tsx`:
```tsx
export function WatchlistsPage() {
  return <div>观察名单 (Task 11)</div>
}
```

- [ ] **Step 6: Smoke test (PortfoliosPage)**

Create `frontend/src/pages/PortfoliosPage.test.tsx`:

```tsx
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { PortfoliosPage } from './PortfoliosPage'

vi.mock('@/lib/portfolio-api', () => ({
  listPortfolios: vi.fn(),
}))
import { listPortfolios } from '@/lib/portfolio-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <PortfoliosPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('PortfoliosPage', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'Growth', description: 'tech', holdings_count: 3, created_at: 0, updated_at: 0 },
    ])
  })
  afterEach(() => cleanup())

  it('renders portfolio cards', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
    expect(screen.getByText('3 个持仓')).toBeInTheDocument()
  })

  it('shows new-portfolio link', async () => {
    renderPage()
    await waitFor(() => screen.getByText('新建组合'))
    expect(screen.getByRole('link', { name: /新建组合/ })).toHaveAttribute('href', '/portfolios/new')
  })
})
```

- [ ] **Step 7: Build + test**

```bash
cd frontend && npm run test -- --run && npm run build
```

Expected: all PASS, build succeeds.

- [ ] **Step 8: Commit**

```bash
git add frontend/src/layouts/AppLayout.tsx frontend/src/router.tsx frontend/src/pages/PortfoliosPage.tsx frontend/src/pages/PortfolioFormPage.tsx frontend/src/pages/PortfolioDetailPage.tsx frontend/src/pages/PortfoliosPage.test.tsx frontend/src/pages/PortfolioAnalyzePage.tsx frontend/src/pages/PortfolioHistoryPage.tsx frontend/src/pages/AnalysisRunDetailPage.tsx frontend/src/pages/WatchlistsPage.tsx
git commit -m "Phase 1: portfolios list/form/detail pages + nav + routes (history/analyze/watchlist stubs)"
```

---

## Task 10: Analyze page, history list, run detail

**Files:**
- Modify: `frontend/src/pages/PortfolioAnalyzePage.tsx`
- Modify: `frontend/src/pages/PortfolioHistoryPage.tsx`
- Modify: `frontend/src/pages/AnalysisRunDetailPage.tsx`

These replace the Task 9 stubs. The analyze page triggers `POST /portfolios/:id/analyze`, polls the run until it completes, then shows the run detail. We reuse the existing `ReportPanel` (markdown) component.

- [ ] **Step 1: PortfolioAnalyzePage**

Replace `frontend/src/pages/PortfolioAnalyzePage.tsx`:

```tsx
import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { ReportPanel } from '@/components/ReportPanel'
import { analyzePortfolioById, getPortfolio, getRun } from '@/lib/portfolio-api'
import { fetchSettings } from '@/lib/settings-api'
import { getApiErrorMessage } from '@/lib/api'

function RunResult({ runId }: { runId: string }) {
  const { data: run } = useQuery({
    queryKey: ['run', runId],
    queryFn: () => getRun(runId),
    refetchInterval: (query) => (query.state.data?.status === 'running' ? 1500 : false),
  })

  if (!run) return <p className="text-sm text-slate-500">加载运行结果…</p>
  if (run.status === 'running') return <p className="text-sm text-slate-500">分析进行中…</p>
  if (run.status === 'failed') {
    return <p className="text-sm text-red-600">分析失败：{run.error_message}</p>
  }
  return (
    <div className="space-y-3">
      {run.warnings.length > 0 && (
        <Card>
          <CardHeader><CardTitle>警告 ({run.warnings.length})</CardTitle></CardHeader>
          <CardContent>
            <ul className="list-disc pl-5 text-sm text-amber-700">
              {run.warnings.map((w, i) => <li key={i}>{w}</li>)}
            </ul>
          </CardContent>
        </Card>
      )}
      <ReportPanel report={run.report} isAnalyzing={false} />
    </div>
  )
}

export function PortfolioAnalyzePage() {
  const { id } = useParams()
  const queryClient = useQueryClient()
  const [runId, setRunId] = useState<string | null>(null)
  const [error, setError] = useState('')

  const { data: portfolio } = useQuery({ queryKey: ['portfolio', id], queryFn: () => getPortfolio(id!), enabled: !!id })
  const { data: settings } = useQuery({ queryKey: ['settings'], queryFn: fetchSettings })
  const apiKeyConfigured = !!settings?.ai_config.api_key_set

  const analyze = useMutation({
    mutationFn: () => analyzePortfolioById(id!),
    onSuccess: (res) => {
      setRunId(res.run_id)
      queryClient.invalidateQueries({ queryKey: ['runs', id] })
    },
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">分析 · {portfolio?.name ?? ''}</h1>
        <Button asChild variant="outline">
          <Link to={`/portfolios/${id}`}>返回</Link>
        </Button>
      </div>

      {!apiKeyConfigured && (
        <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-800">
          尚未配置 API Key。请前往 <Link to="/settings" className="font-medium underline">/settings</Link>。
        </div>
      )}

      <Card>
        <CardHeader>
          <CardTitle>触发一次分析</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <p className="text-sm text-slate-500">分析结果会自动存档到该组合的历史记录。</p>
          <Button onClick={() => { setError(''); analyze.mutate() }} disabled={analyze.isPending || !apiKeyConfigured}>
            {analyze.isPending ? '分析中…' : '开始分析'}
          </Button>
          {error && <p className="text-sm text-red-600">{error}</p>}
        </CardContent>
      </Card>

      {runId && <RunResult runId={runId} />}
    </div>
  )
}
```

- [ ] **Step 2: PortfolioHistoryPage**

Replace `frontend/src/pages/PortfolioHistoryPage.tsx`:

```tsx
import { Link, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { listRuns } from '@/lib/portfolio-api'

const statusLabels: Record<string, string> = {
  running: '进行中',
  completed: '完成',
  failed: '失败',
}

export function PortfolioHistoryPage() {
  const { id } = useParams()
  const { data, isLoading } = useQuery({ queryKey: ['runs', id], queryFn: () => listRuns(id!), enabled: !!id })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">分析历史</h1>
        <Button asChild variant="outline">
          <Link to={`/portfolios/${id}`}>返回</Link>
        </Button>
      </div>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {data && data.length === 0 && <p className="text-sm text-slate-500">还没有分析记录。</p>}

      <Card>
        <CardHeader><CardTitle>运行记录</CardTitle></CardHeader>
        <CardContent>
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-slate-500">
                <th className="py-1">时间</th>
                <th className="py-1">状态</th>
                <th className="py-1">触发</th>
                <th className="py-1">持仓</th>
                <th className="py-1">警告</th>
                <th className="py-1"></th>
              </tr>
            </thead>
            <tbody>
              {data?.map((run) => (
                <tr key={run.id} className="border-t border-slate-100">
                  <td className="py-1.5">{new Date(run.started_at).toLocaleString()}</td>
                  <td className="py-1.5">{statusLabels[run.status] ?? run.status}</td>
                  <td className="py-1.5">{run.triggered_by}</td>
                  <td className="py-1.5">{run.holdings_count}</td>
                  <td className="py-1.5">{run.warnings_count}</td>
                  <td className="py-1.5">
                    <Link className="text-indigo-600 underline" to={`/portfolios/${id}/runs/${run.id}`}>
                      查看
                    </Link>
                  </td>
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

- [ ] **Step 3: AnalysisRunDetailPage**

Replace `frontend/src/pages/AnalysisRunDetailPage.tsx`:

```tsx
import { Link, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { ReportPanel } from '@/components/ReportPanel'
import { getRun } from '@/lib/portfolio-api'

export function AnalysisRunDetailPage() {
  const { id, runId } = useParams()
  const { data: run, isLoading, isError } = useQuery({
    queryKey: ['run', runId],
    queryFn: () => getRun(runId!),
    enabled: !!runId,
  })

  if (isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  if (isError || !run) return <p className="text-sm text-red-600">加载失败</p>

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">运行详情</h1>
        <Button asChild variant="outline">
          <Link to={`/portfolios/${id}/history`}>返回历史</Link>
        </Button>
      </div>

      <Card>
        <CardHeader><CardTitle>概要</CardTitle></CardHeader>
        <CardContent className="space-y-1 text-sm">
          <p>状态：{run.status}</p>
          <p>触发方式：{run.triggered_by}</p>
          <p>开始：{new Date(run.started_at).toLocaleString()}</p>
          {run.completed_at && <p>完成：{new Date(run.completed_at).toLocaleString()}</p>}
          <p>总额：{run.summary.total_amount}</p>
          <p>持仓数：{run.summary.holdings_count}</p>
          {run.error_message && <p className="text-red-600">错误：{run.error_message}</p>}
        </CardContent>
      </Card>

      {run.warnings.length > 0 && (
        <Card>
          <CardHeader><CardTitle>警告 ({run.warnings.length})</CardTitle></CardHeader>
          <CardContent>
            <ul className="list-disc pl-5 text-sm text-amber-700">
              {run.warnings.map((w, i) => <li key={i}>{w}</li>)}
            </ul>
          </CardContent>
        </Card>
      )}

      <ReportPanel report={run.report} isAnalyzing={false} />
    </div>
  )
}
```

- [ ] **Step 4: Build + test**

```bash
cd frontend && npm run test -- --run && npm run build && npm run lint
```

Expected: all PASS. (`ReportPanel` props: confirm via `frontend/src/components/ReportPanel.tsx` — it takes `report: string` and `isAnalyzing: boolean` per `QuickAnalyzePage.tsx`. If the real signature differs, adapt the call sites.)

- [ ] **Step 5: Commit**

```bash
git add frontend/src/pages/PortfolioAnalyzePage.tsx frontend/src/pages/PortfolioHistoryPage.tsx frontend/src/pages/AnalysisRunDetailPage.tsx
git commit -m "Phase 1: portfolio analyze workbench + history list + run detail pages"
```

---

## Task 11: Watchlists page + end-to-end verification + README

**Files:**
- Modify: `frontend/src/pages/WatchlistsPage.tsx`
- Modify: `README.md`

- [ ] **Step 1: WatchlistsPage**

Replace `frontend/src/pages/WatchlistsPage.tsx` with a list + inline create/edit. Keep it simple (single page, no sub-routes):

```tsx
import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  createWatchlist,
  deleteWatchlist,
  listWatchlists,
  type WatchlistItem,
} from '@/lib/watchlist-api'

export function WatchlistsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading } = useQuery({ queryKey: ['watchlists'], queryFn: listWatchlists })

  const [name, setName] = useState('')
  const [codes, setCodes] = useState('')
  const [error, setError] = useState('')

  const create = useMutation({
    mutationFn: () => {
      if (!name.trim()) throw new Error('请填写名称')
      const items: WatchlistItem[] = codes
        .split(/[,\s]+/)
        .map((c) => c.trim())
        .filter(Boolean)
        .map((code) => ({ code, note: '' }))
      return createWatchlist({ name: name.trim(), items })
    },
    onSuccess: () => {
      setName('')
      setCodes('')
      queryClient.invalidateQueries({ queryKey: ['watchlists'] })
    },
    onError: (err) => setError(err instanceof Error ? err.message : '创建失败'),
  })

  const del = useMutation({
    mutationFn: (id: string) => deleteWatchlist(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['watchlists'] }),
  })

  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold text-slate-950">观察名单</h1>

      <Card className="max-w-2xl">
        <CardHeader><CardTitle>新建观察名单</CardTitle></CardHeader>
        <CardContent>
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault()
              setError('')
              create.mutate()
            }}
          >
            <Input placeholder="名称" value={name} onChange={(e) => setName(e.target.value)} />
            <Input
              placeholder="代码，逗号或空格分隔 (如 NVDA, TSM, 000001)"
              value={codes}
              onChange={(e) => setCodes(e.target.value)}
            />
            {error && <p className="text-sm text-red-600">{error}</p>}
            <Button type="submit" disabled={create.isPending}>
              <Plus className="h-4 w-4" /> 创建
            </Button>
          </form>
        </CardContent>
      </Card>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((wl) => (
          <Card key={wl.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle>{wl.name}</CardTitle>
              <Button variant="ghost" size="icon" onClick={() => del.mutate(wl.id)}>
                <Trash2 className="h-4 w-4" />
              </Button>
            </CardHeader>
            <CardContent>
              <div className="flex flex-wrap gap-2">
                {wl.items.map((it) => (
                  <span key={it.code} className="rounded-md bg-slate-100 px-2 py-1 text-xs">
                    {it.code}
                  </span>
                ))}
                {wl.items.length === 0 && <span className="text-sm text-slate-400">无标的</span>}
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
```

- [ ] **Step 2: Full frontend verification**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```

Expected: all PASS.

- [ ] **Step 3: Full backend verification**

```bash
cd backend && go test ./... -count=1
```

Expected: all PASS.

- [ ] **Step 4: End-to-end smoke (full stack)**

```bash
cd backend && rm -rf data && DB_PATH=./data/app.db go run . &
sleep 3
cd frontend && npm run dev &
sleep 3
```

Manual checks (or via curl): create portfolio, list shows it, create watchlist, list shows it. Then kill both:

```bash
kill %1 %2 2>/dev/null || true
wait 2>/dev/null || true
```

Confirm no zombie `go run` / `vite` processes: `ps aux | grep -E "go run|vite" | grep -v grep` → empty.

**Note:** triggering `POST /portfolios/:id/analyze` requires a valid OpenAI key configured via `/settings`. If a key is available, do the full loop: configure key → create portfolio → analyze → see history row → open run detail. If no key, the orchestrator unit tests (Task 6) already cover the persistence path; report that the analyze loop was verified by unit test only.

- [ ] **Step 5: Update README**

Append to `README.md` after the "## 持久化 (Phase 0)" section:

```markdown
## 组合与历史 (Phase 1)

- 支持创建多个命名「组合」（portfolio），每个组合包含若干持仓。
- 支持「观察名单」（watchlist）跟踪不持有但关注的标的。
- 对组合执行分析会自动存档为一次「分析运行」（analysis run），记录输入、报告、数据源与警告，可在历史中回看。
- 新增接口：`/api/portfolios`、`/api/portfolios/:id/analyze`、`/api/portfolios/:id/runs`、`/api/analysis-runs/:id`、`/api/watchlists`。
- 原有的无状态 `POST /api/portfolio/analyze` 接口保留不变。
```

- [ ] **Step 6: Final commit**

```bash
git add frontend/src/pages/WatchlistsPage.tsx README.md
git commit -m "Phase 1: watchlists page + README (portfolios & history)"
```

- [ ] **Step 7: Verify Phase 1 history**

```bash
git log --oneline | head -15
git status --short
```

Expected: ~11 Phase 1 commits; the original pre-existing M/?? files (NOT in our task scope) remain untouched.

---

## Self-Review Notes

- **Spec coverage:** Every Phase 1 deliverable in `2026-05-28-enterprise-features-design.md` is covered: 6 tables (Task 1), 4 repos (Tasks 2-4), 4 services incl. orchestrator (Tasks 5-6), HTTP endpoints (Task 7), frontend pages `/portfolios`, `/portfolios/:id`, `/portfolios/:id/analyze`, `/portfolios/:id/history`, run detail, `/watchlists` (Tasks 8-11). The PRD's `market_data_cache` is written by the orchestrator (Task 6) via `MarketCacheRepository` (Task 4).
- **No placeholders:** all code blocks are complete. Stub pages in Task 9 are explicitly replaced in Tasks 10-11.
- **Type consistency:** `domain.AnalysisRun`, `repository.RunSummary`, the orchestrator ports (`AnalysisRunRepo`, `MarketCache`, `PortfolioAnalyzer`, `ConfigSource`), and the HTTP consumer interfaces all line up. `PortfolioService` (Phase 0) satisfies `PortfolioAnalyzer`; `SettingsService` (Phase 0) satisfies `ConfigSource`; `*AnalysisRunRepository` satisfies both the orchestrator's `AnalysisRunRepo` (Create/Complete/Fail) and the HTTP `AnalysisHistoryReader` (ListByPortfolio/Get/Delete).
- **Existing contracts preserved:** `PortfolioService` and `POST /api/portfolio/analyze` are not modified; `RouterArgs` is extended (additive) so existing `router_test.go` still compiles.
- **YAGNI:** no performance/dashboard/alerts code; market cache is written but not yet read (Phase 4 reads it).
- **Pre-existing working-tree files:** every task `git add`s only its own files explicitly.
