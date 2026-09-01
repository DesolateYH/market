package application

import (
	"io/fs"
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
	// The walk descends: the scan used to read each root with os.ReadDir and skip
	// entries where IsDir(), so internal/application/task was never looked at, and
	// every English sentinel left in the repo had collected there — two of them
	// reaching the user verbatim through writeError(..., err.Error()).
	roots := []string{".", "../domain", "../infrastructure/repository"}
	var offenders []string
	scanned := 0

	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, match := range sentinelPattern.FindAllStringSubmatch(string(body), -1) {
				scanned++
				if !containsHan(match[2]) {
					offenders = append(offenders, path+": "+match[1]+" = "+match[2])
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}

	// The three root directories hold 30 sentinels between them and the subpackage
	// holds the rest, so a threshold above 30 is what makes the count fail if the
	// walk ever stops descending again — which is the way this rule broke before.
	if scanned < 32 {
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
