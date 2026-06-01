package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakePortfolioRepo struct {
	store   map[string]domain.Portfolio
	counter int
}

func newFakePortfolioRepo() *fakePortfolioRepo {
	return &fakePortfolioRepo{store: map[string]domain.Portfolio{}}
}
func (f *fakePortfolioRepo) Create(_ context.Context, p domain.Portfolio) (string, error) {
	f.counter++
	id := "p" + string(rune('0'+f.counter))
	p.ID = id
	f.store[id] = p
	return id, nil
}
func (f *fakePortfolioRepo) Get(_ context.Context, id string) (domain.Portfolio, error) {
	p, ok := f.store[id]
	if !ok {
		return domain.Portfolio{}, ErrPortfolioNotFound
	}
	return p, nil
}
func (f *fakePortfolioRepo) List(_ context.Context) ([]domain.Portfolio, error) {
	out := make([]domain.Portfolio, 0, len(f.store))
	for _, p := range f.store {
		out = append(out, p)
	}
	return out, nil
}
func (f *fakePortfolioRepo) Update(_ context.Context, p domain.Portfolio) error {
	if _, ok := f.store[p.ID]; !ok {
		return ErrPortfolioNotFound
	}
	f.store[p.ID] = p
	return nil
}
func (f *fakePortfolioRepo) Delete(_ context.Context, id string) error {
	if _, ok := f.store[id]; !ok {
		return ErrPortfolioNotFound
	}
	delete(f.store, id)
	return nil
}

func TestPortfolioManagement_CreateValidates(t *testing.T) {
	svc := NewPortfolioManagementService(newFakePortfolioRepo())
	ctx := context.Background()

	if _, err := svc.Create(ctx, CreatePortfolioCommand{Name: "  "}); err == nil {
		t.Fatal("expected error for blank name")
	}
	if _, err := svc.Create(ctx, CreatePortfolioCommand{
		Name:     "P",
		Holdings: []domain.Holding{{Code: "", Amount: 10}},
	}); err == nil {
		t.Fatal("expected error for invalid holding code")
	}
	if _, err := svc.Create(ctx, CreatePortfolioCommand{
		Name:     "P",
		Holdings: []domain.Holding{{Code: "AAPL", Amount: -5}},
	}); err == nil {
		t.Fatal("expected error for non-positive amount")
	}

	id, err := svc.Create(ctx, CreatePortfolioCommand{
		Name:     "Good",
		Holdings: []domain.Holding{{Code: "aapl", Amount: 100}},
	})
	if err != nil {
		t.Fatalf("Create valid: %v", err)
	}
	got, _ := svc.Get(ctx, id)
	if got.Holdings[0].Code != "AAPL" {
		t.Fatalf("expected normalized code AAPL, got %q", got.Holdings[0].Code)
	}
}

func TestPortfolioManagement_UpdateAndDelete(t *testing.T) {
	repo := newFakePortfolioRepo()
	svc := NewPortfolioManagementService(repo)
	ctx := context.Background()
	id, _ := svc.Create(ctx, CreatePortfolioCommand{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})

	err := svc.Update(ctx, id, UpdatePortfolioCommand{Name: "P2", Holdings: []domain.Holding{{Code: "MSFT", Amount: 2}}})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, _ := svc.Get(ctx, id)
	if got.Name != "P2" || got.Holdings[0].Code != "MSFT" {
		t.Fatalf("update wrong: %+v", got)
	}

	if err := svc.Delete(ctx, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := svc.Get(ctx, id); err != ErrPortfolioNotFound {
		t.Fatalf("expected ErrPortfolioNotFound, got %v", err)
	}
}
