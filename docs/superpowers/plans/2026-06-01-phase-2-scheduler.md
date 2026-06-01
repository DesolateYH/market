# Phase 2: Scheduler + Scheduled Analysis Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an in-process cron scheduler so a portfolio can be analyzed automatically on a schedule (e.g. "每日盘后"). Each scheduled execution records a `job_run` row and, for analysis jobs, produces an `analysis_run` (via the Phase 1 orchestrator) tagged `triggered_by=scheduled`. Schedules survive restart (reloaded from DB on startup).

**Architecture:** New dependency `robfig/cron/v3`. A thin `scheduler.Manager` wraps `*cron.Cron` and knows nothing about jobs — it stores `jobID → cron.EntryID` and runs opaque closures. The application-layer `ScheduleService` owns the job lifecycle: it persists `scheduled_job` rows, (un)registers them with the Manager, and on each tick runs `executeJob` which writes a `job_run`, dispatches by `kind` to a registered handler, then records the result. The only job kind in Phase 2 is `run_portfolio_analysis`, whose handler calls `AnalysisOrchestrator.RunAndPersist(..., domain.TriggeredByScheduled)`. The orchestrator dependency is injected at `main.go` wiring time via `ScheduleService.RegisterHandler`, so neither the scheduler package nor the schedule service imports the orchestrator directly. `main.go` loads all enabled jobs and starts the cron at boot; shutdown stops the cron before closing the DB.

**Tech Stack:** Go 1.25, robfig/cron/v3, sqlx, modernc.org/sqlite, google/uuid; React 19, react-router-dom 6, @tanstack/react-query 5, shadcn/ui.

---

## Current State (Phase 0 + Phase 1 baseline — what exists)

- **DB/migrations:** `backend/internal/infrastructure/db/` — `Open`, `Migrate` (embeds `migrations/*.sql`, lexical order, per-migration tx, idempotent). Migrations `001_init.sql`, `002_portfolios_and_runs.sql` exist. `PRAGMA foreign_keys` ON.
- **Repository pattern:** `backend/internal/infrastructure/repository/` — `errors.go` exports `ErrNotFound`; existing repos (`settings_repo.go`, `portfolio_repo.go`, `watchlist_repo.go`, `analysis_run_repo.go`, `market_cache_repo.go`) follow `New<X>Repository(conn *sqlx.DB) *<X>Repository`, context methods, `fmt.Errorf("...: %w", err)`, `uuid.NewString()` for ids, Unix-seconds `INTEGER` timestamps, JSON-in-`TEXT` for blobs.
- **AnalysisRunRepository** (`analysis_run_repo.go`): `Create(ctx, portfolioID, trigger) (id, error)`, `Complete`, `Fail`, `Get`, `ListByPortfolio`, `Delete`; `RunSummary` projection. Good reference for `JobRunRepository`.
- **Orchestrator:** `backend/internal/application/analysis_orchestrator.go` — `AnalysisOrchestrator.RunAndPersist(ctx, portfolioID string, trigger domain.TriggeredBy) (runID string, error)`. `domain.TriggeredByScheduled` already exists. This is what scheduled analysis calls.
- **Domain trigger/status enums:** `backend/internal/domain/portfolio_entity.go` — `TriggeredBy` (`manual`/`scheduled`/`alert_check`, `.Valid()`), `AnalysisRunStatus` (`running`/`completed`/`failed`, `.Valid()`), `ErrInvalidPortfolio`. Pattern to copy for `JobKind`/`JobRunStatus`.
- **HTTP:** `backend/internal/interfaces/http/` — `router.go` has `RouterArgs{PortfolioUseCase, SettingsUseCase, PortfolioHandler, WatchlistHandler, AllowedOrigins}`; routes under `/api`; CORS allows GET/POST/PUT/DELETE/OPTIONS. `errors.go` (pre-existing M, do NOT touch) has `writeError(c, status, code, msg)` and `writeMappedError`. `handlers_portfolio.go` has `writePortfolioError` (maps `repository.ErrNotFound`/`application.ErrPortfolioNotFound`/`application.ErrWatchlistNotFound`→404, validation→400, else 500) and `parseLimit(raw, def)`. `requireJSONContentType()` middleware exists.
- **main.go:** opens DB → migrate → builds settingsRepo/portfolioRepo/watchlistRepo/runRepo/marketCacheRepo + settingsService/portfolioMgmt/watchlistService/orchestrator + portfolioService → `httpapi.NewRouter(...)` → goroutine `ListenAndServe` → `<-quit` → `server.Shutdown` → deferred `conn.Close`.
- **Frontend:** `router.tsx` (`createBrowserRouter`, routes for `/`, `/portfolios*`, `/watchlists`, `/settings`); `layouts/AppLayout.tsx` (`navItems` array with 快速分析/组合/观察名单/设置); `lib/portfolio-api.ts` + `lib/watchlist-api.ts` + `lib/settings-api.ts` (axios client pattern `baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api'`); `components/ui/` (button/button-variants/input/label/card); pages use TanStack Query + react-hook-form. **Lint rule `react-hooks/set-state-in-effect` is enforced** — do NOT use `useEffect`+`setState` to seed form state; pass initial values as props and use a `key` to reset, or derive state.

**Pre-existing uncommitted working-tree files (NOT ours — leave untouched):** `backend/internal/application/portfolio_service.go` (M), `portfolio_service_test.go` (M), `domain/portfolio.go` (M), `interfaces/http/errors.go` (M), `router_test.go` (M), `frontend/src/lib/config.ts` (M), `config.test.ts` (M), `types.ts` (M), and `??` files (`domain/source.go`, `source_test.go`, `ai/web_searcher.go`, `infrastructure/source/`, `components/SourceConfigPanel.tsx`, `SourceResultsPanel.tsx`, `lib/api.test.ts`). **Every task must `git add` only its own files explicitly — never `git add -A` / `git add .` / `git add backend`.**

---

## File Structure

### Backend — new files

| Path | Responsibility |
|------|----------------|
| `backend/internal/infrastructure/db/migrations/003_scheduler.sql` | `scheduled_job` + `job_run` tables |
| `backend/internal/domain/schedule.go` | `ScheduledJob`, `JobRun`, `JobKind`, `JobRunStatus`, validators |
| `backend/internal/domain/schedule_test.go` | enum/validation tests |
| `backend/internal/infrastructure/scheduler/manager.go` | cron wrapper (Schedule/Unschedule/Validate/NextRun/Start/Stop) |
| `backend/internal/infrastructure/scheduler/manager_test.go` | |
| `backend/internal/infrastructure/repository/schedule_repo.go` | scheduled_job CRUD + SetEnabled + MarkRan |
| `backend/internal/infrastructure/repository/schedule_repo_test.go` | |
| `backend/internal/infrastructure/repository/job_run_repo.go` | job_run create/finish/list |
| `backend/internal/infrastructure/repository/job_run_repo_test.go` | |
| `backend/internal/application/schedule_service.go` | CRUD + handler registry + executeJob + LoadAll |
| `backend/internal/application/schedule_service_test.go` | |
| `backend/internal/interfaces/http/handlers_schedule.go` | schedule + job-run HTTP |
| `backend/internal/interfaces/http/handlers_schedule_test.go` | |

### Backend — modified files

| Path | Change |
|------|--------|
| `backend/go.mod` / `go.sum` | add `github.com/robfig/cron/v3` |
| `backend/internal/interfaces/http/router.go` | extend `RouterArgs`, register routes |
| `backend/main.go` | build scheduler + repos + service, register handler, LoadAll, Start, Stop on shutdown |

### Frontend — new files

| Path | Responsibility |
|------|----------------|
| `frontend/src/lib/schedule-api.ts` | typed client |
| `frontend/src/lib/schedule-api.test.ts` | |
| `frontend/src/pages/SchedulesPage.tsx` | list + enable/disable + delete |
| `frontend/src/pages/ScheduleFormPage.tsx` | create/edit form |
| `frontend/src/pages/ScheduleDetailPage.tsx` | detail + recent job_runs |
| `frontend/src/pages/SchedulesPage.test.tsx` | smoke |

### Frontend — modified files

| Path | Change |
|------|--------|
| `frontend/src/layouts/AppLayout.tsx` | add 调度 nav item |
| `frontend/src/router.tsx` | add 3 routes |

---

## Data Model (migration `003_scheduler.sql`)

```sql
CREATE TABLE IF NOT EXISTS scheduled_job (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  kind TEXT NOT NULL,
  cron_expr TEXT NOT NULL,
  payload_json TEXT NOT NULL DEFAULT '{}',
  enabled INTEGER NOT NULL DEFAULT 1,
  last_run_at INTEGER,
  next_run_at INTEGER,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS job_run (
  id TEXT PRIMARY KEY,
  job_id TEXT NOT NULL REFERENCES scheduled_job(id) ON DELETE CASCADE,
  started_at INTEGER NOT NULL,
  completed_at INTEGER,
  status TEXT NOT NULL,
  log TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_job_run_job_started ON job_run(job_id, started_at DESC);
```

Conventions: Unix-seconds `INTEGER`; `kind ∈ {run_portfolio_analysis}` (Phase 2); `status ∈ {running, completed, failed}`; `enabled` is 0/1. Deleting a `scheduled_job` cascades its `job_run` rows.

---

## HTTP API (new)

```
GET    /api/schedules                       -> [{id,name,kind,cron_expr,payload,enabled,last_run_at,next_run_at,created_at,updated_at}]
POST   /api/schedules                       {name,kind,cron_expr,payload,enabled} -> 201 {id}
GET    /api/schedules/:id                   -> full schedule
PUT    /api/schedules/:id                   {name,kind,cron_expr,payload,enabled} -> 200
DELETE /api/schedules/:id                   -> 204
POST   /api/schedules/:id/enable            -> 200
POST   /api/schedules/:id/disable           -> 200
GET    /api/schedules/:id/runs?limit=       -> [{id,job_id,status,started_at,completed_at,log}]
```

Invalid cron expression → 400 `VALIDATION_ERROR`. Unknown id → 404.

---

## Frontend routes (added)

```
/schedules            SchedulesPage
/schedules/new        ScheduleFormPage (create)
/schedules/:id        ScheduleDetailPage
/schedules/:id/edit   ScheduleFormPage (edit)
```

Sidebar nav addition: 调度 (`/schedules`, icon `CalendarClock`).

Cron presets offered in the form: 每分钟 `* * * * *`, 每小时 `0 * * * *`, 每日 16:00 `0 16 * * *`, 每周一 9:00 `0 9 * * 1`.

---

## Task 1: Migration 003 + domain entities + cron dep

**Files:**
- Modify: `backend/go.mod` (+ `go.sum`)
- Create: `backend/internal/infrastructure/db/migrations/003_scheduler.sql`
- Create: `backend/internal/domain/schedule.go`
- Create: `backend/internal/domain/schedule_test.go`

- [ ] **Step 1: Add the cron dependency**

