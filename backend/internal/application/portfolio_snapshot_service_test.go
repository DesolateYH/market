package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeOwnedPortfolios struct {
	items []repository.OwnedPortfolio
	err   error
}

func (f *fakeOwnedPortfolios) ListAllOwned(_ context.Context) ([]repository.OwnedPortfolio, error) {
	return f.items, f.err
}

type fakeSnapshotStore struct {
	written []repository.PortfolioSnapshot
	latest  map[string]string
	err     error
}

func (f *fakeSnapshotStore) Upsert(_ context.Context, s repository.PortfolioSnapshot) error {
	if f.err != nil {
		return f.err
	}
	f.written = append(f.written, s)
	return nil
}

func (f *fakeSnapshotStore) LatestTradeDate(_ context.Context, portfolioID string) (string, bool, error) {
	d, ok := f.latest[portfolioID]
	return d, ok, nil
}

type fakeQuoteFetcher struct {
	prices map[string]float64
	fail   map[string]bool
	// calls counts batch requests, and batches records what each asked for, so a
	// test can assert the sweep resolves a portfolio in one round trip.
	calls   int
	batches [][]string
}

func (f *fakeQuoteFetcher) Quotes(_ context.Context, _ string, codes []string) (map[string]domain.AssetQuote, []string) {
	f.calls++
	f.batches = append(f.batches, codes)
	out := map[string]domain.AssetQuote{}
	var failed []string
	for _, code := range codes {
		if f.fail[code] {
			failed = append(failed, code)
			continue
		}
		p, ok := f.prices[code]
		if !ok {
			failed = append(failed, code)
			continue
		}
		out[code] = domain.AssetQuote{Code: code, Name: code, Price: p, Close: p}
	}
	return out, failed
}

func owned(userID, id string, cash float64, holdings ...domain.Holding) repository.OwnedPortfolio {
	return repository.OwnedPortfolio{
		UserID:    userID,
		Portfolio: domain.Portfolio{ID: id, Name: id, CashAmount: cash, Holdings: holdings},
	}
}

func snapshotSvc(t *testing.T, portfolios *fakeOwnedPortfolios, store *fakeSnapshotStore, quotes *fakeQuoteFetcher, at time.Time) *PortfolioSnapshotService {
	t.Helper()
	svc := NewPortfolioSnapshotService(PortfolioSnapshotServiceArgs{
		Portfolios: portfolios,
		Snapshots:  store,
		Quotes:     quotes,
	})
	svc.now = func() time.Time { return at }
	return svc
}

func TestSnapshotService_RecordsTodaysValuePerPortfolio(t *testing.T) {
	portfolios := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 500, domain.Holding{Code: "600519", Amount: 2000}, domain.Holding{Code: "000001", Amount: 1000}),
		owned("u2", "p2", 0, domain.Holding{Code: "600519", Amount: 3000}),
	}}
	store := &fakeSnapshotStore{}
	quotes := &fakeQuoteFetcher{prices: map[string]float64{"600519": 100, "000001": 10}}
	svc := snapshotSvc(t, portfolios, store, quotes, time.Date(2026, 3, 4, 16, 0, 0, 0, time.UTC))

	n, err := svc.RecordAll(context.Background())
	if err != nil {
		t.Fatalf("RecordAll: %v", err)
	}
	if n != 2 {
		t.Fatalf("recorded %d portfolios, want 2", n)
	}
	if len(store.written) != 2 {
		t.Fatalf("wrote %d rows", len(store.written))
	}
	first := store.written[0]
	if first.UserID != "u1" || first.PortfolioID != "p1" {
		t.Fatalf("first row = %+v", first)
	}
	// Amounts are market values already, so the total is holdings + cash.
	if first.TotalValue != 3500 {
		t.Fatalf("total = %v, want 3500 (2000+1000+500 cash)", first.TotalValue)
	}
	if first.CashAmount != 500 {
		t.Fatalf("cash = %v", first.CashAmount)
	}
	if len(first.Holdings) != 2 {
		t.Fatalf("expected the priced holdings stored for the curve, got %+v", first.Holdings)
	}
	if first.Holdings[0].Quote.Price != 100 {
		t.Fatalf("the day's price was not stored: %+v", first.Holdings[0].Quote)
	}
}

