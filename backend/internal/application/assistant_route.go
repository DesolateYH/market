package application

import (
	"context"

	"market-backend/internal/domain"
)

// AssistantIntent is what one turn is asking for.
type AssistantIntent string

const (
	IntentAsk AssistantIntent = "ask"
	// IntentAskAccount is a question about the account as a whole. Separate from
	// IntentAsk because the two are answered from different snapshots: one book with
	// its quotes and look-through, or every book's money with neither. Inferring it
	// from a missing portfolio_id instead would misread 「这只基金怎么样」 asked
	// outside a book as an account-wide question.
	IntentAskAccount     AssistantIntent = "ask_account"
	IntentImportHoldings AssistantIntent = "import_holdings"
	IntentAddTrade       AssistantIntent = "add_trade"
	IntentPatchHoldings  AssistantIntent = "patch_holdings"
	IntentWatchlistAdd   AssistantIntent = "watchlist_add"
	IntentCreateAlert    AssistantIntent = "create_alert"
	// IntentPatchAlert changes a rule that already exists. Separate from
	// IntentCreateAlert because the two need different things from the sentence: one
	// needs a whole rule, the other needs to know which existing rule and what about
	// it changes.
	IntentPatchAlert AssistantIntent = "patch_alert"
	// IntentUnknown is a legitimate answer. A router that guesses rather than
	// admitting it cannot tell produces a card the user has to notice is wrong.
	IntentUnknown AssistantIntent = "unknown"
)

// Valid reports whether an intent is one this build handles. Anything else is
// downgraded to IntentUnknown rather than carried forward.
func (i AssistantIntent) Valid() bool {
	switch i {
	case IntentAsk, IntentAskAccount, IntentImportHoldings, IntentAddTrade,
		IntentPatchHoldings, IntentWatchlistAdd, IntentCreateAlert, IntentPatchAlert,
		IntentUnknown:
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

// AssistantExtractRequest is what a narrow extractor sees.
//
// Today comes from the server in market time. A model asked to resolve 「昨天」
// against its own idea of the date lands on the wrong day, and a trade dated wrong
// amortizes wrong.
type AssistantExtractRequest struct {
	Message string
	// UserID is needed by the extractors that have to read something back — the
	// alert patch reads the rule it is changing so the card can show before/after.
	UserID string
	// Book is the target book, needed by the holdings extractor to know which rows
	// exist. Zero value for intents that do not touch holdings.
	Book    domain.Portfolio
	Index   AssistantIndex
	History []AssistantTurnMessage
	Today   string
}

// AssistantExtractors turns one classified turn into a payload
// (ai.AssistantExtractors). Each method keeps its own narrow prompt: merging them
// is what would cost the extraction accuracy this app relies on.
type AssistantExtractors interface {
	// Trade returns every row in the message. One sentence routinely carries two.
	Trade(ctx context.Context, req AssistantExtractRequest, config domain.AIConfig) ([]domain.TradeProposal, error)
	Holdings(ctx context.Context, req AssistantExtractRequest, config domain.AIConfig) (domain.HoldingsProposal, error)
	Watchlist(ctx context.Context, req AssistantExtractRequest, config domain.AIConfig) (domain.WatchlistProposal, error)
	Alert(ctx context.Context, req AssistantExtractRequest, config domain.AIConfig) (domain.AlertProposal, error)
	AlertPatch(ctx context.Context, req AssistantExtractRequest, config domain.AIConfig) (domain.AlertPatchProposal, error)
}
