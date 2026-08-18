package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func dashboardWith(portfolios []domain.Portfolio, trades *fakeDashTrades) *DashboardService {
	return NewDashboardService(DashboardServiceArgs{
		Portfolios:    &fakeDashPortfolios{items: portfolios},
		Runs:          &fakeDashRuns{},
		Notifications: &fakeDashNotifications{},
		Alerts:        &fakeDashAlerts{},
		Schedules:     &fakeDashSchedules{},
		Trades:        trades,
	})
}

func costedBook(id string, holdings ...domain.Holding) domain.Portfolio {
	return domain.Portfolio{ID: id, Name: id, Holdings: holdings}
}

func held(code string, amount, cost float64) domain.Holding {
	return domain.Holding{Code: code, Amount: amount, CostAmount: cost, HoldingGain: amount - cost}
}

func dashTrade(portfolioID, code string, side domain.TradeSide, date string, amount float64, sh *float64) domain.Trade {
	return domain.Trade{
		PortfolioID: portfolioID, Code: code, Side: side, TradeDate: date,
		Amount: amount, Shares: sh, CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

// The two halves of the answer were both on this page and never added up:
// 已实现盈亏 from the ledger, 持仓浮盈 from the cost basis. "How much have I made"
// had no number anywhere in the app.
func TestDashboardAddsBankedAndPaperProfitIntoOneTotal(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{costedBook("p1", held("110022", 12000, 10000))},
		&fakeDashTrades{trades: []domain.Trade{
			dashTrade("p1", "005827", domain.TradeSideBuy, "2025-01-01", 1000, shares(1000)),
			dashTrade("p1", "005827", domain.TradeSideSell, "2025-06-01", 1500, shares(1000)),
		}},
	)

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.TotalPnL == nil {
		t.Fatal("total_pnl 缺失")
	}
	// 500 banked on the closed position, 2000 on paper on the open one.
	if *ov.TotalPnL != 2500 {
		t.Fatalf("total = %.2f, want 2500", *ov.TotalPnL)
	}
}

// A ledger read that failed leaves RealizedPnL at 0, which is indistinguishable
// from "banked nothing". Adding that to the paper gain would publish a total
// built on a number nobody produced.
func TestDashboardWithholdsTheTotalWhenTheLedgerCouldNotBeRead(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{costedBook("p1", held("110022", 12000, 10000))},
		&fakeDashTrades{err: errors.New("db down")},
	)

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.TotalPnL != nil {
		t.Fatalf("total = %.2f; the banked half was never read", *ov.TotalPnL)
	}
	// The paper gain is still known and still shown.
	if ov.TotalGain != 2000 {
		t.Fatalf("total_gain = %.2f, want 2000", ov.TotalGain)
	}
}

// Positions with no cost recorded are not break-even positions. Their money has
// to be named next to the total, or the total reads as covering the account.
func TestDashboardWithholdsTheTotalWhenNoPositionHasACost(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{costedBook("p1", domain.Holding{Code: "110022", Amount: 12000})},
		&fakeDashTrades{trades: []domain.Trade{
			dashTrade("p1", "005827", domain.TradeSideBuy, "2025-01-01", 1000, shares(1000)),
		}},
	)

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.TotalPnL != nil {
		t.Fatalf("total = %.2f; nothing held has a cost to compare against", *ov.TotalPnL)
	}
	if ov.UncostedAmount != 12000 {
		t.Fatalf("uncosted amount = %.2f, want 12000", ov.UncostedAmount)
	}
}

// Partial coverage is the normal state — some books came from a ledger, some
// were typed in. The total covers what it can and states the money it does not.
func TestDashboardTotalNamesTheMoneyItDoesNotCover(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{costedBook("p1",
			held("110022", 12000, 10000),
			domain.Holding{Code: "159915", Amount: 30000},
		)},
		&fakeDashTrades{trades: []domain.Trade{
			dashTrade("p1", "110022", domain.TradeSideBuy, "2025-01-01", 10000, shares(5000)),
		}},
	)

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.TotalPnL == nil || *ov.TotalPnL != 2000 {
		t.Fatalf("total = %v, want 2000", ov.TotalPnL)
	}
	if ov.UncostedAmount != 30000 {
		t.Fatalf("uncosted amount = %.2f, want 30000", ov.UncostedAmount)
	}
	if len(ov.UncostedCodes) != 1 || ov.UncostedCodes[0] != "159915" {
		t.Fatalf("uncosted codes = %+v", ov.UncostedCodes)
	}
}

// An account with no portfolios at all has no total to state; a 0 would read as
// "you are exactly break-even".
func TestDashboardHasNoTotalForAnEmptyAccount(t *testing.T) {
	svc := dashboardWith(nil, &fakeDashTrades{})

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.TotalPnL != nil {
		t.Fatalf("total = %.2f for an account with nothing in it", *ov.TotalPnL)
	}
}

// A ledger read that fails leaves LedgerPortfolios at 0, which the card reads as
// "no ledger yet" — so someone whose books are full of trades watches their
// banked P&L, their total, and the per-code ranking all quietly disappear, with
// nothing on the page saying anything went wrong.
func TestDashboardSaysTheLedgerCouldNotBeRead(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{costedBook("p1", held("110022", 12000, 10000))},
		&fakeDashTrades{err: errors.New("db down")},
	)

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.LedgerError == "" {
		t.Fatal("a failed ledger read has to be distinguishable from having no ledger")
	}
	if ov.LedgerPortfolios != 0 {
		t.Fatalf("ledger_portfolios = %d after a failed read", ov.LedgerPortfolios)
	}
}

// An account that genuinely has no trades says nothing: the cards are absent
// because there is nothing to show, which is not an error.
func TestDashboardStaysQuietWhenThereIsSimplyNoLedger(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{costedBook("p1", held("110022", 12000, 10000))},
		&fakeDashTrades{},
	)

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.LedgerError != "" {
		t.Fatalf("ledger_error = %q for an account with no trades", ov.LedgerError)
	}
}
