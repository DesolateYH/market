package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// configStore stands in for the report and schedule services on both ends.
type configStore struct {
	templates []domain.ReportTemplate
	jobs      []domain.ScheduledJob

	gotTemplates []domain.ReportTemplate
	gotJobs      []application.CreateScheduleCommand
	nextID       int
}

func (s *configStore) ListTemplates(context.Context, string) ([]domain.ReportTemplate, error) {
	return s.templates, nil
}
func (s *configStore) CreateTemplate(_ context.Context, _ string, t domain.ReportTemplate) (string, error) {
	s.gotTemplates = append(s.gotTemplates, t)
	s.nextID++
	return "new-t" + string(rune('0'+s.nextID)), nil
}
func (s *configStore) List(context.Context, string) ([]domain.ScheduledJob, error) {
	return s.jobs, nil
}
func (s *configStore) Create(_ context.Context, _ string, cmd application.CreateScheduleCommand) (string, error) {
	s.gotJobs = append(s.gotJobs, cmd)
	return "new-j", nil
}

func configRoundTrip(t *testing.T, store *roundTripStore, cfg *configStore) restoreResult {
	t.Helper()
	r := newTestRouter(RouterArgs{
		BackupHandler:  NewBackupHandler(store, wlReader{store}, store, store).WithConfig(cfg, cfg),
		RestoreHandler: NewRestoreHandler(store, wlWriter{store}, store, tradeWriter{store}).WithConfig(cfg, cfg),
		AllowedOrigins: []string{"*"},
	})

	exportRec := httptest.NewRecorder()
	r.ServeHTTP(exportRec, httptest.NewRequest(http.MethodGet, "/api/backup", nil))
	if exportRec.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", exportRec.Code, exportRec.Body.String())
	}

	restoreRec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/backup/restore", bytes.NewReader(exportRec.Body.Bytes()))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(restoreRec, req)
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("restore status=%d body=%s", restoreRec.Code, restoreRec.Body.String())
	}
	var result restoreResult
	if err := json.Unmarshal(restoreRec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode restore result: %v", err)
	}
	return result
}

func oneBook() *roundTripStore {
	return &roundTripStore{portfolios: []domain.Portfolio{{
		ID: "p1", Name: "核心组合", RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 8500}},
	}}}
}

// The backup called itself "everything the signed-in user owns" and left out the two
// things in the account nobody wants to retype: the report templates and the
// schedules that run them.
func TestBackupCarriesReportTemplatesAndSchedules(t *testing.T) {
	cfg := &configStore{
		templates: []domain.ReportTemplate{{
			ID: "tpl1", Name: "月报", OutputFormat: domain.ReportFormatMarkdown,
			Sections: []string{"overview", "holdings"}, PortfolioIDs: []string{"p1"},
			EmailRecipients: []string{"me@example.com"},
		}},
		jobs: []domain.ScheduledJob{{
			ID: "j1", Name: "每月出报表", Kind: domain.JobKindGenerateReport,
			CronExpr: "0 9 1 * *", Payload: json.RawMessage(`{"template_id":"tpl1"}`), Enabled: true,
		}},
	}
	result := configRoundTrip(t, oneBook(), cfg)

	if result.ReportTemplates != 1 || result.Schedules != 1 {
		t.Fatalf("restored %d templates and %d schedules: %+v", result.ReportTemplates, result.Schedules, result.Skipped)
	}
	got := cfg.gotTemplates[0]
	if got.Name != "月报" || got.OutputFormat != domain.ReportFormatMarkdown ||
		len(got.Sections) != 2 || len(got.EmailRecipients) != 1 {
		t.Fatalf("template lost fields on the trip: %+v", got)
	}
	// Fresh id, not the one from the account it came from.
	if got.ID != "" {
		t.Fatalf("template carried its old id: %q", got.ID)
	}
	// The book list is all new ids, or the template would report on nothing.
	if len(got.PortfolioIDs) != 1 || got.PortfolioIDs[0] != "new-p" {
		t.Fatalf("portfolio ids not remapped: %+v", got.PortfolioIDs)
	}

	job := cfg.gotJobs[0]
	if job.Name != "每月出报表" || job.CronExpr != "0 9 1 * *" || !job.Enabled {
		t.Fatalf("schedule lost fields: %+v", job)
	}
	// And it points at the restored template rather than the old id.
	var payload domain.GenerateReportPayload
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if payload.TemplateID != "new-t1" {
		t.Fatalf("template id not remapped in the job payload: %q", payload.TemplateID)
	}
}

