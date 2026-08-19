package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeOwnedBooks struct {
	owned []repository.OwnedPortfolio
	err   error
	calls int
}

func (f *fakeOwnedBooks) ListAllOwned(context.Context) ([]repository.OwnedPortfolio, error) {
	f.calls++
	return f.owned, f.err
}

func ownedBook(userID, id string, codes ...string) repository.OwnedPortfolio {
	holdings := make([]domain.Holding, 0, len(codes))
	for _, code := range codes {
		holdings = append(holdings, domain.Holding{Code: code, Amount: 1000})
	}
	return repository.OwnedPortfolio{UserID: userID, Portfolio: domain.Portfolio{ID: id, Holdings: holdings}}
}

func warmService(books *fakeOwnedBooks) (*IndustryMixService, *fakeLookThrough, *fakeClassifier) {
	svc, look, classifier := industryServiceFixture()
	return svc.WithOwnedBooks(books), look, classifier
}

// The mix is the slowest thing in the app on a cold cache — a disclosure per fund
// plus a classification per underlying code — and it was always paid inside the
// first request after the cache expired.
func TestWarmAllResolvesEveryAccount(t *testing.T) {
	books := &fakeOwnedBooks{owned: []repository.OwnedPortfolio{
		ownedBook("u1", "p1", "110022"),
		ownedBook("u2", "p2", "005827"),
	}}
	svc, look, _ := warmService(books)

	warmed, err := svc.WarmAll(context.Background())
	if err != nil {
		t.Fatalf("WarmAll: %v", err)
	}
	if warmed != 2 {
		t.Fatalf("warmed = %d, want 2", warmed)
	}
	if look.calls != 2 {
		t.Fatalf("looked through %d times, want one pass per account", look.calls)
	}
}

// Merged per account before resolving, exactly as AccountMix does — otherwise the
// warm-up asks different questions from the request it is meant to serve, and the
// same fund in two books gets its disclosure fetched twice.
func TestWarmAllMergesAnAccountsBooksIntoOnePass(t *testing.T) {
	books := &fakeOwnedBooks{owned: []repository.OwnedPortfolio{
		ownedBook("u1", "p1", "110022"),
		ownedBook("u1", "p2", "110022", "005827"),
	}}
	svc, look, _ := warmService(books)

	if _, err := svc.WarmAll(context.Background()); err != nil {
		t.Fatalf("WarmAll: %v", err)
	}
	if look.calls != 1 {
		t.Fatalf("looked through %d times for one account", look.calls)
	}
}

// A book with nothing in it has nothing to classify, and asking would be a request
// for nothing.
func TestWarmAllSkipsAnEmptyAccount(t *testing.T) {
	books := &fakeOwnedBooks{owned: []repository.OwnedPortfolio{ownedBook("u1", "p1")}}
	svc, look, _ := warmService(books)

	warmed, _ := svc.WarmAll(context.Background())
	if warmed != 0 || look.calls != 0 {
		t.Fatalf("warmed=%d looks=%d for an empty book", warmed, look.calls)
	}
}

func TestWarmAllDoesNothingWithoutABookLister(t *testing.T) {
	svc, look, _ := industryServiceFixture()
	warmed, err := svc.WarmAll(context.Background())
	if err != nil || warmed != 0 || look.calls != 0 {
		t.Fatalf("warmed=%d err=%v looks=%d", warmed, err, look.calls)
	}
}

func TestWarmAllReportsAFailedBookList(t *testing.T) {
	svc, _, _ := warmService(&fakeOwnedBooks{err: errors.New("db down")})
	if _, err := svc.WarmAll(context.Background()); err == nil {
		t.Fatal("expected the failure to surface")
	}
}

// A shutdown mid-sweep stops rather than running through every remaining account:
// nothing is waiting on a warm-up, so finishing it is worth less than exiting.
func TestWarmAllStopsOnCancellation(t *testing.T) {
	books := &fakeOwnedBooks{owned: []repository.OwnedPortfolio{
		ownedBook("u1", "p1", "110022"),
		ownedBook("u2", "p2", "005827"),
	}}
	svc, _, _ := warmService(books)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := svc.WarmAll(ctx); err == nil {
		t.Fatal("expected the cancelled context to stop the sweep")
	}
}
