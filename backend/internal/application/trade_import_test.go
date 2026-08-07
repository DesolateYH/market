package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

const importableCSV = `trade_date,side,code,name,amount,shares,fee,note
2026-07-01,buy,005827,易方达蓝筹,1000,812.34,1.5,定投
2026-07-05,sell,005827,易方达蓝筹,900,400,,止盈
`

func TestTradeServiceImportCSVStoresRowsInFileOrder(t *testing.T) {
	svc, store := tradeServiceFixture()
	result, err := svc.ImportCSV(context.Background(), "u1", "p1", importableCSV, false)
	if err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}
	if result.Parsed != 2 || result.Imported != 2 || len(result.Errors) != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(store.created) != 2 {
		t.Fatalf("expected 2 rows stored, got %d", len(store.created))
	}
	// File order is the only evidence of same-day ordering once every row shares a
	// millisecond stamp, and a sale amortizes against the buys before it.
	if store.created[0].TradeDate != "2026-07-01" || store.created[1].TradeDate != "2026-07-05" {
		t.Fatalf("expected file order preserved: %+v", store.created)
	}
	if store.created[0].Shares == nil || *store.created[0].Shares != 812.34 {
		t.Fatalf("expected the share count carried through: %+v", store.created[0])
	}
	if store.created[0].Code != "005827" || store.created[0].Name != "易方达蓝筹" {
		t.Fatalf("unexpected first row: %+v", store.created[0])
	}
}

// A half-written ledger is worse than none: every derived number (cost basis,
// realized P&L, net invested) would be confidently wrong with no sign that rows
// are missing. So one bad row rejects the file and names the line.
func TestTradeServiceImportCSVWritesNothingWhenAnyRowIsBad(t *testing.T) {
	svc, store := tradeServiceFixture()
	raw := importableCSV + "2026-07-06,buy,005827,易方达蓝筹,-5,,,\n"
	result, err := svc.ImportCSV(context.Background(), "u1", "p1", raw, false)
	if err != nil {
		t.Fatalf("expected a result rather than a bare error, got %v", err)
	}
	if result.Imported != 0 || len(store.created) != 0 {
		t.Fatalf("expected nothing written, got %d/%+v", result.Imported, store.created)
	}
	if len(result.Errors) != 1 || result.Errors[0].Line != 4 {
		t.Fatalf("expected line 4 named, got %+v", result.Errors)
	}
	if !strings.Contains(result.Errors[0].Reason, "金额") {
		t.Fatalf("expected the domain's own reason, got %q", result.Errors[0].Reason)
	}
}

// Domain validation runs on import too, not just on the one-row form: a future
// date is the common paste mistake and it silently breaks the day ordering.
func TestTradeServiceImportCSVAppliesDomainValidation(t *testing.T) {
	svc, _ := tradeServiceFixture()
	raw := "trade_date,side,code,amount\n2099-01-01,buy,005827,100\n"
	result, err := svc.ImportCSV(context.Background(), "u1", "p1", raw, false)
	if err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}
	if len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Reason, "晚于今天") {
		t.Fatalf("expected the future date rejected, got %+v", result.Errors)
	}
}

// The dry run is what the UI shows before committing, so it has to answer the
// same questions as the real thing while writing nothing.
func TestTradeServiceImportCSVDryRunWritesNothing(t *testing.T) {
	svc, store := tradeServiceFixture()
	result, err := svc.ImportCSV(context.Background(), "u1", "p1", importableCSV, true)
	if err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}
	if !result.DryRun || result.Parsed != 2 || result.Imported != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(store.created) != 0 {
		t.Fatalf("a dry run must not write, got %+v", store.created)
	}
}

// Re-uploading the same file is the easiest mistake to make and the hardest to
// notice afterwards, because a doubled ledger still looks internally consistent.
// Identical rows are not blocked — two buys of the same amount on the same day
// are legitimate — but they are named so the dry run can warn.
func TestTradeServiceImportCSVFlagsRowsThatAlreadyExist(t *testing.T) {
	svc, store := tradeServiceFixture()
	if _, err := svc.ImportCSV(context.Background(), "u1", "p1", importableCSV, false); err != nil {
		t.Fatalf("first import: %v", err)
	}
	result, err := svc.ImportCSV(context.Background(), "u1", "p1", importableCSV, true)
	if err != nil {
		t.Fatalf("second import: %v", err)
	}
	if len(result.DuplicateLines) != 2 {
		t.Fatalf("expected both rows flagged as already present, got %+v", result.DuplicateLines)
	}
	if len(store.created) != 2 {
		t.Fatalf("the dry run must not have added anything: %d", len(store.created))
	}
}

func TestTradeServiceImportCSVRefusesToExceedTheLedgerCap(t *testing.T) {
	svc, store := tradeServiceFixture()
	store.count = domain.MaxPortfolioTrades - 1
	_, err := svc.ImportCSV(context.Background(), "u1", "p1", importableCSV, false)
	if !errors.Is(err, domain.ErrInvalidTrade) {
		t.Fatalf("expected the cap enforced, got %v", err)
	}
	if len(store.created) != 0 {
		t.Fatalf("expected nothing written, got %d", len(store.created))
	}
}

func TestTradeServiceImportCSVIs404ForAnUnknownPortfolio(t *testing.T) {
	svc, _ := tradeServiceFixture()
	if _, err := svc.ImportCSV(context.Background(), "u1", "missing", importableCSV, false); !errors.Is(err, ErrPortfolioNotFound) {
		t.Fatalf("expected ErrPortfolioNotFound, got %v", err)
	}
}

func TestTradeServiceImportCSVRejectsAnUnreadableFile(t *testing.T) {
	svc, _ := tradeServiceFixture()
	_, err := svc.ImportCSV(context.Background(), "u1", "p1", "这不是一个 CSV", false)
	if !errors.Is(err, domain.ErrInvalidTradeCSV) {
		t.Fatalf("expected ErrInvalidTradeCSV, got %v", err)
	}
}

// Bad rows are named, but not all 5000 of them: an error list longer than the
// file is not a better error message, and it is what the response body would be.
func TestTradeServiceImportCSVCapsTheErrorList(t *testing.T) {
	svc, _ := tradeServiceFixture()
	var b strings.Builder
	b.WriteString("trade_date,side,code,amount\n")
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, "not-a-date,buy,005827,%d\n", i+1)
	}
	result, err := svc.ImportCSV(context.Background(), "u1", "p1", b.String(), true)
	if err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}
	if result.ErrorCount != 100 {
		t.Fatalf("expected the true count reported, got %d", result.ErrorCount)
	}
	if len(result.Errors) > maxReportedTradeCSVErrors {
		t.Fatalf("expected the listing capped at %d, got %d", maxReportedTradeCSVErrors, len(result.Errors))
	}
}