// A portfolio-targeting job has to land on the restored book, or it runs on its cron
// against an id that no longer exists.
func TestRestoreRemapsAPortfolioTargetingSchedule(t *testing.T) {
	cfg := &configStore{jobs: []domain.ScheduledJob{{
		ID: "j1", Name: "每日分析", Kind: domain.JobKindRunPortfolioAnalysis,
		CronExpr: "0 9 * * *", Payload: json.RawMessage(`{"portfolio_id":"p1"}`), Enabled: true,
	}}}
	result := configRoundTrip(t, oneBook(), cfg)

	if result.Schedules != 1 {
		t.Fatalf("skipped: %+v", result.Skipped)
	}
	var payload domain.RunPortfolioAnalysisPayload
	_ = json.Unmarshal(cfg.gotJobs[0].Payload, &payload)
	if payload.PortfolioID != "new-p" {
		t.Fatalf("portfolio_id = %q, want the restored book", payload.PortfolioID)
	}
}

// A job whose target is not in the backup is reported as skipped rather than
// restored broken: it would otherwise fail on a schedule, in the background, with
// nobody watching.
func TestRestoreSkipsAScheduleWhoseTargetIsMissing(t *testing.T) {
	cfg := &configStore{jobs: []domain.ScheduledJob{{
		ID: "j1", Name: "孤儿任务", Kind: domain.JobKindRunPortfolioAnalysis,
		CronExpr: "0 9 * * *", Payload: json.RawMessage(`{"portfolio_id":"gone"}`), Enabled: true,
	}}}
	result := configRoundTrip(t, oneBook(), cfg)

	if result.Schedules != 0 {
		t.Fatal("a job pointed at a missing book was restored anyway")
	}
	if len(result.Skipped) == 0 || !strings.Contains(strings.Join(result.Skipped, "\n"), "孤儿任务") {
		t.Fatalf("the skip was not reported: %+v", result.Skipped)
	}
}

// A schedule the user had switched off stays off, and one they relied on starts
// running again — neither should depend on their remembering which.
func TestRestoreKeepsAScheduleDisabled(t *testing.T) {
	cfg := &configStore{jobs: []domain.ScheduledJob{{
		ID: "j1", Name: "停着的回测", Kind: domain.JobKindRefreshBacktest,
		CronExpr: "0 3 * * 0", Payload: json.RawMessage(`{"runs":200}`), Enabled: false,
	}}}
	result := configRoundTrip(t, oneBook(), cfg)

	if result.Schedules != 1 {
		t.Fatalf("skipped: %+v", result.Skipped)
	}
	if cfg.gotJobs[0].Enabled {
		t.Fatal("a job restored enabled that was saved switched off")
	}
	// A targetless payload keeps its own settings byte for byte.
	var payload domain.RefreshBacktestPayload
	_ = json.Unmarshal(cfg.gotJobs[0].Payload, &payload)
	if payload.Runs != 200 {
		t.Fatalf("payload settings lost: %+v", payload)
	}
}

// A template covering a book the backup does not contain is restored without it and
// says so: a template silently reporting on fewer books than it names is worse than
// one that failed outright.
func TestRestoreReportsATemplateThatLostABook(t *testing.T) {
	cfg := &configStore{templates: []domain.ReportTemplate{{
		ID: "tpl1", Name: "两本账月报", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{"overview"}, PortfolioIDs: []string{"p1", "p-not-in-backup"},
	}}}
	result := configRoundTrip(t, oneBook(), cfg)

	if result.ReportTemplates != 1 {
		t.Fatalf("the template should still be restored: %+v", result.Skipped)
	}
	if len(cfg.gotTemplates[0].PortfolioIDs) != 1 {
		t.Fatalf("a stale id was carried over: %+v", cfg.gotTemplates[0].PortfolioIDs)
	}
	joined := strings.Join(result.Skipped, "\n")
	if !strings.Contains(joined, "两本账月报") || !strings.Contains(joined, "缺 1 个") {
		t.Fatalf("the partial restore was not reported: %+v", result.Skipped)
	}
}

