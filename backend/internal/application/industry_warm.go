package application

import (
	"context"
	"log"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// IndustryOwnedBooks lists every account's live books
// (repository.PortfolioRepository). Archived books are already excluded there,
// which is what makes warming them free of charge for retired accounts.
type IndustryOwnedBooks interface {
	ListAllOwned(ctx context.Context) ([]repository.OwnedPortfolio, error)
}

// WithOwnedBooks enables background warming.
func (s *IndustryMixService) WithOwnedBooks(books IndustryOwnedBooks) *IndustryMixService {
	s.ownedBooks = books
	return s
}

// WarmAll resolves every live book's industry mix so the caches are hot before
// anyone asks.
//
// The mix is the slowest thing in the app on a cold cache: a look-through of each
// fund's disclosure plus one classification per distinct code underneath. Both are
// cached for as long as the data actually moves — a quarter for a disclosure, a
// week for an industry board — so this is a no-op on almost every run and pays the
// real cost once, in the background, instead of inside the request that happens to
// be first after the cache expires.
//
// Books are merged per account before resolving, exactly as AccountMix does, so
// warming and the request it serves ask the same questions. Returns how many
// accounts were warmed; one account failing does not stop the rest, because a
// warm-up has no user waiting on it and nothing to report to.
func (s *IndustryMixService) WarmAll(ctx context.Context) (int, error) {
	if s.ownedBooks == nil {
		return 0, nil
	}
	owned, err := s.ownedBooks.ListAllOwned(ctx)
	if err != nil {
		return 0, err
	}

	byUser := map[string][]domain.Portfolio{}
	order := []string{}
	for _, item := range owned {
		if _, seen := byUser[item.UserID]; !seen {
			order = append(order, item.UserID)
		}
		byUser[item.UserID] = append(byUser[item.UserID], item.Portfolio)
	}

	warmed := 0
	for _, userID := range order {
		if err := ctx.Err(); err != nil {
			return warmed, err
		}
		// Through mergeHoldings, so the warm-up asks the byte-for-byte question
		// AccountMix asks: same codes, normalized the same way, summed the same
		// way. A near-miss here warms caches nobody then reads.
		holdings := mergeHoldings(byUser[userID])
		if len(holdings) == 0 {
			continue
		}
		// The result is thrown away on purpose: what this call is for is the cache
		// it fills on the way through.
		s.MixForHoldings(ctx, holdings)
		warmed++
	}
	return warmed, nil
}

// WarmAllLogged is WarmAll with the reporting a background sweep needs: nothing is
// waiting on it, so a failure is a log line rather than a returned error nobody
// would read.
func (s *IndustryMixService) WarmAllLogged(ctx context.Context) {
	warmed, err := s.WarmAll(ctx)
	if err != nil {
		log.Printf("industry mix warm: %v", err)
		return
	}
	if warmed > 0 {
		log.Printf("industry mix warm: refreshed %d account(s)", warmed)
	}
}
