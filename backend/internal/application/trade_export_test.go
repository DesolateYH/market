package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func exportFixture() *TradeService {
	store := newFakeTradeStore()
	at := time.Unix(1700000000, 0).UTC()
	store.seed([]domain.Trade{
		{ID: "t1", PortfolioID: "p2", Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-05-01", Amount: 500, CreatedAt: at},
		{ID: "t2", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, CreatedAt: at.Add(time.Second)},
		{ID: "t3", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-07-03", Amount: 600, CreatedAt: at.Add(2 * time.Second)},
	})
	return NewTradeService(store, &fakeTradePortfolios{owned: map[string]domain.Portfolio{
		"p1": {ID: "p1", Name: "核心组合"},
		"p2": {ID: "p2", Name: "卫星组合"},
	}})
}

// One file per book meant five downloads to answer "what did I trade last year",
// and nothing to hand an accountant.
func TestExportAllCarriesEveryBook(t *testing.T) {
	rows, err := exportFixture().ExportAll(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("ExportAll: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d: %+v", len(rows), rows)
	}
	// The book has to be on the row: without it the file is five ledgers stacked
	// with no way to tell which is which.
	names := map[string]bool{}
	for _, row := range rows {
		names[row.PortfolioName] = true
	}
	if !names["核心组合"] || !names["卫星组合"] {
		t.Fatalf("组合名未带上: %+v", rows)
	}
}

// Grouped by book, oldest first inside it. Interleaving the books by date would
// put a sale before the buy it amortizes against as soon as one book is read on
// its own — which is exactly what someone does with this file.
func TestExportAllGroupsByBookAndOrdersOldestFirst(t *testing.T) {
	rows, err := exportFixture().ExportAll(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("ExportAll: %v", err)
	}
	if rows[0].PortfolioName != "核心组合" || rows[1].PortfolioName != "核心组合" {
		t.Fatalf("同一本账应连续: %+v", rows)
	}
	if rows[0].Trade.TradeDate != "2026-07-01" || rows[1].Trade.TradeDate != "2026-07-03" {
		t.Fatalf("同一本账内应从旧到新: %+v", rows)
	}
	if rows[2].PortfolioName != "卫星组合" {
		t.Fatalf("第二本账应在后面: %+v", rows)
	}
}

// Trades outlive a deleted book in some databases; the id stands in so the rows
// do not vanish from the only place they could still be read.
func TestExportAllKeepsRowsOfABookThatIsGone(t *testing.T) {
	store := newFakeTradeStore()
	store.seed([]domain.Trade{
		{ID: "t1", PortfolioID: "gone", Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-05-01", Amount: 500, CreatedAt: time.Unix(1700000000, 0).UTC()},
	})
	svc := NewTradeService(store, &fakeTradePortfolios{owned: map[string]domain.Portfolio{}})

	rows, err := svc.ExportAll(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("ExportAll: %v", err)
	}
	if len(rows) != 1 || rows[0].PortfolioName != "gone" {
		t.Fatalf("已删除组合的流水应仍导出: %+v", rows)
	}
}

func TestExportAllAnswersEmptyForAnAccountWithNoLedger(t *testing.T) {
	svc := NewTradeService(newFakeTradeStore(), &fakeTradePortfolios{owned: map[string]domain.Portfolio{
		"p1": {ID: "p1", Name: "核心组合"},
	}})

	rows, err := svc.ExportAll(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("ExportAll: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected no rows, got %+v", rows)
	}
}
