# Phase 5: Report System Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Let the user define report templates (which portfolios, which sections, which output format) and generate downloadable reports — Markdown, HTML, or XLSX — either on demand or on a schedule, optionally emailed as an attachment. A report aggregates portfolio holdings, the latest AI analysis summary, performance metrics (Phase 4), and recent alert events (Phase 3).

**Architecture / key decisions:**
- **Scheduling reuses the Phase 2 scheduler.** A new `generate_report` job kind (payload `{template_id}`) calls `ReportService.Render`. The schedule form is enhanced to pick the job kind + the right payload target. Report templates do NOT carry their own cron — `scheduled_job` + `job_run` already track that.
- **`reportgen` package depends ONLY on `domain`.** It defines its own plain `ReportData` struct; `ReportService` (application layer) builds `ReportData` from `domain` types + `application.Performance`, mapping numbers in. This avoids an `application ↔ reportgen` import cycle.
- **Email-with-attachment** is a new `notifier.ReportMailer` (separate from Phase 3's notification `SMTPChannel`, which sends bodies without attachments). It reads SMTP config from settings and sends to the template's explicit recipients with the rendered file attached.
- **Files** are written to `./data/reports/{template_id}/{run_id}.{ext}`. Download is by `report_run` id → stored `file_path` (no user-supplied paths → no traversal risk).
- 4 toggleable sections: `portfolio_overview` (holdings table), `ai_summary` (latest completed run's report markdown), `performance` (cum return / max drawdown / value series), `alerts` (recent events).

**Tech Stack:** Go 1.25, github.com/xuri/excelize/v2 (XLSX), wneessen/go-mail (attachment), sqlx, modernc.org/sqlite, robfig/cron; React 19, react-router-dom 6, @tanstack/react-query 5, shadcn/ui.

---

## Current State (Phase 0-4 baseline — what exists)

- **DB/migrations** (`backend/internal/infrastructure/db`): `Open`, `Migrate` (embed `migrations/*.sql`, lexical, per-migration tx, idempotent). `001`–`004` exist. `PRAGMA foreign_keys` ON.
- **Repository pattern**: `repository/errors.go` exports `ErrNotFound`; repos = `New<X>Repository(conn *sqlx.DB)`, ctx methods, `fmt.Errorf("...: %w")`, `uuid.NewString()`, Unix-seconds INTEGER, JSON-in-TEXT, `sql.NullInt64` for nullables, `orEmptySlice` helper exists.
- **analysis_run_repo**: `Create/Complete/Fail/Get/ListByPortfolio/Delete/ListCompletedHoldings`. `Get(id)` returns full `domain.AnalysisRun` (Report, Holdings, Summary, etc). **Task 2 ADDS `GetLatestCompleted(portfolioID)`.** Completed status = `domain.RunStatusCompleted`.
- **portfolio_repo**: `Get(id) domain.Portfolio` (with Holdings), `List`.
- **alert_repo**: `ListEventsByPortfolio(ctx, portfolioID, limit) []domain.AlertEvent`.
- **PerformanceService** (Phase 4, `application/performance_service.go`): `Series(ctx, portfolioID, rng) (Performance, error)`. `Performance{Points []PerfPoint{T,Value,CumulativeReturnPct,DrawdownPct}, CumulativeReturnPct, MaxDrawdownPct, StartValue, EndValue, Count}`.
- **DashboardService** (Phase 4, `application/dashboard_service.go`): `GetOverview() Overview`. `Overview` has portfolio/notification/alert/schedule fields. **Task 5 ADDS a `RecentReports` field + `DashReportReader` port.** Constructed via `DashboardServiceArgs`.
- **Scheduler** (Phase 2/3): `domain.JobKind` = `run_portfolio_analysis` | `evaluate_alerts` (+`.Valid()`). `ScheduleService.RegisterHandler(kind, fn)`; `main.go` registers handlers via closures decoding payload. `domain.RunPortfolioAnalysisPayload{PortfolioID}`. **Task 1 ADDS `JobKindGenerateReport` + `GenerateReportPayload{TemplateID}`.**
- **SMTP** (Phase 3/4): `domain.SMTPConfig{Host,Port,Username,Password,From,To,Enabled}` + `.Ready()`. `SettingsService.GetSMTPConfig(ctx)`. `notifier.SMTPConfigSource` interface (`GetSMTPConfig`). `notifier.SMTPChannel` (notification bodies, no attachment; injectable `send sendFunc`). go-mail v0.6.2: `mail.NewMsg()`, `m.From/To/Subject`, `m.SetBodyString(mail.TypeTextPlain, s)`, `m.AttachFile(path)`, `mail.NewClient(host, mail.WithPort, mail.WithTimeout, mail.WithSMTPAuth(mail.SMTPAuthPlain), mail.WithUsername, mail.WithPassword)`, `client.DialAndSend(m)`.
- **HTTP** (`router.go`): `RouterArgs{PortfolioUseCase, SettingsUseCase, PortfolioHandler, WatchlistHandler, ScheduleHandler, AlertHandler, NotificationHandler, PerformanceHandler, DashboardHandler, AllowedOrigins}`. `writeError(c, status, code, msg)`; `parseLimit`; `requireJSONContentType()`. CORS GET/POST/PUT/DELETE/OPTIONS.
- **main.go**: builds DB + all repos/services; `DB_PATH` env (default `./data/app.db`); graceful shutdown closes DB after cron stop. `data/` is gitignored.
- **Frontend**: `router.tsx` — `/`=DashboardPage, `/quick-analyze`, `/portfolios*`, `/watchlists`, `/schedules*`, `/alerts*`, `/alert-events`, `/notifications`, `/settings`. `layouts/AppLayout.tsx` navItems: 仪表盘/快速分析/组合/观察名单/调度/告警/设置 + NotificationBell. `lib/*-api.ts` use `axios.create({baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api'})`. `lib/schedule-api.ts` `JobKind = 'run_portfolio_analysis'` (Task 8 widens). `pages/ScheduleFormPage.tsx` hardcodes `kind:'run_portfolio_analysis'` + a portfolio `<select>` (Task 8 generalizes). `components/ui/` (button/input/label/card). `pages/DashboardPage.tsx` renders overview cards. **Lint `react-hooks/set-state-in-effect` enforced** — seed state from props + `key`-reset; form pages use the inner-form + `key={existing?.id ?? 'new'}` pattern. Tests: `vi.mock` api, `MemoryRouter`, `afterEach(cleanup)`.

**Working tree CLEAN** (HEAD `635567e`, pushed). Every task `git add`s only its own files explicitly — NEVER `git add -A` / `git add .` / `git add backend` / `git add frontend`. After committing, verify `git diff --name-only <base>..HEAD` lists ONLY the task's files; if anything else appears, STOP and report. (A prior subagent bulk-added by mistake — do not repeat.)

---

## Data Model (migration `005_reports.sql`)

```sql
CREATE TABLE IF NOT EXISTS report_template (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  output_format TEXT NOT NULL,                 -- markdown | html | xlsx
  sections_json TEXT NOT NULL DEFAULT '[]',    -- ["portfolio_overview","ai_summary","performance","alerts"]
  portfolio_ids_json TEXT NOT NULL DEFAULT '[]',
  email_recipients_json TEXT NOT NULL DEFAULT '[]',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS report_run (
  id TEXT PRIMARY KEY,
  template_id TEXT NOT NULL REFERENCES report_template(id) ON DELETE CASCADE,
  triggered_by TEXT NOT NULL,                  -- manual | scheduled
  status TEXT NOT NULL,                        -- running | completed | failed
  generated_at INTEGER NOT NULL,
  completed_at INTEGER,
  file_path TEXT NOT NULL DEFAULT '',
  output_format TEXT NOT NULL DEFAULT '',
  error_message TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_report_run_template_gen ON report_run(template_id, generated_at DESC);
CREATE INDEX IF NOT EXISTS idx_report_run_gen ON report_run(generated_at DESC);
```

Conventions: Unix-seconds INTEGER; `output_format ∈ {markdown, html, xlsx}`; `status ∈ {running, completed, failed}`; `triggered_by ∈ {manual, scheduled}`. Deleting a template cascades its runs.

---

## HTTP API (new)

```
GET    /api/report-templates                  -> [ReportTemplate]
POST   /api/report-templates                  {name,output_format,sections,portfolio_ids,email_recipients} -> 201 {id}
GET    /api/report-templates/:id              -> ReportTemplate
PUT    /api/report-templates/:id              {...} -> 200
DELETE /api/report-templates/:id              -> 204
POST   /api/report-templates/:id/render       -> 201 {run_id}   (immediate, triggered_by=manual)
GET    /api/report-runs?template_id=&limit=   -> [ReportRun]
GET    /api/report-runs/:id                   -> ReportRun
GET    /api/report-runs/:id/download          -> file (Content-Disposition attachment)
```

`GET /api/dashboard/overview` gains `recent_reports: [ReportRun]`. Existing routes unchanged.

---

## Frontend routes (added)

```
/reports             ReportsPage        (templates list + render-now + delete)
/reports/new         ReportFormPage     (create)
/reports/:id/edit    ReportFormPage     (edit)
/report-runs         ReportRunsPage     (recent runs + download)
```

Sidebar nav: add `报表 (/reports, FileText)`. Schedule form (Task 8) gains a kind selector incl. `generate_report` (template dropdown). Dashboard (Task 8) gains a 最近报表 card.

---

## Task List (overview)
1. migration 005 + domain (ReportTemplate/ReportRun/sections/format + GenerateReportPayload + JobKindGenerateReport) + excelize dep
2. ReportRepository (template CRUD + run lifecycle + ListRecentRuns) + analysis_run_repo.GetLatestCompleted + tests
3. reportgen package (ReportData + Renderer + markdown/html/xlsx) + tests
4. notifier.ReportMailer + ReportService (CRUD + Render orchestration + optional email) + tests
5. HTTP handlers + router + main wiring + generate_report scheduler handler + dashboard recent-reports + smoke
6. frontend report-api client + test
7. frontend reports pages (templates list/form + runs/download) + nav + routes
8. frontend ScheduleFormPage kind selector + Dashboard recent-reports card
9. verify + README

Per-task detail with complete code follows (appended incrementally).

---

## Task 1: Migration 005 + domain entities + excelize dep

**Files:**
- Modify: `backend/go.mod` (+ `go.sum`)
- Create: `backend/internal/infrastructure/db/migrations/005_reports.sql`
- Create: `backend/internal/domain/report.go`
- Create: `backend/internal/domain/report_test.go`
- Modify: `backend/internal/domain/schedule.go` (add `JobKindGenerateReport` + payload)
- Modify: `backend/internal/domain/schedule_test.go`

- [ ] **Step 1: Add excelize**

```bash
cd backend && go get github.com/xuri/excelize/v2@v2.9.0
```
Do NOT `go mod tidy` yet (nothing imports it until Task 3). It stays `// indirect`; Task 3 promotes it.

- [ ] **Step 2: Write the migration** — create `005_reports.sql` with the full DDL from the Data Model section above (verbatim).

- [ ] **Step 3: Write failing domain tests**

Create `backend/internal/domain/report_test.go`:
```go
package domain

import "testing"

func TestReportFormatValid(t *testing.T) {
	for _, f := range []ReportFormat{ReportFormatMarkdown, ReportFormatHTML, ReportFormatXLSX} {
		if !f.Valid() {
			t.Fatalf("expected %q valid", f)
		}
	}
	if ReportFormat("pdf").Valid() {
		t.Fatal("pdf not supported in Phase 5")
	}
}

func TestReportSectionValid(t *testing.T) {
	for _, s := range []ReportSection{SectionPortfolioOverview, SectionAISummary, SectionPerformance, SectionAlerts} {
		if !s.Valid() {
			t.Fatalf("expected %q valid", s)
		}
	}
	if ReportSection("bogus").Valid() {
		t.Fatal("bogus section invalid")
	}
}

func TestValidateReportTemplate(t *testing.T) {
	ok := ReportTemplate{Name: "Weekly", OutputFormat: ReportFormatXLSX, Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{"p1"}}
	if err := ValidateReportTemplate(ok); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
	if err := ValidateReportTemplate(ReportTemplate{Name: "", OutputFormat: ReportFormatXLSX, PortfolioIDs: []string{"p1"}}); err == nil {
		t.Fatal("blank name should fail")
	}
	if err := ValidateReportTemplate(ReportTemplate{Name: "x", OutputFormat: "pdf", PortfolioIDs: []string{"p1"}}); err == nil {
		t.Fatal("bad format should fail")
	}
	if err := ValidateReportTemplate(ReportTemplate{Name: "x", OutputFormat: ReportFormatXLSX, PortfolioIDs: nil}); err == nil {
		t.Fatal("no portfolios should fail")
	}
	if err := ValidateReportTemplate(ReportTemplate{Name: "x", OutputFormat: ReportFormatXLSX, PortfolioIDs: []string{"p1"}, Sections: []string{"nope"}}); err == nil {
		t.Fatal("bad section should fail")
	}
}
```

- [ ] **Step 4: Run to confirm fail**

```bash
cd backend && go test ./internal/domain/ -run 'TestReport|TestValidateReportTemplate' -v
```
Expected: FAIL (undefined).

- [ ] **Step 5: Implement `domain/report.go`**

```go
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidReport = errors.New("invalid report")

type ReportFormat string

const (
	ReportFormatMarkdown ReportFormat = "markdown"
	ReportFormatHTML     ReportFormat = "html"
	ReportFormatXLSX     ReportFormat = "xlsx"
)

func (f ReportFormat) Valid() bool {
	switch f {
	case ReportFormatMarkdown, ReportFormatHTML, ReportFormatXLSX:
		return true
	}
	return false
}

// Ext returns the file extension for the format.
func (f ReportFormat) Ext() string {
	switch f {
	case ReportFormatMarkdown:
		return "md"
	case ReportFormatHTML:
		return "html"
	case ReportFormatXLSX:
		return "xlsx"
	}
	return "txt"
}

type ReportSection string

const (
	SectionPortfolioOverview ReportSection = "portfolio_overview"
	SectionAISummary         ReportSection = "ai_summary"
	SectionPerformance       ReportSection = "performance"
	SectionAlerts            ReportSection = "alerts"
)

func (s ReportSection) Valid() bool {
	switch s {
	case SectionPortfolioOverview, SectionAISummary, SectionPerformance, SectionAlerts:
		return true
	}
	return false
}

type ReportRunStatus string

const (
	ReportRunRunning   ReportRunStatus = "running"
	ReportRunCompleted ReportRunStatus = "completed"
	ReportRunFailed    ReportRunStatus = "failed"
)

type ReportTemplate struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	OutputFormat    ReportFormat `json:"output_format"`
	Sections        []string     `json:"sections"`
	PortfolioIDs    []string     `json:"portfolio_ids"`
	EmailRecipients []string     `json:"email_recipients"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

type ReportRun struct {
	ID           string          `json:"id"`
	TemplateID   string          `json:"template_id"`
	TriggeredBy  string          `json:"triggered_by"`
	Status       ReportRunStatus `json:"status"`
	GeneratedAt  time.Time       `json:"generated_at"`
	CompletedAt  *time.Time      `json:"completed_at,omitempty"`
	FilePath     string          `json:"file_path"`
	OutputFormat ReportFormat    `json:"output_format"`
	ErrorMessage string          `json:"error_message"`
}

func ValidateReportTemplate(t ReportTemplate) error {
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidReport)
	}
	if !t.OutputFormat.Valid() {
		return fmt.Errorf("%w: unknown output_format %q", ErrInvalidReport, t.OutputFormat)
	}
	if len(t.PortfolioIDs) == 0 {
		return fmt.Errorf("%w: at least one portfolio is required", ErrInvalidReport)
	}
	for _, s := range t.Sections {
		if !ReportSection(s).Valid() {
			return fmt.Errorf("%w: unknown section %q", ErrInvalidReport, s)
		}
	}
	return nil
}
```

- [ ] **Step 6: Add the scheduler job kind**

Edit `backend/internal/domain/schedule.go`:
- Add constant `JobKindGenerateReport JobKind = "generate_report"`.
- Extend `JobKind.Valid()` to include it.
- Add payload type:
```go
// GenerateReportPayload is the payload for JobKindGenerateReport.
type GenerateReportPayload struct {
	TemplateID string `json:"template_id"`
}
```
Edit `backend/internal/domain/schedule_test.go` `TestJobKindValid`: assert `JobKindGenerateReport.Valid()` is true.

- [ ] **Step 7: Run tests + full domain suite**

```bash
cd backend && go test ./internal/domain/ -v -count=1
```
Expected: new + pre-existing pass.

- [ ] **Step 8: Commit**

```bash
git add backend/go.mod backend/go.sum backend/internal/infrastructure/db/migrations/005_reports.sql backend/internal/domain/report.go backend/internal/domain/report_test.go backend/internal/domain/schedule.go backend/internal/domain/schedule_test.go
git commit -m "Phase 5: add migration 005 + report domain entities + generate_report job kind + excelize dep"
```

---

## Task 2: ReportRepository + analysis_run_repo.GetLatestCompleted

**Files:**
- Create: `backend/internal/infrastructure/repository/report_repo.go`
- Create: `backend/internal/infrastructure/repository/report_repo_test.go`
- Modify: `backend/internal/infrastructure/repository/analysis_run_repo.go`
- Modify: `backend/internal/infrastructure/repository/analysis_run_repo_test.go`

- [ ] **Step 1: Write failing tests**

Create `backend/internal/infrastructure/repository/report_repo_test.go`:
```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newReportRepoForTest(t *testing.T) *ReportRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewReportRepository(conn)
}