func TestSnapshotService_TradeDateIsTheShanghaiDay(t *testing.T) {
	portfolios := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{owned("u1", "p1", 0, domain.Holding{Code: "600519", Amount: 100})}}
	store := &fakeSnapshotStore{}
	quotes := &fakeQuoteFetcher{prices: map[string]float64{"600519": 10}}
	// 2026-03-04 20:00 UTC is already 2026-03-05 in Shanghai.
	svc := snapshotSvc(t, portfolios, store, quotes, time.Date(2026, 3, 4, 20, 0, 0, 0, time.UTC))

	if _, err := svc.RecordAll(context.Background()); err != nil {
		t.Fatalf("RecordAll: %v", err)
	}
	if store.written[0].TradeDate != "2026-03-05" {
		t.Fatalf("trade date = %q, want the Shanghai day 2026-03-05", store.written[0].TradeDate)
	}
}

func TestSnapshotService_SkipsPortfoliosAlreadyRecordedToday(t *testing.T) {
	portfolios := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 0, domain.Holding{Code: "600519", Amount: 100}),
		owned("u1", "p2", 0, domain.Holding{Code: "600519", Amount: 200}),
	}}
	store := &fakeSnapshotStore{latest: map[string]string{"p1": "2026-03-04"}}
	quotes := &fakeQuoteFetcher{prices: map[string]float64{"600519": 10}}
	svc := snapshotSvc(t, portfolios, store, quotes, time.Date(2026, 3, 4, 8, 0, 0, 0, time.UTC))

	n, err := svc.RecordAll(context.Background())
	if err != nil {
		t.Fatalf("RecordAll: %v", err)
	}
	if n != 1 || len(store.written) != 1 || store.written[0].PortfolioID != "p2" {
		t.Fatalf("expected only p2 recorded, got n=%d rows=%+v", n, store.written)
	}
	if quotes.calls != 1 {
		t.Fatalf("a portfolio already recorded today should not cost an upstream fetch (calls=%d)", quotes.calls)
	}
}

func TestSnapshotService_ReRecordsTodayWhenForced(t *testing.T) {
	portfolios := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{owned("u1", "p1", 0, domain.Holding{Code: "600519", Amount: 100})}}
	store := &fakeSnapshotStore{latest: map[string]string{"p1": "2026-03-04"}}
	quotes := &fakeQuoteFetcher{prices: map[string]float64{"600519": 10}}
	svc := snapshotSvc(t, portfolios, store, quotes, time.Date(2026, 3, 4, 8, 0, 0, 0, time.UTC))

	n, err := svc.RecordPortfolio(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("RecordPortfolio: %v", err)
	}
	if n.TotalValue != 100 {
		t.Fatalf("value = %v, want 100", n.TotalValue)
	}
	if len(store.written) != 1 {
		t.Fatalf("an explicit record must overwrite today, got %d rows", len(store.written))
	}
}

func TestSnapshotService_UnpricedHoldingKeepsItsEnteredAmount(t *testing.T) {
	portfolios := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 0, domain.Holding{Code: "600519", Amount: 1000}, domain.Holding{Code: "BADCODE", Amount: 400}),
	}}
	store := &fakeSnapshotStore{}
	quotes := &fakeQuoteFetcher{prices: map[string]float64{"600519": 100}, fail: map[string]bool{"BADCODE": true}}
	svc := snapshotSvc(t, portfolios, store, quotes, time.Date(2026, 3, 4, 8, 0, 0, 0, time.UTC))

	if _, err := svc.RecordAll(context.Background()); err != nil {
		t.Fatalf("RecordAll: %v", err)
	}
	row := store.written[0]
	// Dropping the unpriced position would look like the user sold it — a fake
	// loss on the curve. Its entered amount stands in instead.
	if row.TotalValue != 1400 {
		t.Fatalf("total = %v, want 1400", row.TotalValue)
	}
	if len(row.Holdings) != 2 {
		t.Fatalf("expected both holdings kept, got %+v", row.Holdings)
	}
}

func TestSnapshotService_SkipsEmptyPortfolios(t *testing.T) {
	portfolios := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{owned("u1", "p1", 0)}}
	store := &fakeSnapshotStore{}
	svc := snapshotSvc(t, portfolios, store, &fakeQuoteFetcher{}, time.Date(2026, 3, 4, 8, 0, 0, 0, time.UTC))

	n, err := svc.RecordAll(context.Background())
	if err != nil {
		t.Fatalf("RecordAll: %v", err)
	}
	if n != 0 || len(store.written) != 0 {
		t.Fatalf("a portfolio with neither holdings nor cash has no value to record: n=%d rows=%d", n, len(store.written))
	}
}