```bash
cd backend && go get github.com/robfig/cron/v3@v3.0.1 && go mod tidy
```

Expected: `github.com/robfig/cron/v3 v3.0.1` added to the require block. No other churn.

- [ ] **Step 2: Write the migration**

Create `backend/internal/infrastructure/db/migrations/003_scheduler.sql` with the full DDL from the "Data Model" section above (both tables + index, verbatim).

- [ ] **Step 3: Write failing entity tests**

Create `backend/internal/domain/schedule_test.go`:

```go
package domain

import "testing"

func TestJobKindValid(t *testing.T) {
	if !JobKindRunPortfolioAnalysis.Valid() {
		t.Fatal("run_portfolio_analysis should be valid")
	}
	if JobKind("bogus").Valid() {
		t.Fatal("bogus kind should be invalid")
	}
}

func TestJobRunStatusValid(t *testing.T) {
	for _, s := range []JobRunStatus{JobRunStatusRunning, JobRunStatusCompleted, JobRunStatusFailed} {
		if !s.Valid() {
			t.Fatalf("expected %q valid", s)
		}
	}
	if JobRunStatus("nope").Valid() {
		t.Fatal("nope should be invalid")
	}
}

func TestValidateScheduledJob(t *testing.T) {
	if err := ValidateScheduledJob("", JobKindRunPortfolioAnalysis); err == nil {
		t.Fatal("expected error for blank name")
	}
	if err := ValidateScheduledJob("daily", JobKind("bogus")); err == nil {
		t.Fatal("expected error for bad kind")
	}
	if err := ValidateScheduledJob("daily", JobKindRunPortfolioAnalysis); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
}
```

- [ ] **Step 4: Run to confirm fail**

```bash
cd backend && go test ./internal/domain/ -run 'TestJobKind|TestJobRunStatus|TestValidateScheduledJob' -v
```

Expected: FAIL (undefined symbols).

- [ ] **Step 5: Implement entities**

Create `backend/internal/domain/schedule.go`:

```go
package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidSchedule = errors.New("invalid schedule")

type JobKind string

const (
	JobKindRunPortfolioAnalysis JobKind = "run_portfolio_analysis"
)

func (k JobKind) Valid() bool {
	switch k {
	case JobKindRunPortfolioAnalysis:
		return true
	}
	return false
}

type JobRunStatus string

const (
	JobRunStatusRunning   JobRunStatus = "running"
	JobRunStatusCompleted JobRunStatus = "completed"
	JobRunStatusFailed    JobRunStatus = "failed"
)

func (s JobRunStatus) Valid() bool {
	switch s {
	case JobRunStatusRunning, JobRunStatusCompleted, JobRunStatusFailed:
		return true
	}
	return false
}

// ScheduledJob is a cron-driven task definition.
type ScheduledJob struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Kind      JobKind         `json:"kind"`
	CronExpr  string          `json:"cron_expr"`
	Payload   json.RawMessage `json:"payload"`
	Enabled   bool            `json:"enabled"`
	LastRunAt *time.Time      `json:"last_run_at,omitempty"`
	NextRunAt *time.Time      `json:"next_run_at,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// JobRun is a single execution record of a scheduled job.
type JobRun struct {
	ID          string       `json:"id"`
	JobID       string       `json:"job_id"`
	StartedAt   time.Time    `json:"started_at"`
	CompletedAt *time.Time   `json:"completed_at,omitempty"`
	Status      JobRunStatus `json:"status"`
	Log         string       `json:"log"`
}

// RunPortfolioAnalysisPayload is the payload shape for JobKindRunPortfolioAnalysis.
type RunPortfolioAnalysisPayload struct {
	PortfolioID string `json:"portfolio_id"`
}

func ValidateScheduledJob(name string, kind JobKind) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidSchedule)
	}
	if !kind.Valid() {
		return fmt.Errorf("%w: unknown kind %q", ErrInvalidSchedule, kind)
	}
	return nil
}
```

- [ ] **Step 6: Run tests + full domain suite**

```bash
cd backend && go test ./internal/domain/ -v -count=1
```

Expected: new tests pass; pre-existing domain tests still pass.

- [ ] **Step 7: Commit**

```bash
git add backend/go.mod backend/go.sum backend/internal/infrastructure/db/migrations/003_scheduler.sql backend/internal/domain/schedule.go backend/internal/domain/schedule_test.go
git commit -m "Phase 2: add migration 003 + scheduler domain entities + cron dep"
```

---

## Task 2: scheduler.Manager (cron wrapper)

**Files:**
- Create: `backend/internal/infrastructure/scheduler/manager.go`
- Create: `backend/internal/infrastructure/scheduler/manager_test.go`

The Manager is a thin, job-agnostic wrapper around `*cron.Cron`. It maps a stable `jobID` to a `cron.EntryID` so a job can be re-scheduled or removed. It runs opaque `func()` closures provided by the caller. It also exposes `Validate` and `NextRun` (both just parse the expression) so the application layer never imports the cron library.

- [ ] **Step 1: Write failing test**

Create `backend/internal/infrastructure/scheduler/manager_test.go`:

```go
package scheduler

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestManager_ScheduleRunsClosure(t *testing.T) {
	m := NewManager()
	var n atomic.Int32
	if err := m.Schedule("j1", "@every 1s", func() { n.Add(1) }); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	m.Start()
	defer m.Stop()

	time.Sleep(1300 * time.Millisecond)
	if n.Load() < 1 {
		t.Fatalf("expected closure to run at least once, got %d", n.Load())
	}
}

func TestManager_UnscheduleStopsRuns(t *testing.T) {
	m := NewManager()
	var n atomic.Int32
	if err := m.Schedule("j1", "@every 1s", func() { n.Add(1) }); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	m.Start()
	defer m.Stop()

	m.Unschedule("j1")
	before := n.Load()
	time.Sleep(1300 * time.Millisecond)
	if n.Load() != before {
		t.Fatalf("expected no further runs after Unschedule, before=%d after=%d", before, n.Load())
	}
}

func TestManager_ScheduleReplacesExisting(t *testing.T) {
	m := NewManager()
	if err := m.Schedule("j1", "@every 1h", func() {}); err != nil {
		t.Fatalf("Schedule 1: %v", err)
	}
	// Re-scheduling the same id must not leak entries.
	if err := m.Schedule("j1", "@every 2h", func() {}); err != nil {
		t.Fatalf("Schedule 2: %v", err)
	}
	if got := m.EntryCount(); got != 1 {
		t.Fatalf("expected 1 entry after reschedule, got %d", got)
	}
}

func TestManager_ValidateAndNextRun(t *testing.T) {
	m := NewManager()
	if err := m.Validate("0 16 * * *"); err != nil {
		t.Fatalf("expected valid cron, got %v", err)
	}
	if err := m.Validate("not a cron"); err == nil {
		t.Fatal("expected invalid cron error")
	}
	next, err := m.NextRun("0 16 * * *")
	if err != nil {
		t.Fatalf("NextRun: %v", err)
	}
	if next.IsZero() {
		t.Fatal("expected a non-zero next run time")
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/infrastructure/scheduler/ -v
```

Expected: FAIL (no Go files / undefined `NewManager`).

- [ ] **Step 3: Implement the Manager**

Create `backend/internal/infrastructure/scheduler/manager.go`:

```go
package scheduler

import (
	"fmt"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

// Manager is a thin, job-agnostic wrapper around robfig/cron. It maps a stable
// jobID to a cron entry so jobs can be rescheduled or removed, and runs opaque
// closures. It exposes Validate/NextRun so callers need not import the cron lib.
type Manager struct {
	cron    *cron.Cron
	mu      sync.Mutex
	entries map[string]cron.EntryID
}

func NewManager() *Manager {
	return &Manager{
		cron:    cron.New(),
		entries: make(map[string]cron.EntryID),
	}
}

// Schedule registers fn to run on the given cron expression for jobID. If jobID
// was already scheduled, the previous entry is removed first (no leak).
func (m *Manager) Schedule(jobID, expr string, fn func()) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.entries[jobID]; ok {
		m.cron.Remove(old)
		delete(m.entries, jobID)
	}
	id, err := m.cron.AddFunc(expr, fn)
	if err != nil {
		return fmt.Errorf("scheduler: schedule %s: %w", jobID, err)
	}
	m.entries[jobID] = id
	return nil
}

// Unschedule removes jobID's entry if present (no-op otherwise).
func (m *Manager) Unschedule(jobID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.entries[jobID]; ok {
		m.cron.Remove(id)
		delete(m.entries, jobID)
	}
}

// EntryCount returns the number of scheduled jobs (for tests/diagnostics).
func (m *Manager) EntryCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}

// Validate reports whether expr is a parseable cron expression.
func (m *Manager) Validate(expr string) error {
	if _, err := cron.ParseStandard(expr); err != nil {
		return fmt.Errorf("scheduler: invalid cron %q: %w", expr, err)
	}
	return nil
}

// NextRun returns the next activation time for expr after now.
func (m *Manager) NextRun(expr string) (time.Time, error) {
	sched, err := cron.ParseStandard(expr)
	if err != nil {
		return time.Time{}, fmt.Errorf("scheduler: invalid cron %q: %w", expr, err)
	}
	return sched.Next(time.Now()), nil
}

func (m *Manager) Start() { m.cron.Start() }

// Stop halts the scheduler and returns a context that is done once any running
// jobs complete. Callers may ignore the return (fire-and-forget) or bound their
// wait on it.
func (m *Manager) Stop() context.Context {
	return m.cron.Stop()
}
```

This needs `"context"` in the import block. Final imports for `manager.go`:

```go
import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)
```

**Note:** `cron.ParseStandard` uses the same parser as `cron.New()`'s default (`Minute|Hour|Dom|Month|Dow|Descriptor`), so it accepts both 5-field expressions (`0 16 * * *`) and descriptors (`@every 1s`, `@hourly`). `cron.New().AddFunc` runs each job in its own goroutine.

- [ ] **Step 4: Run tests**

```bash
cd backend && go test ./internal/infrastructure/scheduler/ -v -count=1
```

Expected: all 4 tests PASS. (The two timing tests take ~1.3s each.)

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/scheduler/manager.go backend/internal/infrastructure/scheduler/manager_test.go
git commit -m "Phase 2: add cron scheduler Manager"
```

---

## Task 3: Schedule + JobRun repositories

**Files:**
- Create: `backend/internal/infrastructure/repository/schedule_repo.go`
- Create: `backend/internal/infrastructure/repository/schedule_repo_test.go`
- Create: `backend/internal/infrastructure/repository/job_run_repo.go`
- Create: `backend/internal/infrastructure/repository/job_run_repo_test.go`

- [ ] **Step 1: Write failing tests**

Create `backend/internal/infrastructure/repository/schedule_repo_test.go`:

```go
package repository

import (
	"context"
	"encoding/json"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newScheduleRepoForTest(t *testing.T) *ScheduleRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewScheduleRepository(conn)
}

func TestScheduleRepository_CRUD(t *testing.T) {
	repo := newScheduleRepoForTest(t)
	ctx := context.Background()

	id, err := repo.Create(ctx, domain.ScheduledJob{
		Name:     "daily",
		Kind:     domain.JobKindRunPortfolioAnalysis,
		CronExpr: "0 16 * * *",
		Payload:  json.RawMessage(`{"portfolio_id":"p1"}`),
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "daily" || got.Kind != domain.JobKindRunPortfolioAnalysis || !got.Enabled {
		t.Fatalf("unexpected: %+v", got)
	}
	if string(got.Payload) != `{"portfolio_id":"p1"}` {
		t.Fatalf("payload mismatch: %s", got.Payload)
	}

	list, err := repo.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v len=%d", err, len(list))
	}

	got.Name = "daily v2"
	got.CronExpr = "0 9 * * 1"
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	reloaded, _ := repo.Get(ctx, id)
	if reloaded.Name != "daily v2" || reloaded.CronExpr != "0 9 * * 1" {
		t.Fatalf("update wrong: %+v", reloaded)
	}

	if err := repo.SetEnabled(ctx, id, false); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	reloaded, _ = repo.Get(ctx, id)
	if reloaded.Enabled {
		t.Fatal("expected disabled")
	}

	if err := repo.MarkRan(ctx, id, 1717200000, 1717203600); err != nil {
		t.Fatalf("MarkRan: %v", err)
	}
	reloaded, _ = repo.Get(ctx, id)
	if reloaded.LastRunAt == nil || reloaded.NextRunAt == nil {
		t.Fatalf("expected last/next run set: %+v", reloaded)
	}

	if err := repo.Delete(ctx, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestScheduleRepository_ListEnabled(t *testing.T) {
	repo := newScheduleRepoForTest(t)
	ctx := context.Background()
	_, _ = repo.Create(ctx, domain.ScheduledJob{Name: "on", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true})
	_, _ = repo.Create(ctx, domain.ScheduledJob{Name: "off", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: false})

	enabled, err := repo.ListEnabled(ctx)
	if err != nil {
		t.Fatalf("ListEnabled: %v", err)
	}
	if len(enabled) != 1 || enabled[0].Name != "on" {
		t.Fatalf("expected only the enabled job, got %+v", enabled)
	}
}
```

Create `backend/internal/infrastructure/repository/job_run_repo_test.go`:

```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newJobRunRepoForTest(t *testing.T) (*JobRunRepository, *ScheduleRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewJobRunRepository(conn), NewScheduleRepository(conn)
}

func TestJobRunRepository_Lifecycle(t *testing.T) {
	runRepo, schedRepo := newJobRunRepoForTest(t)
	ctx := context.Background()
	jobID, _ := schedRepo.Create(ctx, domain.ScheduledJob{Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true})

	runID, err := runRepo.Create(ctx, jobID)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Complete one
	if err := runRepo.Finish(ctx, runID, domain.JobRunStatusCompleted, "ok: run abc"); err != nil {
		t.Fatalf("Finish: %v", err)
	}

	// Another, failed
	runID2, _ := runRepo.Create(ctx, jobID)
	if err := runRepo.Finish(ctx, runID2, domain.JobRunStatusFailed, "boom"); err != nil {
		t.Fatalf("Finish failed: %v", err)
	}

	runs, err := runRepo.ListByJob(ctx, jobID, 10)
	if err != nil {
		t.Fatalf("ListByJob: %v", err)
	}
	if len(runs) != 2 {
		t.Fatalf("expected 2 runs, got %d", len(runs))
	}
	// newest first
	if runs[0].ID != runID2 || runs[0].Status != domain.JobRunStatusFailed || runs[0].Log != "boom" {
		t.Fatalf("unexpected newest run: %+v", runs[0])
	}
	if runs[0].CompletedAt == nil {
		t.Fatal("expected completed_at set on finished run")
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/infrastructure/repository/ -run 'TestScheduleRepository|TestJobRunRepository' -v
```

Expected: FAIL (undefined symbols).

- [ ] **Step 3: Implement schedule_repo.go**

Create `backend/internal/infrastructure/repository/schedule_repo.go`:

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

type ScheduleRepository struct {
	db *sqlx.DB
}

func NewScheduleRepository(conn *sqlx.DB) *ScheduleRepository {
	return &ScheduleRepository{db: conn}
}

func (r *ScheduleRepository) Create(ctx context.Context, job domain.ScheduledJob) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	payload := job.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	enabled := 0
	if job.Enabled {
		enabled = 1
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO scheduled_job (id, name, kind, cron_expr, payload_json, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, job.Name, string(job.Kind), job.CronExpr, string(payload), enabled, now, now,
	); err != nil {
		return "", fmt.Errorf("schedule create: %w", err)
	}
	return id, nil
}

type scheduleRow struct {
	ID          string        `db:"id"`
	Name        string        `db:"name"`
	Kind        string        `db:"kind"`
	CronExpr    string        `db:"cron_expr"`
	PayloadJSON string        `db:"payload_json"`
	Enabled     int           `db:"enabled"`
	LastRunAt   sql.NullInt64 `db:"last_run_at"`
	NextRunAt   sql.NullInt64 `db:"next_run_at"`
	CreatedAt   int64         `db:"created_at"`
	UpdatedAt   int64         `db:"updated_at"`
}