func TestReportRepository_TemplateCRUD(t *testing.T) {
	repo := newReportRepoForTest(t)
	ctx := context.Background()

	id, err := repo.CreateTemplate(ctx, domain.ReportTemplate{
		Name: "Weekly", OutputFormat: domain.ReportFormatXLSX,
		Sections: []string{"portfolio_overview", "performance"},
		PortfolioIDs: []string{"p1", "p2"}, EmailRecipients: []string{"me@x.com"},
	})
	if err != nil {
		t.Fatalf("CreateTemplate: %v", err)
	}
	got, err := repo.GetTemplate(ctx, id)
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	if got.Name != "Weekly" || got.OutputFormat != domain.ReportFormatXLSX {
		t.Fatalf("unexpected: %+v", got)
	}
	if len(got.Sections) != 2 || len(got.PortfolioIDs) != 2 || len(got.EmailRecipients) != 1 {
		t.Fatalf("json fields roundtrip wrong: %+v", got)
	}

	list, _ := repo.ListTemplates(ctx)
	if len(list) != 1 {
		t.Fatalf("ListTemplates expected 1, got %d", len(list))
	}

	got.Name = "Monthly"
	if err := repo.UpdateTemplate(ctx, got); err != nil {
		t.Fatalf("UpdateTemplate: %v", err)
	}
	reloaded, _ := repo.GetTemplate(ctx, id)
	if reloaded.Name != "Monthly" {
		t.Fatalf("update failed: %q", reloaded.Name)
	}

	if err := repo.DeleteTemplate(ctx, id); err != nil {
		t.Fatalf("DeleteTemplate: %v", err)
	}
	if _, err := repo.GetTemplate(ctx, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestReportRepository_RunLifecycle(t *testing.T) {
	repo := newReportRepoForTest(t)
	ctx := context.Background()
	tid, _ := repo.CreateTemplate(ctx, domain.ReportTemplate{Name: "T", OutputFormat: domain.ReportFormatMarkdown, PortfolioIDs: []string{"p1"}})

	runID, err := repo.CreateRun(ctx, tid, "manual")
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	running, _ := repo.GetRun(ctx, runID)
	if running.Status != domain.ReportRunRunning || running.TemplateID != tid {
		t.Fatalf("unexpected running run: %+v", running)
	}

	if err := repo.CompleteRun(ctx, runID, "/data/reports/x.md", domain.ReportFormatMarkdown); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	done, _ := repo.GetRun(ctx, runID)
	if done.Status != domain.ReportRunCompleted || done.FilePath != "/data/reports/x.md" || done.CompletedAt == nil {
		t.Fatalf("complete wrong: %+v", done)
	}

	rid2, _ := repo.CreateRun(ctx, tid, "scheduled")
	if err := repo.FailRun(ctx, rid2, "render boom"); err != nil {
		t.Fatalf("FailRun: %v", err)
	}
	failed, _ := repo.GetRun(ctx, rid2)
	if failed.Status != domain.ReportRunFailed || failed.ErrorMessage != "render boom" {
		t.Fatalf("fail wrong: %+v", failed)
	}

	byTpl, _ := repo.ListRunsByTemplate(ctx, tid, 10)
	if len(byTpl) != 2 {
		t.Fatalf("ListRunsByTemplate expected 2, got %d", len(byTpl))
	}
	recent, _ := repo.ListRecentRuns(ctx, 10)
	if len(recent) != 2 {
		t.Fatalf("ListRecentRuns expected 2, got %d", len(recent))
	}
}
```

Append to `backend/internal/infrastructure/repository/analysis_run_repo_test.go`:
```go
func TestAnalysisRunRepository_GetLatestCompleted(t *testing.T) {
	runRepo, pRepo := newRunRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})

	if _, ok, err := runRepo.GetLatestCompleted(ctx, pid); err != nil || ok {
		t.Fatalf("expected no completed run yet, ok=%v err=%v", ok, err)
	}

	r1, _ := runRepo.Create(ctx, pid, domain.TriggeredByManual)
	_ = runRepo.Complete(ctx, r1, domain.AnalysisRun{Report: "# first"})
	r2, _ := runRepo.Create(ctx, pid, domain.TriggeredByManual)
	_ = runRepo.Complete(ctx, r2, domain.AnalysisRun{Report: "# second"})
	_, _ = runRepo.Create(ctx, pid, domain.TriggeredByManual) // running, excluded

	latest, ok, err := runRepo.GetLatestCompleted(ctx, pid)
	if err != nil || !ok {
		t.Fatalf("expected a completed run, ok=%v err=%v", ok, err)
	}
	if latest.Report != "# second" {
		t.Fatalf("expected latest completed = second, got %q", latest.Report)
	}
}
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/infrastructure/repository/ -run 'TestReportRepository|TestAnalysisRunRepository_GetLatestCompleted' -v
```
Expected: FAIL.

- [ ] **Step 3: Add `GetLatestCompleted` to analysis_run_repo.go**

Append (it already has `rowToRun`, the `runRow` struct, and the full column list — reuse them):
```go
// GetLatestCompleted returns the most recent completed run for a portfolio.
// ok=false when the portfolio has no completed run yet.
func (r *AnalysisRunRepository) GetLatestCompleted(ctx context.Context, portfolioID string) (domain.AnalysisRun, bool, error) {
	var row runRow
	err := r.db.GetContext(ctx, &row, `
		SELECT id, portfolio_id, triggered_by, status, started_at, completed_at,
		       source_config_json, holdings_json, summary_json, report_md,
		       warnings_json, source_results_json, data_sources_json, error_message
		FROM analysis_run
		WHERE portfolio_id = ? AND status = ?
		ORDER BY started_at DESC, rowid DESC LIMIT 1`,
		portfolioID, string(domain.RunStatusCompleted))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AnalysisRun{}, false, nil
	}
	if err != nil {
		return domain.AnalysisRun{}, false, fmt.Errorf("analysis run latest completed: %w", err)
	}
	return rowToRun(row), true, nil
}
```
(If the exact `SELECT` column list differs in the file, copy the one used by the existing `Get`/`ListByPortfolio` methods verbatim. `errors` + `sql` are already imported.)

- [ ] **Step 4: Implement `report_repo.go`**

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

type ReportRepository struct {
	db *sqlx.DB
}

func NewReportRepository(conn *sqlx.DB) *ReportRepository {
	return &ReportRepository{db: conn}
}

func (r *ReportRepository) CreateTemplate(ctx context.Context, t domain.ReportTemplate) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	sections, _ := json.Marshal(orEmptySlice(t.Sections))
	pids, _ := json.Marshal(orEmptySlice(t.PortfolioIDs))
	emails, _ := json.Marshal(orEmptySlice(t.EmailRecipients))
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO report_template (id, name, output_format, sections_json, portfolio_ids_json, email_recipients_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, t.Name, string(t.OutputFormat), string(sections), string(pids), string(emails), now, now,
	); err != nil {
		return "", fmt.Errorf("report template create: %w", err)
	}
	return id, nil
}

type templateRow struct {
	ID            string `db:"id"`
	Name          string `db:"name"`
	OutputFormat  string `db:"output_format"`
	Sections      string `db:"sections_json"`
	PortfolioIDs  string `db:"portfolio_ids_json"`
	EmailRecips   string `db:"email_recipients_json"`
	CreatedAt     int64  `db:"created_at"`
	UpdatedAt     int64  `db:"updated_at"`
}

const templateCols = `id, name, output_format, sections_json, portfolio_ids_json, email_recipients_json, created_at, updated_at`

func (r *ReportRepository) GetTemplate(ctx context.Context, id string) (domain.ReportTemplate, error) {
	var row templateRow
	err := r.db.GetContext(ctx, &row, `SELECT `+templateCols+` FROM report_template WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ReportTemplate{}, ErrNotFound
	}
	if err != nil {
		return domain.ReportTemplate{}, fmt.Errorf("report template get: %w", err)
	}
	return rowToTemplate(row), nil
}

func (r *ReportRepository) ListTemplates(ctx context.Context) ([]domain.ReportTemplate, error) {
	var rows []templateRow
	if err := r.db.SelectContext(ctx, &rows, `SELECT `+templateCols+` FROM report_template ORDER BY created_at DESC`); err != nil {
		return nil, fmt.Errorf("report template list: %w", err)
	}
	out := make([]domain.ReportTemplate, 0, len(rows))
	for _, row := range rows {
		out = append(out, rowToTemplate(row))
	}
	return out, nil
}

