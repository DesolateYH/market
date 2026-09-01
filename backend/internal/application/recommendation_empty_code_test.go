package application

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

/*
Two targets with no code must not both survive validation.

recommendation_target is keyed on (recommendation_run_id, code), and an empty
code is a code as far as that key is concerned. The dedup a few lines up
deliberately exempts "" — seen[""] is never written — so a model that returns
two blank rows makes the INSERT fail, the transaction roll back, and the whole
run land as failed. The user asked for advice and got an error, because of two
rows that carry no advice at all.

One is kept rather than all dropped: a blank row is how a prompt regression
becomes visible on the page instead of silently shortening the list.
*/
func TestValidateTargetsKeepsOnlyOneEmptyCodeTarget(t *testing.T) {
	out, warnings := validateOne(t, domain.AssetQuote{Code: "510300", Name: "沪深300ETF"},
		domain.RecommendationTarget{Code: "", TargetWeight: 0.1},
		domain.RecommendationTarget{Code: "  ", TargetWeight: 0.2},
		domain.RecommendationTarget{Code: "510300", TargetWeight: 0.3},
	)

	blanks := 0
	for _, target := range out {
		if target.Code == "" {
			blanks++
		}
	}
	if blanks != 1 {
		t.Fatalf("%d blank-code targets survived, want 1 — (run_id, '') is a primary key", blanks)
	}
	if len(out) != 2 {
		t.Fatalf("expected the blank row plus 510300, got %d targets", len(out))
	}

	matched := []string{}
	for _, warning := range warnings {
		if strings.Contains(warning, "空代码") {
			matched = append(matched, warning)
		}
	}
	if len(matched) != 1 {
		t.Fatalf("expected exactly one blank-code warning, got %d: %q", len(matched), warnings)
	}
	if !strings.Contains(matched[0], "2") {
		t.Fatalf("the warning must say how many were returned, so a prompt regression is countable: %q", matched[0])
	}
}

// A single blank row still says so — the count only appears when it is worth
// saying, and one line per row would drown the risk-rule warnings this same
// list carries.
func TestValidateTargetsStillWarnsAboutASingleEmptyCode(t *testing.T) {
	out, warnings := validateOne(t, domain.AssetQuote{Code: "510300", Name: "沪深300ETF"},
		domain.RecommendationTarget{Code: "", TargetWeight: 0.1},
	)
	if len(out) != 1 || out[0].Warning != "代码为空" {
		t.Fatalf("the blank target must survive carrying its own warning, got %+v", out)
	}
	found := false
	for _, warning := range warnings {
		if strings.Contains(warning, "空代码") {
			found = true
		}
	}
	if !found {
		t.Fatalf("a blank code must be reported, got %q", warnings)
	}
}