// An older backup file has neither key. It must still restore, because bumping the
// version to signal the addition would make every existing file unrestorable.
func TestRestoreAcceptsABackupWithoutTheNewSections(t *testing.T) {
	store := oneBook()
	cfg := &configStore{}
	r := newTestRouter(RouterArgs{
		RestoreHandler: NewRestoreHandler(store, wlWriter{store}, store, tradeWriter{store}).WithConfig(cfg, cfg),
		AllowedOrigins: []string{"*"},
	})

	rec := httptest.NewRecorder()
	body := `{"version":1,"portfolios":[{"name":"旧账","risk_profile":"balanced","holdings":[]}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/backup/restore", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(cfg.gotTemplates) != 0 || len(cfg.gotJobs) != 0 {
		t.Fatal("an older file invented config that was never in it")
	}
}

// A deployment without the two services exports a smaller file rather than failing,
// and a file carrying them into such a deployment says so per entry.
func TestBackupWithoutTheConfigServices(t *testing.T) {
	store := oneBook()
	r := newTestRouter(RouterArgs{
		BackupHandler:  NewBackupHandler(store, wlReader{store}, store, store),
		RestoreHandler: NewRestoreHandler(store, wlWriter{store}, store, tradeWriter{store}),
		AllowedOrigins: []string{"*"},
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/backup", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	// omitempty, so the keys are simply absent rather than present and empty.
	if strings.Contains(rec.Body.String(), "report_templates") || strings.Contains(rec.Body.String(), "schedules") {
		t.Fatalf("empty config sections were written out: %s", rec.Body.String())
	}

	restoreRec := httptest.NewRecorder()
	body := `{"version":1,"schedules":[{"name":"任务","kind":"refresh_backtest","cron_expr":"0 3 * * 0"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/backup/restore", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(restoreRec, req)
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("restore status=%d", restoreRec.Code)
	}
	var result restoreResult
	_ = json.Unmarshal(restoreRec.Body.Bytes(), &result)
	if result.Schedules != 0 || len(result.Skipped) == 0 {
		t.Fatalf("a job was silently dropped: %+v", result)
	}
}

// The version is pinned at 1 forever, so a file written by a newer build is
// indistinguishable from one this build wrote. Restoring it partially and reporting
// success is the failure this guards: the sections nobody understood are named.
func TestRestoreNamesSectionsItDoesNotUnderstand(t *testing.T) {
	store := oneBook()
	cfg := &configStore{}
	r := newTestRouter(RouterArgs{
		RestoreHandler: NewRestoreHandler(store, wlWriter{store}, store, tradeWriter{store}).WithConfig(cfg, cfg),
		AllowedOrigins: []string{"*"},
	})

	body := `{"version":1,"portfolios":[],"verdicts":[{"id":"v1"}],"budget_plans":[{"id":"b1"}]}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/backup/restore", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var result restoreResult
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	joined := strings.Join(result.Skipped, "\n")
	for _, want := range []string{"verdicts", "budget_plans"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("unknown section %q was silently dropped: %+v", want, result.Skipped)
		}
	}
	// Sorted, so the report does not shuffle between runs.
	if strings.Index(joined, "budget_plans") > strings.Index(joined, "verdicts") {
		t.Fatalf("unknown sections are not in a stable order: %+v", result.Skipped)
	}
}

// A file this build wrote produces no such noise, including one whose optional
// sections are absent or empty.
func TestRestoreIsQuietAboutAFileItFullyUnderstands(t *testing.T) {
	store := oneBook()
	cfg := &configStore{}
	r := newTestRouter(RouterArgs{
		RestoreHandler: NewRestoreHandler(store, wlWriter{store}, store, tradeWriter{store}).WithConfig(cfg, cfg),
		AllowedOrigins: []string{"*"},
	})

	body := `{"version":1,"exported_at":"2026-08-19T00:00:00Z","portfolios":[],"watchlists":[],
	          "alerts":[],"trades":[],"report_templates":[],"schedules":[],"future_thing":[]}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/backup/restore", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)

	var result restoreResult
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	// future_thing is present but empty: it carried nothing, so naming it would be
	// noise about nothing.
	if len(result.Skipped) != 0 {
		t.Fatalf("expected a quiet restore, got %+v", result.Skipped)
	}
}