func (r *ReportRepository) UpdateTemplate(ctx context.Context, t domain.ReportTemplate) error {
	now := time.Now().Unix()
	sections, _ := json.Marshal(orEmptySlice(t.Sections))
	pids, _ := json.Marshal(orEmptySlice(t.PortfolioIDs))
	emails, _ := json.Marshal(orEmptySlice(t.EmailRecipients))
	res, err := r.db.ExecContext(ctx, `
		UPDATE report_template SET name = ?, output_format = ?, sections_json = ?, portfolio_ids_json = ?, email_recipients_json = ?, updated_at = ?
		WHERE id = ?`,
		t.Name, string(t.OutputFormat), string(sections), string(pids), string(emails), now, t.ID)
	if err != nil {
		return fmt.Errorf("report template update: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ReportRepository) DeleteTemplate(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM report_template WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("report template delete: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ReportRepository) CreateRun(ctx context.Context, templateID, triggeredBy string) (string, error) {
	id := uuid.NewString()
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO report_run (id, template_id, triggered_by, status, generated_at) VALUES (?, ?, ?, ?, ?)`,
		id, templateID, triggeredBy, string(domain.ReportRunRunning), time.Now().Unix(),
	); err != nil {
		return "", fmt.Errorf("report run create: %w", err)
	}
	return id, nil
}

func (r *ReportRepository) CompleteRun(ctx context.Context, id, filePath string, format domain.ReportFormat) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE report_run SET status = ?, completed_at = ?, file_path = ?, output_format = ? WHERE id = ?`,
		string(domain.ReportRunCompleted), time.Now().Unix(), filePath, string(format), id)
	if err != nil {
		return fmt.Errorf("report run complete: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ReportRepository) FailRun(ctx context.Context, id, message string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE report_run SET status = ?, completed_at = ?, error_message = ? WHERE id = ?`,
		string(domain.ReportRunFailed), time.Now().Unix(), message, id)
	if err != nil {
		return fmt.Errorf("report run fail: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type reportRunRow struct {
	ID           string        `db:"id"`
	TemplateID   string        `db:"template_id"`
	TriggeredBy  string        `db:"triggered_by"`
	Status       string        `db:"status"`
	GeneratedAt  int64         `db:"generated_at"`
	CompletedAt  sql.NullInt64 `db:"completed_at"`
	FilePath     string        `db:"file_path"`
	OutputFormat string        `db:"output_format"`
	ErrorMessage string        `db:"error_message"`
}

const reportRunCols = `id, template_id, triggered_by, status, generated_at, completed_at, file_path, output_format, error_message`

func (r *ReportRepository) GetRun(ctx context.Context, id string) (domain.ReportRun, error) {
	var row reportRunRow
	err := r.db.GetContext(ctx, &row, `SELECT `+reportRunCols+` FROM report_run WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ReportRun{}, ErrNotFound
	}
	if err != nil {
		return domain.ReportRun{}, fmt.Errorf("report run get: %w", err)
	}
	return rowToReportRun(row), nil
}

func (r *ReportRepository) ListRunsByTemplate(ctx context.Context, templateID string, limit int) ([]domain.ReportRun, error) {
	if limit <= 0 {
		limit = 50
	}
	return r.queryRuns(ctx, `SELECT `+reportRunCols+` FROM report_run WHERE template_id = ? ORDER BY generated_at DESC, rowid DESC LIMIT ?`, templateID, limit)
}

func (r *ReportRepository) ListRecentRuns(ctx context.Context, limit int) ([]domain.ReportRun, error) {
	if limit <= 0 {
		limit = 20
	}
	return r.queryRuns(ctx, `SELECT `+reportRunCols+` FROM report_run ORDER BY generated_at DESC, rowid DESC LIMIT ?`, limit)
}

func (r *ReportRepository) queryRuns(ctx context.Context, sqlStr string, args ...any) ([]domain.ReportRun, error) {
	var rows []reportRunRow
	if err := r.db.SelectContext(ctx, &rows, sqlStr, args...); err != nil {
		return nil, fmt.Errorf("report run list: %w", err)
	}
	out := make([]domain.ReportRun, 0, len(rows))
	for _, row := range rows {
		out = append(out, rowToReportRun(row))
	}
	return out, nil
}

func rowToTemplate(row templateRow) domain.ReportTemplate {
	t := domain.ReportTemplate{
		ID: row.ID, Name: row.Name, OutputFormat: domain.ReportFormat(row.OutputFormat),
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(), UpdatedAt: time.Unix(row.UpdatedAt, 0).UTC(),
	}
	_ = json.Unmarshal([]byte(row.Sections), &t.Sections)
	_ = json.Unmarshal([]byte(row.PortfolioIDs), &t.PortfolioIDs)
	_ = json.Unmarshal([]byte(row.EmailRecips), &t.EmailRecipients)
	if t.Sections == nil {
		t.Sections = []string{}
	}
	if t.PortfolioIDs == nil {
		t.PortfolioIDs = []string{}
	}
	if t.EmailRecipients == nil {
		t.EmailRecipients = []string{}
	}
	return t
}

func rowToReportRun(row reportRunRow) domain.ReportRun {
	run := domain.ReportRun{
		ID: row.ID, TemplateID: row.TemplateID, TriggeredBy: row.TriggeredBy,
		Status: domain.ReportRunStatus(row.Status), GeneratedAt: time.Unix(row.GeneratedAt, 0).UTC(),
		FilePath: row.FilePath, OutputFormat: domain.ReportFormat(row.OutputFormat), ErrorMessage: row.ErrorMessage,
	}
	if row.CompletedAt.Valid {
		t := time.Unix(row.CompletedAt.Int64, 0).UTC()
		run.CompletedAt = &t
	}
	return run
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
git add backend/internal/infrastructure/repository/report_repo.go backend/internal/infrastructure/repository/report_repo_test.go backend/internal/infrastructure/repository/analysis_run_repo.go backend/internal/infrastructure/repository/analysis_run_repo_test.go
git commit -m "Phase 5: add ReportRepository + AnalysisRun.GetLatestCompleted"
```

---

## Task 3: reportgen package (ReportData + Renderer + markdown/html/xlsx)

**Files:**
- Modify: `backend/go.mod` / `go.sum` (promote excelize via `go mod tidy` after xlsx.go imports it)
- Create: `backend/internal/infrastructure/reportgen/report.go` (ReportData + Renderer interface)
- Create: `backend/internal/infrastructure/reportgen/markdown.go`
- Create: `backend/internal/infrastructure/reportgen/html.go`
- Create: `backend/internal/infrastructure/reportgen/xlsx.go`
- Create: `backend/internal/infrastructure/reportgen/reportgen_test.go`

`reportgen` imports ONLY `domain` (+ stdlib + excelize). Renderers write a file to `outPath`; the caller picks the path.

- [ ] **Step 1: Write failing test**

Create `backend/internal/infrastructure/reportgen/reportgen_test.go`:
```go
package reportgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func sampleData() ReportData {
	return ReportData{
		GeneratedAt: time.Unix(1717200000, 0).UTC(),
		Title:       "Test Report",
		Portfolios: []PortfolioSection{{
			Name:     "Growth",
			Holdings: []domain.AnalyzedHolding{{Code: "AAPL", Amount: 1000, Allocation: 0.6, Quote: domain.AssetQuote{Code: "AAPL", Price: 190}}, {Code: "MSFT", Amount: 500, Allocation: 0.4, Quote: domain.AssetQuote{Code: "MSFT", Price: 400}}},
			AISummaryMD: "## 分析\n看多科技股。",
			CumulativeReturnPct: 12.5,
			MaxDrawdownPct:      4.2,
			ValuePoints:        []ValuePoint{{T: time.Unix(1717000000, 0).UTC(), Value: 1500}, {T: time.Unix(1717100000, 0).UTC(), Value: 1600}},
			RecentEvents:       []domain.AlertEvent{{Message: "AAPL 跌破 180", Severity: domain.SeverityWarning}},
		}},
	}
}

var allSections = []string{"portfolio_overview", "ai_summary", "performance", "alerts"}

func TestMarkdownRenderer(t *testing.T) {
	r := NewMarkdownRenderer()
	if r.Format() != "markdown" {
		t.Fatalf("format: %q", r.Format())
	}
	out := filepath.Join(t.TempDir(), "r.md")
	if err := r.Render(sampleData(), allSections, out); err != nil {
		t.Fatalf("Render: %v", err)
	}
	b, _ := os.ReadFile(out)
	s := string(b)
	for _, want := range []string{"Growth", "AAPL", "看多科技股", "12.5", "AAPL 跌破 180"} {
		if !strings.Contains(s, want) {
			t.Fatalf("markdown missing %q in:\n%s", want, s)
		}
	}
}

func TestMarkdownRenderer_SectionToggle(t *testing.T) {
	r := NewMarkdownRenderer()
	out := filepath.Join(t.TempDir(), "r.md")
	// only portfolio_overview -> no AI summary text
	if err := r.Render(sampleData(), []string{"portfolio_overview"}, out); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if strings.Contains(string(b), "看多科技股") {
		t.Fatal("ai_summary should be omitted when not selected")
	}
}

func TestHTMLRenderer(t *testing.T) {
	r := NewHTMLRenderer()
	if r.Format() != "html" {
		t.Fatalf("format: %q", r.Format())
	}
	out := filepath.Join(t.TempDir(), "r.html")
	if err := r.Render(sampleData(), allSections, out); err != nil {
		t.Fatalf("Render: %v", err)
	}
	b, _ := os.ReadFile(out)
	s := string(b)
	if !strings.Contains(s, "<html") || !strings.Contains(s, "Growth") || !strings.Contains(s, "AAPL") {
		t.Fatalf("html missing expected content:\n%s", s[:min(400, len(s))])
	}
}

func TestXLSXRenderer(t *testing.T) {
	r := NewXLSXRenderer()
	if r.Format() != "xlsx" {
		t.Fatalf("format: %q", r.Format())
	}
	out := filepath.Join(t.TempDir(), "r.xlsx")
	if err := r.Render(sampleData(), allSections, out); err != nil {
		t.Fatalf("Render: %v", err)
	}
	info, err := os.Stat(out)
	if err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty xlsx file, err=%v", err)
	}
}

func min(a, b int) int { if a < b { return a }; return b }
```

- [ ] **Step 2: Run to confirm fail**

```bash
cd backend && go test ./internal/infrastructure/reportgen/ -v
```
Expected: FAIL (no Go files).

- [ ] **Step 3: Implement `report.go` (types + helpers)**

```go
package reportgen

import (
	"time"

	"market-backend/internal/domain"
)

// ReportData is the renderer input. It uses only domain + plain types (no
// application import) so reportgen never creates an import cycle.
type ReportData struct {
	GeneratedAt time.Time
	Title       string
	Portfolios  []PortfolioSection
}

type PortfolioSection struct {
	Name                string
	Holdings            []domain.AnalyzedHolding
	AISummaryMD         string
	CumulativeReturnPct float64
	MaxDrawdownPct      float64
	ValuePoints         []ValuePoint
	RecentEvents        []domain.AlertEvent
}

type ValuePoint struct {
	T     time.Time
	Value float64
}

// Renderer writes a report file for the given data + selected sections to outPath.
type Renderer interface {
	Format() string
	Render(data ReportData, sections []string, outPath string) error
}

func hasSection(sections []string, name domain.ReportSection) bool {
	for _, s := range sections {
		if s == string(name) {
			return true
		}
	}
	return false
}
```

- [ ] **Step 4: Implement `markdown.go`**

```go
package reportgen

import (
	"fmt"
	"os"
	"strings"

	"market-backend/internal/domain"
)

type MarkdownRenderer struct{}

func NewMarkdownRenderer() *MarkdownRenderer { return &MarkdownRenderer{} }

func (MarkdownRenderer) Format() string { return "markdown" }

func (MarkdownRenderer) Render(data ReportData, sections []string, outPath string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", data.Title)
	fmt.Fprintf(&b, "_生成时间: %s_\n\n", data.GeneratedAt.Format("2006-01-02 15:04:05 MST"))

	for _, p := range data.Portfolios {
		fmt.Fprintf(&b, "## %s\n\n", p.Name)

		if hasSection(sections, domain.SectionPortfolioOverview) {
			b.WriteString("### 持仓\n\n| 代码 | 金额 | 占比 | 现价 |\n|---|---|---|---|\n")
			for _, h := range p.Holdings {
				price, _ := domain.QuotePrice(h.Quote)
				fmt.Fprintf(&b, "| %s | %.2f | %.1f%% | %.4g |\n", h.Code, h.Amount, h.Allocation*100, price)
			}
			b.WriteString("\n")
		}
		if hasSection(sections, domain.SectionPerformance) {
			fmt.Fprintf(&b, "### 绩效\n\n- 累计收益率: %.2f%%\n- 最大回撤: %.2f%%\n- 观测点: %d\n\n", p.CumulativeReturnPct, p.MaxDrawdownPct, len(p.ValuePoints))
		}
		if hasSection(sections, domain.SectionAISummary) && p.AISummaryMD != "" {
			b.WriteString("### AI 分析摘要\n\n")
			b.WriteString(p.AISummaryMD)
			b.WriteString("\n\n")
		}
		if hasSection(sections, domain.SectionAlerts) {
			b.WriteString("### 近期告警\n\n")
			if len(p.RecentEvents) == 0 {
				b.WriteString("_无_\n\n")
			} else {
				for _, e := range p.RecentEvents {
					fmt.Fprintf(&b, "- [%s] %s\n", e.Severity, e.Message)
				}
				b.WriteString("\n")
			}
		}
	}
	return os.WriteFile(outPath, []byte(b.String()), 0o644)
}
```

- [ ] **Step 5: Implement `html.go`**

```go
package reportgen

import (
	"fmt"
	"html"
	"os"
	"strings"

	"market-backend/internal/domain"
)

type HTMLRenderer struct{}

func NewHTMLRenderer() *HTMLRenderer { return &HTMLRenderer{} }

func (HTMLRenderer) Format() string { return "html" }

const htmlStyle = `<style>body{font-family:-apple-system,Segoe UI,Roboto,sans-serif;max-width:900px;margin:2rem auto;color:#0f172a;padding:0 1rem}h1{border-bottom:2px solid #e2e8f0;padding-bottom:.3rem}h2{margin-top:2rem;color:#1e293b}table{border-collapse:collapse;width:100%;margin:.5rem 0}th,td{border:1px solid #e2e8f0;padding:.4rem .6rem;text-align:left;font-size:14px}th{background:#f8fafc}.muted{color:#64748b;font-size:13px}.sev{font-size:12px;color:#b45309}</style>`

func (HTMLRenderer) Render(data ReportData, sections []string, outPath string) error {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"zh\"><head><meta charset=\"utf-8\">")
	fmt.Fprintf(&b, "<title>%s</title>%s</head><body>", html.EscapeString(data.Title), htmlStyle)
	fmt.Fprintf(&b, "<h1>%s</h1><p class=\"muted\">生成时间: %s</p>", html.EscapeString(data.Title), data.GeneratedAt.Format("2006-01-02 15:04:05 MST"))

	for _, p := range data.Portfolios {
		fmt.Fprintf(&b, "<h2>%s</h2>", html.EscapeString(p.Name))
		if hasSection(sections, domain.SectionPortfolioOverview) {
			b.WriteString("<h3>持仓</h3><table><tr><th>代码</th><th>金额</th><th>占比</th><th>现价</th></tr>")
			for _, h := range p.Holdings {
				price, _ := domain.QuotePrice(h.Quote)
				fmt.Fprintf(&b, "<tr><td>%s</td><td>%.2f</td><td>%.1f%%</td><td>%.4g</td></tr>", html.EscapeString(h.Code), h.Amount, h.Allocation*100, price)
			}
			b.WriteString("</table>")
		}
		if hasSection(sections, domain.SectionPerformance) {
			fmt.Fprintf(&b, "<h3>绩效</h3><ul><li>累计收益率: %.2f%%</li><li>最大回撤: %.2f%%</li><li>观测点: %d</li></ul>", p.CumulativeReturnPct, p.MaxDrawdownPct, len(p.ValuePoints))
		}
		if hasSection(sections, domain.SectionAISummary) && p.AISummaryMD != "" {
			// AI summary is markdown; render as preformatted text (escaped) to avoid HTML injection.
			fmt.Fprintf(&b, "<h3>AI 分析摘要</h3><pre style=\"white-space:pre-wrap\">%s</pre>", html.EscapeString(p.AISummaryMD))
		}
		if hasSection(sections, domain.SectionAlerts) {
			b.WriteString("<h3>近期告警</h3>")
			if len(p.RecentEvents) == 0 {
				b.WriteString("<p class=\"muted\">无</p>")
			} else {
				b.WriteString("<ul>")
				for _, e := range p.RecentEvents {
					fmt.Fprintf(&b, "<li class=\"sev\">[%s] %s</li>", html.EscapeString(string(e.Severity)), html.EscapeString(e.Message))
				}
				b.WriteString("</ul>")
			}
		}
	}
	b.WriteString("</body></html>")
	return os.WriteFile(outPath, []byte(b.String()), 0o644)
}
```

- [ ] **Step 6: Implement `xlsx.go`**

```go
package reportgen

import (
	"fmt"

	"github.com/xuri/excelize/v2"

	"market-backend/internal/domain"
)

type XLSXRenderer struct{}

func NewXLSXRenderer() *XLSXRenderer { return &XLSXRenderer{} }

func (XLSXRenderer) Format() string { return "xlsx" }

func (XLSXRenderer) Render(data ReportData, sections []string, outPath string) error {
	f := excelize.NewFile()
	defer f.Close()
	// excelize starts with a default "Sheet1"; we build named sheets then delete it if unused.
	used := false

	if hasSection(sections, domain.SectionPortfolioOverview) {
		sheet := "Holdings"
		f.NewSheet(sheet)
		used = true
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "代码", "金额", "占比%", "现价"})
		row := 2
		for _, p := range data.Portfolios {
			for _, h := range p.Holdings {
				price, _ := domain.QuotePrice(h.Quote)
				f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{p.Name, h.Code, h.Amount, h.Allocation * 100, price})
				row++
			}
		}
	}

	if hasSection(sections, domain.SectionPerformance) {
		sheet := "Performance"
		f.NewSheet(sheet)
		used = true
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "累计收益率%", "最大回撤%", "观测点"})
		row := 2
		for _, p := range data.Portfolios {
			f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{p.Name, p.CumulativeReturnPct, p.MaxDrawdownPct, len(p.ValuePoints)})
			row++
		}
		// value series sheet
		vsheet := "ValueSeries"
		f.NewSheet(vsheet)
		f.SetSheetRow(vsheet, "A1", &[]any{"组合", "时间", "名义价值"})
		vrow := 2
		for _, p := range data.Portfolios {
			for _, vp := range p.ValuePoints {
				f.SetSheetRow(vsheet, fmt.Sprintf("A%d", vrow), &[]any{p.Name, vp.T.Format("2006-01-02 15:04"), vp.Value})
				vrow++
			}
		}
	}

	if hasSection(sections, domain.SectionAlerts) {
		sheet := "Alerts"
		f.NewSheet(sheet)
		used = true
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "级别", "消息"})
		row := 2
		for _, p := range data.Portfolios {
			for _, e := range p.RecentEvents {
				f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{p.Name, string(e.Severity), e.Message})
				row++
			}
		}
	}

	if hasSection(sections, domain.SectionAISummary) {
		sheet := "AISummary"
		f.NewSheet(sheet)
		used = true
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "AI 分析摘要"})
		row := 2
		for _, p := range data.Portfolios {
			f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{p.Name, p.AISummaryMD})
			row++
		}
	}

	if used {
		f.DeleteSheet("Sheet1")
	}
	if err := f.SaveAs(outPath); err != nil {
		return fmt.Errorf("xlsx save: %w", err)
	}
	return nil
}
```

- [ ] **Step 7: Promote excelize + run tests**

```bash
cd backend && go mod tidy
cd backend && go test ./internal/infrastructure/reportgen/ -v -count=1
cd backend && go test ./... -count=1
cd backend && go vet ./...
```
Expected: `go mod tidy` promotes excelize to direct; all tests PASS; vet clean. (If `f.NewSheet` returns `(int, error)` in v2.9.0 and the linter flags the ignored return, assign `_, _ = f.NewSheet(sheet)`. Adapt minimally and report.)

- [ ] **Step 8: Commit**

```bash
git add backend/go.mod backend/go.sum backend/internal/infrastructure/reportgen/
git commit -m "Phase 5: add reportgen (ReportData + markdown/html/xlsx renderers)"
```

---

## Task 4: notifier.ReportMailer + ReportService

**Files:**
- Create: `backend/internal/infrastructure/notifier/report_mailer.go`
- Create: `backend/internal/infrastructure/notifier/report_mailer_test.go`
- Create: `backend/internal/application/report_service.go`
- Create: `backend/internal/application/report_service_test.go`

- [ ] **Step 1: Implement ReportMailer**

Create `backend/internal/infrastructure/notifier/report_mailer.go`:
```go
package notifier

