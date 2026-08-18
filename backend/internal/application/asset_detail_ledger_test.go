package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type stubAssetTrades struct {
	trades []domain.Trade
	err    error
}

func (s stubAssetTrades) ListByUser(context.Context, string) ([]domain.Trade, error) {
	return s.trades, s.err
}

func assetTrade(portfolioID, code, side, date string, amount float64, sh *float64) domain.Trade {
	return domain.Trade{
		PortfolioID: portfolioID, Code: code, Side: domain.TradeSide(side),
		TradeDate: date, Amount: amount, Shares: sh,
		CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

// The page gathers everything known about a code except the one thing the user
// did themselves. "已实现盈亏" was reachable only per-portfolio, in a tab, so
// "did I make money on this fund" needed a book-by-book tour.
func TestAssetDetailCarriesTheCodesLedger(t *testing.T) {
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		Trades: stubAssetTrades{trades: []domain.Trade{
			assetTrade("p1", "110022", "buy", "2025-03-01", 10000, shares(5000)),
			assetTrade("p1", "110022", "sell", "2026-02-01", 6000, shares(2500)),
			assetTrade("p1", "005827", "buy", "2025-04-01", 4000, shares(2000)),
			assetTrade("p2", "110022", "buy", "2026-01-05", 1000, shares(400)),
		}},
	})

	detail, err := svc.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Ledger == nil {
		t.Fatal("ledger 缺失")
	}
	// Three rows for this code; the other code's buy must not be counted.
	if detail.Ledger.TradeCount != 3 {
		t.Fatalf("trade_count = %d, want 3", detail.Ledger.TradeCount)
	}
	if detail.Ledger.BuyAmount != 11000 || detail.Ledger.SellAmount != 6000 {
		t.Fatalf("买卖合计不对: %+v", detail.Ledger)
	}
	// Sold half of a ¥10,000 position for ¥6,000: banked 1000.
	if detail.Ledger.RealizedPnL != 1000 {
		t.Fatalf("realized = %.2f, want 1000", detail.Ledger.RealizedPnL)
	}
	if len(detail.Ledger.Books) != 2 {
		t.Fatalf("期望两本账各一行，得到 %+v", detail.Ledger.Books)
	}
	if detail.Ledger.Books[0].PortfolioName != "核心组合" {
		t.Fatalf("组合名未带上: %+v", detail.Ledger.Books[0])
	}
	if detail.Ledger.FirstDate != "2025-03-01" || detail.Ledger.LastDate != "2026-02-01" {
		t.Fatalf("首末交易日不对: %+v", detail.Ledger)
	}
}

// Each book amortizes against its own trades only. Pooling by code across books
// would net a buy in one against a sale in another, and the figure on this page
// would then contradict the ledger tab that is supposed to explain it — the same
// invariant the portfolio cards and the dashboard total are built on.
func TestAssetDetailAmortizesEachBookOnItsOwn(t *testing.T) {
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		Trades: stubAssetTrades{trades: []domain.Trade{
			// Book 1 bought cheap and sold; book 2 only ever bought, expensively.
			assetTrade("p1", "110022", "buy", "2025-01-01", 1000, shares(1000)),
			assetTrade("p1", "110022", "sell", "2025-06-01", 1500, shares(1000)),
			assetTrade("p2", "110022", "buy", "2025-02-01", 9000, shares(3000)),
		}},
	})

	detail, err := svc.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	// Pooled, the sale would amortize against the ¥10,000 average and bank a
	// loss. Per book it is the ¥500 gain the ledger tab shows.
	if detail.Ledger.RealizedPnL != 500 {
		t.Fatalf("realized = %.2f, want 500 (per-book amortization)", detail.Ledger.RealizedPnL)
	}
	for _, book := range detail.Ledger.Books {
		if book.PortfolioID == "p2" && book.RealizedPnL == nil {
			t.Fatalf("只买入的账也应给出 0 而不是未知: %+v", book)
		}
	}
}

// A sale without a share count cannot be amortized. The total has to name the
// book it left out, exactly as every other realized figure in this app does.
func TestAssetDetailNamesTheBookItCouldNotAmortize(t *testing.T) {
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		Trades: stubAssetTrades{trades: []domain.Trade{
			assetTrade("p1", "110022", "buy", "2025-01-01", 1000, shares(1000)),
			assetTrade("p1", "110022", "sell", "2025-06-01", 1500, nil),
			assetTrade("p2", "110022", "buy", "2025-02-01", 9000, shares(3000)),
			assetTrade("p2", "110022", "sell", "2025-07-01", 3000, shares(1000)),
		}},
	})

	detail, err := svc.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.Ledger.UnamortizedBooks) != 1 || detail.Ledger.UnamortizedBooks[0] != "核心组合" {
		t.Fatalf("未摊销的账未列出: %+v", detail.Ledger.UnamortizedBooks)
	}
	// The book that could be amortized still contributes: 3000 sold out of a
	// 9000/3000-share position banks 0.
	if detail.Ledger.RealizedPnL != 0 {
		t.Fatalf("realized = %.2f, want 0", detail.Ledger.RealizedPnL)
	}
	for _, book := range detail.Ledger.Books {
		if book.PortfolioID == "p1" && (book.RealizedPnL != nil || book.Unknown == "") {
			t.Fatalf("该账应说明为什么算不出来: %+v", book)
		}
	}
}

