package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type ReportUseCase interface {
	CreateTemplate(ctx context.Context, userID string, t domain.ReportTemplate) (string, error)
	GetTemplate(ctx context.Context, userID, id string) (domain.ReportTemplate, error)
	ListTemplates(ctx context.Context, userID string) ([]domain.ReportTemplate, error)
	UpdateTemplate(ctx context.Context, userID, id string, t domain.ReportTemplate) error
	DeleteTemplate(ctx context.Context, userID, id string) error
	DeleteRun(ctx context.Context, userID, id string) error
	Render(ctx context.Context, userID, templateID, triggeredBy string) (string, error)
	ListRuns(ctx context.Context, userID, templateID string, limit int) ([]domain.ReportRun, error)
	GetRun(ctx context.Context, userID, id string) (domain.ReportRun, error)
}

type ReportHandler struct {
	reports    ReportUseCase
	reportsDir string
}

// withinReportsDir reports whether path resolves to somewhere under root.
// Symlinks are resolved first so a link inside the reports dir can't point out
// of it; an empty root denies everything (fail closed — main always sets it).
func withinReportsDir(root, path string) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(path) == "" {
		return false
	}
	resolve := func(p string) string {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return real
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return ""
		}
		return abs
	}
	absRoot, absPath := resolve(root), resolve(path)
	if absRoot == "" || absPath == "" {
		return false
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// reportsDir bounds what Download may serve; see withinReportsDir.
func NewReportHandler(r ReportUseCase, reportsDir string) ReportHandler {
	return ReportHandler{reports: r, reportsDir: reportsDir}
}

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
	items, err := h.reports.ListTemplates(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeInternalError(c, err)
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
	id, err := h.reports.CreateTemplate(c.Request.Context(), currentUserID(c), req.toDomain())
	if err != nil {
		writeReportError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h ReportHandler) GetTemplate(c *gin.Context) {
	t, err := h.reports.GetTemplate(c.Request.Context(), currentUserID(c), c.Param("id"))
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
	if err := h.reports.UpdateTemplate(c.Request.Context(), currentUserID(c), c.Param("id"), req.toDomain()); err != nil {
		writeReportError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h ReportHandler) DeleteTemplate(c *gin.Context) {
	if err := h.reports.DeleteTemplate(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writeReportError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h ReportHandler) Render(c *gin.Context) {
	runID, err := h.reports.Render(c.Request.Context(), currentUserID(c), c.Param("id"), "manual")
	if err != nil {
		writeReportError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"run_id": runID})
}

func (h ReportHandler) ListRuns(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.reports.ListRuns(c.Request.Context(), currentUserID(c), c.Query("template_id"), limit)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

func (h ReportHandler) GetRun(c *gin.Context) {
	run, err := h.reports.GetRun(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writeReportError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (h ReportHandler) Download(c *gin.Context) {
	run, err := h.reports.GetRun(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writeReportError(c, err)
		return
	}
	if run.Status != domain.ReportRunCompleted || run.FilePath == "" {
		writeError(c, http.StatusConflict, "NOT_READY", "report is not ready for download")
		return
	}
	if !withinReportsDir(h.reportsDir, run.FilePath) {
		// The path comes from our own generator today, so this can only trip on
		// a corrupted/attacker-written row — serve nothing rather than whatever
		// the process can read.
		writeError(c, http.StatusNotFound, "NOT_FOUND", "report file is not available")
		return
	}
	c.FileAttachment(run.FilePath, h.downloadName(c, run))
}

// downloadName prefers "<template>-<date>.<ext>" over the stored UUID filename,
// so a folder of downloads stays readable. Falls back to the file's own name.
func (h ReportHandler) downloadName(c *gin.Context, run domain.ReportRun) string {
	base := filepath.Base(run.FilePath)
	tpl, err := h.reports.GetTemplate(c.Request.Context(), currentUserID(c), run.TemplateID)
	if err != nil || strings.TrimSpace(tpl.Name) == "" {
		return base
	}
	stamp := run.GeneratedAt
	if stamp.IsZero() {
		stamp = time.Now()
	}
	return fmt.Sprintf("%s-%s%s", strings.TrimSpace(tpl.Name), stamp.Format("2006-01-02"), filepath.Ext(base))
}

func writeReportError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrReportNotFound), errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidReport):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeInternalError(c, err)
	}
}

// DeleteRun removes one generated report and its file.
func (h ReportHandler) DeleteRun(c *gin.Context) {
	if err := h.reports.DeleteRun(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writeReportError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
