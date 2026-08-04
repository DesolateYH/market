package application

import (
	"context"
	"fmt"
	"time"

	"market-backend/internal/domain"
)

// TradeStore is the ledger's persistence (repository.TradeRepository).
type TradeStore interface {
	Create(ctx context.Context, userID string, trade domain.Trade) (string, error)
	Get(ctx context.Context, userID, id string) (domain.Trade, error)
	ListByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.Trade, error)
	CountByPortfolio(ctx context.Context, userID, portfolioID string) (int, error)
	Update(ctx context.Context, userID string, trade domain.Trade) error
	Delete(ctx context.Context, userID, id string) error
}

// TradePortfolios resolves the owning portfolio (repository.PortfolioRepository).
type TradePortfolios interface {
	Get(ctx context.Context, userID, id string) (domain.Portfolio, error)
}

type TradeService struct {
	trades     TradeStore
	portfolios TradePortfolios
	now        func() time.Time
}

func NewTradeService(trades TradeStore, portfolios TradePortfolios) *TradeService {
	return &TradeService{trades: trades, portfolios: portfolios, now: time.Now}
}

// TradeCommand is one row as the caller supplies it. The portfolio comes from the
// path, not from here, so a payload cannot file a trade against another portfolio.
type TradeCommand struct {
	Code      string
	Name      string
	Side      domain.TradeSide
	TradeDate string
	Amount    float64
	Shares    *float64
	Fee       float64
	Note      string
}

// TradeLedgerView is what the ledger tab needs in one round trip: the rows to
// show plus the totals derived from them. Deriving in the frontend would mean
// shipping the amortization rules twice, and they are the part worth testing.
type TradeLedgerView struct {
	Trades []domain.Trade     `json:"trades"`
	Basis  domain.LedgerBasis `json:"basis"`
}

func (s *TradeService) Create(ctx context.Context, userID, portfolioID string, cmd TradeCommand) (string, error) {
	if err := s.requirePortfolio(ctx, userID, portfolioID); err != nil {
		return "", err
	}
	trade, err := s.normalize(cmd, portfolioID, "")
	if err != nil {
		return "", err
	}
	count, err := s.trades.CountByPortfolio(ctx, userID, portfolioID)
	if err != nil {
		return "", err
	}
	if count >= domain.MaxPortfolioTrades {
		return "", fmt.Errorf("%w：一个组合最多 %d 条流水，请先清理旧记录",
			domain.ErrInvalidTrade, domain.MaxPortfolioTrades)
	}
	return s.trades.Create(ctx, userID, trade)
}

// List returns the ledger together with the basis derived from it.
func (s *TradeService) List(ctx context.Context, userID, portfolioID string) (TradeLedgerView, error) {
	if err := s.requirePortfolio(ctx, userID, portfolioID); err != nil {
		return TradeLedgerView{}, err
	}
	trades, err := s.trades.ListByPortfolio(ctx, userID, portfolioID)
	if err != nil {
		return TradeLedgerView{}, err
	}
	if trades == nil {
		trades = []domain.Trade{}
	}
	return TradeLedgerView{Trades: trades, Basis: domain.BuildLedgerBasis(chronological(trades))}, nil
}

func (s *TradeService) Get(ctx context.Context, userID, id string) (domain.Trade, error) {
	return s.trades.Get(ctx, userID, id)
}

// Update rewrites one row in place. The portfolio is taken from the stored row, so
// an edit cannot move a trade into a different portfolio — that would be a
// transfer, and it would need both ledgers' caps and both bases rechecked.
func (s *TradeService) Update(ctx context.Context, userID, id string, cmd TradeCommand) error {
	existing, err := s.trades.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	trade, err := s.normalize(cmd, existing.PortfolioID, id)
	if err != nil {
		return err
	}
	return s.trades.Update(ctx, userID, trade)
}

func (s *TradeService) Delete(ctx context.Context, userID, id string) error {
	return s.trades.Delete(ctx, userID, id)
}

func (s *TradeService) normalize(cmd TradeCommand, portfolioID, id string) (domain.Trade, error) {
	return domain.NormalizeTrade(domain.Trade{
		ID:          id,
		PortfolioID: portfolioID,
		Code:        cmd.Code,
		Name:        cmd.Name,
		Side:        cmd.Side,
		TradeDate:   cmd.TradeDate,
		Amount:      cmd.Amount,
		Shares:      cmd.Shares,
		Fee:         cmd.Fee,
		Note:        cmd.Note,
	}, s.now())
}

// requirePortfolio turns "not yours" and "does not exist" into the same 404, and
// runs before anything is written: a trade filed against a foreign portfolio id
// would carry the caller's user_id and so appear in neither account's ledger.
func (s *TradeService) requirePortfolio(ctx context.Context, userID, portfolioID string) error {
	if _, err := s.portfolios.Get(ctx, userID, portfolioID); err != nil {
		return ErrPortfolioNotFound
	}
	return nil
}

// chronological reverses the display order the repository returns. The basis
// derivation reads same-instant rows in the caller's order, so handing it the
// newest-first list would amortize a same-day sale before the buy that funded it.
func chronological(trades []domain.Trade) []domain.Trade {
	out := make([]domain.Trade, len(trades))
	for i, trade := range trades {
		out[len(trades)-1-i] = trade
	}
	return out
}
