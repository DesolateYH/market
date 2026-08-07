package application

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

// Every package-level error sentinel here is echoed straight to the user: the
// HTTP layer maps it to a status and passes err.Error() through as the response
// message. Seven of them were English ("portfolio not found", "recommendation
// conflict") and had been since they were written, so a stale link produced an
// English 404 body in an otherwise Chinese app.
//
// Fixing the seven is not the durable part; the next sentinel will be written in
// English too, because that is what a Go author reaches for. So the rule is
// pinned instead of the instances, by scanning the source — the same approach the
// frontend uses for its primitive rules.
var sentinelPattern = regexp.MustCompile(`(?m)^var (Err\w+) = errors\.New\("([^"]*)"\)`)

func TestUserFacingErrorSentinelsAreWrittenInChinese(t *testing.T) {
	packages := []string{".", "../domain", "../infrastructure/repository"}
	var offenders []string
	scanned := 0

	for _, pkg := range packages {
		entries, err := os.ReadDir(pkg)
		if err != nil {
			t.Fatalf("read %s: %v", pkg, err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			body, err := os.ReadFile(filepath.Join(pkg, name))
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			for _, match := range sentinelPattern.FindAllStringSubmatch(string(body), -1) {
				scanned++
				if !containsHan(match[2]) {
					offenders = append(offenders, filepath.Join(pkg, name)+": "+match[1]+" = "+match[2])
				}
			}
		}
	}

	if scanned < 10 {
		t.Fatalf("expected the scan to find the sentinels, only saw %d — the pattern has drifted", scanned)
	}
	if len(offenders) > 0 {
		t.Fatalf("these error sentinels reach the user as-is and must be written in Chinese:\n  %s",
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
