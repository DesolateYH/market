package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"
)

// TradeStore is the ledger's persistence (repository.TradeRepository).
type TradeStore interface {
	Create(ctx context.Context, userID string, trade domain.Trade) (string, error)
	Get(ctx context.Context, userID, id string) (domain.Trade, error)
	ListByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.Trade, error)
	// ListByUser answers oldest first, across every portfolio the account owns.
	ListByUser(ctx context.Context, userID string) ([]domain.Trade, error)
	CountByPortfolio(ctx context.Context, userID, portfolioID string) (int, error)
	Update(ctx context.Context, userID string, trade domain.Trade) error
	Delete(ctx context.Context, userID, id string) error
}

// TradePortfolios resolves and rewrites the owning portfolio
// (repository.PortfolioRepository). List is what lets a book's paper gain be
// answered alongside its banked one, from the holdings of that book only.
type TradePortfolios interface {
	Get(ctx context.Context, userID, id string) (domain.Portfolio, error)
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
	Update(ctx context.Context, userID string, p domain.Portfolio) error
}

type TradeService struct {
	trades     TradeStore
	portfolios TradePortfolios
	now        func() time.Time
	// markQuotes prices the holdings for the mark-to-market preview. Optional; see
	// WithQuotes.
	markQuotes MarkQuoteBatch
	// markSnapshots re-records today's value after a mark-to-market write.
	markSnapshots TodaySnapshotRecorder
}

func NewTradeService(trades TradeStore, portfolios TradePortfolios) *TradeService {
	return &TradeService{trades: trades, portfolios: portfolios, now: time.Now}
}

