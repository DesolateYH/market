package ai

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func TestRecommendationTargetsPromptAsksForConfidence(t *testing.T) {
	prompt := buildRecommendationTargetsPrompt(domain.RecommendationInput{})

	// Asserted inside the field list rather than anywhere in the prompt: the model
	// answers with the fields it was told to answer with, and a mention buried in
	// prose does not put it in the JSON.
	if !strings.Contains(prompt, "target_weight, confidence, reason") {
		t.Fatalf("confidence is not in the targets field list:\n%s", prompt)
	}
	// The constraint that makes the number worth having. A model that answers 80
	// to everything produces a column, not a signal.
	if !strings.Contains(prompt, "必须按证据强弱拉开差距") {
		t.Fatalf("the prompt does not demand the confidence be spread:\n%s", prompt)
	}
}

// The report call explains targets that are already fixed — its first rule is to
// not change them. Asking it to argue about how sure it is invites exactly that.
func TestRecommendationReportPromptDoesNotAskAboutConfidence(t *testing.T) {
	prompt := buildRecommendationReportPrompt(domain.RecommendationInput{}, nil)

	if strings.Contains(prompt, "拉开差距") {
		t.Fatalf("the report prompt must not carry the confidence instruction:\n%s", prompt)
	}
}