import (
	"context"
	"fmt"

	"github.com/wneessen/go-mail"

	"market-backend/internal/domain"
)

// reportSendFunc abstracts attachment-email transmission (injectable in tests).
type reportSendFunc func(cfg domain.SMTPConfig, recipients []string, subject, body, attachmentPath string) error

// ReportMailer sends a report file as an email attachment to explicit recipients,
// using the stored SMTP host/auth/from. Separate from SMTPChannel (notifications).
type ReportMailer struct {
	source SMTPConfigSource
	send   reportSendFunc
}

func NewReportMailer(source SMTPConfigSource) *ReportMailer {
	return &ReportMailer{source: source, send: liveReportSend}
}

// Send emails the attachment. recipients overrides cfg.To (a template's own list).
func (m *ReportMailer) Send(ctx context.Context, recipients []string, subject, body, attachmentPath string) error {
	if len(recipients) == 0 {
		return nil // nothing to do
	}
	cfg, err := m.source.GetSMTPConfig(ctx)
	if err != nil {
		return fmt.Errorf("report mail: load config: %w", err)
	}
	// For reports we require host/from/auth-enabled but use explicit recipients,
	// so we check the transport bits rather than cfg.To.
	if !cfg.Enabled || cfg.Host == "" || cfg.Port == 0 || cfg.From == "" {
		return fmt.Errorf("report mail: smtp not configured")
	}
	return m.send(cfg, recipients, subject, body, attachmentPath)
}

func liveReportSend(cfg domain.SMTPConfig, recipients []string, subject, body, attachmentPath string) error {
	msg := mail.NewMsg()
	if err := msg.From(cfg.From); err != nil {
		return fmt.Errorf("report mail: from: %w", err)
	}
	if err := msg.To(recipients...); err != nil {
		return fmt.Errorf("report mail: to: %w", err)
	}
	msg.Subject(subject)
	msg.SetBodyString(mail.TypeTextPlain, body)
	if attachmentPath != "" {
		if err := msg.AttachFile(attachmentPath); err != nil {
			return fmt.Errorf("report mail: attach: %w", err)
		}
	}
	opts := []mail.Option{mail.WithPort(cfg.Port), mail.WithTimeout(20_000_000_000)}
	if cfg.Username != "" {
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthPlain), mail.WithUsername(cfg.Username), mail.WithPassword(cfg.Password))
	}
	client, err := mail.NewClient(cfg.Host, opts...)
	if err != nil {
		return fmt.Errorf("report mail: client: %w", err)
	}
	return client.DialAndSend(msg)
}
```

Create `backend/internal/infrastructure/notifier/report_mailer_test.go`:
```go
package notifier

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

func TestReportMailer_NoRecipientsNoop(t *testing.T) {
	m := NewReportMailer(fakeSMTPSource{cfg: domain.SMTPConfig{Enabled: true, Host: "h", Port: 25, From: "a@x"}})
	if err := m.Send(context.Background(), nil, "s", "b", "/tmp/x"); err != nil {
		t.Fatalf("expected no-op for empty recipients, got %v", err)
	}
}

func TestReportMailer_NotConfigured(t *testing.T) {
	m := NewReportMailer(fakeSMTPSource{cfg: domain.SMTPConfig{Enabled: false}})
	if err := m.Send(context.Background(), []string{"me@x"}, "s", "b", "/tmp/x"); err == nil {
		t.Fatal("expected error when smtp not configured")
	}
}

func TestReportMailer_SendsWhenReady(t *testing.T) {
	m := NewReportMailer(fakeSMTPSource{cfg: domain.SMTPConfig{Enabled: true, Host: "h", Port: 587, From: "a@x"}})
	var gotRecipients []string
	var gotAttach string
	m.send = func(_ domain.SMTPConfig, recipients []string, _, _, attachmentPath string) error {
		gotRecipients = recipients
		gotAttach = attachmentPath
		return nil
	}
	if err := m.Send(context.Background(), []string{"a@x", "b@x"}, "Report", "see attached", "/data/reports/r.xlsx"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(gotRecipients) != 2 || gotAttach != "/data/reports/r.xlsx" {
		t.Fatalf("send got recipients=%v attach=%q", gotRecipients, gotAttach)
	}
}
```
(`fakeSMTPSource` already exists in `smtp_test.go` in the same package — reuse it, do NOT redefine.)

- [ ] **Step 2: Write failing ReportService test**

Create `backend/internal/application/report_service_test.go`:
```go
package application

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/reportgen"
)

// --- fakes ---

type fakeReportRepo struct {
	templates map[string]domain.ReportTemplate
	runs      map[string]domain.ReportRun
	counter   int
}

func newFakeReportRepo() *fakeReportRepo {
	return &fakeReportRepo{templates: map[string]domain.ReportTemplate{}, runs: map[string]domain.ReportRun{}}
}
func (f *fakeReportRepo) CreateTemplate(_ context.Context, t domain.ReportTemplate) (string, error) {
	f.counter++
	id := "t" + string(rune('0'+f.counter))
	t.ID = id
	f.templates[id] = t
	return id, nil
}
func (f *fakeReportRepo) GetTemplate(_ context.Context, id string) (domain.ReportTemplate, error) {
	t, ok := f.templates[id]
	if !ok {
		return domain.ReportTemplate{}, ErrReportNotFound
	}
	return t, nil
}
func (f *fakeReportRepo) ListTemplates(_ context.Context) ([]domain.ReportTemplate, error) {
	out := []domain.ReportTemplate{}
	for _, t := range f.templates {
		out = append(out, t)
	}
	return out, nil
}
func (f *fakeReportRepo) UpdateTemplate(_ context.Context, t domain.ReportTemplate) error {
	if _, ok := f.templates[t.ID]; !ok {
		return ErrReportNotFound
	}
	f.templates[t.ID] = t
	return nil
}
func (f *fakeReportRepo) DeleteTemplate(_ context.Context, id string) error {
	if _, ok := f.templates[id]; !ok {
		return ErrReportNotFound
	}
	delete(f.templates, id)
	return nil
}
func (f *fakeReportRepo) CreateRun(_ context.Context, templateID, triggeredBy string) (string, error) {
	f.counter++
	id := "r" + string(rune('0'+f.counter))
	f.runs[id] = domain.ReportRun{ID: id, TemplateID: templateID, TriggeredBy: triggeredBy, Status: domain.ReportRunRunning}
	return id, nil
}
func (f *fakeReportRepo) CompleteRun(_ context.Context, id, filePath string, format domain.ReportFormat) error {
	r := f.runs[id]
	r.Status = domain.ReportRunCompleted
	r.FilePath = filePath
	r.OutputFormat = format
	f.runs[id] = r
	return nil
}
func (f *fakeReportRepo) FailRun(_ context.Context, id, msg string) error {
	r := f.runs[id]
	r.Status = domain.ReportRunFailed
	r.ErrorMessage = msg
	f.runs[id] = r
	return nil
}
func (f *fakeReportRepo) GetRun(_ context.Context, id string) (domain.ReportRun, error) {
	r, ok := f.runs[id]
	if !ok {
		return domain.ReportRun{}, ErrReportNotFound
	}
	return r, nil
}
func (f *fakeReportRepo) ListRunsByTemplate(_ context.Context, tid string, _ int) ([]domain.ReportRun, error) {
	out := []domain.ReportRun{}
	for _, r := range f.runs {
		if r.TemplateID == tid {
			out = append(out, r)
		}
	}
	return out, nil
}

