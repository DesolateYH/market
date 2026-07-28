package application

import (
	"context"
	"errors"
	"fmt"

	"market-backend/internal/domain"
)

// ErrPortfolioNotFound mirrors the repository's not-found at the application layer
// so handlers/tests can map it to 404 without importing the repository package.
var ErrPortfolioNotFound = errors.New("portfolio not found")

type PortfolioRepo interface {
	Create(ctx context.Context, userID string, p domain.Portfolio) (string, error)
	Get(ctx context.Context, userID, id string) (domain.Portfolio, error)
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
	Update(ctx context.Context, userID string, p domain.Portfolio) error
	Delete(ctx context.Context, userID, id string) error
}

type PortfolioManagementService struct {
	repo  PortfolioRepo
	names HoldingNameResolver
}

func NewPortfolioManagementService(repo PortfolioRepo, names HoldingNameResolver) *PortfolioManagementService {
	return &PortfolioManagementService{repo: repo, names: names}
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
	if cashAmount < 0 {
		return fmt.Errorf("%w：可用现金不能为负", domain.ErrInvalidPortfolio)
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
	return s.repo.Update(ctx, userID, domain.Portfolio{
		ID:          id,
		Name:        cmd.Name,
		Description: cmd.Description,
		CashAmount:  cmd.CashAmount,
		RiskProfile: cmd.RiskProfile.Normalized(),
		Holdings:    holdings,
	})
}

func (s *PortfolioManagementService) Delete(ctx context.Context, userID, id string) error {
	return s.repo.Delete(ctx, userID, id)
}
