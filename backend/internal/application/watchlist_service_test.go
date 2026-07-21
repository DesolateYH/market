package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakeWatchlistRepo struct {
	store   map[string]domain.Watchlist
	counter int
}

func newFakeWatchlistRepo() *fakeWatchlistRepo {
	return &fakeWatchlistRepo{store: map[string]domain.Watchlist{}}
}
func (f *fakeWatchlistRepo) Create(_ context.Context, _ string, w domain.Watchlist) (string, error) {
	f.counter++
	id := "w" + string(rune('0'+f.counter))
	w.ID = id
	f.store[id] = w
	return id, nil
}
func (f *fakeWatchlistRepo) Get(_ context.Context, _ string, id string) (domain.Watchlist, error) {
	w, ok := f.store[id]
	if !ok {
		return domain.Watchlist{}, ErrWatchlistNotFound
	}
	return w, nil
}
func (f *fakeWatchlistRepo) List(_ context.Context, _ string) ([]domain.Watchlist, error) {
	out := make([]domain.Watchlist, 0, len(f.store))
	for _, w := range f.store {
		out = append(out, w)
	}
	return out, nil
}
func (f *fakeWatchlistRepo) Update(_ context.Context, _ string, w domain.Watchlist) error {
	if _, ok := f.store[w.ID]; !ok {
		return ErrWatchlistNotFound
	}
	f.store[w.ID] = w
	return nil
}
func (f *fakeWatchlistRepo) Delete(_ context.Context, _ string, id string) error {
	if _, ok := f.store[id]; !ok {
		return ErrWatchlistNotFound
	}
	delete(f.store, id)
	return nil
}

func TestWatchlistService_CreateValidatesAndNormalizes(t *testing.T) {
	svc := NewWatchlistService(newFakeWatchlistRepo())
	ctx := context.Background()

	if _, err := svc.Create(ctx, testUserID, WatchlistCommand{Name: ""}); err == nil {
		t.Fatal("expected blank-name error")
	}
	if _, err := svc.Create(ctx, testUserID, WatchlistCommand{Name: "W", Items: []domain.WatchlistItem{{Code: "  "}}}); err == nil {
		t.Fatal("expected blank-code error")
	}
	id, err := svc.Create(ctx, testUserID, WatchlistCommand{Name: "W", Items: []domain.WatchlistItem{{Code: "nvda", Note: "x"}}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, _ := svc.Get(ctx, testUserID, id)
	if got.Items[0].Code != "NVDA" {
		t.Fatalf("expected normalized NVDA, got %q", got.Items[0].Code)
	}
}

func TestWatchlistService_RejectsDuplicateCodes(t *testing.T) {
	svc := NewWatchlistService(newFakeWatchlistRepo())
	ctx := context.Background()

	if _, err := svc.Create(ctx, testUserID, WatchlistCommand{
		Name:  "W",
		Items: []domain.WatchlistItem{{Code: "NVDA"}, {Code: "nvda"}},
	}); err == nil {
		t.Fatal("expected duplicate-code error on create")
	}

	id, err := svc.Create(ctx, testUserID, WatchlistCommand{Name: "W", Items: []domain.WatchlistItem{{Code: "NVDA"}}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := svc.Update(ctx, testUserID, id, WatchlistCommand{
		Name:  "W",
		Items: []domain.WatchlistItem{{Code: "TSM"}, {Code: "tsm"}},
	}); err == nil {
		t.Fatal("expected duplicate-code error on update")
	}
}