type fakeLatestRun struct {
	run domain.AnalysisRun
	ok  bool
}

func (f fakeLatestRun) GetLatestCompleted(_ context.Context, _ string) (domain.AnalysisRun, bool, error) {
	return f.run, f.ok, nil
}

type fakePerfReader struct{ perf Performance }

func (f fakePerfReader) Series(_ context.Context, _, _ string) (Performance, error) { return f.perf, nil }

type fakeAlertEventReader struct{ events []domain.AlertEvent }

func (f fakeAlertEventReader) ListEventsByPortfolio(_ context.Context, _ string, _ int) ([]domain.AlertEvent, error) {
	return f.events, nil
}

func newReportServiceForTest(t *testing.T) (*ReportService, *fakeReportRepo, *fakePortfolioRepo, string) {
	t.Helper()
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	dir := t.TempDir()
	svc := NewReportService(ReportServiceArgs{
		Reports:    repo,
		Portfolios: pRepo,
		LatestRun:  fakeLatestRun{run: domain.AnalysisRun{Report: "# AI says buy"}, ok: true},
		Perf:       fakePerfReader{perf: Performance{CumulativeReturnPct: 8.0, MaxDrawdownPct: 3.0, Count: 5}},
		Alerts:     fakeAlertEventReader{events: []domain.AlertEvent{{Message: "x"}}},
		Renderers:  []reportgen.Renderer{reportgen.NewMarkdownRenderer(), reportgen.NewHTMLRenderer(), reportgen.NewXLSXRenderer()},
		ReportsDir: dir,
	})
	return svc, repo, pRepo, dir
}

func TestReportService_CreateValidates(t *testing.T) {
	svc, _, _, _ := newReportServiceForTest(t)
	ctx := context.Background()
	if _, err := svc.CreateTemplate(ctx, domain.ReportTemplate{Name: "", OutputFormat: domain.ReportFormatXLSX, PortfolioIDs: []string{"p1"}}); err == nil {
		t.Fatal("blank name should fail")
	}
	id, err := svc.CreateTemplate(ctx, domain.ReportTemplate{Name: "W", OutputFormat: domain.ReportFormatMarkdown, Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{"p1"}})
	if err != nil || id == "" {
		t.Fatalf("valid create failed: %v", err)
	}
}

func TestReportService_RenderWritesFileAndCompletesRun(t *testing.T) {
	svc, repo, pRepo, dir := newReportServiceForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "Growth", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	tid, _ := svc.CreateTemplate(ctx, domain.ReportTemplate{
		Name: "W", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{"portfolio_overview", "ai_summary", "performance", "alerts"}, PortfolioIDs: []string{pid},
	})

	runID, err := svc.Render(ctx, tid, "manual")
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	run := repo.runs[runID]
	if run.Status != domain.ReportRunCompleted {
		t.Fatalf("expected completed, got %q (err=%q)", run.Status, run.ErrorMessage)
	}
	if run.FilePath == "" {
		t.Fatal("expected file path set")
	}
	// file exists under dir and contains portfolio name + ai summary
	if !filepath.HasPrefix(run.FilePath, dir) {
		t.Fatalf("file should be under reports dir: %s", run.FilePath)
	}
	b, err := os.ReadFile(run.FilePath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	s := string(b)
	if !contains(s, "Growth") || !contains(s, "AI says buy") {
		t.Fatalf("report content missing expected sections:\n%s", s)
	}
}

func TestReportService_RenderUnknownFormatFails(t *testing.T) {
	svc, repo, pRepo, _ := newReportServiceForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})
	// Inject a template with a format that has no registered renderer by tampering the repo directly.
	repo.templates["tbad"] = domain.ReportTemplate{ID: "tbad", Name: "bad", OutputFormat: domain.ReportFormat("pdf"), PortfolioIDs: []string{pid}}
	if _, err := svc.Render(ctx, "tbad", "manual"); err == nil {
		t.Fatal("expected error for unknown format")
	}
}

func contains(s, sub string) bool { return len(s) >= len(sub) && (func() bool { return indexOf(s, sub) >= 0 })() }
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
```

- [ ] **Step 3: Implement `report_service.go`**

```go
package application

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/reportgen"
)

var ErrReportNotFound = errors.New("report not found")

type ReportRepo interface {
	CreateTemplate(ctx context.Context, t domain.ReportTemplate) (string, error)
	GetTemplate(ctx context.Context, id string) (domain.ReportTemplate, error)
	ListTemplates(ctx context.Context) ([]domain.ReportTemplate, error)
	UpdateTemplate(ctx context.Context, t domain.ReportTemplate) error
	DeleteTemplate(ctx context.Context, id string) error
	CreateRun(ctx context.Context, templateID, triggeredBy string) (string, error)
	CompleteRun(ctx context.Context, id, filePath string, format domain.ReportFormat) error
	FailRun(ctx context.Context, id, message string) error
	GetRun(ctx context.Context, id string) (domain.ReportRun, error)
	ListRunsByTemplate(ctx context.Context, templateID string, limit int) ([]domain.ReportRun, error)
}

// LatestRunReader returns a portfolio's latest completed analysis (for ai_summary).
type LatestRunReader interface {
	GetLatestCompleted(ctx context.Context, portfolioID string) (domain.AnalysisRun, bool, error)
}

// PerformanceReader computes a portfolio's performance series.
type PerformanceReader interface {
	Series(ctx context.Context, portfolioID, rng string) (Performance, error)
}

// AlertEventReader lists recent alert events.
type AlertEventReader interface {
	ListEventsByPortfolio(ctx context.Context, portfolioID string, limit int) ([]domain.AlertEvent, error)
}

// ReportMailer emails a rendered report file (optional; may be nil).
type ReportMailer interface {
	Send(ctx context.Context, recipients []string, subject, body, attachmentPath string) error
}

type ReportServiceArgs struct {
	Reports    ReportRepo
	Portfolios PortfolioRepo
	LatestRun  LatestRunReader
	Perf       PerformanceReader
	Alerts     AlertEventReader
	Renderers  []reportgen.Renderer
	ReportsDir string
	Mailer     ReportMailer // optional
}

type ReportService struct {
	reports    ReportRepo
	portfolios PortfolioRepo
	latestRun  LatestRunReader
	perf       PerformanceReader
	alerts     AlertEventReader
	renderers  map[string]reportgen.Renderer
	reportsDir string
	mailer     ReportMailer
}

func NewReportService(args ReportServiceArgs) *ReportService {
	renderers := make(map[string]reportgen.Renderer, len(args.Renderers))
	for _, r := range args.Renderers {
		renderers[r.Format()] = r
	}
	dir := args.ReportsDir
	if dir == "" {
		dir = "./data/reports"
	}
	return &ReportService{
		reports: args.Reports, portfolios: args.Portfolios, latestRun: args.LatestRun,
		perf: args.Perf, alerts: args.Alerts, renderers: renderers, reportsDir: dir, mailer: args.Mailer,
	}
}

func (s *ReportService) CreateTemplate(ctx context.Context, t domain.ReportTemplate) (string, error) {
	if err := domain.ValidateReportTemplate(t); err != nil {
		return "", err
	}
	return s.reports.CreateTemplate(ctx, t)
}

func (s *ReportService) GetTemplate(ctx context.Context, id string) (domain.ReportTemplate, error) {
	return s.reports.GetTemplate(ctx, id)
}
func (s *ReportService) ListTemplates(ctx context.Context) ([]domain.ReportTemplate, error) {
	return s.reports.ListTemplates(ctx)
}
func (s *ReportService) UpdateTemplate(ctx context.Context, id string, t domain.ReportTemplate) error {
	t.ID = id
	if err := domain.ValidateReportTemplate(t); err != nil {
		return err
	}
	return s.reports.UpdateTemplate(ctx, t)
}
func (s *ReportService) DeleteTemplate(ctx context.Context, id string) error {
	return s.reports.DeleteTemplate(ctx, id)
}
func (s *ReportService) ListRuns(ctx context.Context, templateID string, limit int) ([]domain.ReportRun, error) {
	return s.reports.ListRunsByTemplate(ctx, templateID, limit)
}
func (s *ReportService) GetRun(ctx context.Context, id string) (domain.ReportRun, error) {
	return s.reports.GetRun(ctx, id)
}

// Render builds the report data, renders the file, records the run, and (if the
// template has recipients and a mailer is configured) emails the file. Returns runID.
func (s *ReportService) Render(ctx context.Context, templateID, triggeredBy string) (string, error) {
	tpl, err := s.reports.GetTemplate(ctx, templateID)
	if err != nil {
		return "", err
	}
	renderer, ok := s.renderers[string(tpl.OutputFormat)]
	if !ok {
		return "", fmt.Errorf("%w: no renderer for format %q", domain.ErrInvalidReport, tpl.OutputFormat)
	}

	runID, err := s.reports.CreateRun(ctx, templateID, triggeredBy)
	if err != nil {
		return "", fmt.Errorf("report render: create run: %w", err)
	}

	data := s.buildData(ctx, tpl)

	dir := filepath.Join(s.reportsDir, templateID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		_ = s.reports.FailRun(ctx, runID, err.Error())
		return runID, fmt.Errorf("report render: mkdir: %w", err)
	}
	outPath := filepath.Join(dir, runID+"."+tpl.OutputFormat.Ext())
	if err := renderer.Render(data, tpl.Sections, outPath); err != nil {
		_ = s.reports.FailRun(ctx, runID, err.Error())
		return runID, fmt.Errorf("report render: %w", err)
	}
	if err := s.reports.CompleteRun(ctx, runID, outPath, tpl.OutputFormat); err != nil {
		return runID, fmt.Errorf("report render: complete run: %w", err)
	}

	// Best-effort email; never fail the run on a mail error.
	if s.mailer != nil && len(tpl.EmailRecipients) > 0 {
		subject := fmt.Sprintf("报表: %s", tpl.Name)
		body := fmt.Sprintf("附件为报表「%s」，生成于 %s。", tpl.Name, data.GeneratedAt.Format("2006-01-02 15:04"))
		_ = s.mailer.Send(ctx, tpl.EmailRecipients, subject, body, outPath)
	}
	return runID, nil
}

func (s *ReportService) buildData(ctx context.Context, tpl domain.ReportTemplate) reportgen.ReportData {
	data := reportgen.ReportData{
		GeneratedAt: time.Now().UTC(),
		Title:       tpl.Name,
		Portfolios:  make([]reportgen.PortfolioSection, 0, len(tpl.PortfolioIDs)),
	}
	for _, pid := range tpl.PortfolioIDs {
		portfolio, err := s.portfolios.Get(ctx, pid)
		if err != nil {
			continue // skip portfolios that no longer exist
		}
		sec := reportgen.PortfolioSection{Name: portfolio.Name}

		// holdings: prefer the latest completed run's analyzed holdings (have quotes);
		// fall back to the portfolio's plain holdings.
		latest, ok, _ := s.latestRun.GetLatestCompleted(ctx, pid)
		if ok {
			sec.Holdings = latest.Holdings
			sec.AISummaryMD = latest.Report
		}
		if len(sec.Holdings) == 0 {
			for _, h := range portfolio.Holdings {
				sec.Holdings = append(sec.Holdings, domain.AnalyzedHolding{Code: h.Code, Amount: h.Amount})
			}
		}

		if perf, err := s.perf.Series(ctx, pid, "all"); err == nil {
			sec.CumulativeReturnPct = perf.CumulativeReturnPct
			sec.MaxDrawdownPct = perf.MaxDrawdownPct
			for _, p := range perf.Points {
				sec.ValuePoints = append(sec.ValuePoints, reportgen.ValuePoint{T: p.T, Value: p.Value})
			}
		}
		if events, err := s.alerts.ListEventsByPortfolio(ctx, pid, 10); err == nil {
			sec.RecentEvents = events
		}
		data.Portfolios = append(data.Portfolios, sec)
	}
	return data
}
```

- [ ] **Step 4: Run tests + full suite**

```bash
cd backend && go test ./internal/infrastructure/notifier/ ./internal/application/ -v -count=1
cd backend && go test ./... -count=1 && go vet ./...
```
Expected: all PASS. (`PortfolioRepo` is the existing application port from Phase 1; `Performance` is the Phase 4 type. No import cycle: application→reportgen only.)

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/notifier/report_mailer.go backend/internal/infrastructure/notifier/report_mailer_test.go backend/internal/application/report_service.go backend/internal/application/report_service_test.go
git commit -m "Phase 5: add ReportMailer + ReportService (template CRUD + render orchestration)"
```

---

## Task 5: HTTP handlers + router + main wiring + generate_report scheduler + dashboard reports

