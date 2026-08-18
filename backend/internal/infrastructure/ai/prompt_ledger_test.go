package ai

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func realized(v float64) *float64 { return &v }

// The model was told what the user holds and never what they did to get there.
// "You have already round-tripped this fund twice at a loss" changes the advice,
// and the ledger was sitting one query away.
func TestPromptExplainsTheLedgerWhenItIsThere(t *testing.T) {
	analysis := domain.PortfolioAnalysis{
		Holdings: []domain.AnalyzedHolding{{Code: "110022", Amount: 6000}},
		Ledger: &domain.LedgerBasis{
			RealizedPnL: -1200, NetInvested: 20000,
			ByCode: []domain.CodeBasis{
				{Code: "110022", BuyAmount: 30000, SellAmount: 28800, RealizedPnL: realized(-1200), TradeCount: 6},
			},
		},
	}

	system, user, err := BuildPortfolioAnalysisMessages(analysis)
	if err != nil {
		t.Fatalf("BuildPortfolioAnalysisMessages: %v", err)
	}
	if !strings.Contains(system, "ledger") {
		t.Fatalf("system prompt does not explain the ledger:\n%s", system)
	}
	// The one thing that is easy to get wrong: a nil realized figure is unknown,
	// not zero, and a model that reads it as zero will call a loss break-even.
	if !strings.Contains(system, "realized_pnl") || !strings.Contains(system, "无法摊销") {
		t.Fatalf("system prompt does not state the nil rule:\n%s", system)
	}
	// And the one thing easy to over-read: past trades are history, not a forecast.
	if !strings.Contains(system, "不要") {
		t.Fatalf("system prompt does not bound what the history may be used for:\n%s", system)
	}
	if !strings.Contains(user, "110022") {
		t.Fatalf("user message lost the data:\n%s", user)
	}
}

// Same guard as the look-through and the industry mix, one level over: a model
// given holdings and no ledger will discuss "your recent trading" from nothing
// at all, and it reads like evidence.
func TestPromptSaysThereIsNoLedger(t *testing.T) {
	system, _, err := BuildPortfolioAnalysisMessages(domain.PortfolioAnalysis{
		Holdings: []domain.AnalyzedHolding{{Code: "110022", Amount: 6000}},
	})
	if err != nil {
		t.Fatalf("BuildPortfolioAnalysisMessages: %v", err)
	}
	if !strings.Contains(system, "未提供交易流水") {
		t.Fatalf("system prompt does not say the ledger is missing:\n%s", system)
	}
	// The guidance is not both present and absent.
	if strings.Contains(system, "net_invested") {
		t.Fatalf("ledger guidance appeared without a ledger:\n%s", system)
	}
}

// A book with trades recorded but nothing sold has a ledger worth sending: the
// buys are the cost history. It is only the absent object that gets the note.
func TestPromptTreatsAnEmptyByCodeAsNoLedger(t *testing.T) {
	system, _, err := BuildPortfolioAnalysisMessages(domain.PortfolioAnalysis{
		Ledger: &domain.LedgerBasis{ByCode: []domain.CodeBasis{}},
	})
	if err != nil {
		t.Fatalf("BuildPortfolioAnalysisMessages: %v", err)
	}
	if !strings.Contains(system, "未提供交易流水") {
		t.Fatalf("an empty ledger should read as none:\n%s", system)
	}
}
