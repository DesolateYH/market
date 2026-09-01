package application

import (
	"context"
	"fmt"
	"log"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// OwnedPortfolioLister enumerates every account's portfolios in one pass, so the
// daily sweep does not need to walk the account list first
// (repository.PortfolioRepository).
type OwnedPortfolioLister interface {
	ListAllOwned(ctx context.Context) ([]repository.OwnedPortfolio, error)
}

// PortfolioSnapshotStore persists one value point per portfolio per trading day
// (repository.PortfolioSnapshotRepository).
type PortfolioSnapshotStore interface {
	Upsert(ctx context.Context, s repository.PortfolioSnapshot) error
	LatestTradeDate(ctx context.Context, portfolioID string) (string, bool, error)
}

// BatchQuoteResolver resolves many codes in one call, sharing the market cache
// (application.QuoteBatchService). Fetching code by code meant one sequential
// upstream request per holding — each with its own 10s timeout — and none of them
// benefited from the cache the rest of the app reads.
type BatchQuoteResolver interface {
	Quotes(ctx context.Context, userID string, codes []string) (map[string]domain.AssetQuote, []string)
}

type PortfolioSnapshotServiceArgs struct {
	Portfolios OwnedPortfolioLister
	Snapshots  PortfolioSnapshotStore
	Quotes     BatchQuoteResolver
}

// PortfolioSnapshotService records each portfolio's market value once a trading
// day. Before this, the performance curve was built from completed analysis
// runs, so it only moved when the user asked an AI to look at the portfolio.
type PortfolioSnapshotService struct {
	portfolios OwnedPortfolioLister
	snapshots  PortfolioSnapshotStore
	quotes     BatchQuoteResolver
	now        func() time.Time
}

func NewPortfolioSnapshotService(args PortfolioSnapshotServiceArgs) *PortfolioSnapshotService {
	return &PortfolioSnapshotService{
		portfolios: args.Portfolios,
		snapshots:  args.Snapshots,
		quotes:     args.Quotes,
		now:        time.Now,
	}
}

// tradeDate is the Shanghai calendar day, which is what "today's close" means
// for the markets this app tracks — a UTC day would split an A-share session.
func (s *PortfolioSnapshotService) tradeDate() string {
	return s.now().In(marketLocation()).Format("2006-01-02")
}

func marketLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*60*60)
}

// RecordAll writes today's value for every portfolio that does not have one yet,
// and returns how many it recorded. A portfolio whose quotes fail is still
// recorded with what could be priced: a gap in the curve is worse than a
// slightly stale point.
func (s *PortfolioSnapshotService) RecordAll(ctx context.Context) (int, error) {
	owned, err := s.portfolios.ListAllOwned(ctx)
	if err != nil {
		return 0, fmt.Errorf("snapshot sweep: list portfolios: %w", err)
	}
	today := s.tradeDate()
	recorded := 0
	for _, item := range owned {
		if err := ctx.Err(); err != nil {
			return recorded, err
		}
		// Cash counts toward the recorded value, so a book parked entirely in cash
		// still moves the curve — skipping it left the asset trend short of the
		// 总资产 shown beside it. A book with neither is the only one worth skipping:
		// it would pin a run of zeros onto the trend.
		if len(item.Portfolio.Holdings) == 0 && item.Portfolio.CashAmount <= 0 {
			continue
		}
		latest, ok, err := s.snapshots.LatestTradeDate(ctx, item.Portfolio.ID)
		if err != nil {
			log.Printf("snapshot sweep: latest date for %s: %v", item.Portfolio.ID, err)
			continue
		}
		if ok && latest >= today {
			continue
		}
		if _, err := s.record(ctx, item.UserID, item.Portfolio, today); err != nil {
			log.Printf("snapshot sweep: portfolio %s: %v", item.Portfolio.ID, err)
			continue
		}
		recorded++
	}
	return recorded, nil
}

// RecordPortfolio writes (or overwrites) today's value for one portfolio.
func (s *PortfolioSnapshotService) RecordPortfolio(ctx context.Context, userID, portfolioID string) (repository.PortfolioSnapshot, error) {
	owned, err := s.portfolios.ListAllOwned(ctx)
	if err != nil {
		return repository.PortfolioSnapshot{}, fmt.Errorf("snapshot: list portfolios: %w", err)
	}
	for _, item := range owned {
		if item.UserID == userID && item.Portfolio.ID == portfolioID {
			return s.record(ctx, userID, item.Portfolio, s.tradeDate())
		}
	}
	return repository.PortfolioSnapshot{}, repository.ErrNotFound
}

func (s *PortfolioSnapshotService) record(ctx context.Context, userID string, p domain.Portfolio, tradeDate string) (repository.PortfolioSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return repository.PortfolioSnapshot{}, err
	}

	// One batch for the whole portfolio: the resolver dedupes, caps its own
	// concurrency, bounds itself with a budget, and shares the market cache.
	quoteByCode := map[string]domain.AssetQuote{}
	if s.quotes != nil {
		codes := make([]string, 0, len(p.Holdings))
		for _, h := range p.Holdings {
			codes = append(codes, h.Code)
		}
		quoteByCode, _ = s.quotes.Quotes(ctx, userID, codes)
	}

	holdingsValue := 0.0
	holdings := make([]domain.AnalyzedHolding, 0, len(p.Holdings))
	for _, h := range p.Holdings {
		// Amount is the position's market value as the user entered it. A quote
		// that resolves attaches the day's price so the curve can tell a price
		// move from a top-up; one that fails leaves the entered amount, because
		// dropping the position would read as a sale and show a fake loss.
		analyzed := domain.AnalyzedHolding{Code: h.Code, Amount: h.Amount}
		if quote, ok := quoteByCode[domain.NormalizeCode(h.Code)]; ok {
			analyzed.Quote = quote
		}
		holdingsValue += h.Amount
		holdings = append(holdings, analyzed)
	}
	if holdingsValue > 0 {
		for i := range holdings {
			holdings[i].Allocation = holdings[i].Amount / holdingsValue
		}
	}
	total := holdingsValue + p.CashAmount

	snapshot := repository.PortfolioSnapshot{
		UserID:      userID,
		PortfolioID: p.ID,
		TradeDate:   tradeDate,
		ObservedAt:  s.now().UTC(),
		TotalValue:  total,
		CashAmount:  p.CashAmount,
		Holdings:    holdings,
	}
	if err := s.snapshots.Upsert(ctx, snapshot); err != nil {
		return repository.PortfolioSnapshot{}, err
	}
	return snapshot, nil
}
