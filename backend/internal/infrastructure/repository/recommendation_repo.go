package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type RecommendationRepository struct {
	db *sqlx.DB
}

func NewRecommendationRepository(conn *sqlx.DB) *RecommendationRepository {
	return &RecommendationRepository{db: conn}
}

// recommendationRunColumns lists the columns mapped into recommendationRunRow.
// Explicit (not SELECT *) so added table columns like user_id don't break sqlx scans.
const recommendationRunColumns = `recommendation_run_id, portfolio_id, triggered_by, status, risk_profile, cash_amount, total_asset_amount, report_md, warnings_json, created_at, completed_at, executed_at, error_message`

type RecommendationRunSummary struct {
	ID               string                         `json:"id"`
	PortfolioID      string                         `json:"portfolio_id"`
	TriggeredBy      domain.TriggeredBy             `json:"triggered_by"`
	Status           domain.RecommendationRunStatus `json:"status"`
	RiskProfile      domain.RiskProfile             `json:"risk_profile"`
	TotalAssetAmount float64                        `json:"total_asset_amount"`
	ActionsCount     int                            `json:"actions_count"`
	WarningsCount    int                            `json:"warnings_count"`
	CreatedAt        time.Time                      `json:"created_at"`
	CompletedAt      *time.Time                     `json:"completed_at,omitempty"`
	ExecutedAt       *time.Time                     `json:"executed_at,omitempty"`
	ErrorMessage     string                         `json:"error_message"`
}

func (r *RecommendationRepository) Create(ctx context.Context, userID, portfolioID string, trigger domain.TriggeredBy) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO recommendation_run
		  (recommendation_run_id, user_id, portfolio_id, triggered_by, status, risk_profile, cash_amount, total_asset_amount, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, portfolioID, string(trigger), string(domain.RecommendationRunRunning), string(domain.RiskProfileBalanced), 0, 0, now); err != nil {
		return "", fmt.Errorf("recommendation run create: %w", err)
	}
	return id, nil
}

func (r *RecommendationRepository) Complete(ctx context.Context, id string, result domain.RecommendationRun) error {
	warnings, _ := json.Marshal(orEmptySlice(result.Warnings))
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("recommendation run complete: begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE recommendation_run SET status = ?, risk_profile = ?, cash_amount = ?, total_asset_amount = ?,
		  report_md = ?, warnings_json = ?, completed_at = ?, error_message = ''
		WHERE recommendation_run_id = ?`,
		string(domain.RecommendationRunCompleted), string(result.RiskProfile.Normalized()), result.CashAmount,
		result.TotalAssetAmount, result.Report, string(warnings), now, id)
	if err != nil {
		return fmt.Errorf("recommendation run complete: update: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := replaceTargets(ctx, tx, id, result.Targets); err != nil {
		return err
	}
	if err := replaceActions(ctx, tx, id, result.Actions); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *RecommendationRepository) Fail(ctx context.Context, id string, message string) error {
	now := time.Now().Unix()
	res, err := r.db.ExecContext(ctx,
		`UPDATE recommendation_run SET status = ?, completed_at = ?, error_message = ? WHERE recommendation_run_id = ?`,
		string(domain.RecommendationRunFailed), now, message, id)
	if err != nil {
		return fmt.Errorf("recommendation run fail: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *RecommendationRepository) Get(ctx context.Context, userID, id string) (domain.RecommendationRun, error) {
	var row recommendationRunRow
	err := r.db.GetContext(ctx, &row, `SELECT `+recommendationRunColumns+` FROM recommendation_run WHERE recommendation_run_id = ? AND user_id = ?`, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.RecommendationRun{}, ErrNotFound
	}
	if err != nil {
		return domain.RecommendationRun{}, fmt.Errorf("recommendation run get: %w", err)
	}
	run := rowToRecommendationRun(row)
	targets, err := r.targetsFor(ctx, id)
	if err != nil {
		return domain.RecommendationRun{}, err
	}
	actions, err := r.actionsFor(ctx, id)
	if err != nil {
		return domain.RecommendationRun{}, err
	}
	run.Targets = targets
	run.Actions = actions
	return run, nil
}

func (r *RecommendationRepository) ListByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]RecommendationRunSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []recommendationRunRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT `+recommendationRunColumns+` FROM recommendation_run WHERE portfolio_id = ? AND user_id = ? ORDER BY created_at DESC LIMIT ?`, portfolioID, userID, limit); err != nil {
		return nil, fmt.Errorf("recommendation run list: %w", err)
	}
	out := make([]RecommendationRunSummary, 0, len(rows))
	for _, row := range rows {
		run := rowToRecommendationRun(row)
		actionCount, warningCount := 0, len(run.Warnings)
		_ = r.db.GetContext(ctx, &actionCount, `SELECT COUNT(*) FROM recommendation_action WHERE recommendation_run_id = ?`, run.ID)
		out = append(out, RecommendationRunSummary{
			ID: run.ID, PortfolioID: run.PortfolioID, TriggeredBy: run.TriggeredBy, Status: run.Status,
			RiskProfile: run.RiskProfile, TotalAssetAmount: run.TotalAssetAmount, ActionsCount: actionCount,
			WarningsCount: warningCount, CreatedAt: run.CreatedAt, CompletedAt: run.CompletedAt,
			ExecutedAt: run.ExecutedAt, ErrorMessage: run.ErrorMessage,
		})
	}
	return out, nil
}