**Files:**
- Create: `backend/internal/interfaces/http/handlers_report.go`
- Create: `backend/internal/interfaces/http/handlers_report_test.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/internal/application/dashboard_service.go` (add RecentReports + DashReportReader)
- Modify: `backend/internal/application/dashboard_service_test.go`
- Modify: `backend/main.go`

- [ ] **Step 1: Implement report handlers**

Create `backend/internal/interfaces/http/handlers_report.go`:
```go
package httpapi

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type ReportUseCase interface {
	CreateTemplate(ctx context.Context, t domain.ReportTemplate) (string, error)
	GetTemplate(ctx context.Context, id string) (domain.ReportTemplate, error)
	ListTemplates(ctx context.Context) ([]domain.ReportTemplate, error)
	UpdateTemplate(ctx context.Context, id string, t domain.ReportTemplate) error
	DeleteTemplate(ctx context.Context, id string) error
	Render(ctx context.Context, templateID, triggeredBy string) (string, error)
	ListRuns(ctx context.Context, templateID string, limit int) ([]domain.ReportRun, error)
	GetRun(ctx context.Context, id string) (domain.ReportRun, error)
}

type ReportHandler struct {
	reports ReportUseCase
}

func NewReportHandler(r ReportUseCase) ReportHandler { return ReportHandler{reports: r} }

type reportTemplatePayload struct {
	Name            string   `json:"name"`
	OutputFormat    string   `json:"output_format"`
	Sections        []string `json:"sections"`
	PortfolioIDs    []string `json:"portfolio_ids"`
	EmailRecipients []string `json:"email_recipients"`
}

func (p reportTemplatePayload) toDomain() domain.ReportTemplate {
	return domain.ReportTemplate{
		Name: p.Name, OutputFormat: domain.ReportFormat(p.OutputFormat),
		Sections: p.Sections, PortfolioIDs: p.PortfolioIDs, EmailRecipients: p.EmailRecipients,
	}
}

func (h ReportHandler) ListTemplates(c *gin.Context) {
	items, err := h.reports.ListTemplates(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h ReportHandler) CreateTemplate(c *gin.Context) {
	var req reportTemplatePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	id, err := h.reports.CreateTemplate(c.Request.Context(), req.toDomain())
	if err != nil {
		writeReportError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h ReportHandler) GetTemplate(c *gin.Context) {
	t, err := h.reports.GetTemplate(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeReportError(c, err)
		return
	}
	c.JSON(http.StatusOK, t)
}

func (h ReportHandler) UpdateTemplate(c *gin.Context) {
	var req reportTemplatePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := h.reports.UpdateTemplate(c.Request.Context(), c.Param("id"), req.toDomain()); err != nil {
		writeReportError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h ReportHandler) DeleteTemplate(c *gin.Context) {
	if err := h.reports.DeleteTemplate(c.Request.Context(), c.Param("id")); err != nil {
		writeReportError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h ReportHandler) Render(c *gin.Context) {
	runID, err := h.reports.Render(c.Request.Context(), c.Param("id"), "manual")
	if err != nil {
		writeReportError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"run_id": runID})
}

func (h ReportHandler) ListRuns(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.reports.ListRuns(c.Request.Context(), c.Query("template_id"), limit)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, runs)
}

func (h ReportHandler) GetRun(c *gin.Context) {
	run, err := h.reports.GetRun(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeReportError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (h ReportHandler) Download(c *gin.Context) {
	run, err := h.reports.GetRun(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeReportError(c, err)
		return
	}
	if run.Status != domain.ReportRunCompleted || run.FilePath == "" {
		writeError(c, http.StatusConflict, "NOT_READY", "report is not ready for download")
		return
	}
	filename := filepath.Base(run.FilePath)
	c.FileAttachment(run.FilePath, filename)
}

func writeReportError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrReportNotFound), errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidReport):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}
```

- [ ] **Step 2: Wire routes in router.go**

Add to `RouterArgs`:
```go
	ReportHandler       ReportHandler
```
Inside the `api` group:
```go
		api.GET("/report-templates", args.ReportHandler.ListTemplates)
		api.POST("/report-templates", requireJSONContentType(), args.ReportHandler.CreateTemplate)
		api.GET("/report-templates/:id", args.ReportHandler.GetTemplate)
		api.PUT("/report-templates/:id", requireJSONContentType(), args.ReportHandler.UpdateTemplate)
		api.DELETE("/report-templates/:id", args.ReportHandler.DeleteTemplate)
		api.POST("/report-templates/:id/render", args.ReportHandler.Render)
		api.GET("/report-runs", args.ReportHandler.ListRuns)
		api.GET("/report-runs/:id", args.ReportHandler.GetRun)
		api.GET("/report-runs/:id/download", args.ReportHandler.Download)
```
**Gin note:** `/report-templates/:id` and `/report-runs/:id` are different top-level segments → no wildcard conflict. `/report-runs/:id` and `/report-runs/:id/download` share `:id` consistently.

- [ ] **Step 3: Add RecentReports to DashboardService**

Edit `backend/internal/application/dashboard_service.go`:
- Add port:
```go
type DashReportReader interface {
	ListRecentRuns(ctx context.Context, limit int) ([]domain.ReportRun, error)
}
```
- Add `Reports DashReportReader` to `DashboardServiceArgs` + a `reports DashReportReader` field + assign in constructor.
- Add `RecentReports []domain.ReportRun \`json:"recent_reports"\`` to `Overview`.
- In `GetOverview`, after the schedules block, add (nil-safe since Reports is optional in older tests):
```go
	if s.reports != nil {
		reports, err := s.reports.ListRecentRuns(ctx, 5)
		if err != nil {
			return ov, err
		}
		ov.RecentReports = reports
	}
	if ov.RecentReports == nil {
		ov.RecentReports = []domain.ReportRun{}
	}
```

Edit `backend/internal/application/dashboard_service_test.go`: add a `fakeDashReports` implementing `ListRecentRuns` returning one run, pass it via `Reports:` in the existing `TestDashboard_GetOverview`, and assert `len(ov.RecentReports) == 1`.

- [ ] **Step 4: Write handler test**

Create `backend/internal/interfaces/http/handlers_report_test.go`:
```go
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/domain"
)

type fakeReportUC struct {
	created  domain.ReportTemplate
	createErr error
	runID    string
}

func (f *fakeReportUC) CreateTemplate(_ context.Context, t domain.ReportTemplate) (string, error) {
	f.created = t
	if f.createErr != nil {
		return "", f.createErr
	}
	return "tpl-1", nil
}
func (f *fakeReportUC) GetTemplate(_ context.Context, _ string) (domain.ReportTemplate, error) {
	return domain.ReportTemplate{ID: "t1", Name: "W"}, nil
}
func (f *fakeReportUC) ListTemplates(_ context.Context) ([]domain.ReportTemplate, error) {
	return []domain.ReportTemplate{{ID: "t1", Name: "W"}}, nil
}
func (f *fakeReportUC) UpdateTemplate(_ context.Context, _ string, _ domain.ReportTemplate) error { return nil }
func (f *fakeReportUC) DeleteTemplate(_ context.Context, _ string) error                          { return nil }
func (f *fakeReportUC) Render(_ context.Context, _, _ string) (string, error)                     { return f.runID, nil }
func (f *fakeReportUC) ListRuns(_ context.Context, _ string, _ int) ([]domain.ReportRun, error) {
	return []domain.ReportRun{{ID: "r1", Status: domain.ReportRunCompleted}}, nil
}
func (f *fakeReportUC) GetRun(_ context.Context, _ string) (domain.ReportRun, error) {
	return domain.ReportRun{ID: "r1", Status: domain.ReportRunCompleted}, nil
}

func newReportRouter(t *testing.T, uc *fakeReportUC) http.Handler {
	t.Helper()
	return NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		ReportHandler:    NewReportHandler(uc),
		AllowedOrigins:   []string{"*"},
	})
}

func TestCreateReportTemplate(t *testing.T) {
	uc := &fakeReportUC{}
	r := newReportRouter(t, uc)
	body, _ := json.Marshal(map[string]any{
		"name": "Weekly", "output_format": "xlsx",
		"sections": []string{"portfolio_overview", "performance"}, "portfolio_ids": []string{"p1"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/report-templates", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.created.Name != "Weekly" || uc.created.OutputFormat != domain.ReportFormatXLSX || len(uc.created.Sections) != 2 {
		t.Fatalf("create not forwarded: %+v", uc.created)
	}
}

func TestCreateReportInvalid(t *testing.T) {
	uc := &fakeReportUC{createErr: domain.ErrInvalidReport}
	r := newReportRouter(t, uc)
	body, _ := json.Marshal(map[string]any{"name": "", "output_format": "xlsx"})
	req := httptest.NewRequest(http.MethodPost, "/api/report-templates", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestRenderReport(t *testing.T) {
	uc := &fakeReportUC{runID: "run-9"}
	r := newReportRouter(t, uc)
	req := httptest.NewRequest(http.MethodPost, "/api/report-templates/t1/render", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d", rec.Code)
	}
	var resp map[string]string
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["run_id"] != "run-9" {
		t.Fatalf("expected run_id run-9, got %v", resp)
	}
}
```

- [ ] **Step 5: Run backend tests**

```bash
cd backend && go test ./internal/interfaces/http/ ./internal/application/ -v -count=1
cd backend && go test ./... -count=1 && go vet ./...
```
Expected: all PASS (incl. updated dashboard test + existing tests with zero-valued ReportHandler).

- [ ] **Step 6: Wire main.go**

After the report/perf/alert services exist, build:
```go
	reportRepo := repository.NewReportRepository(conn)
	reportMailer := notifier.NewReportMailer(settingsService)
	reportsDir := envOrDefault("REPORTS_DIR", filepath.Join(filepath.Dir(dbPath), "reports"))
	reportService := application.NewReportService(application.ReportServiceArgs{
		Reports:    reportRepo,
		Portfolios: portfolioRepo,
		LatestRun:  runRepo,
		Perf:       performanceService,
		Alerts:     alertRepo,
		Renderers: []reportgen.Renderer{
			reportgen.NewMarkdownRenderer(),
			reportgen.NewHTMLRenderer(),
			reportgen.NewXLSXRenderer(),
		},
		ReportsDir: reportsDir,
		Mailer:     reportMailer,
	})
```
Add imports: `"path/filepath"`, `"market-backend/internal/infrastructure/reportgen"`.

Register the `generate_report` scheduler handler (next to the others):
```go
	scheduleService.RegisterHandler(domain.JobKindGenerateReport, func(ctx context.Context, job domain.ScheduledJob) error {
		var p domain.GenerateReportPayload
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return fmt.Errorf("bad payload: %w", err)
		}
		if p.TemplateID == "" {
			return fmt.Errorf("payload missing template_id")
		}
		_, err := reportService.Render(ctx, p.TemplateID, "scheduled")
		return err
	})
```

Add the dashboard `Reports` port + the report handler to NewRouter:
```go
	dashboardService := application.NewDashboardService(application.DashboardServiceArgs{
		Portfolios:    portfolioRepo,
		Runs:          runRepo,
		Notifications: notificationService,
		Alerts:        alertRepo,
		Schedules:     scheduleRepo,
		Reports:       reportRepo,
	})
```
(Adjust the existing dashboardService construction to add `Reports: reportRepo`.) And:
```go
		ReportHandler:       httpapi.NewReportHandler(reportService),
```
**Type checks:** `runRepo` satisfies `application.LatestRunReader` (GetLatestCompleted from Task 2); `performanceService` satisfies `PerformanceReader` (Series); `alertRepo` satisfies `AlertEventReader` (ListEventsByPortfolio); `reportRepo` satisfies `ReportRepo`, `DashReportReader`; `reportMailer` satisfies `application.ReportMailer`; `reportService` satisfies `httpapi.ReportUseCase`.

- [ ] **Step 7: Build + smoke (markdown render end-to-end, no AI key needed)**

```bash
cd backend && go build -o /tmp/market-p5 . && echo build-ok
rm -f /tmp/p5.db /tmp/p5.db-wal /tmp/p5.db-shm; rm -rf /tmp/p5-reports
DB_PATH=/tmp/p5.db REPORTS_DIR=/tmp/p5-reports /tmp/market-p5 >/tmp/p5.log 2>&1 &
SRV=$!
sleep 2
PID=$(curl -sS -X POST http://localhost:8000/api/portfolios -H 'Content-Type: application/json' -d '{"name":"Rep","holdings":[{"code":"AAPL","amount":100}]}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
TID=$(curl -sS -X POST http://localhost:8000/api/report-templates -H 'Content-Type: application/json' -d "{\"name\":\"Weekly\",\"output_format\":\"markdown\",\"sections\":[\"portfolio_overview\",\"performance\",\"alerts\"],\"portfolio_ids\":[\"$PID\"]}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "template=$TID"
RID=$(curl -sS -X POST http://localhost:8000/api/report-templates/$TID/render | python3 -c 'import sys,json;print(json.load(sys.stdin)["run_id"])')
echo "run=$RID"
sleep 1
echo "=== run status ==="; curl -sS "http://localhost:8000/api/report-runs?template_id=$TID"
echo; echo "=== download (first 200 chars of markdown) ==="; curl -sS "http://localhost:8000/api/report-runs/$RID/download" | head -c 200
echo; echo "=== invalid template (no portfolios) -> 400 ==="; curl -sS -o /dev/null -w '%{http_code}\n' -X POST http://localhost:8000/api/report-templates -H 'Content-Type: application/json' -d '{"name":"bad","output_format":"xlsx","portfolio_ids":[]}'
echo "=== xlsx render ==="; TID2=$(curl -sS -X POST http://localhost:8000/api/report-templates -H 'Content-Type: application/json' -d "{\"name\":\"X\",\"output_format\":\"xlsx\",\"sections\":[\"portfolio_overview\"],\"portfolio_ids\":[\"$PID\"]}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
RID2=$(curl -sS -X POST http://localhost:8000/api/report-templates/$TID2/render | python3 -c 'import sys,json;print(json.load(sys.stdin)["run_id"])')
sleep 1; curl -sS -o /tmp/p5-out.xlsx "http://localhost:8000/api/report-runs/$RID2/download"; file /tmp/p5-out.xlsx 2>/dev/null || ls -l /tmp/p5-out.xlsx
kill $SRV 2>/dev/null; wait $SRV 2>/dev/null
lsof -ti tcp:8000 >/dev/null 2>&1 && echo "PORT BOUND" || echo "port clear"
rm -f /tmp/p5.db /tmp/p5.db-wal /tmp/p5.db-shm /tmp/market-p5 /tmp/p5-out.xlsx; rm -rf /tmp/p5-reports
```
Expected: template + run created; run status `completed`; markdown download contains "Rep"/"持仓"; invalid template → 400; xlsx download is a non-empty file (zip-format). Port clear.

