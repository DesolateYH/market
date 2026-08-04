package repository

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func tradeRepoFixture(t *testing.T) (*TradeRepository, *PortfolioRepository, context.Context) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewTradeRepository(conn), NewPortfolioRepository(conn), ctx
}

func aTrade(portfolioID, code, date string, amount float64) domain.Trade {
	return domain.Trade{
		PortfolioID: portfolioID,
		Code:        code,
		Name:        "易方达蓝筹",
		Side:        domain.TradeSideBuy,
		TradeDate:   date,
		Amount:      amount,
		Fee:         1.5,
		Note:        "定投",
	}
}

func TestTradeRepositoryRoundTripsEveryField(t *testing.T) {
	repo, portfolios, ctx := tradeRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "u1", "组合")
	shares := 812.34
	in := aTrade(pid, "005827", "2026-07-01", 1000)
	in.Shares = &shares

	id, err := repo.Create(ctx, "u1", in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id == "" {
		t.Fatal("expected an id")
	}
	got, err := repo.Get(ctx, "u1", id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Code != "005827" || got.Name != "易方达蓝筹" || got.Side != domain.TradeSideBuy {
		t.Fatalf("unexpected identity fields: %+v", got)
	}
	if got.TradeDate != "2026-07-01" || got.Amount != 1000 || got.Fee != 1.5 || got.Note != "定投" {
		t.Fatalf("unexpected value fields: %+v", got)
	}
	if got.Shares == nil || *got.Shares != shares {
		t.Fatalf("expected shares %v, got %v", shares, got.Shares)
	}
	if got.PortfolioID != pid {
		t.Fatalf("expected portfolio %s, got %s", pid, got.PortfolioID)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("expected created_at to be stamped")
	}
}

// Missing shares must come back as nil. Stored as 0 and read back as 0 it becomes
// a real share count, and the cost derivation would amortize against it.
func TestTradeRepositoryKeepsMissingSharesNull(t *testing.T) {
	repo, portfolios, ctx := tradeRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "u1", "组合")
	id, err := repo.Create(ctx, "u1", aTrade(pid, "005827", "2026-07-01", 1000))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := repo.Get(ctx, "u1", id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Shares != nil {
		t.Fatalf("expected nil shares, got %v", *got.Shares)
	}
}

// The ledger tab reads newest first; the derivation needs oldest first. Both come
// from this one method, so the order it promises has to be the one it delivers.
func TestTradeRepositoryListsNewestFirstWithSameDayTiesStable(t *testing.T) {
	repo, portfolios, ctx := tradeRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "u1", "组合")
	first, _ := repo.Create(ctx, "u1", aTrade(pid, "A", "2026-07-01", 100))
	second, _ := repo.Create(ctx, "u1", aTrade(pid, "B", "2026-07-01", 200))
	third, _ := repo.Create(ctx, "u1", aTrade(pid, "C", "2026-07-03", 300))

	list, err := repo.ListByPortfolio(ctx, "u1", pid)
	if err != nil {
		t.Fatalf("ListByPortfolio: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 trades, got %d", len(list))
	}
	if list[0].ID != third {
		t.Fatalf("expected the latest date first, got %s", list[0].ID)
	}
	if list[1].ID != second || list[2].ID != first {
		t.Fatalf("expected same-day ties newest-recorded-first, got %s then %s", list[1].ID, list[2].ID)
	}
}

func TestTradeRepositoryScopesEveryReadAndWriteToTheOwner(t *testing.T) {
	repo, portfolios, ctx := tradeRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "owner", "组合")
	id, err := repo.Create(ctx, "owner", aTrade(pid, "005827", "2026-07-01", 1000))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := repo.Get(ctx, "intruder", id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for a foreign read, got %v", err)
	}
	if list, err := repo.ListByPortfolio(ctx, "intruder", pid); err != nil || len(list) != 0 {
		t.Fatalf("expected an empty list for a foreign account, got %v %v", list, err)
	}
	updated := aTrade(pid, "005827", "2026-07-02", 2000)
	updated.ID = id
	if err := repo.Update(ctx, "intruder", updated); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for a foreign update, got %v", err)
	}
	if err := repo.Delete(ctx, "intruder", id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for a foreign delete, got %v", err)
	}
	if _, err := repo.Get(ctx, "owner", id); err != nil {
		t.Fatalf("the owner's row should be untouched: %v", err)
	}
}