func (r *RecommendationRepository) MarkExecuted(ctx context.Context, userID, id string, portfolio domain.Portfolio) error {
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("recommendation run execute: begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE portfolio SET cash_amount = ?, risk_profile = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		portfolio.CashAmount, string(portfolio.RiskProfile.Normalized()), now, portfolio.ID, userID)
	if err != nil {
		return fmt.Errorf("recommendation run execute: update portfolio: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM portfolio_holding WHERE portfolio_id = ?`, portfolio.ID); err != nil {
		return fmt.Errorf("recommendation run execute: clear holdings: %w", err)
	}
	if err := insertHoldings(ctx, tx, portfolio.ID, portfolio.Holdings); err != nil {
		return err
	}
	res, err = tx.ExecContext(ctx,
		`UPDATE recommendation_run SET status = ?, executed_at = ? WHERE recommendation_run_id = ? AND user_id = ? AND status = ?`,
		string(domain.RecommendationRunExecuted), now, id, userID, string(domain.RecommendationRunCompleted))
	if err != nil {
		return fmt.Errorf("recommendation run execute: mark executed: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrConflict
	}
	return tx.Commit()
}

type recommendationRunRow struct {
	ID               string        `db:"recommendation_run_id"`
	PortfolioID      string        `db:"portfolio_id"`
	TriggeredBy      string        `db:"triggered_by"`
	Status           string        `db:"status"`
	RiskProfile      string        `db:"risk_profile"`
	CashAmount       float64       `db:"cash_amount"`
	TotalAssetAmount float64       `db:"total_asset_amount"`
	ReportMD         string        `db:"report_md"`
	WarningsJSON     string        `db:"warnings_json"`
	CreatedAt        int64         `db:"created_at"`
	CompletedAt      sql.NullInt64 `db:"completed_at"`
	ExecutedAt       sql.NullInt64 `db:"executed_at"`
	ErrorMessage     string        `db:"error_message"`
}

func rowToRecommendationRun(row recommendationRunRow) domain.RecommendationRun {
	run := domain.RecommendationRun{
		ID: row.ID, PortfolioID: row.PortfolioID, TriggeredBy: domain.TriggeredBy(row.TriggeredBy),
		Status: domain.RecommendationRunStatus(row.Status), RiskProfile: domain.RiskProfile(row.RiskProfile).Normalized(),
		CashAmount: row.CashAmount, TotalAssetAmount: row.TotalAssetAmount, Report: row.ReportMD,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(), ErrorMessage: row.ErrorMessage,
	}
	if row.CompletedAt.Valid {
		t := time.Unix(row.CompletedAt.Int64, 0).UTC()
		run.CompletedAt = &t
	}
	if row.ExecutedAt.Valid {
		t := time.Unix(row.ExecutedAt.Int64, 0).UTC()
		run.ExecutedAt = &t
	}
	_ = json.Unmarshal([]byte(row.WarningsJSON), &run.Warnings)
	return run
}

func replaceTargets(ctx context.Context, tx *sqlx.Tx, runID string, targets []domain.RecommendationTarget) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM recommendation_target WHERE recommendation_run_id = ?`, runID); err != nil {
		return fmt.Errorf("recommendation targets clear: %w", err)
	}
	for i, target := range targets {
		// Confidence and EntryNav go in as the pointers they are: a nil reaches the
		// driver as NULL, and NULL is what "the model did not say" has to look like
		// on the way back out. Writing 0 instead would be a claim, and for the net
		// value a dangerous one — the settlement that will read it divides by it.
		var entryNavDate any
		if target.EntryNavDate != "" {
			entryNavDate = target.EntryNavDate
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO recommendation_target
			  (recommendation_run_id, code, name, target_weight, reason, risk_note, is_new, is_new_sector,
			   validated, warning, confidence, entry_nav, entry_nav_date, position)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			runID, target.Code, target.Name, target.TargetWeight, target.Reason, target.RiskNote,
			boolInt(target.IsNew), boolInt(target.IsNewSector),
			boolInt(target.Validated), target.Warning,
			target.Confidence, target.EntryNav, entryNavDate, i); err != nil {
			return fmt.Errorf("recommendation target insert: %w", err)
		}
	}
	return nil
}

func replaceActions(ctx context.Context, tx *sqlx.Tx, runID string, actions []domain.RecommendationAction) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM recommendation_action WHERE recommendation_run_id = ?`, runID); err != nil {
		return fmt.Errorf("recommendation actions clear: %w", err)
	}
	for i, action := range actions {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO recommendation_action
			  (recommendation_run_id, action_type, code, name, amount, current_weight, target_weight, reason, executable, warning, position)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			runID, string(action.Type), action.Code, action.Name, action.Amount, action.CurrentWeight,
			action.TargetWeight, action.Reason, boolInt(action.Executable), action.Warning, i); err != nil {
			return fmt.Errorf("recommendation action insert: %w", err)
		}
	}
	return nil
}

