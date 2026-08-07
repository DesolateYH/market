package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type fakeDashTrades struct {
	trades []domain.Trade
	err    error
}

func (f *fakeDashTrades) ListByUser(_ context.Context, _ string) ([]domain.Trade, error) {
	return f.trades, f.err
}

func shares(v float64) *float64 { return &v }

func dashboardWithTrades(trades *fakeDashTrades) *DashboardService {
	return NewDashboardService(DashboardServiceArgs{
		Portfolios:    &fakeDashPortfolios{},
		Runs:          &fakeDashRuns{},
		Notifications: &fakeDashNotifications{},
		Alerts:        &fakeDashAlerts{},
		Schedules:     &fakeDashSchedules{},
		Trades:        trades,
	})
}

// The account total has to equal the sum of what each ledger tab shows. Pooling
// every portfolio's trades by code instead would net a buy in one portfolio
// against a sale in another, and the dashboard would disagree with every tab
// that feeds it.
func TestDashboardRealizedPnLSumsEachPortfolioSeparately(t *testing.T) {
	stamp := time.Unix(1700000000, 0).UTC()
	svc := dashboardWithTrades(&fakeDashTrades{trades: []domain.Trade{
		{PortfolioID: "p1", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, Shares: shares(1000), CreatedAt: stamp},
		{PortfolioID: "p1", Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-07-10", Amount: 600, Shares: shares(500), CreatedAt: stamp.Add(time.Second)},
		{PortfolioID: "p2", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-02", Amount: 2000, Shares: shares(2000), CreatedAt: stamp.Add(2 * time.Second)},
		{PortfolioID: "p2", Code: "005827", Side: domain.TradeSideDividend, TradeDate: "2026-07-11", Amount: 30, CreatedAt: stamp.Add(3 * time.Second)},
	}})

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	// p1: sold 500 of 1000 shares costing 1000 → cost out 500, proceeds 600 → +100.
	// p2: a dividend of 30, nothing sold → +30.
	if ov.RealizedPnL != 130 {
		t.Fatalf("expected 130, got %v", ov.RealizedPnL)
	}
	if ov.LedgerPortfolios != 2 {
		t.Fatalf("expected 2 portfolios with a ledger, got %d", ov.LedgerPortfolios)
	}
}

// A total that quietly drops the codes it could not amortize reads as complete.
// Every other place in this app names its denominator; the dashboard card has to
// as well, or it is the one number a user cannot check.
func TestDashboardRealizedPnLNamesTheCodesItCouldNotCompute(t *testing.T) {
	stamp := time.Unix(1700000000, 0).UTC()
	svc := dashboardWithTrades(&fakeDashTrades{trades: []domain.Trade{
		{PortfolioID: "p1", Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, CreatedAt: stamp},
		{PortfolioID: "p1", Code: "110022", Side: domain.TradeSideSell, TradeDate: "2026-07-10", Amount: 600, CreatedAt: stamp.Add(time.Second)},
	}})

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.RealizedPnL != 0 {
		t.Fatalf("expected the unamortizable code left out of the total, got %v", ov.RealizedPnL)
	}
	if len(ov.RealizedSkippedCodes) != 1 || ov.RealizedSkippedCodes[0] != "110022" {
		t.Fatalf("expected 110022 named, got %v", ov.RealizedSkippedCodes)
	}
}

// The same code skipped in two portfolios is one thing to tell the user about.
func TestDashboardRealizedPnLDeduplicatesSkippedCodes(t *testing.T) {
	stamp := time.Unix(1700000000, 0).UTC()
	trades := []domain.Trade{}
	for _, portfolio := range []string{"p1", "p2"} {
		trades = append(trades,
			domain.Trade{PortfolioID: portfolio, Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, CreatedAt: stamp},
			domain.Trade{PortfolioID: portfolio, Code: "110022", Side: domain.TradeSideSell, TradeDate: "2026-07-10", Amount: 600, CreatedAt: stamp.Add(time.Second)},
		)
	}
	ov, err := dashboardWithTrades(&fakeDashTrades{trades: trades}).GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if len(ov.RealizedSkippedCodes) != 1 {
		t.Fatalf("expected one entry, got %v", ov.RealizedSkippedCodes)
	}
}

// The ledger is one card. A repository failure must not take the whole dashboard
// down with it — every other optional reader here behaves the same way.
func TestDashboardSurvivesATradeReadFailure(t *testing.T) {
	ov, err := dashboardWithTrades(&fakeDashTrades{err: errors.New("db is gone")}).GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("expected the dashboard to survive, got %v", err)
	}
	if ov.LedgerPortfolios != 0 || ov.RealizedPnL != 0 {
		t.Fatalf("expected an empty ledger card, got %+v", ov)
	}
}

// No trades at all is not "0 已实现盈亏" — it is "no ledger yet", and the two have
// to stay distinguishable so the card can hide instead of asserting a number.
func TestDashboardReportsNoLedgerRatherThanZero(t *testing.T) {
	ov, err := dashboardWithTrades(&fakeDashTrades{}).GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.LedgerPortfolios != 0 {
		t.Fatalf("expected 0 portfolios with a ledger, got %d", ov.LedgerPortfolios)
	}
}
