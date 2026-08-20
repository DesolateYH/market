package application

import (
	"context"
	"log"

	"market-backend/internal/domain"
)

// assistantIndexCodeCap bounds how many holding codes reach the model.
//
// The index is background, not the answer: it exists so the router can resolve
// 「主组合」 to an id and 「茅台」 to a code. Ten books of fifty positions would
// spend real tokens on a list nobody reads to the end, so it stops — and says so,
// because a truncated list that looks complete is worse than a short one.
const assistantIndexCodeCap = 200

// AssistantPortfolios lists the account's books (repository.PortfolioRepository).
type AssistantPortfolios interface {
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
}

// AssistantWatchlists lists the account's watchlists (WatchlistService).
type AssistantWatchlists interface {
	List(ctx context.Context, userID string) ([]domain.Watchlist, error)
}

// AssistantAlerts lists the account's rules (AlertService). "" = every book.
type AssistantAlerts interface {
	ListRules(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error)
}

// AssistantBook is one book as the model sees it: enough to name it and to know
// what it holds, and nothing else.
type AssistantBook struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Codes []string `json:"codes,omitempty"`
}

// AssistantIndex is the entire context a turn hands to the model.
//
// Names and ids, not figures. The router needs to resolve 「加进主组合」 to an id;
// it does not need amounts, and sending them would spend tokens on numbers the
// proposal is going to be validated against anyway.
type AssistantIndex struct {
	Books      []AssistantBook `json:"books"`
	Watchlists []string        `json:"watchlists,omitempty"`
	AlertRules []string        `json:"alert_rules,omitempty"`
	// Truncated says the code lists stop short of the truth.
	Truncated bool `json:"truncated,omitempty"`
}

// buildIndex assembles the context for one turn, scoped to one account.
//
// Every read is best-effort: the index is background, so a section that cannot be
// read costs the model some context rather than costing the user their turn.
func (s *AssistantService) buildIndex(ctx context.Context, userID string) AssistantIndex {
	index := AssistantIndex{Books: []AssistantBook{}}

	if s.portfolios != nil {
		books, err := s.portfolios.List(ctx, userID)
		if err != nil {
			log.Printf("assistant index: books for %s: %v", userID, err)
		}
		codes := 0
		for _, book := range books {
			// An archived book is not being maintained, so it takes no new writes —
			// and listing it would invite the model to propose one.
			if book.Archived() {
				continue
			}
			entry := AssistantBook{ID: book.ID, Name: book.Name}
			for _, h := range book.Holdings {
				if codes >= assistantIndexCodeCap {
					index.Truncated = true
					break
				}
				if code := domain.NormalizeCode(h.Code); code != "" {
					entry.Codes = append(entry.Codes, code)
					codes++
				}
			}
			index.Books = append(index.Books, entry)
		}
	}

	if s.watchlists != nil {
		lists, err := s.watchlists.List(ctx, userID)
		if err != nil {
			log.Printf("assistant index: watchlists for %s: %v", userID, err)
		}
		for _, list := range lists {
			index.Watchlists = append(index.Watchlists, list.Name)
		}
	}

	if s.alerts != nil {
		rules, err := s.alerts.ListRules(ctx, userID, "")
		if err != nil {
			log.Printf("assistant index: alert rules for %s: %v", userID, err)
		}
		for _, rule := range rules {
			index.AlertRules = append(index.AlertRules, rule.Name)
		}
	}
	return index
}
