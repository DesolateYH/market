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
