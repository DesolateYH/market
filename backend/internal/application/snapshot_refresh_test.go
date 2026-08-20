package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type stubSnapshotRecorder struct {
	calls []string
	err   error
}

func (s *stubSnapshotRecorder) RecordPortfolio(_ context.Context, _, portfolioID string) (repository.PortfolioSnapshot, error) {
	s.calls = append(s.calls, portfolioID)
	return repository.PortfolioSnapshot{}, s.err
}

// The daily sweep runs on a timer, so a book edited at 14:00 kept the value the
// morning pass recorded until the next day: the asset trend showed one number and the
// holdings table another, with nothing saying they were from different moments.
func TestUpdateRefreshesTodaysSnapshot(t *testing.T) {
	repo := newFakePortfolioRepo()
	repo.put("p1", domain.Portfolio{ID: "p1", Name: "主组合"})
	recorder := &stubSnapshotRecorder{}
	svc := NewPortfolioManagementService(repo, nil).WithSnapshots(recorder)

	if err := svc.Update(context.Background(), "u1", "p1", UpdatePortfolioCommand{
		Name: "主组合", RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110022", Amount: 11000}},
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if len(recorder.calls) != 1 || recorder.calls[0] != "p1" {
		t.Fatalf("recorded %+v", recorder.calls)
	}
}

func TestAddHoldingRefreshesTodaysSnapshot(t *testing.T) {
	repo := newFakePortfolioRepo()
	repo.put("p1", domain.Portfolio{ID: "p1", Name: "主组合"})
	recorder := &stubSnapshotRecorder{}
	svc := NewPortfolioManagementService(repo, nil).WithSnapshots(recorder)

	if err := svc.AddHolding(context.Background(), "u1", "p1", domain.Holding{Code: "110022", Amount: 5000}); err != nil {
		t.Fatalf("AddHolding: %v", err)
	}
	if len(recorder.calls) != 1 {
		t.Fatalf("recorded %+v", recorder.calls)
	}
}

// The holdings are already written and correct by then, and tomorrow's sweep catches
// up on its own. Failing the user's edit because a derived record could not be
// refreshed would be the wrong trade.
func TestUpdateSucceedsWhenTheSnapshotRefreshFails(t *testing.T) {
	repo := newFakePortfolioRepo()
	repo.put("p1", domain.Portfolio{ID: "p1", Name: "主组合"})
	svc := NewPortfolioManagementService(repo, nil).
		WithSnapshots(&stubSnapshotRecorder{err: errors.New("db busy")})

	if err := svc.Update(context.Background(), "u1", "p1", UpdatePortfolioCommand{
		Name: "主组合", RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110022", Amount: 11000}},
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
}

// A write that failed changed nothing, so there is nothing to re-record — and
// re-recording would hide the failure behind a fresh-looking snapshot.
func TestNoSnapshotRefreshWhenTheWriteFails(t *testing.T) {
	repo := newFakePortfolioRepo() // p1 absent, so Update fails
	recorder := &stubSnapshotRecorder{}
	svc := NewPortfolioManagementService(repo, nil).WithSnapshots(recorder)

	if err := svc.Update(context.Background(), "u1", "p1", UpdatePortfolioCommand{
		Name: "主组合", RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110022", Amount: 11000}},
	}); err == nil {
		t.Fatal("expected the update to fail")
	}
	if len(recorder.calls) != 0 {
		t.Fatalf("re-recorded after a failed write: %+v", recorder.calls)
	}
}

// A service wired without a recorder must keep working — that is every existing
// construction and every other test in this package.
func TestUpdateWithoutASnapshotRecorder(t *testing.T) {
	repo := newFakePortfolioRepo()
	repo.put("p1", domain.Portfolio{ID: "p1", Name: "主组合"})
	svc := NewPortfolioManagementService(repo, nil)

	if err := svc.Update(context.Background(), "u1", "p1", UpdatePortfolioCommand{
		Name: "主组合", RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110022", Amount: 11000}},
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
}

// The mark-to-market write moves the amounts by exactly the delta the user was shown,
// so today's recorded value is stale by that much.
func TestApplyMarkToMarketRefreshesTodaysSnapshot(t *testing.T) {
	recorder := &stubSnapshotRecorder{}
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 10000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)
	svc = svc.WithSnapshots(recorder)

	if _, err := svc.ApplyMarkToMarket(context.Background(), "u1", "p1"); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(recorder.calls) != 1 {
		t.Fatalf("recorded %+v", recorder.calls)
	}
}

// Nothing written means nothing to re-record.
func TestNoSnapshotRefreshWhenMarkToMarketChangesNothing(t *testing.T) {
	recorder := &stubSnapshotRecorder{}
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 11000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)
	svc = svc.WithSnapshots(recorder)

	if _, err := svc.ApplyMarkToMarket(context.Background(), "u1", "p1"); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(recorder.calls) != 0 {
		t.Fatalf("re-recorded for a no-op: %+v", recorder.calls)
	}
}
