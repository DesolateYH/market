package application

import (
	"context"

	"market-backend/internal/domain"
)

// AssistantIntent is what one turn is asking for.
type AssistantIntent string

const (
	IntentAsk            AssistantIntent = "ask"
	IntentImportHoldings AssistantIntent = "import_holdings"
	IntentAddTrade       AssistantIntent = "add_trade"
	IntentPatchHoldings  AssistantIntent = "patch_holdings"
	IntentWatchlistAdd   AssistantIntent = "watchlist_add"
	IntentCreateAlert    AssistantIntent = "create_alert"
	// IntentUnknown is a legitimate answer. A router that guesses rather than
	// admitting it cannot tell produces a card the user has to notice is wrong.
	IntentUnknown AssistantIntent = "unknown"
)

// Valid reports whether an intent is one this build handles. Anything else is
// downgraded to IntentUnknown rather than carried forward.
func (i AssistantIntent) Valid() bool {
	switch i {
	case IntentAsk, IntentImportHoldings, IntentAddTrade, IntentPatchHoldings,
		IntentWatchlistAdd, IntentCreateAlert, IntentUnknown:
		return true
	}
	return false
}

// AssistantTurnMessage is one prior exchange, as the client kept it.
type AssistantTurnMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// AssistantRouteRequest is what the router sees.
//
// HasImage rather than the image itself: routing stays a cheap text call, so the
// router is told an image is attached and never reads its bytes.
type AssistantRouteRequest struct {
	Message            string
	HasImage           bool
	CurrentPortfolioID string
	Index              AssistantIndex
	History            []AssistantTurnMessage
}

// AssistantRoute is the router's answer.
type AssistantRoute struct {
	Intent AssistantIntent
	// PortfolioID is empty when the router could not tell which book. The UI asks;
	// a guess here would write money into the wrong account.
	PortfolioID string
	// Reply is what to say to the user when there is nothing to propose.
	Reply string
}

// AssistantRouterPort classifies one turn (ai.AssistantRouter).
type AssistantRouterPort interface {
	Route(ctx context.Context, req AssistantRouteRequest, config domain.AIConfig) (AssistantRoute, error)
}
