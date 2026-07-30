package application

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
func (f *fakeReportRepo) CreateTemplate(_ context.Context, _ string, t domain.ReportTemplate) (string, error) {
	f.counter++
	id := "t" + string(rune('0'+f.counter))
	t.ID = id
	f.templates[id] = t
	return id, nil
}
func (f *fakeReportRepo) GetTemplate(_ context.Context, _ string, id string) (domain.ReportTemplate, error) {
	t, ok := f.templates[id]
	if !ok {
		return domain.ReportTemplate{}, ErrReportNotFound
	}
	return t, nil
}
func (f *fakeReportRepo) ListTemplates(_ context.Context, _ string) ([]domain.ReportTemplate, error) {
	out := []domain.ReportTemplate{}
	for _, t := range f.templates {
		out = append(out, t)
	}
	return out, nil
}
func (f *fakeReportRepo) UpdateTemplate(_ context.Context, _ string, t domain.ReportTemplate) error {
	if _, ok := f.templates[t.ID]; !ok {
		return ErrReportNotFound
	}
	f.templates[t.ID] = t
	return nil
}
func (f *fakeReportRepo) DeleteTemplate(_ context.Context, _ string, id string) error {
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
func (f *fakeReportRepo) NoteRunProblem(_ context.Context, id, msg string) error {
	r := f.runs[id]
	r.ErrorMessage = msg
	f.runs[id] = r
	return nil
}
func (f *fakeReportRepo) GetRun(_ context.Context, _ string, id string) (domain.ReportRun, error) {
	r, ok := f.runs[id]
	if !ok {
		return domain.ReportRun{}, ErrReportNotFound
	}
	return r, nil
}
func (f *fakeReportRepo) ListRunsByTemplate(_ context.Context, _ string, tid string, _ int) ([]domain.ReportRun, error) {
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

func (f fakeLatestRun) GetLatestCompleted(_ context.Context, _ string, _ string) (domain.AnalysisRun, bool, error) {
	return f.run, f.ok, nil
}

type fakePerfReader struct{ perf Performance }

func (f fakePerfReader) Series(_ context.Context, _, _, _, _ string) (Performance, error) {
	return f.perf, nil
}

type fakeAlertEventReader struct{ events []domain.AlertEvent }

func (f fakeAlertEventReader) ListEventsByPortfolio(_ context.Context, _ string, _ string, _ int) ([]domain.AlertEvent, error) {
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
	if _, err := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{Name: "", OutputFormat: domain.ReportFormatXLSX, PortfolioIDs: []string{"p1"}}); err == nil {
		t.Fatal("blank name should fail")
	}
	id, err := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{Name: "W", OutputFormat: domain.ReportFormatMarkdown, Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{"p1"}})
	if err != nil || id == "" {
		t.Fatalf("valid create failed: %v", err)
	}
}

func TestReportService_RenderWritesFileAndCompletesRun(t *testing.T) {
	svc, repo, pRepo, dir := newReportServiceForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "Growth", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "W", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{"portfolio_overview", "ai_summary", "performance", "alerts"}, PortfolioIDs: []string{pid},
	})

	runID, err := svc.Render(ctx, testUserID, tid, "manual")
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
	if !strings.HasPrefix(run.FilePath, dir) {
		t.Fatalf("file should be under reports dir: %s", run.FilePath)
	}
	b, err := os.ReadFile(run.FilePath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	s := string(b)
	if !strings.Contains(s, "Growth") || !strings.Contains(s, "AI says buy") {
		t.Fatalf("report content missing expected sections:\n%s", s)
	}
}

func TestReportService_RenderUnknownFormatFails(t *testing.T) {
	svc, repo, pRepo, _ := newReportServiceForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})
	// Inject a template with a format that has no registered renderer by tampering the repo directly.
	repo.templates["tbad"] = domain.ReportTemplate{ID: "tbad", Name: "bad", OutputFormat: domain.ReportFormat("pdf"), PortfolioIDs: []string{pid}}
	if _, err := svc.Render(ctx, testUserID, "tbad", "manual"); err == nil {
		t.Fatal("expected error for unknown format")
	}
	for _, run := range repo.runs {
		if run.TemplateID == "tbad" {
			t.Fatalf("unknown format must not create a run, got %+v", run)
		}
	}
}

type errRenderer struct{}

func (errRenderer) Format() string { return "markdown" }
func (errRenderer) Render(_ reportgen.ReportData, _ []string, _ string) error {
	return errReportRender
}