- [ ] **Step 8: Commit**

```bash
git add backend/internal/interfaces/http/handlers_report.go backend/internal/interfaces/http/handlers_report_test.go backend/internal/interfaces/http/router.go backend/internal/application/dashboard_service.go backend/internal/application/dashboard_service_test.go backend/main.go
git commit -m "Phase 5: wire report HTTP + generate_report scheduler + dashboard recent reports"
```

---

## Task 6: Frontend report-api client

**Files:**
- Create: `frontend/src/lib/report-api.ts`
- Create: `frontend/src/lib/report-api.test.ts`

- [ ] **Step 1: report-api.ts**

```ts
import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 60_000,
})

export type ReportFormat = 'markdown' | 'html' | 'xlsx'
export type ReportSection = 'portfolio_overview' | 'ai_summary' | 'performance' | 'alerts'

export type ReportTemplate = {
  id: string
  name: string
  output_format: ReportFormat
  sections: string[]
  portfolio_ids: string[]
  email_recipients: string[]
  created_at: string
  updated_at: string
}

export type ReportTemplateInput = {
  name: string
  output_format: ReportFormat
  sections: string[]
  portfolio_ids: string[]
  email_recipients: string[]
}

export type ReportRun = {
  id: string
  template_id: string
  triggered_by: string
  status: 'running' | 'completed' | 'failed'
  generated_at: string
  completed_at?: string
  file_path: string
  output_format: ReportFormat
  error_message: string
}

export const FORMAT_LABELS: Record<ReportFormat, string> = {
  markdown: 'Markdown',
  html: 'HTML',
  xlsx: 'Excel (XLSX)',
}

export const SECTION_LABELS: Record<ReportSection, string> = {
  portfolio_overview: '持仓概览',
  ai_summary: 'AI 分析摘要',
  performance: '绩效指标',
  alerts: '近期告警',
}

const apiBase = import.meta.env.VITE_API_BASE_URL ?? '/api'
// Direct browser download URL (served as a file attachment by the backend).
export function downloadUrl(runId: string): string {
  return `${apiBase}/report-runs/${runId}/download`
}

export async function listTemplates(): Promise<ReportTemplate[]> {
  return (await client.get<ReportTemplate[]>('/report-templates')).data
}
export async function getTemplate(id: string): Promise<ReportTemplate> {
  return (await client.get<ReportTemplate>(`/report-templates/${id}`)).data
}
export async function createTemplate(input: ReportTemplateInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>('/report-templates', input)).data
}
export async function updateTemplate(id: string, input: ReportTemplateInput): Promise<void> {
  await client.put(`/report-templates/${id}`, input)
}
export async function deleteTemplate(id: string): Promise<void> {
  await client.delete(`/report-templates/${id}`)
}
export async function renderTemplate(id: string): Promise<{ run_id: string }> {
  return (await client.post<{ run_id: string }>(`/report-templates/${id}/render`)).data
}
export async function listRuns(templateId?: string, limit = 50): Promise<ReportRun[]> {
  return (await client.get<ReportRun[]>('/report-runs', { params: { template_id: templateId, limit } })).data
}
```

- [ ] **Step 2: report-api.test.ts**

```ts
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('report-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('createTemplate POSTs the input', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'new' } })
    const { createTemplate } = await import('./report-api')
    const res = await createTemplate({ name: 'W', output_format: 'xlsx', sections: ['performance'], portfolio_ids: ['p1'], email_recipients: [] })
    expect(res.id).toBe('new')
    expect(mockedAxios.post).toHaveBeenCalledWith('/report-templates', expect.objectContaining({ name: 'W', output_format: 'xlsx' }))
  })

  it('renderTemplate POSTs the render endpoint', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { run_id: 'r1' } })
    const { renderTemplate } = await import('./report-api')
    const res = await renderTemplate('t1')
    expect(res.run_id).toBe('r1')
    expect(mockedAxios.post).toHaveBeenCalledWith('/report-templates/t1/render')
  })

  it('downloadUrl builds the file URL', async () => {
    const { downloadUrl } = await import('./report-api')
    expect(downloadUrl('r9')).toContain('/report-runs/r9/download')
  })
})
```

- [ ] **Step 3: Test + lint + build**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS.

- [ ] **Step 4: Commit**

```bash
git add frontend/src/lib/report-api.ts frontend/src/lib/report-api.test.ts
git commit -m "Phase 5: frontend report API client"
```

---

## Task 7: Frontend reports pages (templates list/form + runs/download) + nav + routes

**Files:**
- Create: `frontend/src/pages/ReportsPage.tsx`
- Create: `frontend/src/pages/ReportFormPage.tsx`
- Create: `frontend/src/pages/ReportRunsPage.tsx`
- Create: `frontend/src/pages/ReportsPage.test.tsx`
- Modify: `frontend/src/router.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`

Follow established patterns (TanStack Query; form = prop-driven inner form + `key`-reset; NO `useEffect`+`setState`).

- [ ] **Step 1: ReportsPage.tsx (templates list + render-now + delete)**

```tsx
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FileText, Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { FORMAT_LABELS, deleteTemplate, listTemplates, renderTemplate } from '@/lib/report-api'

export function ReportsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError } = useQuery({ queryKey: ['report-templates'], queryFn: listTemplates })

  const render = useMutation({
    mutationFn: (id: string) => renderTemplate(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['report-runs'] })
      alert('已开始生成，稍后可在「生成记录」下载。')
    },
  })
  const del = useMutation({
    mutationFn: (id: string) => deleteTemplate(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['report-templates'] }),
  })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">报表</h1>
        <div className="flex gap-2">
          <Button asChild variant="outline"><Link to="/report-runs">生成记录</Link></Button>
          <Button asChild><Link to="/reports/new"><Plus className="h-4 w-4" /> 新建模板</Link></Button>
        </div>
      </div>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {isError && <p className="text-sm text-red-600">加载失败</p>}
      {data && data.length === 0 && (
        <Card><CardContent className="flex flex-col items-center gap-3 py-12 text-center text-slate-500"><FileText className="h-8 w-8" /><p>还没有报表模板。点击「新建模板」创建。</p></CardContent></Card>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((t) => (
          <Card key={t.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle><Link to={`/reports/${t.id}/edit`} className="hover:underline">{t.name}</Link></CardTitle>
              <Button variant="ghost" size="icon" onClick={() => del.mutate(t.id)}><Trash2 className="h-4 w-4" /></Button>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <p className="text-slate-500">{FORMAT_LABELS[t.output_format]} · {t.portfolio_ids.length} 个组合 · {t.sections.length} 个区块</p>
              {t.email_recipients.length > 0 && <p className="text-xs text-slate-400">邮件: {t.email_recipients.join(', ')}</p>}
              <Button size="sm" onClick={() => render.mutate(t.id)} disabled={render.isPending}>立即生成</Button>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
```

- [ ] **Step 2: ReportFormPage.tsx (create + edit)**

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
  FORMAT_LABELS,
  SECTION_LABELS,
  createTemplate,
  getTemplate,
  updateTemplate,
  type ReportFormat,
  type ReportSection,
  type ReportTemplate,
} from '@/lib/report-api'

const FORMATS: ReportFormat[] = ['markdown', 'html', 'xlsx']
const SECTIONS: ReportSection[] = ['portfolio_overview', 'ai_summary', 'performance', 'alerts']

type FormProps = { initial?: ReportTemplate; onDone: (id: string) => void }

function ReportForm({ initial, onDone }: FormProps) {
  const isEdit = !!initial
  const [name, setName] = useState(initial?.name ?? '')
  const [format, setFormat] = useState<ReportFormat>(initial?.output_format ?? 'xlsx')
  const [sections, setSections] = useState<string[]>(initial?.sections ?? ['portfolio_overview', 'performance'])
  const [portfolioIds, setPortfolioIds] = useState<string[]>(initial?.portfolio_ids ?? [])
  const [recipients, setRecipients] = useState(initial?.email_recipients.join(', ') ?? '')
  const [error, setError] = useState('')

  const { data: portfolios } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })

  const toggle = (arr: string[], v: string) => (arr.includes(v) ? arr.filter((x) => x !== v) : [...arr, v])

  const mutation = useMutation({
    mutationFn: async () => {
      if (!name.trim()) throw new Error('请填写名称')
      if (portfolioIds.length === 0) throw new Error('请至少选择一个组合')
      const input = {
        name: name.trim(),
        output_format: format,
        sections,
        portfolio_ids: portfolioIds,
        email_recipients: recipients.split(/[,\s]+/).map((s) => s.trim()).filter(Boolean),
      }
      if (isEdit) {
        await updateTemplate(initial!.id, input)
        return initial!.id
      }
      return (await createTemplate(input)).id
    },
    onSuccess: onDone,
    onError: (err) => setError(err instanceof Error ? err.message : '保存失败'),
  })

  return (
    <Card className="max-w-2xl">
      <CardHeader><CardTitle>{isEdit ? '编辑报表模板' : '新建报表模板'}</CardTitle></CardHeader>
      <CardContent>
        <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); setError(''); mutation.mutate() }}>
          <div className="space-y-2">
            <Label htmlFor="name">名称</Label>
            <Input id="name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="format">输出格式</Label>
            <select id="format" className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm" value={format} onChange={(e) => setFormat(e.target.value as ReportFormat)}>
              {FORMATS.map((f) => <option key={f} value={f}>{FORMAT_LABELS[f]}</option>)}
            </select>
          </div>
          <div className="space-y-2">
            <Label>区块</Label>
            <div className="flex flex-wrap gap-3 text-sm">
              {SECTIONS.map((s) => (
                <label key={s} className="flex items-center gap-2">
                  <input type="checkbox" checked={sections.includes(s)} onChange={() => setSections((cur) => toggle(cur, s))} />
                  {SECTION_LABELS[s]}
                </label>
              ))}
            </div>
          </div>
          <div className="space-y-2">
            <Label>组合（可多选）</Label>
            <div className="flex flex-wrap gap-3 text-sm">
              {portfolios?.map((p) => (
                <label key={p.id} className="flex items-center gap-2">
                  <input type="checkbox" checked={portfolioIds.includes(p.id)} onChange={() => setPortfolioIds((cur) => toggle(cur, p.id))} />
                  {p.name}
                </label>
              ))}
              {portfolios && portfolios.length === 0 && <span className="text-slate-400">先创建组合</span>}
            </div>
          </div>
          <div className="space-y-2">
            <Label htmlFor="recipients">邮件收件人（逗号分隔，可选）</Label>
            <Input id="recipients" placeholder="me@example.com" value={recipients} onChange={(e) => setRecipients(e.target.value)} />
          </div>
          {error && <p className="text-sm text-red-600">{error}</p>}
          <Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? '保存中…' : '保存'}</Button>
        </form>
      </CardContent>
    </Card>
  )
}

export function ReportFormPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const isEdit = !!id

  const { data: existing, isLoading } = useQuery({ queryKey: ['report-template', id], queryFn: () => getTemplate(id!), enabled: isEdit })

  const onDone = (savedId: string) => {
    queryClient.invalidateQueries({ queryKey: ['report-templates'] })
    queryClient.invalidateQueries({ queryKey: ['report-template', savedId] })
    navigate('/reports')
  }

  if (isEdit && isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  return <ReportForm key={existing?.id ?? 'new'} initial={existing} onDone={onDone} />
}
```

- [ ] **Step 3: ReportRunsPage.tsx (runs list + download)**

```tsx
import { useQuery } from '@tanstack/react-query'
import { Download } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { downloadUrl, listRuns } from '@/lib/report-api'

const statusLabels: Record<string, string> = { running: '生成中', completed: '完成', failed: '失败' }

