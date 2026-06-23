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
	created   domain.ReportTemplate
	createErr error
	runID     string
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
	return newTestRouter(RouterArgs{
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