// ErrDuplicateTrade means the ledger already holds a row identical to this one.
//
// A refusal the caller can override rather than a validation failure: two buys of
// the same amount on the same day are legitimate, so the answer is a question, not
// a rule. It is a refusal at all because the CSV importer's reasoning applies here
// too — submitting the same row twice is the easiest mistake to make, and a doubled
// ledger stays internally consistent afterwards, so nothing on screen will ever
// look wrong again.
var ErrDuplicateTrade = errors.New("这本账里已经有一笔一模一样的流水（同一天、同一只、同类型、同金额同份额同费用）")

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
	// AllowDuplicate is the caller answering 「yes, I meant to record it twice」.
	// Never defaulted on: the whole point is that the second identical row is a
	// decision somebody made rather than one that happened.
	AllowDuplicate bool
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
	if err := s.refuseDuplicate(ctx, userID, portfolioID, trade, cmd.AllowDuplicate); err != nil {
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

// refuseDuplicate stops a row the ledger already holds, unless the caller said to
// go ahead. The row being edited never counts as its own duplicate, so saving an
// unchanged form works.
//
// A read failure lets the write through: the guard is worth a question, not worth
// blocking someone from recording a trade because a list query failed.
func (s *TradeService) refuseDuplicate(
	ctx context.Context, userID, portfolioID string, trade domain.Trade, allow bool,
) error {
	if allow {
		return nil
	}
	existing, err := s.trades.ListByPortfolio(ctx, userID, portfolioID)
	if err != nil {
		return nil
	}
	identity := domain.TradeIdentity(trade)
	for _, other := range existing {
		if other.ID != trade.ID && domain.TradeIdentity(other) == identity {
			return ErrDuplicateTrade
		}
	}
	return nil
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
	// Editing a row into an exact copy of another doubles the banked figure just as
	// surely as filing it twice would.
	if err := s.refuseDuplicate(ctx, userID, existing.PortfolioID, trade, cmd.AllowDuplicate); err != nil {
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

// SkippedCode is one code the cost basis could not be written back for, with the
// reason. A silent skip would leave the user comparing a stale 成本 against a fresh
// ledger and finding no explanation.
type SkippedCode struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

// CostBasisApplyResult reports exactly what the write-back did and did not touch.
type CostBasisApplyResult struct {
	Applied int           `json:"applied"`
	Skipped []SkippedCode `json:"skipped,omitempty"`
	// NoLedger are holdings with no trades recorded. Their hand-entered cost is
	// left as it is — the point of the feature is to stop needing that number, not
	// to destroy it on the way.
	NoLedger []string `json:"no_ledger,omitempty"`
	// NotHeld are codes the ledger knows about that the portfolio does not list:
	// either a holding was never added, or the position is closed.
	NotHeld []string `json:"not_held,omitempty"`
}

// ApplyCostBasis writes the ledger-derived cost onto the portfolio's holdings.
//
// This overwrites a hand-entered 成本, which is the whole point, so it only ever
// touches a holding the ledger can actually answer for: a code with no trades, an
// unamortizable code, and a closed position are all left alone and named in the
// result. Zeroing a live holding's cost because the ledger says the position is
// closed would report an infinite gain on it.
func (s *TradeService) ApplyCostBasis(ctx context.Context, userID, portfolioID string) (CostBasisApplyResult, error) {
	portfolio, err := s.portfolios.Get(ctx, userID, portfolioID)
	if err != nil {
		return CostBasisApplyResult{}, ErrPortfolioNotFound
	}
	trades, err := s.trades.ListByPortfolio(ctx, userID, portfolioID)
	if err != nil {
		return CostBasisApplyResult{}, err
	}
	basis := domain.BuildLedgerBasis(chronological(trades))

	byCode := make(map[string]domain.CodeBasis, len(basis.ByCode))
	for _, code := range basis.ByCode {
		byCode[code.Code] = code
	}

	result := CostBasisApplyResult{}
	held := make(map[string]bool, len(portfolio.Holdings))
	holdings := make([]domain.Holding, len(portfolio.Holdings))
	copy(holdings, portfolio.Holdings)
	rowsPerCode := rowsPerHoldingCode(holdings)
	for i := range holdings {
		held[holdings[i].Code] = true
		// RemainingCost is the position's cost, so writing it to every row carrying
		// that code would double the book's cost basis and 持有收益 with it. Splitting
		// it between the rows would invent an allocation the ledger does not have.
		if rowsPerCode[domain.NormalizeCode(holdings[i].Code)] > 1 {
			result.Skipped = append(result.Skipped, SkippedCode{
				Code:   holdings[i].Code,
				Reason: "持仓里这个代码有多行，成本没法对应到某一行——请先把它们合并成一行",
			})
			continue
		}
		code, ok := byCode[holdings[i].Code]
		if !ok {
			result.NoLedger = append(result.NoLedger, holdings[i].Code)
			continue
		}
		switch {
		case code.Unknown != "":
			result.Skipped = append(result.Skipped, SkippedCode{Code: code.Code, Reason: code.Unknown})
		case code.Closed || code.RemainingCost == nil || *code.RemainingCost <= 0:
			result.Skipped = append(result.Skipped, SkippedCode{
				Code:   code.Code,
				Reason: "流水显示该标的已清仓，成本为 0，没有回填（持仓里还有金额，请核对）",
			})
		default:
			holdings[i].CostAmount = *code.RemainingCost
			// 持有收益 is 金额 − 成本 everywhere else in the app. Leaving the old value
			// would put two disagreeing numbers on the same row.
			holdings[i].HoldingGain = domainAmountRound(holdings[i].Amount - *code.RemainingCost)
			result.Applied++
		}
	}
	for _, code := range basis.ByCode {
		if !held[code.Code] {
			result.NotHeld = append(result.NotHeld, code.Code)
		}
	}

	// Nothing to write means no write: an operation that changed nothing should not
	// move the portfolio's updated_at.
	if result.Applied == 0 {
		return result, nil
	}
	portfolio.Holdings = holdings
	if err := s.portfolios.Update(ctx, userID, portfolio); err != nil {
		return CostBasisApplyResult{}, err
	}
	return result, nil
}

// rowsPerHoldingCode counts how many rows each normalized code occupies.
//
// The holdings table permits the same code on more than one row (domain.DiffPositions
// sums repeated codes for exactly that reason), while every ledger-derived figure —
// remaining cost, remaining shares — belongs to the position rather than to a row.
// Writing one to each row multiplies it.
func rowsPerHoldingCode(holdings []domain.Holding) map[string]int {
	out := make(map[string]int, len(holdings))
	for _, h := range holdings {
		out[domain.NormalizeCode(h.Code)]++
	}
	return out
}