var errReportRender = errors.New("render boom")

func TestReportService_RenderErrorMarksRunFailed(t *testing.T) {
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	dir := t.TempDir()
	svc := NewReportService(ReportServiceArgs{
		Reports:    repo,
		Portfolios: pRepo,
		LatestRun:  fakeLatestRun{ok: false},
		Perf:       fakePerfReader{},
		Alerts:     fakeAlertEventReader{},
		Renderers:  []reportgen.Renderer{errRenderer{}},
		ReportsDir: dir,
	})
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{Name: "T", OutputFormat: domain.ReportFormatMarkdown, Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{pid}})

	runID, err := svc.Render(ctx, testUserID, tid, "manual")
	if err == nil {
		t.Fatal("expected render error")
	}
	if repo.runs[runID].Status != domain.ReportRunFailed {
		t.Fatalf("expected run failed, got %q", repo.runs[runID].Status)
	}
}

// Smoke-tested against the running server: a portfolio that has never been
// analysed rendered every 占比 as 0.0%, because the fallback branch copied
// only code+amount off the portfolio.
func TestReportServiceComputesAllocationWithoutAnAnalysisRun(t *testing.T) {
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	svc := NewReportService(ReportServiceArgs{
		Reports:    repo,
		Portfolios: pRepo,
		LatestRun:  fakeLatestRun{ok: false}, // never analysed
		Perf:       fakePerfReader{},
		Alerts:     fakeAlertEventReader{},
		Renderers:  []reportgen.Renderer{reportgen.NewMarkdownRenderer()},
		ReportsDir: t.TempDir(),
	})
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name:     "Growth",
		Holdings: []domain.Holding{{Code: "110011", Amount: 3000}, {Code: "AAPL", Amount: 2000}},
	})
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "W", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{pid},
	})

	runID, err := svc.Render(ctx, testUserID, tid, "manual")
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	body, err := os.ReadFile(repo.runs[runID].FilePath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	out := string(body)
	if !strings.Contains(out, "60.0%") || !strings.Contains(out, "40.0%") {
		t.Fatalf("expected 60/40 weights, got:\n%s", out)
	}
}

func TestReportServiceLeavesAllocationAloneWhenTheBookIsEmpty(t *testing.T) {
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	svc := NewReportService(ReportServiceArgs{
		Reports: repo, Portfolios: pRepo, LatestRun: fakeLatestRun{ok: false},
		Perf: fakePerfReader{}, Alerts: fakeAlertEventReader{},
		Renderers: []reportgen.Renderer{reportgen.NewMarkdownRenderer()}, ReportsDir: t.TempDir(),
	})
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "Empty"})
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "W", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{pid},
	})
	if _, err := svc.Render(ctx, testUserID, tid, "manual"); err != nil {
		t.Fatalf("an empty portfolio must still render: %v", err)
	}
}

// A template keeps the ids of portfolios that were later deleted. Rendering
// used to skip them silently and produce a report with no content at all.
func TestReportRenderFailsWhenEveryPortfolioIsGone(t *testing.T) {
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	svc := NewReportService(ReportServiceArgs{
		Reports: repo, Portfolios: pRepo, LatestRun: fakeLatestRun{ok: false},
		Perf: fakePerfReader{}, Alerts: fakeAlertEventReader{},
		Renderers: []reportgen.Renderer{reportgen.NewMarkdownRenderer()}, ReportsDir: t.TempDir(),
	})
	ctx := context.Background()
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "W", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{"deleted-1", "deleted-2"},
	})

	runID, err := svc.Render(ctx, testUserID, tid, "scheduled")
	if err == nil {
		t.Fatal("rendering a template whose portfolios are all gone should fail, not produce an empty report")
	}
	if !errors.Is(err, ErrJobTargetGone) {
		t.Fatalf("err = %v, want ErrJobTargetGone so a schedule retires itself", err)
	}
	if run := repo.runs[runID]; run.Status != domain.ReportRunFailed {
		t.Fatalf("run status = %q, want failed", run.Status)
	}
}