func TestTradeRepositoryUpdateReplacesEveryEditableField(t *testing.T) {
	repo, portfolios, ctx := tradeRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "u1", "组合")
	shares := 500.0
	in := aTrade(pid, "005827", "2026-07-01", 1000)
	in.Shares = &shares
	id, _ := repo.Create(ctx, "u1", in)

	edited := domain.Trade{
		ID:          id,
		PortfolioID: pid,
		Code:        "110022",
		Name:        "易方达消费",
		Side:        domain.TradeSideSell,
		TradeDate:   "2026-07-09",
		Amount:      1200,
		Fee:         0,
		Note:        "",
	}
	if err := repo.Update(ctx, "u1", edited); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err := repo.Get(ctx, "u1", id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Code != "110022" || got.Side != domain.TradeSideSell || got.Amount != 1200 || got.Fee != 0 {
		t.Fatalf("unexpected row after update: %+v", got)
	}
	// Clearing shares must actually clear them: an update that only writes
	// non-nil values leaves the old count behind and the amortization is wrong.
	if got.Shares != nil {
		t.Fatalf("expected shares cleared, got %v", *got.Shares)
	}
	if got.Note != "" {
		t.Fatalf("expected note cleared, got %q", got.Note)
	}
}

func TestTradeRepositoryDeleteAndMissingRows(t *testing.T) {
	repo, portfolios, ctx := tradeRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "u1", "组合")
	id, _ := repo.Create(ctx, "u1", aTrade(pid, "005827", "2026-07-01", 1000))

	if err := repo.Delete(ctx, "u1", id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, "u1", id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
	if err := repo.Delete(ctx, "u1", id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting twice, got %v", err)
	}
	if _, err := repo.Get(ctx, "u1", "does-not-exist"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for a missing id, got %v", err)
	}
}

// The ledger is bounded, and the count is what the service checks against the
// cap before accepting another row.
func TestTradeRepositoryCountsPerPortfolio(t *testing.T) {
	repo, portfolios, ctx := tradeRepoFixture(t)
	mine := seedPortfolio(t, portfolios, ctx, "u1", "组合")
	other := seedPortfolio(t, portfolios, ctx, "u1", "另一个")
	_, _ = repo.Create(ctx, "u1", aTrade(mine, "A", "2026-07-01", 100))
	_, _ = repo.Create(ctx, "u1", aTrade(mine, "B", "2026-07-02", 100))
	_, _ = repo.Create(ctx, "u1", aTrade(other, "C", "2026-07-02", 100))

	n, err := repo.CountByPortfolio(ctx, "u1", mine)
	if err != nil {
		t.Fatalf("CountByPortfolio: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2, got %d", n)
	}
}

// Deleting a portfolio must take its ledger with it, the same way its snapshots
// and analysis runs go. Otherwise the rows survive as an invisible ledger that a
// later portfolio with a recycled id would inherit.
func TestTradeRepositoryRowsCascadeWithThePortfolio(t *testing.T) {
	repo, portfolios, ctx := tradeRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "u1", "组合")
	id, _ := repo.Create(ctx, "u1", aTrade(pid, "005827", "2026-07-01", 1000))

	if err := portfolios.Delete(ctx, "u1", pid); err != nil {
		t.Fatalf("Delete portfolio: %v", err)
	}
	if _, err := repo.Get(ctx, "u1", id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected the trade to be gone with the portfolio, got %v", err)
	}
}

// The whole account's ledger, for the backup export and the cross-portfolio
// totals — grouped so the caller does not have to fan out per portfolio.
func TestTradeRepositoryListsEverythingForAnAccount(t *testing.T) {
	repo, portfolios, ctx := tradeRepoFixture(t)
	a := seedPortfolio(t, portfolios, ctx, "u1", "甲")
	b := seedPortfolio(t, portfolios, ctx, "u1", "乙")
	foreign := seedPortfolio(t, portfolios, ctx, "u2", "别人的")
	_, _ = repo.Create(ctx, "u1", aTrade(a, "A", "2026-07-01", 100))
	_, _ = repo.Create(ctx, "u1", aTrade(b, "B", "2026-07-02", 200))
	_, _ = repo.Create(ctx, "u2", aTrade(foreign, "C", "2026-07-03", 300))

	list, err := repo.ListByUser(ctx, "u1")
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 trades for u1, got %d", len(list))
	}
	for _, trade := range list {
		if trade.Code == "C" {
			t.Fatal("another account's trade leaked into the list")
		}
	}
}
