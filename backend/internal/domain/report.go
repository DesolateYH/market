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
	if len(t.Sections) == 0 {
		return fmt.Errorf("%w: at least one section is required", ErrInvalidReport)
	}
	for _, s := range t.Sections {
		if !ReportSection(s).Valid() {
			return fmt.Errorf("%w: unknown section %q", ErrInvalidReport, s)
		}
	}
	return nil
}