func (r *ScheduleRepository) Get(ctx context.Context, id string) (domain.ScheduledJob, error) {
	var row scheduleRow
	err := r.db.GetContext(ctx, &row, `
		SELECT id, name, kind, cron_expr, payload_json, enabled, last_run_at, next_run_at, created_at, updated_at
		FROM scheduled_job WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ScheduledJob{}, ErrNotFound
	}
	if err != nil {
		return domain.ScheduledJob{}, fmt.Errorf("schedule get: %w", err)
	}
	return rowToSchedule(row), nil
}

func (r *ScheduleRepository) List(ctx context.Context) ([]domain.ScheduledJob, error) {
	return r.query(ctx, `
		SELECT id, name, kind, cron_expr, payload_json, enabled, last_run_at, next_run_at, created_at, updated_at
		FROM scheduled_job ORDER BY created_at DESC`)
}

func (r *ScheduleRepository) ListEnabled(ctx context.Context) ([]domain.ScheduledJob, error) {
	return r.query(ctx, `
		SELECT id, name, kind, cron_expr, payload_json, enabled, last_run_at, next_run_at, created_at, updated_at
		FROM scheduled_job WHERE enabled = 1 ORDER BY created_at DESC`)
}

func (r *ScheduleRepository) query(ctx context.Context, sqlStr string) ([]domain.ScheduledJob, error) {
	var rows []scheduleRow
	if err := r.db.SelectContext(ctx, &rows, sqlStr); err != nil {
		return nil, fmt.Errorf("schedule list: %w", err)
	}
	out := make([]domain.ScheduledJob, 0, len(rows))
	for _, row := range rows {
		out = append(out, rowToSchedule(row))
	}
	return out, nil
}

func (r *ScheduleRepository) Update(ctx context.Context, job domain.ScheduledJob) error {
	now := time.Now().Unix()
	payload := job.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	enabled := 0
	if job.Enabled {
		enabled = 1
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE scheduled_job SET name = ?, kind = ?, cron_expr = ?, payload_json = ?, enabled = ?, updated_at = ?
		WHERE id = ?`,
		job.Name, string(job.Kind), job.CronExpr, string(payload), enabled, now, job.ID)
	if err != nil {
		return fmt.Errorf("schedule update: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ScheduleRepository) SetEnabled(ctx context.Context, id string, enabled bool) error {
	v := 0
	if enabled {
		v = 1
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE scheduled_job SET enabled = ?, updated_at = ? WHERE id = ?`, v, time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("schedule set enabled: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkRan records the last run time and the computed next run time.
func (r *ScheduleRepository) MarkRan(ctx context.Context, id string, lastRunAt, nextRunAt int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE scheduled_job SET last_run_at = ?, next_run_at = ? WHERE id = ?`, lastRunAt, nextRunAt, id)
	if err != nil {
		return fmt.Errorf("schedule mark ran: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ScheduleRepository) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM scheduled_job WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("schedule delete: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func rowToSchedule(row scheduleRow) domain.ScheduledJob {
	job := domain.ScheduledJob{
		ID:        row.ID,
		Name:      row.Name,
		Kind:      domain.JobKind(row.Kind),
		CronExpr:  row.CronExpr,
		Payload:   json.RawMessage(row.PayloadJSON),
		Enabled:   row.Enabled == 1,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(),
		UpdatedAt: time.Unix(row.UpdatedAt, 0).UTC(),
	}
	if row.LastRunAt.Valid {
		t := time.Unix(row.LastRunAt.Int64, 0).UTC()
		job.LastRunAt = &t
	}
	if row.NextRunAt.Valid {
		t := time.Unix(row.NextRunAt.Int64, 0).UTC()
		job.NextRunAt = &t
	}
	return job
}
```

- [ ] **Step 4: Implement job_run_repo.go**

Create `backend/internal/infrastructure/repository/job_run_repo.go`:

```go
package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type JobRunRepository struct {
	db *sqlx.DB
}

func NewJobRunRepository(conn *sqlx.DB) *JobRunRepository {
	return &JobRunRepository{db: conn}
}

// Create inserts a job_run in the "running" state and returns its id.
func (r *JobRunRepository) Create(ctx context.Context, jobID string) (string, error) {
	id := uuid.NewString()
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO job_run (id, job_id, started_at, status) VALUES (?, ?, ?, ?)`,
		id, jobID, time.Now().Unix(), string(domain.JobRunStatusRunning),
	); err != nil {
		return "", fmt.Errorf("job run create: %w", err)
	}
	return id, nil
}

// Finish records the terminal status + log and sets completed_at.
func (r *JobRunRepository) Finish(ctx context.Context, id string, status domain.JobRunStatus, log string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE job_run SET status = ?, completed_at = ?, log = ? WHERE id = ?`,
		string(status), time.Now().Unix(), log, id)
	if err != nil {
		return fmt.Errorf("job run finish: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type jobRunRow struct {
	ID          string        `db:"id"`
	JobID       string        `db:"job_id"`
	StartedAt   int64         `db:"started_at"`
	CompletedAt sql.NullInt64 `db:"completed_at"`
	Status      string        `db:"status"`
	Log         string        `db:"log"`
}

func (r *JobRunRepository) ListByJob(ctx context.Context, jobID string, limit int) ([]domain.JobRun, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []jobRunRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, job_id, started_at, completed_at, status, log
		 FROM job_run WHERE job_id = ? ORDER BY started_at DESC LIMIT ?`, jobID, limit); err != nil {
		return nil, fmt.Errorf("job run list: %w", err)
	}
	out := make([]domain.JobRun, 0, len(rows))
	for _, row := range rows {
		run := domain.JobRun{
			ID:        row.ID,
			JobID:     row.JobID,
			StartedAt: time.Unix(row.StartedAt, 0).UTC(),
			Status:    domain.JobRunStatus(row.Status),
			Log:       row.Log,
		}
		if row.CompletedAt.Valid {
			t := time.Unix(row.CompletedAt.Int64, 0).UTC()
			run.CompletedAt = &t
		}
		out = append(out, run)
	}
	return out, nil
}
```

- [ ] **Step 5: Run tests + full suite**

```bash
cd backend && go test ./internal/infrastructure/repository/ -v -count=1
cd backend && go test ./... -count=1
```

Expected: all PASS.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/infrastructure/repository/schedule_repo.go backend/internal/infrastructure/repository/schedule_repo_test.go backend/internal/infrastructure/repository/job_run_repo.go backend/internal/infrastructure/repository/job_run_repo_test.go
git commit -m "Phase 2: add ScheduleRepository + JobRunRepository"
```

---

## Task 4: ScheduleService (CRUD + handler registry + executeJob + LoadAll)

**Files:**
- Create: `backend/internal/application/schedule_service.go`
- Create: `backend/internal/application/schedule_service_test.go`

The service owns the job lifecycle. It defines consumer-side ports (`ScheduleRepo`, `JobRunRepo`, `CronManager`) so it's fully testable with fakes. CRUD operations validate (name+kind via `domain.ValidateScheduledJob`, cron via `CronManager.Validate`), persist, then sync the cron manager. `executeJob(ctx, jobID)` is what the cron closure calls on each tick: it reloads the job, skips if missing/disabled, writes a `job_run(running)`, dispatches by kind to a registered handler, then finishes the run and calls `MarkRan`. Handlers are registered via `RegisterHandler` (so the orchestrator dependency is injected at wiring time, not imported here).

- [ ] **Step 1: Write failing test**

Create `backend/internal/application/schedule_service_test.go`:

```go
package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// --- fakes ---

type fakeScheduleRepo struct {
	store   map[string]domain.ScheduledJob
	counter int
	marked  map[string]bool
}

func newFakeScheduleRepo() *fakeScheduleRepo {
	return &fakeScheduleRepo{store: map[string]domain.ScheduledJob{}, marked: map[string]bool{}}
}
func (f *fakeScheduleRepo) Create(_ context.Context, job domain.ScheduledJob) (string, error) {
	f.counter++
	id := "s" + string(rune('0'+f.counter))
	job.ID = id
	f.store[id] = job
	return id, nil
}
func (f *fakeScheduleRepo) Get(_ context.Context, id string) (domain.ScheduledJob, error) {
	j, ok := f.store[id]
	if !ok {
		return domain.ScheduledJob{}, ErrScheduleNotFound
	}
	return j, nil
}
func (f *fakeScheduleRepo) List(_ context.Context) ([]domain.ScheduledJob, error) {
	out := make([]domain.ScheduledJob, 0, len(f.store))
	for _, j := range f.store {
		out = append(out, j)
	}
	return out, nil
}
func (f *fakeScheduleRepo) ListEnabled(_ context.Context) ([]domain.ScheduledJob, error) {
	out := []domain.ScheduledJob{}
	for _, j := range f.store {
		if j.Enabled {
			out = append(out, j)
		}
	}
	return out, nil
}
func (f *fakeScheduleRepo) Update(_ context.Context, job domain.ScheduledJob) error {
	if _, ok := f.store[job.ID]; !ok {
		return ErrScheduleNotFound
	}
	f.store[job.ID] = job
	return nil
}
func (f *fakeScheduleRepo) SetEnabled(_ context.Context, id string, enabled bool) error {
	j, ok := f.store[id]
	if !ok {
		return ErrScheduleNotFound
	}
	j.Enabled = enabled
	f.store[id] = j
	return nil
}
func (f *fakeScheduleRepo) MarkRan(_ context.Context, id string, _, _ int64) error {
	f.marked[id] = true
	return nil
}
func (f *fakeScheduleRepo) Delete(_ context.Context, id string) error {
	if _, ok := f.store[id]; !ok {
		return ErrScheduleNotFound
	}
	delete(f.store, id)
	return nil
}

type fakeJobRunRepo struct {
	created  []string
	finished map[string]domain.JobRunStatus
	counter  int
}

func newFakeJobRunRepo() *fakeJobRunRepo {
	return &fakeJobRunRepo{finished: map[string]domain.JobRunStatus{}}
}
func (f *fakeJobRunRepo) Create(_ context.Context, jobID string) (string, error) {
	f.counter++
	id := "jr" + string(rune('0'+f.counter))
	f.created = append(f.created, id)
	return id, nil
}
func (f *fakeJobRunRepo) Finish(_ context.Context, id string, status domain.JobRunStatus, _ string) error {
	f.finished[id] = status
	return nil
}

type fakeCron struct {
	scheduled   map[string]string // id -> expr
	unscheduled []string
	validateErr error
}

func newFakeCron() *fakeCron { return &fakeCron{scheduled: map[string]string{}} }
func (f *fakeCron) Schedule(id, expr string, _ func()) error {
	f.scheduled[id] = expr
	return nil
}
func (f *fakeCron) Unschedule(id string) { f.unscheduled = append(f.unscheduled, id) }
func (f *fakeCron) Validate(_ string) error { return f.validateErr }
func (f *fakeCron) NextRun(_ string) (time.Time, error) { return time.Unix(1717203600, 0), nil }

func newScheduleServiceForTest() (*ScheduleService, *fakeScheduleRepo, *fakeJobRunRepo, *fakeCron) {
	sched := newFakeScheduleRepo()
	runs := newFakeJobRunRepo()
	cronm := newFakeCron()
	svc := NewScheduleService(ScheduleServiceArgs{Schedules: sched, JobRuns: runs, Cron: cronm})
	return svc, sched, runs, cronm
}

func TestScheduleService_CreateValidatesAndSchedules(t *testing.T) {
	svc, _, _, cronm := newScheduleServiceForTest()
	ctx := context.Background()

	// blank name rejected
	if _, err := svc.Create(ctx, CreateScheduleCommand{Name: "", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *"}); err == nil {
		t.Fatal("expected blank-name error")
	}
	// bad kind rejected
	if _, err := svc.Create(ctx, CreateScheduleCommand{Name: "x", Kind: "bogus", CronExpr: "* * * * *"}); err == nil {
		t.Fatal("expected bad-kind error")
	}
	// bad cron rejected
	cronm.validateErr = errors.New("bad cron")
	if _, err := svc.Create(ctx, CreateScheduleCommand{Name: "x", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "nope"}); err == nil {
		t.Fatal("expected bad-cron error")
	}
	cronm.validateErr = nil

	id, err := svc.Create(ctx, CreateScheduleCommand{
		Name: "daily", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "0 16 * * *",
		Payload: json.RawMessage(`{"portfolio_id":"p1"}`), Enabled: true,
	})
	if err != nil {
		t.Fatalf("Create valid: %v", err)
	}
	// enabled job is registered with cron
	if cronm.scheduled[id] != "0 16 * * *" {
		t.Fatalf("expected cron scheduled for %s, got %v", id, cronm.scheduled)
	}
}

func TestScheduleService_CreateDisabledDoesNotSchedule(t *testing.T) {
	svc, _, _, cronm := newScheduleServiceForTest()
	id, err := svc.Create(context.Background(), CreateScheduleCommand{
		Name: "off", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: false,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, ok := cronm.scheduled[id]; ok {
		t.Fatal("disabled job must not be scheduled in cron")
	}
}

func TestScheduleService_EnableDisableSyncsCron(t *testing.T) {
	svc, _, _, cronm := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, CreateScheduleCommand{Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: false})

	if err := svc.Enable(ctx, id); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if _, ok := cronm.scheduled[id]; !ok {
		t.Fatal("enable should schedule the job")
	}
	if err := svc.Disable(ctx, id); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if len(cronm.unscheduled) == 0 || cronm.unscheduled[len(cronm.unscheduled)-1] != id {
		t.Fatalf("disable should unschedule the job, got %v", cronm.unscheduled)
	}
}

func TestScheduleService_DeleteUnschedules(t *testing.T) {
	svc, _, _, cronm := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, CreateScheduleCommand{Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true})
	if err := svc.Delete(ctx, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	found := false
	for _, u := range cronm.unscheduled {
		if u == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("delete should unschedule, got %v", cronm.unscheduled)
	}
}

func TestScheduleService_ExecuteJobDispatchesHandler(t *testing.T) {
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, CreateScheduleCommand{
		Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *",
		Payload: json.RawMessage(`{"portfolio_id":"p1"}`), Enabled: true,
	})

	var gotJob domain.ScheduledJob
	svc.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(_ context.Context, job domain.ScheduledJob) error {
		gotJob = job
		return nil
	})

	svc.executeJob(ctx, id)

	if gotJob.ID != id {
		t.Fatalf("handler did not receive the job, got %+v", gotJob)
	}
	if len(runs.created) != 1 {
		t.Fatalf("expected 1 job_run created, got %d", len(runs.created))
	}
	if runs.finished[runs.created[0]] != domain.JobRunStatusCompleted {
		t.Fatalf("expected job_run completed, got %v", runs.finished)
	}
}

func TestScheduleService_ExecuteJobHandlerErrorMarksFailed(t *testing.T) {
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, CreateScheduleCommand{
		Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true,
	})
	svc.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(_ context.Context, _ domain.ScheduledJob) error {
		return errors.New("handler boom")
	})

	svc.executeJob(ctx, id)

	if runs.finished[runs.created[0]] != domain.JobRunStatusFailed {
		t.Fatalf("expected job_run failed, got %v", runs.finished)
	}
}

func TestScheduleService_ExecuteJobSkipsDisabled(t *testing.T) {
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, CreateScheduleCommand{Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: false})
	svc.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(_ context.Context, _ domain.ScheduledJob) error { return nil })

	svc.executeJob(ctx, id)

	if len(runs.created) != 0 {
		t.Fatalf("expected no job_run for disabled job, got %d", len(runs.created))
	}
}

func TestScheduleService_LoadAllSchedulesEnabled(t *testing.T) {
	svc, _, _, cronm := newScheduleServiceForTest()
	ctx := context.Background()
	idOn, _ := svc.Create(ctx, CreateScheduleCommand{Name: "on", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true})
	// Clear what Create scheduled, to prove LoadAll re-schedules.
	cronm.scheduled = map[string]string{}

	if err := svc.LoadAll(ctx); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if _, ok := cronm.scheduled[idOn]; !ok {
		t.Fatalf("LoadAll should schedule enabled job %s, got %v", idOn, cronm.scheduled)
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/application/ -run TestScheduleService -v
```

Expected: FAIL (undefined symbols).

- [ ] **Step 3: Implement the service**

Create `backend/internal/application/schedule_service.go`:

```go
package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"
)

// ErrScheduleNotFound mirrors the repository's not-found at the application layer.
var ErrScheduleNotFound = errors.New("schedule not found")

// ScheduleRepo is the persistence port for scheduled jobs.
type ScheduleRepo interface {
	Create(ctx context.Context, job domain.ScheduledJob) (string, error)
	Get(ctx context.Context, id string) (domain.ScheduledJob, error)
	List(ctx context.Context) ([]domain.ScheduledJob, error)
	ListEnabled(ctx context.Context) ([]domain.ScheduledJob, error)
	Update(ctx context.Context, job domain.ScheduledJob) error
	SetEnabled(ctx context.Context, id string, enabled bool) error
	MarkRan(ctx context.Context, id string, lastRunAt, nextRunAt int64) error
	Delete(ctx context.Context, id string) error
}

// JobRunRepo records executions.
type JobRunRepo interface {
	Create(ctx context.Context, jobID string) (string, error)
	Finish(ctx context.Context, id string, status domain.JobRunStatus, log string) error
}

// CronManager is the scheduling port (the real scheduler.Manager satisfies it).
type CronManager interface {
	Schedule(id, expr string, fn func()) error
	Unschedule(id string)
	Validate(expr string) error
	NextRun(expr string) (time.Time, error)
}

// JobHandler executes one occurrence of a job kind.
type JobHandler func(ctx context.Context, job domain.ScheduledJob) error

type ScheduleServiceArgs struct {
	Schedules ScheduleRepo
	JobRuns   JobRunRepo
	Cron      CronManager
}

type ScheduleService struct {
	schedules ScheduleRepo
	jobRuns   JobRunRepo
	cron      CronManager
	handlers  map[domain.JobKind]JobHandler
}

func NewScheduleService(args ScheduleServiceArgs) *ScheduleService {
	return &ScheduleService{
		schedules: args.Schedules,
		jobRuns:   args.JobRuns,
		cron:      args.Cron,
		handlers:  make(map[domain.JobKind]JobHandler),
	}
}

// RegisterHandler wires a handler for a job kind. Called once per kind at startup.
func (s *ScheduleService) RegisterHandler(kind domain.JobKind, handler JobHandler) {
	s.handlers[kind] = handler
}

type CreateScheduleCommand struct {
	Name     string
	Kind     domain.JobKind
	CronExpr string
	Payload  json.RawMessage
	Enabled  bool
}

type UpdateScheduleCommand struct {
	Name     string
	Kind     domain.JobKind
	CronExpr string
	Payload  json.RawMessage
	Enabled  bool
}

func (s *ScheduleService) validate(name string, kind domain.JobKind, cronExpr string) error {
	if err := domain.ValidateScheduledJob(name, kind); err != nil {
		return err
	}
	if err := s.cron.Validate(cronExpr); err != nil {
		return fmt.Errorf("%w: %v", domain.ErrInvalidSchedule, err)
	}
	return nil
}

func (s *ScheduleService) Create(ctx context.Context, cmd CreateScheduleCommand) (string, error) {
	if err := s.validate(cmd.Name, cmd.Kind, cmd.CronExpr); err != nil {
		return "", err
	}
	id, err := s.schedules.Create(ctx, domain.ScheduledJob{
		Name: cmd.Name, Kind: cmd.Kind, CronExpr: cmd.CronExpr, Payload: cmd.Payload, Enabled: cmd.Enabled,
	})
	if err != nil {
		return "", err
	}
	if cmd.Enabled {
		if err := s.scheduleInCron(id, cmd.CronExpr); err != nil {
			return "", err
		}
	}
	return id, nil
}

func (s *ScheduleService) Get(ctx context.Context, id string) (domain.ScheduledJob, error) {
	return s.schedules.Get(ctx, id)
}

func (s *ScheduleService) List(ctx context.Context) ([]domain.ScheduledJob, error) {
	return s.schedules.List(ctx)
}

func (s *ScheduleService) Update(ctx context.Context, id string, cmd UpdateScheduleCommand) error {
	if err := s.validate(cmd.Name, cmd.Kind, cmd.CronExpr); err != nil {
		return err
	}
	if err := s.schedules.Update(ctx, domain.ScheduledJob{
		ID: id, Name: cmd.Name, Kind: cmd.Kind, CronExpr: cmd.CronExpr, Payload: cmd.Payload, Enabled: cmd.Enabled,
	}); err != nil {
		return err
	}
	// Re-sync cron: always unschedule, then (re)schedule only if enabled.
	s.cron.Unschedule(id)
	if cmd.Enabled {
		return s.scheduleInCron(id, cmd.CronExpr)
	}
	return nil
}

func (s *ScheduleService) Enable(ctx context.Context, id string) error {
	job, err := s.schedules.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := s.schedules.SetEnabled(ctx, id, true); err != nil {
		return err
	}
	return s.scheduleInCron(id, job.CronExpr)
}

func (s *ScheduleService) Disable(ctx context.Context, id string) error {
	if err := s.schedules.SetEnabled(ctx, id, false); err != nil {
		return err
	}
	s.cron.Unschedule(id)
	return nil
}

func (s *ScheduleService) Delete(ctx context.Context, id string) error {
	if err := s.schedules.Delete(ctx, id); err != nil {
		return err
	}
	s.cron.Unschedule(id)
	return nil
}

// LoadAll schedules every enabled job. Call once at startup before Start().
func (s *ScheduleService) LoadAll(ctx context.Context) error {
	jobs, err := s.schedules.ListEnabled(ctx)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if err := s.scheduleInCron(job.ID, job.CronExpr); err != nil {
			return err
		}
	}
	return nil
}

func (s *ScheduleService) scheduleInCron(id, expr string) error {
	return s.cron.Schedule(id, expr, func() {
		s.executeJob(context.Background(), id)
	})
}

// executeJob is invoked by the cron closure on each tick. It records a job_run,
// dispatches by kind to the registered handler, then finishes the run and updates
// the schedule's last/next run timestamps.
func (s *ScheduleService) executeJob(ctx context.Context, jobID string) {
	job, err := s.schedules.Get(ctx, jobID)
	if err != nil {
		return // job vanished; nothing to do
	}
	if !job.Enabled {
		return
	}

	runID, err := s.jobRuns.Create(ctx, jobID)
	if err != nil {
		return
	}

	handler, ok := s.handlers[job.Kind]
	if !ok {
		_ = s.jobRuns.Finish(ctx, runID, domain.JobRunStatusFailed, fmt.Sprintf("no handler for kind %q", job.Kind))
		return
	}

	status := domain.JobRunStatusCompleted
	log := "ok"
	if err := handler(ctx, job); err != nil {
		status = domain.JobRunStatusFailed
		log = err.Error()
	}
	_ = s.jobRuns.Finish(ctx, runID, status, log)

	lastRun := time.Now().Unix()
	nextRun := lastRun
	if next, err := s.cron.NextRun(job.CronExpr); err == nil {
		nextRun = next.Unix()
	}
	_ = s.schedules.MarkRan(ctx, jobID, lastRun, nextRun)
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
git add backend/internal/application/schedule_service.go backend/internal/application/schedule_service_test.go
git commit -m "Phase 2: add ScheduleService (CRUD + handler registry + executeJob + LoadAll)"
```

---

## Task 5: HTTP handlers + router + main.go wiring

**Files:**
- Create: `backend/internal/interfaces/http/handlers_schedule.go`
- Create: `backend/internal/interfaces/http/handlers_schedule_test.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/main.go`

- [ ] **Step 1: Implement handlers**

Create `backend/internal/interfaces/http/handlers_schedule.go`:

```go
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type ScheduleUseCase interface {
	Create(ctx context.Context, cmd application.CreateScheduleCommand) (string, error)
	Get(ctx context.Context, id string) (domain.ScheduledJob, error)
	List(ctx context.Context) ([]domain.ScheduledJob, error)
	Update(ctx context.Context, id string, cmd application.UpdateScheduleCommand) error
	Enable(ctx context.Context, id string) error
	Disable(ctx context.Context, id string) error
	Delete(ctx context.Context, id string) error
}

// JobRunReader reads execution history for a job.
type JobRunReader interface {
	ListByJob(ctx context.Context, jobID string, limit int) ([]domain.JobRun, error)
}

type ScheduleHandler struct {
	schedules ScheduleUseCase
	jobRuns   JobRunReader
}

func NewScheduleHandler(s ScheduleUseCase, j JobRunReader) ScheduleHandler {
	return ScheduleHandler{schedules: s, jobRuns: j}
}

type schedulePayload struct {
	Name     string          `json:"name"`
	Kind     string          `json:"kind"`
	CronExpr string          `json:"cron_expr"`
	Payload  json.RawMessage `json:"payload"`
	Enabled  bool            `json:"enabled"`
}

func (h ScheduleHandler) List(c *gin.Context) {
	jobs, err := h.schedules.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, jobs)
}

func (h ScheduleHandler) Create(c *gin.Context) {
	var req schedulePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	id, err := h.schedules.Create(c.Request.Context(), application.CreateScheduleCommand{
		Name: req.Name, Kind: domain.JobKind(req.Kind), CronExpr: req.CronExpr, Payload: req.Payload, Enabled: req.Enabled,
	})
	if err != nil {
		writeScheduleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h ScheduleHandler) Get(c *gin.Context) {
	job, err := h.schedules.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeScheduleError(c, err)
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h ScheduleHandler) Update(c *gin.Context) {
	var req schedulePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	err := h.schedules.Update(c.Request.Context(), c.Param("id"), application.UpdateScheduleCommand{
		Name: req.Name, Kind: domain.JobKind(req.Kind), CronExpr: req.CronExpr, Payload: req.Payload, Enabled: req.Enabled,
	})
	if err != nil {
		writeScheduleError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h ScheduleHandler) Enable(c *gin.Context) {
	if err := h.schedules.Enable(c.Request.Context(), c.Param("id")); err != nil {
		writeScheduleError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h ScheduleHandler) Disable(c *gin.Context) {
	if err := h.schedules.Disable(c.Request.Context(), c.Param("id")); err != nil {
		writeScheduleError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h ScheduleHandler) Delete(c *gin.Context) {
	if err := h.schedules.Delete(c.Request.Context(), c.Param("id")); err != nil {
		writeScheduleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h ScheduleHandler) ListRuns(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.jobRuns.ListByJob(c.Request.Context(), c.Param("id"), limit)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, runs)
}

// writeScheduleError maps not-found to 404, schedule validation to 400, else 500.
// The service passes the repository's ErrNotFound through unchanged (the
// application.ErrScheduleNotFound sentinel is only produced by test fakes), so
// both must map to 404 — mirroring writePortfolioError.
func writeScheduleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrScheduleNotFound), errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidSchedule):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}
```

- [ ] **Step 2: Wire routes in router.go**

Edit `backend/internal/interfaces/http/router.go`. Extend `RouterArgs`:

```go
type RouterArgs struct {
	PortfolioUseCase PortfolioUseCase
	SettingsUseCase  SettingsUseCase
	PortfolioHandler PortfolioHandler
	WatchlistHandler WatchlistHandler
	ScheduleHandler  ScheduleHandler
	AllowedOrigins   []string
}
```

Inside the `api := router.Group("/api")` block add:

```go
		api.GET("/schedules", args.ScheduleHandler.List)
		api.POST("/schedules", requireJSONContentType(), args.ScheduleHandler.Create)
		api.GET("/schedules/:id", args.ScheduleHandler.Get)
		api.PUT("/schedules/:id", requireJSONContentType(), args.ScheduleHandler.Update)
		api.DELETE("/schedules/:id", args.ScheduleHandler.Delete)
		api.POST("/schedules/:id/enable", args.ScheduleHandler.Enable)
		api.POST("/schedules/:id/disable", args.ScheduleHandler.Disable)
		api.GET("/schedules/:id/runs", args.ScheduleHandler.ListRuns)
```

All `/schedules/:id...` routes use the same param name `:id` — no Gin wildcard conflict.

- [ ] **Step 3: Write handler tests**

Create `backend/internal/interfaces/http/handlers_schedule_test.go`:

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

type fakeScheduleUC struct {
	created   application.CreateScheduleCommand
	createErr error
	getResult domain.ScheduledJob
	getErr    error
	enabled   string
	disabled  string
	deleted   string
}

func (f *fakeScheduleUC) Create(_ context.Context, cmd application.CreateScheduleCommand) (string, error) {
	f.created = cmd
	if f.createErr != nil {
		return "", f.createErr
	}
	return "sched-1", nil
}
func (f *fakeScheduleUC) Get(_ context.Context, _ string) (domain.ScheduledJob, error) {
	return f.getResult, f.getErr
}
func (f *fakeScheduleUC) List(_ context.Context) ([]domain.ScheduledJob, error) {
	return []domain.ScheduledJob{{ID: "s1", Name: "daily", Kind: domain.JobKindRunPortfolioAnalysis}}, nil
}
func (f *fakeScheduleUC) Update(_ context.Context, _ string, _ application.UpdateScheduleCommand) error {
	return nil
}
func (f *fakeScheduleUC) Enable(_ context.Context, id string) error  { f.enabled = id; return nil }
func (f *fakeScheduleUC) Disable(_ context.Context, id string) error { f.disabled = id; return nil }
func (f *fakeScheduleUC) Delete(_ context.Context, id string) error  { f.deleted = id; return nil }

type fakeJobRunReader struct {
	runs []domain.JobRun
}

func (f *fakeJobRunReader) ListByJob(_ context.Context, _ string, _ int) ([]domain.JobRun, error) {
	return f.runs, nil
}

func newScheduleRouter(t *testing.T, uc *fakeScheduleUC, jr *fakeJobRunReader) http.Handler {
	t.Helper()
	return NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		ScheduleHandler:  NewScheduleHandler(uc, jr),
		AllowedOrigins:   []string{"*"},
	})
}

func TestCreateSchedule(t *testing.T) {
	uc := &fakeScheduleUC{}
	r := newScheduleRouter(t, uc, &fakeJobRunReader{})

	body, _ := json.Marshal(map[string]any{
		"name": "daily", "kind": "run_portfolio_analysis", "cron_expr": "0 16 * * *",
		"payload": map[string]any{"portfolio_id": "p1"}, "enabled": true,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/schedules", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.created.Name != "daily" || uc.created.Kind != domain.JobKindRunPortfolioAnalysis || !uc.created.Enabled {
		t.Fatalf("create not forwarded: %+v", uc.created)
	}
}

func TestCreateScheduleInvalidCron(t *testing.T) {
	uc := &fakeScheduleUC{createErr: domain.ErrInvalidSchedule}
	r := newScheduleRouter(t, uc, &fakeJobRunReader{})

	body, _ := json.Marshal(map[string]any{"name": "x", "kind": "run_portfolio_analysis", "cron_expr": "nope", "enabled": true})
	req := httptest.NewRequest(http.MethodPost, "/api/schedules", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid schedule, got %d", rec.Code)
	}
}

func TestEnableDisableSchedule(t *testing.T) {
	uc := &fakeScheduleUC{}
	r := newScheduleRouter(t, uc, &fakeJobRunReader{})

	req := httptest.NewRequest(http.MethodPost, "/api/schedules/s1/enable", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || uc.enabled != "s1" {
		t.Fatalf("enable failed: code=%d enabled=%q", rec.Code, uc.enabled)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/schedules/s1/disable", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || uc.disabled != "s1" {
		t.Fatalf("disable failed: code=%d disabled=%q", rec.Code, uc.disabled)
	}
}

func TestListScheduleRuns(t *testing.T) {
	jr := &fakeJobRunReader{runs: []domain.JobRun{{ID: "jr1", JobID: "s1", Status: domain.JobRunStatusCompleted}}}
	r := newScheduleRouter(t, &fakeScheduleUC{}, jr)

	req := httptest.NewRequest(http.MethodGet, "/api/schedules/s1/runs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var runs []domain.JobRun
	json.Unmarshal(rec.Body.Bytes(), &runs)
	if len(runs) != 1 || runs[0].ID != "jr1" {
		t.Fatalf("unexpected runs: %+v", runs)
	}
}
```

**Note:** existing `router_test.go` and `handlers_portfolio_test.go` construct `RouterArgs` without `ScheduleHandler` — Go zero-values it to `ScheduleHandler{}` (nil interface fields), never invoked by their routes, so they keep compiling/passing.

- [ ] **Step 4: Run backend tests**

```bash
cd backend && go test ./internal/interfaces/http/ -v -count=1
cd backend && go test ./... -count=1
```

Expected: all PASS (incl. pre-existing router/portfolio/watchlist tests).

- [ ] **Step 5: Wire main.go**

Edit `backend/main.go`.

Add imports: `"market-backend/internal/infrastructure/scheduler"` and `"encoding/json"` (for the handler closure).

After the `orchestrator := application.NewAnalysisOrchestrator(...)` block and before `router := httpapi.NewRouter(...)`, add:

```go
	cronManager := scheduler.NewManager()
	scheduleRepo := repository.NewScheduleRepository(conn)
	jobRunRepo := repository.NewJobRunRepository(conn)
	scheduleService := application.NewScheduleService(application.ScheduleServiceArgs{
		Schedules: scheduleRepo,
		JobRuns:   jobRunRepo,
		Cron:      cronManager,
	})
	scheduleService.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(ctx context.Context, job domain.ScheduledJob) error {
		var p domain.RunPortfolioAnalysisPayload
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return fmt.Errorf("bad payload: %w", err)
		}
		if p.PortfolioID == "" {
			return fmt.Errorf("payload missing portfolio_id")
		}
		_, err := orchestrator.RunAndPersist(ctx, p.PortfolioID, domain.TriggeredByScheduled)
		return err
	})
	if err := scheduleService.LoadAll(context.Background()); err != nil {
		log.Fatalf("scheduler load: %v", err)
	}
	cronManager.Start()
```

Add the new imports to the import block: `"market-backend/internal/domain"`, `"encoding/json"`, `"fmt"`, `"market-backend/internal/infrastructure/scheduler"` (some may already be present — check; `domain`/`fmt`/`json` may need adding).

Change the `NewRouter` call to include the schedule handler:

```go
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: portfolioService,
		SettingsUseCase:  settingsService,
		PortfolioHandler: httpapi.NewPortfolioHandler(portfolioMgmt, orchestrator, runRepo),
		WatchlistHandler: httpapi.NewWatchlistHandler(watchlistService),
		ScheduleHandler:  httpapi.NewScheduleHandler(scheduleService, jobRunRepo),
		AllowedOrigins:   allowedOrigins,
	})
```

In the shutdown sequence, stop the cron BEFORE the deferred `conn.Close()` runs. After `server.Shutdown(ctx)` (and its error check) add:

```go
	cronManager.Stop()
```

(`cronManager.Stop()` halts the scheduler; in-flight job goroutines are abandoned on process exit, acceptable for a local single-user tool.)

**Type check:** `scheduleService` satisfies `httpapi.ScheduleUseCase` (Create/Get/List/Update/Enable/Disable/Delete); `jobRunRepo` (`*repository.JobRunRepository`) satisfies `httpapi.JobRunReader` (ListByJob); `cronManager` (`*scheduler.Manager`) satisfies `application.CronManager` (Schedule/Unschedule/Validate/NextRun).

- [ ] **Step 6: Build + smoke test schedule CRUD (no timing yet)**

```bash
cd backend && go build -o /tmp/market-p2 . && echo build-ok
rm -f /tmp/p2.db /tmp/p2.db-wal /tmp/p2.db-shm
DB_PATH=/tmp/p2.db /tmp/market-p2 >/tmp/p2.log 2>&1 &
SRV=$!
sleep 2
# create a portfolio to target
PID=$(curl -sS -X POST http://localhost:8000/api/portfolios -H 'Content-Type: application/json' -d '{"name":"Sched","holdings":[{"code":"AAPL","amount":100}]}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "portfolio=$PID"
# create a schedule (disabled, daily) targeting it
SID=$(curl -sS -X POST http://localhost:8000/api/schedules -H 'Content-Type: application/json' -d "{\"name\":\"daily\",\"kind\":\"run_portfolio_analysis\",\"cron_expr\":\"0 16 * * *\",\"payload\":{\"portfolio_id\":\"$PID\"},\"enabled\":false}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "schedule=$SID"
echo "--- list schedules ---"; curl -sS http://localhost:8000/api/schedules
echo; echo "--- invalid cron (expect 400) ---"; curl -sS -o /dev/null -w '%{http_code}\n' -X POST http://localhost:8000/api/schedules -H 'Content-Type: application/json' -d '{"name":"bad","kind":"run_portfolio_analysis","cron_expr":"not a cron","enabled":true}'
echo "--- enable (expect 200) ---"; curl -sS -o /dev/null -w '%{http_code}\n' -X POST http://localhost:8000/api/schedules/$SID/enable
echo "--- runs (expect []) ---"; curl -sS http://localhost:8000/api/schedules/$SID/runs
echo; echo "--- delete (expect 204) ---"; curl -sS -o /dev/null -w '%{http_code}\n' -X DELETE http://localhost:8000/api/schedules/$SID
kill $SRV 2>/dev/null; wait $SRV 2>/dev/null
lsof -ti tcp:8000 >/dev/null 2>&1 && echo "PORT STILL OPEN" || echo "port clear"
rm -f /tmp/p2.db /tmp/p2.db-wal /tmp/p2.db-shm /tmp/market-p2
```

Expected: portfolio + schedule created; list shows the schedule; invalid cron → 400; enable → 200; runs → `[]`; delete → 204; port clear.

- [ ] **Step 7: Commit**

```bash
git add backend/internal/interfaces/http/handlers_schedule.go backend/internal/interfaces/http/handlers_schedule_test.go backend/internal/interfaces/http/router.go backend/main.go
git commit -m "Phase 2: wire scheduler HTTP endpoints + cron lifecycle in main"
```

---

## Task 6: Frontend — schedule API client + pages + nav + routes

**Files:**
- Create: `frontend/src/lib/schedule-api.ts`
- Create: `frontend/src/lib/schedule-api.test.ts`
- Create: `frontend/src/pages/SchedulesPage.tsx`
- Create: `frontend/src/pages/ScheduleFormPage.tsx`
- Create: `frontend/src/pages/ScheduleDetailPage.tsx`
- Create: `frontend/src/pages/SchedulesPage.test.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`
- Modify: `frontend/src/router.tsx`

- [ ] **Step 1: schedule-api.ts**

Create `frontend/src/lib/schedule-api.ts`:

```ts
import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export type JobKind = 'run_portfolio_analysis'

export type ScheduledJob = {
  id: string
  name: string
  kind: JobKind
  cron_expr: string
  payload: { portfolio_id?: string } | Record<string, unknown>
  enabled: boolean
  last_run_at?: string
  next_run_at?: string
  created_at: string
  updated_at: string
}

export type ScheduleInput = {
  name: string
  kind: JobKind
  cron_expr: string
  payload: Record<string, unknown>
  enabled: boolean
}

export type JobRun = {
  id: string
  job_id: string
  started_at: string
  completed_at?: string
  status: 'running' | 'completed' | 'failed'
  log: string
}

export async function listSchedules(): Promise<ScheduledJob[]> {
  return (await client.get<ScheduledJob[]>('/schedules')).data
}
export async function getSchedule(id: string): Promise<ScheduledJob> {
  return (await client.get<ScheduledJob>(`/schedules/${id}`)).data
}
export async function createSchedule(input: ScheduleInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>('/schedules', input)).data
}
export async function updateSchedule(id: string, input: ScheduleInput): Promise<void> {
  await client.put(`/schedules/${id}`, input)
}
export async function deleteSchedule(id: string): Promise<void> {
  await client.delete(`/schedules/${id}`)
}
export async function enableSchedule(id: string): Promise<void> {
  await client.post(`/schedules/${id}/enable`)
}
export async function disableSchedule(id: string): Promise<void> {
  await client.post(`/schedules/${id}/disable`)
}
export async function listJobRuns(id: string, limit = 10): Promise<JobRun[]> {
  return (await client.get<JobRun[]>(`/schedules/${id}/runs`, { params: { limit } })).data
}

export const CRON_PRESETS: { label: string; value: string }[] = [
  { label: '每分钟', value: '* * * * *' },
  { label: '每小时', value: '0 * * * *' },
  { label: '每日 16:00', value: '0 16 * * *' },
  { label: '每周一 9:00', value: '0 9 * * 1' },
]
```

- [ ] **Step 2: schedule-api.test.ts**

Create `frontend/src/lib/schedule-api.test.ts`:

```ts
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('schedule-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('listSchedules GETs /schedules', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: [{ id: 's1', name: 'daily' }] })
    const { listSchedules } = await import('./schedule-api')
    const result = await listSchedules()
    expect(result[0].id).toBe('s1')
    expect(mockedAxios.get).toHaveBeenCalledWith('/schedules')
  })

  it('createSchedule POSTs the input', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'new' } })
    const { createSchedule } = await import('./schedule-api')
    const res = await createSchedule({
      name: 'daily', kind: 'run_portfolio_analysis', cron_expr: '0 16 * * *',
      payload: { portfolio_id: 'p1' }, enabled: true,
    })
    expect(res.id).toBe('new')
    expect(mockedAxios.post).toHaveBeenCalledWith('/schedules', expect.objectContaining({ name: 'daily' }))
  })

  it('enableSchedule POSTs the enable endpoint', async () => {
    mockedAxios.post.mockResolvedValueOnce({})
    const { enableSchedule } = await import('./schedule-api')
    await enableSchedule('s1')
    expect(mockedAxios.post).toHaveBeenCalledWith('/schedules/s1/enable')
  })
})
```

- [ ] **Step 3: SchedulesPage.tsx (list + toggle + delete)**

Create `frontend/src/pages/SchedulesPage.tsx`:

```tsx
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  deleteSchedule,
  disableSchedule,
  enableSchedule,
  listSchedules,
} from '@/lib/schedule-api'

export function SchedulesPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError } = useQuery({ queryKey: ['schedules'], queryFn: listSchedules })

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['schedules'] })
  const toggle = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      enabled ? disableSchedule(id) : enableSchedule(id),
    onSuccess: invalidate,
  })
  const del = useMutation({ mutationFn: (id: string) => deleteSchedule(id), onSuccess: invalidate })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">调度</h1>
        <Button asChild>
          <Link to="/schedules/new">
            <Plus className="h-4 w-4" /> 新建调度
          </Link>
        </Button>
      </div>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {isError && <p className="text-sm text-red-600">加载失败</p>}

      {data && data.length === 0 && (
        <Card>
          <CardContent className="flex flex-col items-center gap-3 py-12 text-center text-slate-500">
            <CalendarClock className="h-8 w-8" />
            <p>还没有调度任务。点击「新建调度」创建定时分析。</p>
          </CardContent>
        </Card>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((s) => (
          <Card key={s.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle>
                <Link to={`/schedules/${s.id}`} className="hover:underline">{s.name}</Link>
              </CardTitle>
              <Button variant="ghost" size="icon" onClick={() => del.mutate(s.id)}>
                <Trash2 className="h-4 w-4" />
              </Button>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <p className="text-slate-500">
                <code className="rounded bg-slate-100 px-1">{s.cron_expr}</code>
              </p>
              <p className="text-xs text-slate-400">
                {s.last_run_at ? `上次运行 ${new Date(s.last_run_at).toLocaleString()}` : '尚未运行'}
              </p>
              <Button
                variant={s.enabled ? 'secondary' : 'outline'}
                size="sm"
                onClick={() => toggle.mutate({ id: s.id, enabled: s.enabled })}
              >
                {s.enabled ? '已启用 · 点击停用' : '已停用 · 点击启用'}
              </Button>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
```

- [ ] **Step 4: ScheduleFormPage.tsx (create + edit)**

Create `frontend/src/pages/ScheduleFormPage.tsx`. Follow the Phase 1 form pattern (prop-driven inner form + key-reset for edit, NO useEffect+setState):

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
  CRON_PRESETS,
  createSchedule,
  getSchedule,
  updateSchedule,
  type ScheduledJob,
} from '@/lib/schedule-api'

type FormProps = {
  initial?: ScheduledJob
  onDone: (id: string) => void
}

function ScheduleForm({ initial, onDone }: FormProps) {
  const isEdit = !!initial
  const [name, setName] = useState(initial?.name ?? '')
  const [cronExpr, setCronExpr] = useState(initial?.cron_expr ?? '0 16 * * *')
  const [portfolioId, setPortfolioId] = useState(
    (initial?.payload as { portfolio_id?: string })?.portfolio_id ?? '',
  )
  const [enabled, setEnabled] = useState(initial?.enabled ?? true)
  const [error, setError] = useState('')

  const { data: portfolios } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })

  const mutation = useMutation({
    mutationFn: async () => {
      if (!name.trim()) throw new Error('请填写名称')
      if (!portfolioId) throw new Error('请选择组合')
      const input = {
        name: name.trim(),
        kind: 'run_portfolio_analysis' as const,
        cron_expr: cronExpr.trim(),
        payload: { portfolio_id: portfolioId },
        enabled,
      }
      if (isEdit) {
        await updateSchedule(initial!.id, input)
        return initial!.id
      }
      return (await createSchedule(input)).id
    },
    onSuccess: onDone,
    onError: (err) => setError(err instanceof Error ? err.message : '保存失败'),
  })

  return (
    <Card className="max-w-2xl">
      <CardHeader>
        <CardTitle>{isEdit ? '编辑调度' : '新建调度'}</CardTitle>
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
            <Label htmlFor="portfolio">目标组合</Label>
            <select
              id="portfolio"
              className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
              value={portfolioId}
              onChange={(e) => setPortfolioId(e.target.value)}
            >
              <option value="">— 选择组合 —</option>
              {portfolios?.map((p) => (
                <option key={p.id} value={p.id}>{p.name}</option>
              ))}
            </select>
          </div>

          <div className="space-y-2">
            <Label htmlFor="cron">Cron 表达式</Label>
            <Input id="cron" value={cronExpr} onChange={(e) => setCronExpr(e.target.value)} />
            <div className="flex flex-wrap gap-2">
              {CRON_PRESETS.map((preset) => (
                <Button
                  key={preset.value}
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setCronExpr(preset.value)}
                >
                  {preset.label}
                </Button>
              ))}
            </div>
          </div>

          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
            启用
          </label>

          {error && <p className="text-sm text-red-600">{error}</p>}

          <div className="flex gap-3">
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : '保存'}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}

