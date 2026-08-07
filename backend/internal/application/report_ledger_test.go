package application

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/reportgen"
)

type fakeReportTrades struct {
	trades []domain.Trade
	err    error
}

func (f fakeReportTrades) ListByPortfolio(_ context.Context, _, _ string) ([]domain.Trade, error) {
	return f.trades, f.err
}

func renderWithTrades(t *testing.T, trades fakeReportTrades) string {
	t.Helper()
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	dir := t.TempDir()
	svc := NewReportService(ReportServiceArgs{
		Reports:    repo,
		Portfolios: pRepo,
		LatestRun:  fakeLatestRun{ok: false},
		Perf:       fakePerfReader{perf: Performance{CumulativeReturnPct: 8.0}},
		Alerts:     fakeAlertEventReader{},
		Trades:     trades,
		Renderers:  []reportgen.Renderer{reportgen.NewMarkdownRenderer()},
		ReportsDir: dir,
	})
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "005827", Amount: 1000}}})
	tid, err := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "T", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{string(domain.SectionPerformance)}, PortfolioIDs: []string{pid},
	})
	if err != nil {
		t.Fatalf("CreateTemplate: %v", err)
	}
	runID, err := svc.Render(ctx, testUserID, tid, "manual")
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	run, err := svc.GetRun(ctx, testUserID, runID)
	if err != nil {
		t.Fatalf("GetRun: %v", err)
	}
	body, err := os.ReadFile(run.FilePath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	return string(body)
}

// The report is the artefact people read away from the app; without this the
// ledger was visible only inside one tab.
func TestReportServiceFeedsTheLedgerIntoTheReport(t *testing.T) {
	stamp := time.Unix(1700000000, 0).UTC()
	body := renderWithTrades(t, fakeReportTrades{trades: []domain.Trade{
		// Newest first, as the repository answers — the service is responsible for
		// flipping it, and a sale amortized before its buy would be wrong here.
		{Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-07-10", Amount: 600, Shares: shares(500), CreatedAt: stamp.Add(time.Second)},
		{Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, Shares: shares(1000), CreatedAt: stamp},
	}})
	if !strings.Contains(body, "已实现盈亏: 100.00") {
		t.Fatalf("expected the realized figure in the report:\n%s", body)
	}
	if !strings.Contains(body, "净投入: 400.00") {
		t.Fatalf("expected net invested in the report:\n%s", body)
	}
}

func TestReportServiceOmitsTheLedgerWhenTheresNoneAndWhenItFails(t *testing.T) {
	for name, trades := range map[string]fakeReportTrades{
		"no trades":  {},
		"read fails": {err: os.ErrClosed},
	} {
		body := renderWithTrades(t, trades)
		if strings.Contains(body, "已实现盈亏") {
			t.Fatalf("%s: expected no ledger lines:\n%s", name, body)
		}
		if !strings.Contains(body, "累计收益率") {
			t.Fatalf("%s: the rest of the report must still render:\n%s", name, body)
		}
	}
}
