package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidPortfolio = errors.New("组合数据无效")

// ErrInvalidWatchlist marks a watchlist the caller got wrong. Without a sentinel
// these fell through to the handler's default branch and came back as 500, which
// blamed the server for the caller's input and hid the reason.
var ErrInvalidWatchlist = errors.New("观察名单无效")

// MaxWatchlistItems bounds one list. The batch quote endpoint resolves at most
// 60 codes per request, so a list far past that would silently show prices for
// only part of itself.
const MaxWatchlistItems = 200

// Portfolio is a named, persisted set of holdings.
type Portfolio struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Holdings    []Holding   `json:"holdings"`
	CashAmount  float64     `json:"cash_amount"`
	RiskProfile RiskProfile `json:"risk_profile"`
	// ArchivedAt is when the book was retired. Nil means live.
	//
	// A timestamp rather than a flag: the list can say when, and archiving and
	// un-archiving are one column write rather than two states that can disagree.
	// An archived book keeps everything — ledger, snapshots, analysis history —
	// which is the whole point: deleting it destroys the one number that would
	// justify keeping it.
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Archived reports whether the book has been retired.
func (p Portfolio) Archived() bool { return p.ArchivedAt != nil }

// Watchlist is a named set of tracked codes (not necessarily held).
type Watchlist struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Items     []WatchlistItem `json:"items"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type WatchlistItem struct {
	Code string `json:"code"`
	Note string `json:"note"`
}

type AnalysisRunStatus string

const (
	RunStatusRunning   AnalysisRunStatus = "running"
	RunStatusCompleted AnalysisRunStatus = "completed"
	RunStatusFailed    AnalysisRunStatus = "failed"
)

func (s AnalysisRunStatus) Valid() bool {
	switch s {
	case RunStatusRunning, RunStatusCompleted, RunStatusFailed:
		return true
	}
	return false
}

type TriggeredBy string

const (
	TriggeredByManual     TriggeredBy = "manual"
	TriggeredByScheduled  TriggeredBy = "scheduled"
	TriggeredByAlertCheck TriggeredBy = "alert_check"
)

func (t TriggeredBy) Valid() bool {
	switch t {
	case TriggeredByManual, TriggeredByScheduled, TriggeredByAlertCheck:
		return true
	}
	return false
}

// AnalysisRun is a persisted record of one portfolio analysis.
type AnalysisRun struct {
	ID            string            `json:"id"`
	PortfolioID   string            `json:"portfolio_id"`
	TriggeredBy   TriggeredBy       `json:"triggered_by"`
	Status        AnalysisRunStatus `json:"status"`
	StartedAt     time.Time         `json:"started_at"`
	CompletedAt   *time.Time        `json:"completed_at,omitempty"`
	SourceConfig  SourceConfig      `json:"source_config"`
	Holdings      []AnalyzedHolding `json:"holdings"`
	Summary       PortfolioSummary  `json:"summary"`
	Report        string            `json:"report"`
	Warnings      []string          `json:"warnings"`
	SourceResults []SourceResult    `json:"source_results"`
	DataSources   []string          `json:"data_sources"`
	ErrorMessage  string            `json:"error_message"`
	// Mode is how this report was produced; Debate holds the two sides when it
	// was an argument. Both are optional so older runs read back unchanged.
	Mode   AnalysisMode      `json:"mode,omitempty"`
	Debate *DebateTranscript `json:"debate,omitempty"`
}

func ValidatePortfolioName(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w：请填写组合名称", ErrInvalidPortfolio)
	}
	return validateNameLength(name, "组合名称", ErrInvalidPortfolio)
}

func ValidatePortfolioDescription(description string) error {
	if tooLong(description, MaxDescriptionRunes) {
		return fmt.Errorf("%w：组合描述不能超过 %d 个字符", ErrInvalidPortfolio, MaxDescriptionRunes)
	}
	return nil
}