export function ScheduleFormPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const isEdit = !!id

  const { data: existing, isLoading } = useQuery({
    queryKey: ['schedule', id],
    queryFn: () => getSchedule(id!),
    enabled: isEdit,
  })

  const onDone = (savedId: string) => {
    queryClient.invalidateQueries({ queryKey: ['schedules'] })
    queryClient.invalidateQueries({ queryKey: ['schedule', savedId] })
    navigate(`/schedules/${savedId}`)
  }

  if (isEdit && isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  // key forces a fresh form instance once `existing` arrives (no useEffect needed)
  return <ScheduleForm key={existing?.id ?? 'new'} initial={existing} onDone={onDone} />
}
```

- [ ] **Step 5: ScheduleDetailPage.tsx**

Create `frontend/src/pages/ScheduleDetailPage.tsx`:

```tsx
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { deleteSchedule, getSchedule, listJobRuns } from '@/lib/schedule-api'

const statusLabels: Record<string, string> = { running: '进行中', completed: '完成', failed: '失败' }

export function ScheduleDetailPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const { data: job, isLoading, isError } = useQuery({
    queryKey: ['schedule', id],
    queryFn: () => getSchedule(id!),
    enabled: !!id,
  })
  const { data: runs } = useQuery({
    queryKey: ['jobRuns', id],
    queryFn: () => listJobRuns(id!, 10),
    enabled: !!id,
    refetchInterval: 5000,
  })

  const del = useMutation({
    mutationFn: () => deleteSchedule(id!),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['schedules'] })
      navigate('/schedules')
    },
  })

  if (isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  if (isError || !job) return <p className="text-sm text-red-600">加载失败</p>

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-bold text-slate-950">{job.name}</h1>
        <div className="flex gap-2">
          <Button asChild variant="outline"><Link to={`/schedules/${id}/edit`}>编辑</Link></Button>
          <Button asChild variant="outline"><Link to="/schedules">返回</Link></Button>
          <Button variant="destructive" onClick={() => { if (confirm('确认删除该调度？')) del.mutate() }}>删除</Button>
        </div>
      </div>

      <Card>
        <CardHeader><CardTitle>配置</CardTitle></CardHeader>
        <CardContent className="space-y-1 text-sm">
          <p>类型：{job.kind}</p>
          <p>Cron：<code className="rounded bg-slate-100 px-1">{job.cron_expr}</code></p>
          <p>状态：{job.enabled ? '已启用' : '已停用'}</p>
          <p>上次运行：{job.last_run_at ? new Date(job.last_run_at).toLocaleString() : '—'}</p>
          <p>下次运行：{job.next_run_at ? new Date(job.next_run_at).toLocaleString() : '—'}</p>
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle>最近运行</CardTitle></CardHeader>
        <CardContent>
          {runs && runs.length === 0 && <p className="text-sm text-slate-500">尚无运行记录。</p>}
          <table className="w-full text-sm">
            <tbody>
              {runs?.map((run) => (
                <tr key={run.id} className="border-t border-slate-100">
                  <td className="py-1.5">{new Date(run.started_at).toLocaleString()}</td>
                  <td className="py-1.5">{statusLabels[run.status] ?? run.status}</td>
                  <td className="py-1.5 text-slate-500">{run.log}</td>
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

- [ ] **Step 6: Add nav item + routes**

Edit `frontend/src/layouts/AppLayout.tsx` — add `CalendarClock` to the lucide import and a nav entry (place 调度 after 观察名单):

```tsx
import { Briefcase, CalendarClock, Eye, Settings as SettingsIcon, TrendingUp } from 'lucide-react'
```
```tsx
const navItems = [
  { to: '/', label: '快速分析', icon: TrendingUp },
  { to: '/portfolios', label: '组合', icon: Briefcase },
  { to: '/watchlists', label: '观察名单', icon: Eye },
  { to: '/schedules', label: '调度', icon: CalendarClock },
  { to: '/settings', label: '设置', icon: SettingsIcon },
]
```

Edit `frontend/src/router.tsx` — add imports and routes (place after the watchlists route, before settings):

```tsx
import { SchedulesPage } from '@/pages/SchedulesPage'
import { ScheduleFormPage } from '@/pages/ScheduleFormPage'
import { ScheduleDetailPage } from '@/pages/ScheduleDetailPage'
```
```tsx
      { path: 'schedules', element: <SchedulesPage /> },
      { path: 'schedules/new', element: <ScheduleFormPage /> },
      { path: 'schedules/:id', element: <ScheduleDetailPage /> },
      { path: 'schedules/:id/edit', element: <ScheduleFormPage /> },
```

- [ ] **Step 7: SchedulesPage smoke test**

Create `frontend/src/pages/SchedulesPage.test.tsx`:

```tsx
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { SchedulesPage } from './SchedulesPage'

vi.mock('@/lib/schedule-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/schedule-api')>('@/lib/schedule-api')
  return {
    ...actual,
    listSchedules: vi.fn(),
    enableSchedule: vi.fn(),
    disableSchedule: vi.fn(),
    deleteSchedule: vi.fn(),
  }
})
import { listSchedules } from '@/lib/schedule-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <SchedulesPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('SchedulesPage', () => {
  beforeEach(() => {
    vi.mocked(listSchedules).mockResolvedValue([
      {
        id: 's1', name: 'daily', kind: 'run_portfolio_analysis', cron_expr: '0 16 * * *',
        payload: { portfolio_id: 'p1' }, enabled: true, created_at: '', updated_at: '',
      },
    ])
  })
  afterEach(() => cleanup())

  it('renders schedule cards with cron expr', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('daily')).toBeInTheDocument())
    expect(screen.getByText('0 16 * * *')).toBeInTheDocument()
  })

  it('shows the enabled toggle label', async () => {
    renderPage()
    await waitFor(() => screen.getByText('daily'))
    expect(screen.getByText(/已启用/)).toBeInTheDocument()
  })
})
```

- [ ] **Step 8: Build + test + lint**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```

Expected: all PASS.

- [ ] **Step 9: Commit**

```bash
git add frontend/src/lib/schedule-api.ts frontend/src/lib/schedule-api.test.ts frontend/src/pages/SchedulesPage.tsx frontend/src/pages/ScheduleFormPage.tsx frontend/src/pages/ScheduleDetailPage.tsx frontend/src/pages/SchedulesPage.test.tsx frontend/src/layouts/AppLayout.tsx frontend/src/router.tsx
git commit -m "Phase 2: schedules pages (list/form/detail) + nav + routes + api client"
```

---

## Task 7: Timing verification + README

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Full test sweeps**

```bash
cd backend && go test ./... -count=1
cd frontend && npm run test -- --run && npm run lint && npm run build
```

Expected: all PASS.

- [ ] **Step 2: Timing smoke — a "every minute" job actually fires**

This proves the cron actually executes scheduled jobs end-to-end. Because triggering the analysis handler needs no real AI key to prove the *scheduling* works — the orchestrator will create an `analysis_run` and mark it `failed` (no key), AND a `job_run` will be recorded — we just verify rows appear.

```bash
cd backend && go build -o /tmp/market-p2 . && echo build-ok
rm -f /tmp/p2.db /tmp/p2.db-wal /tmp/p2.db-shm
DB_PATH=/tmp/p2.db /tmp/market-p2 >/tmp/p2.log 2>&1 &
SRV=$!
sleep 2
PID=$(curl -sS -X POST http://localhost:8000/api/portfolios -H 'Content-Type: application/json' -d '{"name":"Sched","holdings":[{"code":"AAPL","amount":100}]}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
SID=$(curl -sS -X POST http://localhost:8000/api/schedules -H 'Content-Type: application/json' -d "{\"name\":\"everymin\",\"kind\":\"run_portfolio_analysis\",\"cron_expr\":\"* * * * *\",\"payload\":{\"portfolio_id\":\"$PID\"},\"enabled\":true}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "portfolio=$PID schedule=$SID; waiting up to 75s for the minute boundary…"
# Wait for the next minute tick (cron fires at the top of each minute).
for i in $(seq 1 75); do
  sleep 1
  N=$(curl -sS "http://localhost:8000/api/schedules/$SID/runs" | python3 -c 'import sys,json;print(len(json.load(sys.stdin)))')
  if [ "$N" -ge 1 ]; then echo "job_run appeared after ${i}s"; break; fi
done
echo "--- job runs ---"; curl -sS "http://localhost:8000/api/schedules/$SID/runs"
echo; echo "--- analysis runs for portfolio (triggered_by should include 'scheduled') ---"; curl -sS "http://localhost:8000/api/portfolios/$PID/runs"
echo; echo "--- restart persistence check: kill, restart, confirm schedule still loaded ---"
kill $SRV 2>/dev/null; wait $SRV 2>/dev/null
DB_PATH=/tmp/p2.db /tmp/market-p2 >/tmp/p2b.log 2>&1 &
SRV=$!
sleep 2
echo "schedules after restart:"; curl -sS http://localhost:8000/api/schedules | python3 -c 'import sys,json; d=json.load(sys.stdin); print(f"count={len(d)} enabled={d[0][\"enabled\"] if d else None}")'
kill $SRV 2>/dev/null; wait $SRV 2>/dev/null
lsof -ti tcp:8000 >/dev/null 2>&1 && echo "PORT STILL OPEN" || echo "port clear"
rm -f /tmp/p2.db /tmp/p2.db-wal /tmp/p2.db-shm /tmp/market-p2
```

Expected:
- A `job_run` appears within ~75s (at the next minute boundary), status `completed` or `failed` (failed if no AI key — that's fine; the schedule fired).
- The portfolio's `analysis_run` list gains a row with `triggered_by: "scheduled"`.
- After restart, the schedule is still present and `enabled: true` (proves `LoadAll` reloads from DB).
- Port clear, no zombie.

**If no AI key is configured**, the `job_run` will be `failed` with log `invalid ai config: api_key is required`, and the `analysis_run` will be `failed` with the same — this still PROVES the scheduler fired and the orchestrator ran. Note this in the report. If a real key is available via `/settings`, the run will be `completed`.

- [ ] **Step 3: Update README**

Append to `README.md` after the "## 组合与历史 (Phase 1)" section:

```markdown
## 定时调度 (Phase 2)

- 支持为组合创建「定时分析」任务：用 cron 表达式（如每日 16:00 `0 16 * * *`）让后端自动触发分析。
- 调度由后端进程内的 cron 调度器驱动（`robfig/cron`）。后端启动时自动加载所有已启用的任务；关闭时停止调度。
- 每次执行记录一条 `job_run`；分析类任务会产生一条 `triggered_by=scheduled` 的 `analysis_run`，可在组合历史中回看。
- 新增接口：`/api/schedules`（CRUD）、`/api/schedules/:id/enable`、`/api/schedules/:id/disable`、`/api/schedules/:id/runs`。
- 注意：调度依赖后端进程常驻；进程未运行期间的任务不会补跑（单用户本地工具的固有限制）。
```

- [ ] **Step 4: Final commit**

```bash
git add README.md
git commit -m "Phase 2: README (scheduler)"
```

- [ ] **Step 5: Verify Phase 2 history**

```bash
git log --oneline | head -10
git status --short
```

Expected: ~7 Phase 2 commits; the original pre-existing M/?? files (NOT in our scope) remain untouched.

---

## Self-Review Notes

- **Spec coverage:** Every Phase 2 deliverable from `2026-05-28-enterprise-features-design.md` is covered: `scheduled_job`/`job_run` tables (Task 1), `scheduler.Manager` wrapping robfig/cron (Task 2), repos (Task 3), `ScheduleService` with CRUD + `run_portfolio_analysis` handler + `LoadAll` (Task 4), HTTP endpoints incl. enable/disable + runs + cron lifecycle in main (Task 5), `/schedules` list/form/detail with cron presets (Task 6), and the restart-persistence + every-minute timing verification (Task 7).
- **No placeholders:** every code block is complete.
- **Type consistency:** `application.CronManager` (Schedule/Unschedule/Validate/NextRun) ← `*scheduler.Manager`; `application.ScheduleRepo`/`JobRunRepo` ← the concrete repos; `httpapi.ScheduleUseCase` ← `*ScheduleService`; `httpapi.JobRunReader` ← `*repository.JobRunRepository`. The handler closure in `main.go` decodes `domain.RunPortfolioAnalysisPayload` and calls `orchestrator.RunAndPersist(..., domain.TriggeredByScheduled)`.
- **Decoupling:** the scheduler package imports only robfig/cron; the schedule service imports neither robfig/cron nor the orchestrator (handler injected at wiring time). The orchestrator dependency lives only in `main.go`.
- **Existing contracts preserved:** `RouterArgs` extended additively; existing router/portfolio/watchlist tests keep compiling. `PortfolioService`, `AnalysisOrchestrator`, and all Phase 0/1 routes unchanged.
- **Known limitation (documented):** in-process scheduler does not catch up missed runs while the process is down; in-flight jobs are abandoned on shutdown. Acceptable for a single-user local tool; noted in README and main.go comment.
