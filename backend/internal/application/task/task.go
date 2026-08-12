package task

import (
	"context"

	"market-backend/internal/domain"
)

type Type string

const (
	TypeQuickAnalysis          Type = "quick_analysis"
	TypePortfolioAnalysis      Type = "portfolio_analysis"
	TypeRecommendation         Type = "recommendation"
	TypeIndustryRecommendation Type = "industry_recommendation"
	TypePortfolioImport        Type = "portfolio_import"
)

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCanceled  Status = "canceled"
)

// QuickAnalysisSpec carries everything the quick-analysis executor needs.
type QuickAnalysisSpec struct {
	Holdings     []domain.Holding
	AIConfig     domain.AIConfig
	SourceConfig domain.SourceConfig
}

// PortfolioImportSpec points at a screenshot waiting in the import store rather
// than carrying it. A Spec is kept for the lifetime of the task record and is
// replayed on retry, so an 8MB image inside one would be held by every finished
// import too; the store bounds them in one place instead.
type PortfolioImportSpec struct {
	ImportID string
	// TotalAmount is the total the user typed in, used to check the sum that was
	// read. Zero means they did not fill it in.
	TotalAmount float64
}

// Spec is the immutable description of a task, also used to re-create it on retry.
type Spec struct {
	Type        Type
	Label       string
	UserID      string               // owning user; the worker executes as this user
	PortfolioID string               // portfolio_analysis / recommendation
	Mode        domain.AnalysisMode  // portfolio_analysis only; "" = standard
	Industry    string               // industry_recommendation only
	Quick       *QuickAnalysisSpec   // quick_analysis only
	Import      *PortfolioImportSpec // portfolio_import only
}

// Task is the mutable in-memory record. cancel is set when the task starts running.
type Task struct {
	ID         string
	Spec       Spec
	Status     Status
	Progress   *domain.AnalysisProgress
	ResultRun  string
	Err        string
	CreatedAt  int64
	StartedAt  int64
	FinishedAt int64

	canceled bool
	cancel   context.CancelFunc
}

// TaskView is the JSON-serializable projection sent over HTTP/SSE.
type TaskView struct {
	ID           string `json:"id"`
	Type         Type   `json:"type"`
	Label        string `json:"label"`
	UserID       string `json:"user_id,omitempty"`
	PortfolioID  string `json:"portfolio_id,omitempty"`
	Status       Status `json:"status"`
	Stage        string `json:"stage,omitempty"`
	StageMessage string `json:"stage_message,omitempty"`
	Current      int    `json:"current,omitempty"`
	Total        int    `json:"total,omitempty"`
	ResultRunID  string `json:"result_run_id,omitempty"`
	Error        string `json:"error,omitempty"`
	CreatedAt    int64  `json:"created_at"`
	StartedAt    int64  `json:"started_at,omitempty"`
	FinishedAt   int64  `json:"finished_at,omitempty"`
	CanRetry     bool   `json:"can_retry"`
}

func (t *Task) view() TaskView {
	v := TaskView{
		ID: t.ID, Type: t.Spec.Type, Label: t.Spec.Label, UserID: t.Spec.UserID, PortfolioID: t.Spec.PortfolioID,
		Status: t.Status, ResultRunID: t.ResultRun, Error: t.Err,
		CreatedAt: t.CreatedAt, StartedAt: t.StartedAt, FinishedAt: t.FinishedAt,
		CanRetry: t.Status == StatusFailed || t.Status == StatusCanceled,
	}
	if t.Progress != nil {
		v.Stage = string(t.Progress.Stage)
		v.StageMessage = t.Progress.Message
		v.Current = t.Progress.Current
		v.Total = t.Progress.Total
	}
	return v
}

func isTerminal(s Status) bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusCanceled
}

// Event is a single broadcast: a task view change, or a removal.
type Event struct {
	Task    TaskView `json:"task"`
	Removed bool     `json:"removed"`
}

// Executors are injected closures that run each task type. The package never
// imports concrete services. onProgress is nil-safe.
type Executors struct {
	QuickAnalysis          func(ctx context.Context, userID string, spec QuickAnalysisSpec, onProgress func(domain.AnalysisProgress)) (runID string, err error)
	PortfolioAnalysis      func(ctx context.Context, userID, portfolioID string, mode domain.AnalysisMode, onProgress func(domain.AnalysisProgress)) (runID string, err error)
	Recommendation         func(ctx context.Context, userID, portfolioID string) (runID string, err error)
	IndustryRecommendation func(ctx context.Context, userID, industry string) (runID string, err error)
	// PortfolioImport returns the import id whose preview is now readable, which
	// travels to the page in the same ResultRunID field an analysis run uses.
	PortfolioImport func(ctx context.Context, userID string, spec PortfolioImportSpec, onProgress func(domain.AnalysisProgress)) (importID string, err error)
	// OnTerminal is called once per task when it reaches a terminal state.
	OnTerminal func(view TaskView)
}
