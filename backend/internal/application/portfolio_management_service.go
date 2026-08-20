package application

import (
	"context"
	"errors"
	"fmt"

	"market-backend/internal/domain"
)

// ErrPortfolioNotFound mirrors the repository's not-found at the application layer
// so handlers/tests can map it to 404 without importing the repository package.
var ErrPortfolioNotFound = errors.New("组合不存在或已被删除")

type PortfolioRepo interface {
	Create(ctx context.Context, userID string, p domain.Portfolio) (string, error)
	Get(ctx context.Context, userID, id string) (domain.Portfolio, error)
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
	Update(ctx context.Context, userID string, p domain.Portfolio) error
	Delete(ctx context.Context, userID, id string) error
}

// ManagedPortfolioRepo is PortfolioRepo plus the writes only the management
// service performs.
//
// Archiving is not on PortfolioRepo because that port is shared by the news,
// alert, analysis and report services, none of which has any business retiring a
// book — and widening it would have made every one of their test doubles grow a
// method they never call.
type ManagedPortfolioRepo interface {
	PortfolioRepo
	SetArchived(ctx context.Context, userID, id string, archived bool) error
}

type PortfolioManagementService struct {
	repo  ManagedPortfolioRepo
	names HoldingNameResolver
	// snapshots re-records today's value after a write. Optional; see WithSnapshots.
	snapshots TodaySnapshotRecorder
}

func NewPortfolioManagementService(repo ManagedPortfolioRepo, names HoldingNameResolver) *PortfolioManagementService {
	return &PortfolioManagementService{repo: repo, names: names}
}

// WithSnapshots keeps today's recorded value in step with an edit.
//
// Without it a book edited at 14:00 keeps the value the morning sweep recorded until
// the next day, so the asset trend disagrees with the holdings table and nothing says
// the two are from different moments.
func (s *PortfolioManagementService) WithSnapshots(snapshots TodaySnapshotRecorder) *PortfolioManagementService {
	s.snapshots = snapshots
	return s
}

type CreatePortfolioCommand struct {
	Name        string
	Description string
	CashAmount  float64
	RiskProfile domain.RiskProfile
	Holdings    []domain.Holding
}

type UpdatePortfolioCommand struct {
	Name        string
	Description string
	CashAmount  float64
	RiskProfile domain.RiskProfile
	Holdings    []domain.Holding
}

func validateHoldings(in []domain.Holding) ([]domain.Holding, error) {
	out := make([]domain.Holding, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, h := range in {
		nh, err := domain.NormalizeHolding(h)
		if err != nil {
			return nil, err
		}
		if seen[nh.Code] {
			return nil, fmt.Errorf("%w：持仓 %q 重复", domain.ErrInvalidPortfolio, nh.Code)
		}
		seen[nh.Code] = true
		out = append(out, nh)
	}
	return out, nil
}

func validatePortfolioFinancials(cashAmount float64, riskProfile domain.RiskProfile) error {
	if err := domain.ValidateCashAmount(cashAmount); err != nil {
		return err
	}
	if !riskProfile.Valid() {
		return fmt.Errorf("%w：风险档位无效", domain.ErrInvalidPortfolio)
	}
	return nil
}

func (s *PortfolioManagementService) Create(ctx context.Context, userID string, cmd CreatePortfolioCommand) (string, error) {
	if err := domain.ValidatePortfolioName(cmd.Name); err != nil {
		return "", err
	}
	if err := domain.ValidatePortfolioDescription(cmd.Description); err != nil {
		return "", err
	}
	if err := validatePortfolioFinancials(cmd.CashAmount, cmd.RiskProfile); err != nil {
		return "", err
	}
	holdings, err := validateHoldings(cmd.Holdings)
	if err != nil {
		return "", err
	}
	holdings = fillMissingHoldingNames(ctx, s.names, holdings)
	return s.repo.Create(ctx, userID, domain.Portfolio{
		Name:        cmd.Name,
		Description: cmd.Description,
		CashAmount:  cmd.CashAmount,
		RiskProfile: cmd.RiskProfile.Normalized(),
		Holdings:    holdings,
	})
}

func (s *PortfolioManagementService) Get(ctx context.Context, userID, id string) (domain.Portfolio, error) {
	return s.repo.Get(ctx, userID, id)
}

func (s *PortfolioManagementService) List(ctx context.Context, userID string) ([]domain.Portfolio, error) {
	return s.repo.List(ctx, userID)
}

func (s *PortfolioManagementService) Update(ctx context.Context, userID, id string, cmd UpdatePortfolioCommand) error {
	if err := domain.ValidatePortfolioName(cmd.Name); err != nil {
		return err
	}
	if err := domain.ValidatePortfolioDescription(cmd.Description); err != nil {
		return err
	}
	if err := validatePortfolioFinancials(cmd.CashAmount, cmd.RiskProfile); err != nil {
		return err
	}
	holdings, err := validateHoldings(cmd.Holdings)
	if err != nil {
		return err
	}
	holdings = fillMissingHoldingNames(ctx, s.names, holdings)
	if err := s.repo.Update(ctx, userID, domain.Portfolio{
		ID:          id,
		Name:        cmd.Name,
		Description: cmd.Description,
		CashAmount:  cmd.CashAmount,
		RiskProfile: cmd.RiskProfile.Normalized(),
		Holdings:    holdings,
	}); err != nil {
		return err
	}
	refreshTodaySnapshot(ctx, s.snapshots, userID, id)
	return nil
}

// ErrHoldingExists is returned when appending a code the portfolio already holds.
var ErrHoldingExists = errors.New("持仓已存在")

// AddHolding appends one position, leaving everything else untouched. Adding a
// watchlist item to a portfolio through the full update path would mean the
// client reading the portfolio, splicing the list, and writing it all back —
// which loses whatever changed in between and risks dropping fields the client
// does not know about (a cost basis, a resolved name).
func (s *PortfolioManagementService) AddHolding(ctx context.Context, userID, portfolioID string, holding domain.Holding) error {
	normalized, err := domain.NormalizeHolding(holding)
	if err != nil {
		return err
	}
	portfolio, err := s.repo.Get(ctx, userID, portfolioID)
	if err != nil {
		return err
	}
	for _, existing := range portfolio.Holdings {
		if existing.Code == normalized.Code {
			return fmt.Errorf("%w：%s 已在该组合中，请直接编辑该持仓", ErrHoldingExists, normalized.Code)
		}
	}
	portfolio.Holdings = append(portfolio.Holdings, fillMissingHoldingNames(ctx, s.names, []domain.Holding{normalized})...)
	if err := s.repo.Update(ctx, userID, portfolio); err != nil {
		return err
	}
	refreshTodaySnapshot(ctx, s.snapshots, userID, portfolioID)
	return nil
}

func (s *PortfolioManagementService) Delete(ctx context.Context, userID, id string) error {
	return s.repo.Delete(ctx, userID, id)
}

// SetArchived retires a book or brings it back.
//
// The alternative for a finished book was Delete, which also takes the ledger,
// the snapshots and the analysis history — the three things that make a finished
// book worth keeping. Archiving keeps all of it and drops the book out of the
// background sweeps.
func (s *PortfolioManagementService) SetArchived(ctx context.Context, userID, id string, archived bool) error {
	return s.repo.SetArchived(ctx, userID, id, archived)
}
