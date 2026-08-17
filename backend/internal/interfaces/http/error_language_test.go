package httpapi

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

// The application layer pins the same rule for its error sentinels, and this is
// the other half of the surface: writeError's fourth argument is the `message`
// field of the JSON body, which the frontend renders verbatim. Sixteen of them
// were English — "admin role required", "too many requests", "invalid severity"
// — in an app whose every other string is Chinese.
//
// The instances are not the durable part: the next one will be written in
// English too, because that is what a Go author reaches for at the moment of
// writing a validation branch. So the rule is scanned rather than the instances
// fixed, the same way the sentinels are.
var writeErrorPattern = regexp.MustCompile(`writeError\(c, [^,]+, "[A-Z_]+", "([^"]*)"`)

func TestUserFacingHTTPMessagesAreWrittenInChinese(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	var offenders []string
	scanned := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, match := range writeErrorPattern.FindAllStringSubmatch(string(body), -1) {
			scanned++
			if !containsHan(match[1]) {
				offenders = append(offenders, name+": "+match[1])
			}
		}
	}

	if scanned < 20 {
		t.Fatalf("expected the scan to find the error bodies, only saw %d — the pattern has drifted", scanned)
	}
	if len(offenders) > 0 {
		t.Fatalf("these messages are rendered to the user verbatim and must be written in Chinese:\n  %s",
			strings.Join(offenders, "\n  "))
	}
}

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
