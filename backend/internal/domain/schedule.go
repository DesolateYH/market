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
	JobKindRunPortfolioAnalysis   JobKind = "run_portfolio_analysis"
	JobKindEvaluateAlerts         JobKind = "evaluate_alerts"
	JobKindGenerateReport         JobKind = "generate_report"
	JobKindGenerateRecommendation JobKind = "generate_recommendation"
)

func (k JobKind) Valid() bool {
	switch k {
	case JobKindRunPortfolioAnalysis, JobKindEvaluateAlerts, JobKindGenerateReport, JobKindGenerateRecommendation:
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
	UserID    string          `json:"user_id"`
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

// GenerateReportPayload is the payload for JobKindGenerateReport.
type GenerateReportPayload struct {
	TemplateID string `json:"template_id"`
}

// GenerateRecommendationPayload is the payload for JobKindGenerateRecommendation.
type GenerateRecommendationPayload struct {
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
