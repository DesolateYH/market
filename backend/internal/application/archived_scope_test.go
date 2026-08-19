package application

import (
	"os"
	"strings"
	"testing"
)

func readSource(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v — the file was renamed and this list went stale", name, err)
	}
	return string(body)
}

// The rule R17 settled on the dashboard, checked everywhere else it applies:
// "what I hold now" leaves archived books out, "what I have made" keeps them.
//
// This is a scanning test rather than one case per service, because the failure
// mode is not a wrong number in a known place — it is the next service that walks
// every book and forgets, six months from now. Each site below is listed with the
// side of the rule it falls on, so adding a caller means deciding which side it
// is on rather than defaulting to whichever is easier.
func TestEveryBookWalkerDecidesAboutArchivedBooks(t *testing.T) {
	// Files that ask "what does the account hold now": every one of these must
	// consult Archived().
	holdingsNow := []string{
		"dashboard_service.go",
		"industry_mix_service.go",
		"news_service.go",
		"asset_detail_service.go",
	}
	for _, name := range holdingsNow {
		src := readSource(t, name)
		if !strings.Contains(src, "Archived()") {
			t.Errorf("%s walks every book to describe what is held now, but never checks Archived() — "+
				"a retired book's positions are not part of what the account holds", name)
		}
	}

	// Files that ask "what has the account made", where archiving a book must not
	// unbank its profit or rewrite its history. Listed so a later change that
	// starts filtering them has to delete a line here and say why.
	history := []string{
		"trade_export.go",
		"trade_realized.go",
	}
	for _, name := range history {
		src := readSource(t, name)
		if strings.Contains(src, "Archived()") {
			t.Errorf("%s reports what the account has banked; filtering archived books there would "+
				"make a lifetime figure fall the day someone tidied up", name)
		}
	}
}
