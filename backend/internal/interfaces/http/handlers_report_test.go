package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeReportUC struct {
	deletedRun bool
	created    domain.ReportTemplate
	createErr  error
	runID      string
	getRunErr  error
	run        *domain.ReportRun
	updated    *domain.ReportTemplate
	deleted    string
	runsLimit  int
	runsTpl    string
}

func (f *fakeReportUC) CreateTemplate(_ context.Context, _ string, t domain.ReportTemplate) (string, error) {
	f.created = t
	if f.createErr != nil {
		return "", f.createErr
	}
	return "tpl-1", nil
}
func (f *fakeReportUC) GetTemplate(_ context.Context, _, _ string) (domain.ReportTemplate, error) {
	return domain.ReportTemplate{ID: "t1", Name: "W"}, nil
}
func (f *fakeReportUC) ListTemplates(_ context.Context, _ string) ([]domain.ReportTemplate, error) {
	return []domain.ReportTemplate{{ID: "t1", Name: "W"}}, nil
}
func (f *fakeReportUC) UpdateTemplate(_ context.Context, _, _ string, t domain.ReportTemplate) error {
	f.updated = &t
	return nil
}
func (f *fakeReportUC) DeleteTemplate(_ context.Context, _, id string) error {
	f.deleted = id
	return nil
}
func (f *fakeReportUC) Render(_ context.Context, _, _, _ string) (string, error) {
	return f.runID, nil
}
func (f *fakeReportUC) ListRuns(_ context.Context, _, templateID string, limit int) ([]domain.ReportRun, error) {
	f.runsTpl, f.runsLimit = templateID, limit
	return []domain.ReportRun{{ID: "r1", Status: domain.ReportRunCompleted}}, nil
}
func (f *fakeReportUC) GetRun(_ context.Context, _, _ string) (domain.ReportRun, error) {
	if f.getRunErr != nil {
		return domain.ReportRun{}, f.getRunErr
	}
	if f.run != nil {
		return *f.run, nil
	}
	return domain.ReportRun{ID: "r1", Status: domain.ReportRunCompleted}, nil
}

func (f *fakeReportUC) DeleteRun(_ context.Context, _, _ string) error {
	f.deletedRun = true
	return f.getRunErr
}

func newReportRouter(t *testing.T, uc *fakeReportUC, reportsDir ...string) http.Handler {
	t.Helper()
	root := t.TempDir()
	if len(reportsDir) > 0 {
		root = reportsDir[0]
	}
	return newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		ReportHandler:    NewReportHandler(uc, root),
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

func TestReportTemplateCRUDRoutes(t *testing.T) {
	uc := &fakeReportUC{}
	r := newReportRouter(t, uc)

	// list
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-templates", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"t1"`) {
		t.Fatalf("list: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// get one
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-templates/t1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get: status=%d", rec.Code)
	}

	// update
	body, _ := json.Marshal(map[string]any{"name": "改名", "output_format": "md", "sections": []string{"portfolio_overview"}})
	req := httptest.NewRequest(http.MethodPut, "/api/report-templates/t1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || uc.updated == nil || uc.updated.Name != "改名" {
		t.Fatalf("update: status=%d updated=%+v", rec.Code, uc.updated)
	}

	// delete
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/report-templates/t1", nil))
	if rec.Code != http.StatusNoContent || uc.deleted != "t1" {
		t.Fatalf("delete: status=%d deleted=%q", rec.Code, uc.deleted)
	}
}

func TestListReportRunsForwardsTemplateAndLimit(t *testing.T) {
	uc := &fakeReportUC{}
	r := newReportRouter(t, uc)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-runs?template_id=t7&limit=5", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if uc.runsTpl != "t7" || uc.runsLimit != 5 {
		t.Fatalf("filters not forwarded: tpl=%q limit=%d", uc.runsTpl, uc.runsLimit)
	}
}

func TestDownloadReportServesTheGeneratedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "周报.md")
	if err := os.WriteFile(path, []byte("# 周报正文"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	uc := &fakeReportUC{run: &domain.ReportRun{ID: "r1", Status: domain.ReportRunCompleted, FilePath: path}}
	r := newReportRouter(t, uc, dir)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-runs/r1/download", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "周报正文") {
		t.Fatalf("file body not served: %s", rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Fatalf("expected an attachment disposition, got %q", cd)
	}
}

func TestDownloadReportNamesTheFileAfterTheTemplate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "9f0c-uuid.xlsx")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	generated := time.Date(2026, 7, 27, 8, 30, 0, 0, time.UTC)
	uc := &fakeReportUC{run: &domain.ReportRun{
		ID: "r1", TemplateID: "t1", Status: domain.ReportRunCompleted, FilePath: path, GeneratedAt: generated,
	}}
	r := newReportRouter(t, uc, dir)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-runs/r1/download", nil))

	// A folder of UUID-named files is unusable; name it after the template.
	cd := rec.Header().Get("Content-Disposition")
	if !strings.Contains(cd, url.PathEscape("W-2026-07-27.xlsx")) {
		t.Fatalf("expected a template-and-date filename, got %q", cd)
	}
}

