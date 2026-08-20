package application

import (
	"os"
	"strings"
	"testing"
)

// The assistant's whole safety story is that it has no write path of its own: every
// change goes through the same service a form calls, so every guard those services
// carry applies for free. That is a property, not a coincidence — and a property has
// to be enforced, or the next person adding an intent reaches for the repository
// because it is one line shorter.
//
// Scanned rather than asserted per call site, like archived_scope_test.go and
// user_scoping_test.go: the failure to catch is the next file, not this one.
func TestAssistantNeverTouchesARepositoryDirectly(t *testing.T) {
	files := []string{
		"assistant_service.go",
		"assistant_apply.go",
		"assistant_index.go",
		"assistant_route.go",
	}
	// Names that only appear on a repository. A service method never looks like this.
	banned := []string{
		"repository.New",
		".db.",
		"sqlx.",
		"ExecContext",
		"QueryContext",
		"SelectContext",
	}
	for _, name := range files {
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v — the file was renamed and this list went stale", name, err)
		}
		for _, needle := range banned {
			if strings.Contains(string(body), needle) {
				t.Errorf("%s reaches for %q. Every assistant write must go through an "+
					"application service, so the guards those services carry keep applying.",
					name, needle)
			}
		}
	}
}
