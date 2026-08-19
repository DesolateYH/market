package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidSchedule = errors.New("调度配置无效")

type JobKind string

const (
	JobKindRunPortfolioAnalysis   JobKind = "run_portfolio_analysis"
	JobKindEvaluateAlerts         JobKind = "evaluate_alerts"
	JobKindGenerateReport         JobKind = "generate_report"
	JobKindGenerateRecommendation JobKind = "generate_recommendation"
	// JobKindRefreshBacktest recomputes the recommendation backtest. The numbers
	// are derived on read, so without this they are only ever as fresh as the last
	// time somebody opened the page — and a pick that has just aged into its
	// horizon is exactly the one nobody thinks to go and look at.
	JobKindRefreshBacktest JobKind = "refresh_backtest"
)

func (k JobKind) Valid() bool {
	switch k {
	case JobKindRunPortfolioAnalysis, JobKindEvaluateAlerts, JobKindGenerateReport,
		JobKindGenerateRecommendation, JobKindRefreshBacktest:
		return true
	}
	return false
}

type JobRunStatus string

const (
	JobRunStatusRunning   JobRunStatus = "running"
	JobRunStatusCompleted JobRunStatus = "completed"
	JobRunStatusFailed    JobRunStatus = "failed"
	// JobRunStatusSkipped is a run that deliberately did nothing: its target is
	// archived. Not completed — nothing ran — and not failed, because nothing went
	// wrong and there is nothing to fix.
	JobRunStatusSkipped JobRunStatus = "skipped"
)

func (s JobRunStatus) Valid() bool {
	switch s {
	case JobRunStatusRunning, JobRunStatusCompleted, JobRunStatusFailed, JobRunStatusSkipped:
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

// RefreshBacktestPayload is the payload for JobKindRefreshBacktest. Both fields
// are optional; the service's own defaults apply when they are absent, which is
// what a schedule created from the UI's simplest form sends.
type RefreshBacktestPayload struct {
	HorizonDays int `json:"horizon_days"`
	Runs        int `json:"runs"`
}

func ValidateScheduledJob(name string, kind JobKind) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w：请填写任务名称", ErrInvalidSchedule)
	}
	if !kind.Valid() {
		return fmt.Errorf("%w：未知任务类型 %q", ErrInvalidSchedule, kind)
	}
	return nil
}
