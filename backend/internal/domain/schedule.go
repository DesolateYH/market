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
	ID       string          `json:"id"`
	UserID   string          `json:"user_id"`
	Name     string          `json:"name"`
	Kind     JobKind         `json:"kind"`
	CronExpr string          `json:"cron_expr"`
	Payload  json.RawMessage `json:"payload"`
	Enabled  bool            `json:"enabled"`
	// LastRunStatus and LastRunStreak describe how the job has actually been doing.
	// Derived at read time from the run history, never stored.
	//
	// A list showing only LastRunAt cannot tell a job that has failed every night
	// for a month from one that works: both read "上次运行 <昨天 03:00>". Empty
	// status means it has never run, which is not the same as having failed.
	LastRunStatus JobRunStatus `json:"last_run_status,omitempty"`
	// LastRunStreak is how many consecutive runs ended in LastRunStatus. It is what
	// turns "failed once, whatever" into "this has been broken for two weeks".
	LastRunStreak int        `json:"last_run_streak,omitempty"`
	LastRunAt     *time.Time `json:"last_run_at,omitempty"`
	NextRunAt     *time.Time `json:"next_run_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// JobRunHealth is how a job's most recent runs went.
//
// It lives here rather than in the application layer because the repository is what
// computes it, and the repository must not import application.
type JobRunHealth struct {
	Status JobRunStatus
	// Streak counts consecutive runs ending in Status, newest first. Capped by the
	// scan window, so a large number means "at least this many".
	Streak int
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

// RemapPayloadIDs rewrites the ids a job payload targets.
//
// Called by a restore: everything in a backup gets a fresh id on the way in, so a
// schedule carried over still names the portfolio or template it had in the account
// it came from. Left alone the job runs on its cron, in the background, and fails
// against an id that no longer exists.
//
// It lives beside the payload types because it is the same knowledge — which kinds
// target what — and splitting the two is how one gets updated without the other.
// A target that is not in the maps is an error rather than a pass-through: a job
// pointed at a stale id is worse than a job the restore openly skipped.
func RemapPayloadIDs(kind JobKind, payload json.RawMessage, portfolios, templates map[string]string) (json.RawMessage, error) {
	switch kind {
	case JobKindRunPortfolioAnalysis, JobKindGenerateRecommendation:
		// Both shapes carry the same single field, so one decode covers them.
		var p RunPortfolioAnalysisPayload
		if err := decodePayload(payload, &p); err != nil {
			return nil, err
		}
		mapped, ok := portfolios[p.PortfolioID]
		if !ok {
			return nil, fmt.Errorf("%w：备份里没有它指向的组合", ErrInvalidSchedule)
		}
		p.PortfolioID = mapped
		return json.Marshal(p)
	case JobKindGenerateReport:
		var p GenerateReportPayload
		if err := decodePayload(payload, &p); err != nil {
			return nil, err
		}
		mapped, ok := templates[p.TemplateID]
		if !ok {
			return nil, fmt.Errorf("%w：备份里没有它指向的报表模板", ErrInvalidSchedule)
		}
		p.TemplateID = mapped
		return json.Marshal(p)
	}
	// Kinds that target nothing keep their payload byte for byte: re-encoding it
	// would be a chance to drop settings for no benefit.
	return payload, nil
}

// decodePayload treats an absent payload as an empty object, which is what the
// UI's simplest form sends.
func decodePayload(payload json.RawMessage, into any) error {
	if len(payload) == 0 {
		return nil
	}
	if err := json.Unmarshal(payload, into); err != nil {
		return fmt.Errorf("%w：任务参数无法解析", ErrInvalidSchedule)
	}
	return nil
}
