package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func watchlistSvc() *WatchlistService {
	return NewWatchlistService(newFakeWatchlistRepo())
}

// These are the caller's own mistakes, so they have to reach the handler as
// validation errors. Plain errors.New fell through to the default branch and
// came back as 500 "服务器内部错误" — blaming the server and hiding the reason.
func TestWatchlistItemErrorsAreValidationErrors(t *testing.T) {
	cases := map[string][]domain.WatchlistItem{
		"blank code":     {{Code: "  "}},
		"duplicate code": {{Code: "AAPL"}, {Code: "aapl"}},
	}
	for name, items := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := watchlistSvc().Create(context.Background(), testUserID, WatchlistCommand{Name: "w", Items: items})
			if err == nil {
				t.Fatal("expected an error")
			}
			if !errors.Is(err, domain.ErrInvalidWatchlist) {
				t.Fatalf("error must wrap ErrInvalidWatchlist so it maps to 400: %v", err)
			}
			// The message is shown to the user, so it has to be in the UI's language.
			if !strings.ContainsAny(err.Error(), "观代重请") {
				t.Fatalf("message is not in Chinese: %q", err.Error())
			}
		})
	}
}

func TestWatchlistIsCapped(t *testing.T) {
	items := make([]domain.WatchlistItem, domain.MaxWatchlistItems+1)
	for i := range items {
		items[i] = domain.WatchlistItem{Code: "A" + strings.Repeat("0", 3) + itoa(i)}
	}
	_, err := watchlistSvc().Create(context.Background(), testUserID, WatchlistCommand{Name: "w", Items: items})
	if err == nil {
		t.Fatalf("a watchlist of %d items was accepted", len(items))
	}
	if !errors.Is(err, domain.ErrInvalidWatchlist) {
		t.Fatalf("error should wrap ErrInvalidWatchlist: %v", err)
	}
}

func TestWatchlistAtTheCapIsAccepted(t *testing.T) {
	items := make([]domain.WatchlistItem, domain.MaxWatchlistItems)
	for i := range items {
		items[i] = domain.WatchlistItem{Code: "A" + itoa(i)}
	}
	if _, err := watchlistSvc().Create(context.Background(), testUserID, WatchlistCommand{Name: "w", Items: items}); err != nil {
		t.Fatalf("a watchlist at the cap was refused: %v", err)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}
