package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type fakePortfolioRepo struct {
	store   map[string]domain.Portfolio
	counter int
	// gets counts reads, so a caller that looks a book up per row instead of per
	// distinct book is visible to a test.
	gets int
}

func newFakePortfolioRepo() *fakePortfolioRepo {
	return &fakePortfolioRepo{store: map[string]domain.Portfolio{}}
}
func (f *fakePortfolioRepo) Create(_ context.Context, _ string, p domain.Portfolio) (string, error) {
	f.counter++
	id := "p" + string(rune('0'+f.counter))
	p.ID = id
	f.store[id] = p
	return id, nil
}
func (f *fakePortfolioRepo) put(id string, p domain.Portfolio) {
	p.ID = id
	f.store[id] = p
}
func (f *fakePortfolioRepo) Get(_ context.Context, _ string, id string) (domain.Portfolio, error) {
	f.gets++
	p, ok := f.store[id]
	if !ok {
		return domain.Portfolio{}, ErrPortfolioNotFound
	}
	return p, nil
}
func (f *fakePortfolioRepo) List(_ context.Context, _ string) ([]domain.Portfolio, error) {
	out := make([]domain.Portfolio, 0, len(f.store))
	for _, p := range f.store {
		out = append(out, p)
	}
	return out, nil
}
func (f *fakePortfolioRepo) Update(_ context.Context, _ string, p domain.Portfolio) error {
	if _, ok := f.store[p.ID]; !ok {
		return ErrPortfolioNotFound
	}
	f.store[p.ID] = p
	return nil
}
func (f *fakePortfolioRepo) Delete(_ context.Context, _ string, id string) error {
	if _, ok := f.store[id]; !ok {
		return ErrPortfolioNotFound
	}
	delete(f.store, id)
	return nil
}

func (f *fakePortfolioRepo) SetArchived(_ context.Context, _ string, id string, archived bool) error {
	p, ok := f.store[id]
	if !ok {
		return ErrPortfolioNotFound
	}
	if archived {
		at := time.Unix(1700000000, 0).UTC()
		p.ArchivedAt = &at
	} else {
		p.ArchivedAt = nil
	}
	f.store[id] = p
	return nil
}

const testUserID = "u1"

func TestPortfolioManagement_CreateValidates(t *testing.T) {
	svc := NewPortfolioManagementService(newFakePortfolioRepo(), nil)
	ctx := context.Background()

	if _, err := svc.Create(ctx, testUserID, CreatePortfolioCommand{Name: "  "}); err == nil {
		t.Fatal("expected error for blank name")
	}
	if _, err := svc.Create(ctx, testUserID, CreatePortfolioCommand{
		Name:     "P",
		Holdings: []domain.Holding{{Code: "", Amount: 10}},
	}); err == nil {
		t.Fatal("expected error for invalid holding code")
	}
	if _, err := svc.Create(ctx, testUserID, CreatePortfolioCommand{
		Name:     "P",
		Holdings: []domain.Holding{{Code: "AAPL", Amount: -5}},
	}); err == nil {
		t.Fatal("expected error for non-positive amount")
	}
	if _, err := svc.Create(ctx, testUserID, CreatePortfolioCommand{
		Name:        "P",
		CashAmount:  -1,
		RiskProfile: domain.RiskProfileBalanced,
	}); err == nil {
		t.Fatal("expected error for negative cash")
	}
	if _, err := svc.Create(ctx, testUserID, CreatePortfolioCommand{
		Name:        "P",
		CashAmount:  1,
		RiskProfile: domain.RiskProfile("wild"),
	}); err == nil {
		t.Fatal("expected error for invalid risk profile")
	}

	id, err := svc.Create(ctx, testUserID, CreatePortfolioCommand{
		Name:        "Good",
		CashAmount:  200,
		RiskProfile: domain.RiskProfileAggressive,
		Holdings:    []domain.Holding{{Code: "aapl", Amount: 100, CostAmount: 90}},
	})
	if err != nil {
		t.Fatalf("Create valid: %v", err)
	}
	got, _ := svc.Get(ctx, testUserID, id)
	if got.Holdings[0].Code != "AAPL" {
		t.Fatalf("expected normalized code AAPL, got %q", got.Holdings[0].Code)
	}
	if got.CashAmount != 200 || got.RiskProfile != domain.RiskProfileAggressive {
		t.Fatalf("expected cash/risk persisted, got %+v", got)
	}
	if got.Holdings[0].CostAmount != 90 {
		t.Fatalf("expected holding cost persisted, got %+v", got.Holdings[0])
	}
}

func TestPortfolioManagement_CreateFillsMissingNames(t *testing.T) {
	repo := newFakePortfolioRepo()
	resolver := fakeNameResolver{names: map[string]string{"600519": "贵州茅台"}}
	svc := NewPortfolioManagementService(repo, resolver)
	ctx := context.Background()

	id, err := svc.Create(ctx, testUserID, CreatePortfolioCommand{
		Name:        "P",
		RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{
			{Code: "600519", Amount: 100},            // empty -> filled
			{Code: "AAPL", Amount: 50, Name: "我的苹果"}, // kept
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := svc.Get(ctx, testUserID, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Holdings[0].Name != "贵州茅台" {
		t.Fatalf("expected filled name, got %q", got.Holdings[0].Name)
	}
	if got.Holdings[1].Name != "我的苹果" {
		t.Fatalf("expected kept name, got %q", got.Holdings[1].Name)
	}
}

func TestPortfolioManagement_UpdateAndDelete(t *testing.T) {
	repo := newFakePortfolioRepo()
	svc := NewPortfolioManagementService(repo, nil)
	ctx := context.Background()
	id, _ := svc.Create(ctx, testUserID, CreatePortfolioCommand{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})

	err := svc.Update(ctx, testUserID, id, UpdatePortfolioCommand{Name: "P2", Holdings: []domain.Holding{{Code: "MSFT", Amount: 2}}})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, _ := svc.Get(ctx, testUserID, id)
	if got.Name != "P2" || got.Holdings[0].Code != "MSFT" {
		t.Fatalf("update wrong: %+v", got)
	}

	if err := svc.Delete(ctx, testUserID, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := svc.Get(ctx, testUserID, id); err != ErrPortfolioNotFound {
		t.Fatalf("expected ErrPortfolioNotFound, got %v", err)
	}
}

func TestPortfolioManagement_RejectsDuplicateHoldingCodes(t *testing.T) {
	svc := NewPortfolioManagementService(newFakePortfolioRepo(), nil)
	ctx := context.Background()

	if _, err := svc.Create(ctx, testUserID, CreatePortfolioCommand{
		Name:        "P",
		CashAmount:  0,
		RiskProfile: domain.RiskProfileBalanced,
		Holdings:    []domain.Holding{{Code: "AAPL", Amount: 100}, {Code: "aapl", Amount: 50}},
	}); err == nil {
		t.Fatal("expected duplicate-holding error on create")
	}
}