func TestSnapshotService_RecordsACashOnlyPortfolio(t *testing.T) {
	// 总资产 counts this book's cash, so leaving it out of the sweep made the asset
	// trend on the same screen short by exactly that amount.
	portfolios := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{owned("u1", "p1", 5000)}}
	store := &fakeSnapshotStore{}
	svc := snapshotSvc(t, portfolios, store, &fakeQuoteFetcher{}, time.Date(2026, 3, 4, 8, 0, 0, 0, time.UTC))

	n, err := svc.RecordAll(context.Background())
	if err != nil {
		t.Fatalf("RecordAll: %v", err)
	}
	if n != 1 || len(store.written) != 1 {
		t.Fatalf("a book holding only cash still has a value to record: n=%d rows=%d", n, len(store.written))
	}
	row := store.written[0]
	if row.TotalValue != 5000 || row.CashAmount != 5000 {
		t.Fatalf("row = %+v, want total and cash of 5000", row)
	}
}

func TestSnapshotService_OnePortfolioFailingDoesNotStopTheRest(t *testing.T) {
	portfolios := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 0, domain.Holding{Code: "BADCODE", Amount: 100}),
		owned("u1", "p2", 0, domain.Holding{Code: "600519", Amount: 200}),
	}}
	store := &fakeSnapshotStore{}
	quotes := &fakeQuoteFetcher{prices: map[string]float64{"600519": 10}, fail: map[string]bool{"BADCODE": true}}
	svc := snapshotSvc(t, portfolios, store, quotes, time.Date(2026, 3, 4, 8, 0, 0, 0, time.UTC))

	n, err := svc.RecordAll(context.Background())
	if err != nil {
		t.Fatalf("RecordAll: %v", err)
	}
	if n != 2 {
		t.Fatalf("recorded %d, want both", n)
	}
}

func TestSnapshotService_SurfacesAListingFailure(t *testing.T) {
	svc := snapshotSvc(t, &fakeOwnedPortfolios{err: errors.New("db gone")}, &fakeSnapshotStore{}, &fakeQuoteFetcher{}, time.Now())
	if _, err := svc.RecordAll(context.Background()); err == nil {
		t.Fatal("expected the listing error to surface")
	}
}

func TestSnapshotService_RespectsCancellation(t *testing.T) {
	portfolios := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 0, domain.Holding{Code: "600519", Amount: 100}),
		owned("u1", "p2", 0, domain.Holding{Code: "600519", Amount: 200}),
	}}
	store := &fakeSnapshotStore{}
	quotes := &fakeQuoteFetcher{prices: map[string]float64{"600519": 10}}
	svc := snapshotSvc(t, portfolios, store, quotes, time.Now())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.RecordAll(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if len(store.written) != 0 {
		t.Fatal("a cancelled sweep should not keep writing")
	}
}

func TestSnapshotService_ResolvesAPortfolioInOneBatch(t *testing.T) {
	// Fetching code by code meant N sequential upstream calls per portfolio, each
	// with its own timeout, and none of them shared the market cache the rest of
	// the app reads. One batch per portfolio bounds the sweep and reuses the cache.
	portfolios := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 0,
			domain.Holding{Code: "600519", Amount: 100},
			domain.Holding{Code: "000001", Amount: 200},
			domain.Holding{Code: "AAPL", Amount: 300},
		),
	}}
	store := &fakeSnapshotStore{}
	quotes := &fakeQuoteFetcher{prices: map[string]float64{"600519": 10, "000001": 20, "AAPL": 30}}
	svc := snapshotSvc(t, portfolios, store, quotes, time.Date(2026, 3, 4, 8, 0, 0, 0, time.UTC))

	if _, err := svc.RecordAll(context.Background()); err != nil {
		t.Fatalf("RecordAll: %v", err)
	}
	if quotes.calls != 1 {
		t.Fatalf("expected one batch for the portfolio, got %d", quotes.calls)
	}
	if len(quotes.batches[0]) != 3 {
		t.Fatalf("the batch should carry every code at once: %v", quotes.batches[0])
	}
	for _, h := range store.written[0].Holdings {
		if h.Quote.Code == "" {
			t.Fatalf("holding %s came back without its quote", h.Code)
		}
	}
}