// No trades is not a realized P&L of 0 — the same rule the report renderers
// follow. A zeroed block tells the reader their selling made them nothing.
func TestAssetDetailOmitsTheLedgerForACodeNeverTraded(t *testing.T) {
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		Trades: stubAssetTrades{trades: []domain.Trade{
			assetTrade("p1", "005827", "buy", "2025-04-01", 4000, shares(2000)),
		}},
	})

	detail, err := svc.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Ledger != nil {
		t.Fatalf("从未交易过的代码不应有流水块: %+v", detail.Ledger)
	}
}

// Every source on this page is best-effort: a ledger read that fails must not
// blank the quote, the positions or the news.
func TestAssetDetailSurvivesAFailedLedgerRead(t *testing.T) {
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		Trades:     stubAssetTrades{err: errors.New("db down")},
	})

	detail, err := svc.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("流水读取失败不应让整页失败: %v", err)
	}
	if detail.Ledger != nil {
		t.Fatalf("读取失败时不应编造流水: %+v", detail.Ledger)
	}
	if len(detail.HeldIn) != 2 {
		t.Fatalf("持仓区块应照常返回: %+v", detail.HeldIn)
	}
}

// A book deleted after its trades were recorded still has rows in the ledger.
// Falling back to the id keeps the money visible instead of filing it under "".
func TestAssetDetailFallsBackToThePortfolioIDWhenTheBookIsGone(t *testing.T) {
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		Trades: stubAssetTrades{trades: []domain.Trade{
			assetTrade("gone", "110022", "buy", "2025-01-01", 1000, shares(1000)),
		}},
	})

	detail, err := svc.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.Ledger.Books) != 1 || detail.Ledger.Books[0].PortfolioName != "gone" {
		t.Fatalf("已删除组合的流水应仍可见: %+v", detail.Ledger.Books)
	}
}

// The roll-up says how much was banked and says nothing about when anything
// happened. "When did I buy this" needs the rows, and they were one filter away.
func TestAssetDetailCarriesTheRecentTradeRows(t *testing.T) {
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		Trades: stubAssetTrades{trades: []domain.Trade{
			assetTrade("p1", "110022", "buy", "2025-03-01", 10000, shares(5000)),
			assetTrade("p1", "005827", "buy", "2025-04-01", 4000, shares(2000)),
			assetTrade("p2", "110022", "buy", "2026-01-05", 1000, shares(400)),
			assetTrade("p1", "110022", "sell", "2026-02-01", 6000, shares(2500)),
		}},
	})

	detail, err := svc.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	rows := detail.Ledger.Trades
	if len(rows) != 3 {
		t.Fatalf("期望 3 行（另一个代码的不算），得到 %+v", rows)
	}
	// Newest first: the question is what happened recently.
	if rows[0].TradeDate != "2026-02-01" || rows[2].TradeDate != "2025-03-01" {
		t.Fatalf("应按日期从新到旧: %+v", rows)
	}
	// Each row says which book it was in, or the roll-up above is unreadable.
	if rows[0].PortfolioName != "核心组合" || rows[1].PortfolioName != "卫星组合" {
		t.Fatalf("组合名未带上: %+v", rows)
	}
}

// A ten-year ledger would push everything below it off the page. The cap is
// stated in the payload so the card can say the list is not the whole story.
func TestAssetDetailBoundsTheTradeRows(t *testing.T) {
	var trades []domain.Trade
	for i := 0; i < maxAssetTradeRows+5; i++ {
		trades = append(trades, assetTrade("p1", "110022", "buy", "2025-01-01", 100, shares(10)))
	}
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		Trades:     stubAssetTrades{trades: trades},
	})

	detail, err := svc.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.Ledger.Trades) != maxAssetTradeRows {
		t.Fatalf("rows = %d, want %d", len(detail.Ledger.Trades), maxAssetTradeRows)
	}
	// The counts above are over everything, not over the rows shown.
	if detail.Ledger.TradeCount != maxAssetTradeRows+5 {
		t.Fatalf("trade_count = %d; the cap must not change the total", detail.Ledger.TradeCount)
	}
}
