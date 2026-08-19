package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidReport = errors.New("报表模板无效")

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
	// SectionIndustryMix is where the money sits by industry, seen through the
	// funds. It is the one thing about a book that cannot be read off the
	// holdings table, and so the one a report away from the app most needs.
	SectionIndustryMix ReportSection = "industry_mix"
	// SectionPositionChanges is what moved during the period. A monthly report
	// that cannot say what changed is a snapshot rather than a report, and for a
	// book with no trade ledger it is the only record that anything moved.
	SectionPositionChanges ReportSection = "position_changes"
)

func (s ReportSection) Valid() bool {
	switch s {
	case SectionPortfolioOverview, SectionAISummary, SectionPerformance, SectionAlerts, SectionIndustryMix,
		SectionPositionChanges:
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
	ID          string          `json:"id"`
	TemplateID  string          `json:"template_id"`
	TriggeredBy string          `json:"triggered_by"`
	Status      ReportRunStatus `json:"status"`
	GeneratedAt time.Time       `json:"generated_at"`
	CompletedAt *time.Time      `json:"completed_at,omitempty"`
	// Server-side path: never sent to a client — the browser downloads via
	// /api/report-runs/:id/download, and the absolute path only discloses how
	// the deployment is laid out.
	FilePath     string       `json:"-"`
	OutputFormat ReportFormat `json:"output_format"`
	ErrorMessage string       `json:"error_message"`
}

func ValidateReportTemplate(t ReportTemplate) error {
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("%w：请填写模板名称", ErrInvalidReport)
	}
	if err := validateNameLength(t.Name, "模板名称", ErrInvalidReport); err != nil {
		return err
	}
	if !t.OutputFormat.Valid() {
		return fmt.Errorf("%w：未知输出格式 %q", ErrInvalidReport, t.OutputFormat)
	}
	if len(t.PortfolioIDs) == 0 {
		return fmt.Errorf("%w：请至少选择一个组合", ErrInvalidReport)
	}
	if len(t.Sections) == 0 {
		return fmt.Errorf("%w：请至少选择一个区块", ErrInvalidReport)
	}
	for _, s := range t.Sections {
		if !ReportSection(s).Valid() {
			return fmt.Errorf("%w：未知区块 %q", ErrInvalidReport, s)
		}
	}
	return nil
}