export function ReportRunsPage() {
  const { data, isLoading } = useQuery({ queryKey: ['report-runs'], queryFn: () => listRuns(undefined, 50), refetchInterval: 5000 })

  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold text-slate-950">报表生成记录</h1>
      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {data && data.length === 0 && <p className="text-sm text-slate-500">还没有生成记录。</p>}
      <Card>
        <CardHeader><CardTitle>最近生成</CardTitle></CardHeader>
        <CardContent>
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-slate-500"><th className="py-1">时间</th><th>格式</th><th>状态</th><th>触发</th><th></th></tr>
            </thead>
            <tbody>
              {data?.map((run) => (
                <tr key={run.id} className="border-t border-slate-100">
                  <td className="py-1.5">{new Date(run.generated_at).toLocaleString()}</td>
                  <td className="py-1.5 uppercase">{run.output_format}</td>
                  <td className="py-1.5">{statusLabels[run.status] ?? run.status}{run.error_message ? `: ${run.error_message}` : ''}</td>
                  <td className="py-1.5">{run.triggered_by}</td>
                  <td className="py-1.5">
                    {run.status === 'completed' && (
                      <a href={downloadUrl(run.id)} className="inline-flex items-center gap-1 text-indigo-600 hover:underline">
                        <Download className="h-4 w-4" /> 下载
                      </a>
                    )}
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

- [ ] **Step 4: Routes + nav**

Edit `frontend/src/router.tsx` — add imports + routes (before settings):
```tsx
import { ReportsPage } from '@/pages/ReportsPage'
import { ReportFormPage } from '@/pages/ReportFormPage'
import { ReportRunsPage } from '@/pages/ReportRunsPage'
```
```tsx
      { path: 'reports', element: <ReportsPage /> },
      { path: 'reports/new', element: <ReportFormPage /> },
      { path: 'reports/:id/edit', element: <ReportFormPage /> },
      { path: 'report-runs', element: <ReportRunsPage /> },
```
Edit `frontend/src/layouts/AppLayout.tsx` — add `FileText` to the lucide import and a nav item (after 告警):
```tsx
  { to: '/reports', label: '报表', icon: FileText },
```

- [ ] **Step 5: ReportsPage.test.tsx**

```tsx
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ReportsPage } from './ReportsPage'

vi.mock('@/lib/report-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/report-api')>('@/lib/report-api')
  return { ...actual, listTemplates: vi.fn(), renderTemplate: vi.fn(), deleteTemplate: vi.fn() }
})
import { listTemplates } from '@/lib/report-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><ReportsPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('ReportsPage', () => {
  beforeEach(() => {
    vi.mocked(listTemplates).mockResolvedValue([
      { id: 't1', name: '周报', output_format: 'xlsx', sections: ['performance'], portfolio_ids: ['p1'], email_recipients: [], created_at: '', updated_at: '' },
    ])
  })
  afterEach(() => cleanup())

  it('renders template cards', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('周报')).toBeInTheDocument())
    expect(screen.getByText(/Excel/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '立即生成' })).toBeInTheDocument()
  })
})
```

- [ ] **Step 6: Test + lint + build**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS.

- [ ] **Step 7: Commit**

```bash
git add frontend/src/pages/ReportsPage.tsx frontend/src/pages/ReportFormPage.tsx frontend/src/pages/ReportRunsPage.tsx frontend/src/pages/ReportsPage.test.tsx frontend/src/router.tsx frontend/src/layouts/AppLayout.tsx
git commit -m "Phase 5: reports pages (templates/form/runs) + nav + routes"
```

---

## Task 8: ScheduleFormPage kind selector + Dashboard recent-reports card

**Files:**
- Modify: `frontend/src/lib/schedule-api.ts` (widen JobKind)
- Modify: `frontend/src/pages/ScheduleFormPage.tsx` (kind selector + conditional payload target)
- Modify: `frontend/src/pages/DashboardPage.tsx` (最近报表 card)

- [ ] **Step 1: Widen JobKind in schedule-api.ts**

Change:
```ts
export type JobKind = 'run_portfolio_analysis'
```
to:
```ts
export type JobKind = 'run_portfolio_analysis' | 'evaluate_alerts' | 'generate_report'

export const JOB_KIND_LABELS: Record<JobKind, string> = {
  run_portfolio_analysis: '组合分析',
  evaluate_alerts: '告警检查',
  generate_report: '生成报表',
}
```

- [ ] **Step 2: Generalize ScheduleFormPage**

Edit `frontend/src/pages/ScheduleFormPage.tsx`. The inner form currently hardcodes `kind: 'run_portfolio_analysis'` and always shows a portfolio `<select>`. Generalize:
- Import `listTemplates` from `@/lib/report-api` and `JOB_KIND_LABELS, type JobKind` from `@/lib/schedule-api`.
- Add `kind` state, seeded from `initial?.kind ?? 'run_portfolio_analysis'`.
- Add a 任务类型 `<select>` over the 3 kinds (using JOB_KIND_LABELS).
- When `kind === 'generate_report'`: show a 报表模板 `<select>` (from `listTemplates`) and put `{ template_id }` in the payload. Otherwise show the existing 目标组合 `<select>` and use `{ portfolio_id }`.
- Seed `templateId` from `(initial?.payload as { template_id?: string })?.template_id ?? ''`.
- In the mutation: validate the right target is selected; set `kind` and `payload` accordingly:
  ```ts
  const payload = kind === 'generate_report' ? { template_id: templateId } : { portfolio_id: portfolioId }
  ```
  and `kind` in the input.
- Fetch templates with `useQuery({ queryKey: ['report-templates'], queryFn: listTemplates })`.

Keep the cron presets + enabled checkbox as-is. Keep the prop-driven inner-form + `key`-reset pattern (no useEffect+setState). Read the existing file first and make minimal, targeted edits.

- [ ] **Step 3: Add 最近报表 card to DashboardPage**

Edit `frontend/src/pages/DashboardPage.tsx`. The `Overview` type comes from `@/lib/dashboard-api`. Add `recent_reports` to that type (in dashboard-api.ts) as:
```ts
export type DashReport = { id: string; status: string; output_format: string; generated_at: string }
// add to Overview:
//   recent_reports: DashReport[]
```
(Apply that addition to `dashboard-api.ts` `Overview` type.)

In DashboardPage, add a 4th card to the lower grid (change `lg:grid-cols-3` → `lg:grid-cols-4` for that row, or add a new row) showing recent reports with a download link via `report-api`'s `downloadUrl`:
```tsx
import { FileText } from 'lucide-react'
import { downloadUrl } from '@/lib/report-api'
// ...
<Card>
  <CardHeader className="flex-row items-center gap-2"><FileText className="h-4 w-4 text-slate-500" /><CardTitle className="text-base">最近报表</CardTitle></CardHeader>
  <CardContent className="space-y-2 text-sm">
    {data.recent_reports.length === 0 && <p className="text-slate-400">暂无</p>}
    {data.recent_reports.map((r) => (
      <div key={r.id} className="flex items-center justify-between border-b border-slate-100 pb-1">
        <span className="text-slate-700">{r.output_format.toUpperCase()} · {new Date(r.generated_at).toLocaleString()}</span>
        {r.status === 'completed' && <a href={downloadUrl(r.id)} className="text-xs text-indigo-600 hover:underline">下载</a>}
      </div>
    ))}
    <Link to="/reports" className="text-xs text-indigo-600 hover:underline">报表中心 →</Link>
  </CardContent>
</Card>
```
(Adjust the existing 3-column row to fit a 4th card, or add it under the existing row in its own grid. Keep the existing cards intact.)

- [ ] **Step 4: Test + lint + build**

```bash
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS. The existing `DashboardPage.test.tsx` mock must include `recent_reports: []` — update that test's mock `getOverview` return to add `recent_reports: []` so it still type-checks/passes. The existing `SchedulesPage.test.tsx` should still pass (it doesn't render the form's new fields).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/schedule-api.ts frontend/src/lib/dashboard-api.ts frontend/src/pages/ScheduleFormPage.tsx frontend/src/pages/DashboardPage.tsx frontend/src/pages/DashboardPage.test.tsx
git commit -m "Phase 5: schedule generate_report kind + dashboard recent-reports card"
```

---

## Task 9: End-to-end verification + README

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Full sweeps**

```bash
cd backend && go test ./... -count=1 && go vet ./...
cd frontend && npm run test -- --run && npm run lint && npm run build
```
Expected: all PASS.

- [ ] **Step 2: End-to-end scheduled-report smoke (no AI key needed; markdown)**

```bash
cd backend && go build -o /tmp/market-p5 . && echo build-ok
rm -f /tmp/p5.db /tmp/p5.db-wal /tmp/p5.db-shm; rm -rf /tmp/p5-reports
DB_PATH=/tmp/p5.db REPORTS_DIR=/tmp/p5-reports /tmp/market-p5 >/tmp/p5.log 2>&1 &
SRV=$!
sleep 2
PID=$(curl -sS -X POST http://localhost:8000/api/portfolios -H 'Content-Type: application/json' -d '{"name":"Rep","holdings":[{"code":"AAPL","amount":100}]}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
TID=$(curl -sS -X POST http://localhost:8000/api/report-templates -H 'Content-Type: application/json' -d "{\"name\":\"Weekly\",\"output_format\":\"markdown\",\"sections\":[\"portfolio_overview\",\"performance\"],\"portfolio_ids\":[\"$PID\"]}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
# schedule a generate_report job every minute
SID=$(curl -sS -X POST http://localhost:8000/api/schedules -H 'Content-Type: application/json' -d "{\"name\":\"autoreport\",\"kind\":\"generate_report\",\"cron_expr\":\"* * * * *\",\"payload\":{\"template_id\":\"$TID\"},\"enabled\":true}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "portfolio=$PID template=$TID schedule=$SID; waiting up to 80s for a scheduled report run…"
FIRED=0
for i in $(seq 1 80); do
  sleep 1
  N=$(curl -sS "http://localhost:8000/api/report-runs?template_id=$TID" | python3 -c 'import sys,json;print(len(json.load(sys.stdin)))' 2>/dev/null || echo 0)
  if [ "$N" -ge 1 ]; then echo ">>> report run appeared after ${i}s"; FIRED=1; break; fi
done
echo "--- report runs ---"; curl -sS "http://localhost:8000/api/report-runs?template_id=$TID"
echo; echo "--- dashboard recent_reports count ---"; curl -sS http://localhost:8000/api/dashboard/overview | python3 -c 'import sys,json;print(len(json.load(sys.stdin).get("recent_reports",[])))'
kill $SRV 2>/dev/null; wait $SRV 2>/dev/null
lsof -ti tcp:8000 >/dev/null 2>&1 && echo "PORT BOUND" || echo "port clear"
ls -R /tmp/p5-reports 2>/dev/null | head
rm -f /tmp/p5.db /tmp/p5.db-wal /tmp/p5.db-shm /tmp/market-p5; rm -rf /tmp/p5-reports
echo "FIRED=$FIRED"
```
Expected: within ~80s a `report_run` appears with status `completed` and `triggered_by:scheduled`; dashboard `recent_reports` ≥ 1; a `.md` file exists under the reports dir. This proves the full chain: scheduler → generate_report handler → ReportService.Render → reportgen → file + run record. Port clear.

- [ ] **Step 3: README**

Append after the "## 绩效与仪表盘 (Phase 4)" section:
```markdown
## 报表系统 (Phase 5)

- 支持「报表模板」：选择组合（可多选）、区块（持仓概览 / AI 分析摘要 / 绩效指标 / 近期告警）、输出格式（Markdown / HTML / Excel XLSX）、邮件收件人。
- 「立即生成」即时出报表，或新建 `generate_report` 定时任务（调度页选「生成报表」+ 模板）周期性生成；配了收件人则把文件作为邮件附件发出。
- 生成记录可在 `/report-runs` 查看并下载；仪表盘新增「最近报表」卡。
- 文件存于 `./data/reports/{模板}/{运行}.{ext}`（可用 `REPORTS_DIR` 覆盖）。
- 新增接口：`/api/report-templates`（CRUD + `/render`）、`/api/report-runs`（列表 + `/:id/download`）。
- 说明：PDF 暂未实现（HTML 报表可用浏览器「打印为 PDF」）；调度依赖后端常驻进程。
```

- [ ] **Step 4: Final commit**

```bash
git add README.md
git commit -m "Phase 5: README (report system)"
```

- [ ] **Step 5: Verify Phase 5 history**

```bash
git log --oneline | head -12
git status --short
```
Expected: ~9 Phase 5 commits; working tree clean.

---

## Self-Review Notes

- **Spec coverage:** report_template/report_run tables, 3 renderers (md/html/xlsx), ReportService (CRUD + Render), generate_report scheduler kind + handler, email-with-attachment, download endpoint, frontend templates/form/runs pages + schedule integration + dashboard card.
- **No import cycle:** `reportgen` imports only `domain`; `application` (ReportService) imports `reportgen`. ReportData built by mapping `application.Performance` → `reportgen` plain types.
- **Type consistency:** `runRepo.GetLatestCompleted` ↔ `LatestRunReader`; `performanceService.Series` ↔ `PerformanceReader`; `alertRepo.ListEventsByPortfolio` ↔ `AlertEventReader`; `reportRepo` ↔ `ReportRepo` + `DashReportReader`; `reportMailer` ↔ `application.ReportMailer`; `reportService` ↔ `httpapi.ReportUseCase`.
- **Additive HTTP/dashboard:** `RouterArgs` + `Overview`/`DashboardServiceArgs` extended; existing tests keep compiling (zero-valued / nil-safe). The DashboardPage + its test are updated together for `recent_reports`.
- **Scheduling reuse:** generate_report rides the Phase 2 scheduler + job_run tracking; the schedule form is generalized to all 3 job kinds.
- **Clean-tree start; explicit staging per task (no bulk add).**