func TestDownloadReportNotReadyIs409(t *testing.T) {
	uc := &fakeReportUC{run: &domain.ReportRun{ID: "r1", Status: domain.ReportRunRunning}}
	r := newReportRouter(t, uc)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-runs/r1/download", nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for a run still generating, got %d", rec.Code)
	}
}

func TestDownloadReportOfAnotherUserIs404(t *testing.T) {
	// GetRun is user-scoped; a foreign id must not reveal a file.
	uc := &fakeReportUC{getRunErr: repository.ErrNotFound}
	r := newReportRouter(t, uc)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-runs/someone-elses/download", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestDownloadReportWithAnEmptyPathIs409(t *testing.T) {
	uc := &fakeReportUC{run: &domain.ReportRun{ID: "r1", Status: domain.ReportRunCompleted, FilePath: ""}}
	r := newReportRouter(t, uc)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-runs/r1/download", nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 when the run has no file, got %d", rec.Code)
	}
}

// A stored path is not user input today, but treating it as trusted means any
// future write into report_run.file_path turns into arbitrary file disclosure.
func TestDownloadReportRefusesAPathOutsideTheReportsDir(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("SECRET"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	uc := &fakeReportUC{run: &domain.ReportRun{ID: "r1", Status: domain.ReportRunCompleted, FilePath: outside}}
	r := newReportRouter(t, uc, dir)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-runs/r1/download", nil))

	if rec.Code == http.StatusOK {
		t.Fatalf("served a file from outside the reports dir: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "SECRET") {
		t.Fatalf("leaked the file body: %s", rec.Body.String())
	}
}

func TestDownloadReportRefusesATraversalPath(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("SECRET"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	traversal := filepath.Join(dir, "..", filepath.Base(filepath.Dir(outside)), "secret.txt")
	uc := &fakeReportUC{run: &domain.ReportRun{ID: "r1", Status: domain.ReportRunCompleted, FilePath: traversal}}
	r := newReportRouter(t, uc, dir)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-runs/r1/download", nil))

	if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "SECRET") {
		t.Fatalf("traversal was served: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDownloadReportServesAFileInASubdirectoryOfTheReportsDir(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "tpl-1")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(sub, "run.md")
	if err := os.WriteFile(path, []byte("# 正文"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	uc := &fakeReportUC{run: &domain.ReportRun{ID: "r1", Status: domain.ReportRunCompleted, FilePath: path}}
	r := newReportRouter(t, uc, dir)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-runs/r1/download", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("a real report under the reports dir must still download: status=%d", rec.Code)
	}
}

// The absolute path of a file on the server is of no use to a browser (the
// download goes through /report-runs/:id/download) and tells anyone who asks
// where the deployment keeps its data.
func TestReportRunResponsesDoNotLeakTheServerPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "run.md")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	uc := &fakeReportUC{run: &domain.ReportRun{ID: "r1", Status: domain.ReportRunCompleted, FilePath: path}}
	r := newReportRouter(t, uc, dir)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/report-runs/r1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), dir) || strings.Contains(rec.Body.String(), "file_path") {
		t.Fatalf("run response leaks the server path: %s", rec.Body.String())
	}
	// The status the UI actually needs must survive.
	if !strings.Contains(rec.Body.String(), "completed") {
		t.Fatalf("status missing from the response: %s", rec.Body.String())
	}
}

func TestDeleteReportRun(t *testing.T) {
	uc := &fakeReportUC{}
	r := newReportRouter(t, uc)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/report-runs/r1", nil))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !uc.deletedRun {
		t.Fatal("the handler should ask the use case to delete the run")
	}
}

func TestDeleteReportRunOfAnotherUserIs404(t *testing.T) {
	uc := &fakeReportUC{getRunErr: application.ErrReportNotFound}
	r := newReportRouter(t, uc)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/report-runs/r1", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", rec.Code)
	}
}