func (r *RecommendationRepository) targetsFor(ctx context.Context, runID string) ([]domain.RecommendationTarget, error) {
	type row struct {
		Code         string  `db:"code"`
		Name         string  `db:"name"`
		TargetWeight float64 `db:"target_weight"`
		Reason       string  `db:"reason"`
		RiskNote     string  `db:"risk_note"`
		IsNew        int     `db:"is_new"`
		IsNewSector  int     `db:"is_new_sector"`
		Validated    int     `db:"validated"`
		Warning      string  `db:"warning"`
		// Pointers so a NULL stays absent. A confidence of 0 and no confidence are
		// different statements, and an entry net value of 0 is one the settlement
		// would divide by.
		Confidence   *int     `db:"confidence"`
		EntryNav     *float64 `db:"entry_nav"`
		EntryNavDate *string  `db:"entry_nav_date"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `SELECT code, name, target_weight, reason, risk_note, is_new, is_new_sector, validated, warning, confidence, entry_nav, entry_nav_date FROM recommendation_target WHERE recommendation_run_id = ? ORDER BY position`, runID); err != nil {
		return nil, fmt.Errorf("recommendation targets: %w", err)
	}
	out := make([]domain.RecommendationTarget, 0, len(rows))
	for _, row := range rows {
		target := domain.RecommendationTarget{
			Code: row.Code, Name: row.Name, TargetWeight: row.TargetWeight,
			Reason: row.Reason, RiskNote: row.RiskNote,
			IsNew: row.IsNew == 1, IsNewSector: row.IsNewSector == 1,
			Validated: row.Validated == 1, Warning: row.Warning,
			Confidence: row.Confidence, EntryNav: row.EntryNav,
		}
		if row.EntryNavDate != nil {
			target.EntryNavDate = *row.EntryNavDate
		}
		out = append(out, target)
	}
	return out, nil
}

// RebalanceTargetRow is one target of one finished run, carrying the two things
// the target row alone cannot answer: what the book already held in that code,
// and which day the advice was given.
//
// The held weight lives on the action row because that is where it was computed.
// It is a pointer: a run whose actions were never written has no weight at all,
// and reading that as 0 would turn every 维持 into a brand new position.
type RebalanceTargetRow struct {
	RunID         string
	PortfolioID   string
	Code          string
	Name          string
	TargetWeight  float64
	CurrentWeight *float64
	Validated     bool
	Confidence    *int
	// RunAt is completed_at, falling back to created_at for rows written before
	// completion stamped one. It dates the advice; the settlement turns it into a
	// trading day in the market's own timezone.
	RunAt time.Time
}

// ListTargetsSince returns every target this account was advised since the given
// time, newest run first.
//
// Only completed and executed runs: a run still going or one that failed
// produced no advice anybody could act on, and counting its targets would put
// rows in a denominator that were never shown to anyone.
//
// The held weight comes from a correlated subquery rather than a join. The
// action table is keyed by (run, type, code), so a code that appears under two
// action types would multiply the target row — and a target counted twice is a
// vote counted twice.
func (r *RecommendationRepository) ListTargetsSince(ctx context.Context, userID string, since time.Time, limit int) ([]RebalanceTargetRow, error) {
	if limit <= 0 {
		limit = 500
	}
	type row struct {
		RunID         string   `db:"run_id"`
		PortfolioID   string   `db:"portfolio_id"`
		Code          string   `db:"code"`
		Name          string   `db:"name"`
		TargetWeight  float64  `db:"target_weight"`
		CurrentWeight *float64 `db:"current_weight"`
		Validated     int      `db:"validated"`
		Confidence    *int     `db:"confidence"`
		RunAt         int64    `db:"run_at"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT t.recommendation_run_id AS run_id, r.portfolio_id, t.code, t.name, t.target_weight,
		       (SELECT a.current_weight FROM recommendation_action a
		         WHERE a.recommendation_run_id = t.recommendation_run_id AND a.code = t.code
		         ORDER BY a.position LIMIT 1) AS current_weight,
		       t.validated, t.confidence,
		       COALESCE(r.completed_at, r.created_at) AS run_at
		FROM recommendation_target t
		JOIN recommendation_run r ON r.recommendation_run_id = t.recommendation_run_id
		WHERE r.user_id = ? AND r.status IN (?, ?) AND COALESCE(r.completed_at, r.created_at) >= ?
		ORDER BY run_at DESC, t.position ASC
		LIMIT ?`,
		userID, string(domain.RecommendationRunCompleted), string(domain.RecommendationRunExecuted),
		since.Unix(), limit); err != nil {
		return nil, fmt.Errorf("recommendation targets since: %w", err)
	}
	out := make([]RebalanceTargetRow, 0, len(rows))
	for _, item := range rows {
		out = append(out, RebalanceTargetRow{
			RunID: item.RunID, PortfolioID: item.PortfolioID, Code: item.Code, Name: item.Name,
			TargetWeight: item.TargetWeight, CurrentWeight: item.CurrentWeight,
			Validated: item.Validated == 1, Confidence: item.Confidence,
			RunAt: time.Unix(item.RunAt, 0).UTC(),
		})
	}
	return out, nil
}

func (r *RecommendationRepository) actionsFor(ctx context.Context, runID string) ([]domain.RecommendationAction, error) {
	type row struct {
		Type          string  `db:"action_type"`
		Code          string  `db:"code"`
		Name          string  `db:"name"`
		Amount        float64 `db:"amount"`
		CurrentWeight float64 `db:"current_weight"`
		TargetWeight  float64 `db:"target_weight"`
		Reason        string  `db:"reason"`
		Executable    int     `db:"executable"`
		Warning       string  `db:"warning"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `SELECT action_type, code, name, amount, current_weight, target_weight, reason, executable, warning FROM recommendation_action WHERE recommendation_run_id = ? ORDER BY position`, runID); err != nil {
		return nil, fmt.Errorf("recommendation actions: %w", err)
	}
	out := make([]domain.RecommendationAction, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.RecommendationAction{Type: domain.RecommendationActionType(row.Type), Code: row.Code, Name: row.Name, Amount: row.Amount, CurrentWeight: row.CurrentWeight, TargetWeight: row.TargetWeight, Reason: row.Reason, Executable: row.Executable == 1, Warning: row.Warning})
	}
	return out, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