func TestReportRenderNotesThePortfoliosItCouldNotFind(t *testing.T) {
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	svc := NewReportService(ReportServiceArgs{
		Reports: repo, Portfolios: pRepo, LatestRun: fakeLatestRun{ok: false},
		Perf: fakePerfReader{}, Alerts: fakeAlertEventReader{},
		Renderers: []reportgen.Renderer{reportgen.NewMarkdownRenderer()}, ReportsDir: t.TempDir(),
	})
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name: "Growth", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}},
	})
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "W", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{pid, "deleted-1"},
	})

	runID, err := svc.Render(ctx, testUserID, tid, "manual")
	if err != nil {
		t.Fatalf("a partially-valid template must still render: %v", err)
	}
	body, err := os.ReadFile(repo.runs[runID].FilePath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(body), "Growth") {
		t.Fatalf("the surviving portfolio is missing:\n%s", body)
	}
	if !strings.Contains(string(body), "1 个组合已不存在") {
		t.Fatalf("the report should say what it could not include:\n%s", body)
	}
}

type recordingMailer struct {
	recipients []string
	subject    string
	body       string
	attachment string
	calls      int
	err        error
}

func (m *recordingMailer) Send(_ context.Context, recipients []string, subject, body, attachment string) error {
	m.calls++
	m.recipients, m.subject, m.body, m.attachment = recipients, subject, body, attachment
	return m.err
}

func TestReportEmailCarriesTheDisclaimerAndTheAttachment(t *testing.T) {
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	mailer := &recordingMailer{}
	svc := NewReportService(ReportServiceArgs{
		Reports: repo, Portfolios: pRepo, LatestRun: fakeLatestRun{ok: false},
		Perf: fakePerfReader{}, Alerts: fakeAlertEventReader{},
		Renderers:  []reportgen.Renderer{reportgen.NewMarkdownRenderer()},
		ReportsDir: t.TempDir(), Mailer: mailer,
	})
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name: "Growth", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}},
	})
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "周报", OutputFormat: domain.ReportFormatMarkdown, Sections: []string{"portfolio_overview"},
		PortfolioIDs: []string{pid}, EmailRecipients: []string{"me@example.com"},
	})

	if _, err := svc.Render(ctx, testUserID, tid, "scheduled"); err != nil {
		t.Fatalf("Render: %v", err)
	}

	if mailer.calls != 1 || len(mailer.recipients) != 1 {
		t.Fatalf("mail calls=%d recipients=%v", mailer.calls, mailer.recipients)
	}
	if !strings.Contains(mailer.body, reportgen.Disclaimer) {
		t.Fatalf("the mail body should say what the attachment is:\n%s", mailer.body)
	}
	if !strings.Contains(mailer.body, "周报") {
		t.Fatalf("the mail body should name the report:\n%s", mailer.body)
	}
	if mailer.attachment == "" {
		t.Fatal("no attachment path was passed to the mailer")
	}
}

func TestNoEmailWithoutRecipients(t *testing.T) {
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	mailer := &recordingMailer{}
	svc := NewReportService(ReportServiceArgs{
		Reports: repo, Portfolios: pRepo, LatestRun: fakeLatestRun{ok: false},
		Perf: fakePerfReader{}, Alerts: fakeAlertEventReader{},
		Renderers:  []reportgen.Renderer{reportgen.NewMarkdownRenderer()},
		ReportsDir: t.TempDir(), Mailer: mailer,
	})
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "G", Holdings: []domain.Holding{{Code: "A", Amount: 1}}})
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "无收件人", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{pid},
	})
	if _, err := svc.Render(ctx, testUserID, tid, "manual"); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if mailer.calls != 0 {
		t.Fatal("a template with no recipients must not send mail")
	}
}

func (f *fakeReportRepo) DeleteRun(_ context.Context, _ string, id string) error {
	if _, ok := f.runs[id]; !ok {
		return ErrReportNotFound
	}
	delete(f.runs, id)
	return nil
}

func (f *fakeReportRepo) ListRecentRuns(_ context.Context, _ string, _ int) ([]domain.ReportRun, error) {
	out := []domain.ReportRun{}
	for _, r := range f.runs {
		out = append(out, r)
	}
	return out, nil
}

type runListRecorder struct {
	fakeReportRepo
	byTemplate int
	recent     int
}

func (f *runListRecorder) ListRunsByTemplate(_ context.Context, _, templateID string, _ int) ([]domain.ReportRun, error) {
	f.byTemplate++
	return []domain.ReportRun{{ID: "by-template", TemplateID: templateID}}, nil
}

func (f *runListRecorder) ListRecentRuns(_ context.Context, _ string, _ int) ([]domain.ReportRun, error) {
	f.recent++
	return []domain.ReportRun{{ID: "recent"}}, nil
}

// The 报表运行 page asks for every run, with no template filter. ListRuns sent
// that straight to ListRunsByTemplate, whose WHERE template_id = ” matches
// nothing — so the page was permanently empty while the dashboard card (which
// calls ListRecentRuns) showed the same runs fine.
func TestListRunsWithoutATemplateReturnsEveryRun(t *testing.T) {
	repo := &runListRecorder{}
	svc := NewReportService(ReportServiceArgs{
		Reports: repo, Portfolios: newFakePortfolioRepo(), LatestRun: fakeLatestRun{},
		Perf: fakePerfReader{}, Alerts: fakeAlertEventReader{}, ReportsDir: t.TempDir(),
	})

	runs, err := svc.ListRuns(context.Background(), testUserID, "", 50)
	if err != nil {
		t.Fatalf("ListRuns: %v", err)
	}
	if repo.recent != 1 || repo.byTemplate != 0 {
		t.Fatalf("queries: recent=%d byTemplate=%d — an empty filter must not filter", repo.recent, repo.byTemplate)
	}
	if len(runs) != 1 || runs[0].ID != "recent" {
		t.Fatalf("runs = %+v", runs)
	}
}

func TestListRunsWithATemplateStillFilters(t *testing.T) {
	repo := &runListRecorder{}
	svc := NewReportService(ReportServiceArgs{
		Reports: repo, Portfolios: newFakePortfolioRepo(), LatestRun: fakeLatestRun{},
		Perf: fakePerfReader{}, Alerts: fakeAlertEventReader{}, ReportsDir: t.TempDir(),
	})

	runs, err := svc.ListRuns(context.Background(), testUserID, "t-1", 50)
	if err != nil {
		t.Fatalf("ListRuns: %v", err)
	}
	if repo.byTemplate != 1 || repo.recent != 0 {
		t.Fatalf("queries: recent=%d byTemplate=%d", repo.recent, repo.byTemplate)
	}
	if runs[0].TemplateID != "t-1" {
		t.Fatalf("runs = %+v", runs)
	}
}

func TestDeleteRunRemovesTheFileAndTheRow(t *testing.T) {
	repo := newFakeReportRepo()
	dir := t.TempDir()
	svc := NewReportService(ReportServiceArgs{
		Reports: repo, Portfolios: newFakePortfolioRepo(), LatestRun: fakeLatestRun{ok: false},
		Perf: fakePerfReader{}, Alerts: fakeAlertEventReader{},
		Renderers: []reportgen.Renderer{reportgen.NewMarkdownRenderer()}, ReportsDir: dir,
	})
	ctx := context.Background()
	pid, _ := newFakePortfolioRepo().Create(ctx, testUserID, domain.Portfolio{Name: "G"})
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "周报", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{pid},
	})
	// Render fails (the portfolio belongs to another repo instance), so create a
	// completed run directly with a real file on disk.
	runID, _ := repo.CreateRun(ctx, tid, "manual")
	path := filepath.Join(dir, "run.md")
	if err := os.WriteFile(path, []byte("# 报表"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := repo.CompleteRun(ctx, runID, path, domain.ReportFormatMarkdown); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}

	if err := svc.DeleteRun(ctx, testUserID, runID); err != nil {
		t.Fatalf("DeleteRun: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the generated file should be gone, stat err = %v", err)
	}
	if _, ok := repo.runs[runID]; ok {
		t.Fatal("the run row should be gone")
	}
}

func TestDeleteRunRefusesAPathOutsideTheReportsDir(t *testing.T) {
	repo := newFakeReportRepo()
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "keepme.txt")
	if err := os.WriteFile(outside, []byte("not a report"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	svc := NewReportService(ReportServiceArgs{
		Reports: repo, Portfolios: newFakePortfolioRepo(), LatestRun: fakeLatestRun{ok: false},
		Perf: fakePerfReader{}, Alerts: fakeAlertEventReader{},
		Renderers: []reportgen.Renderer{reportgen.NewMarkdownRenderer()}, ReportsDir: dir,
	})
	ctx := context.Background()
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "周报", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{"p1"},
	})
	runID, _ := repo.CreateRun(ctx, tid, "manual")
	if err := repo.CompleteRun(ctx, runID, outside, domain.ReportFormatMarkdown); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}

	if err := svc.DeleteRun(ctx, testUserID, runID); err != nil {
		t.Fatalf("DeleteRun: %v", err)
	}
	// The row goes; a path outside the reports dir is never unlinked.
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("a file outside the reports dir must not be deleted: %v", err)
	}
}
