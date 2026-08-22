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
// The optional fmt.Sprintf is what keeps the rule from being sidestepped by the
// most natural way to name the offending value in a message. Without it, a
// message assembled by a formatter is simply not scanned, so the rule would
// silently stop covering the branches most likely to need wording.
var writeErrorPattern = regexp.MustCompile(`writeError\(c, [^,]+, "[A-Z_]+", (?:fmt\.Sprintf\()?"([^"]*)"`)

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

// The gap the rule above deliberately leaves open, closed from the other side.
//
// err.Error() is exempt there, and rightly: it forwards a domain sentinel, and
// those are covered by the sibling rule in the application layer. But a JSON
// decoder failure is not a sentinel, and its own text names a Go struct field
// and its type
//
//	json: cannot unmarshal string into Go struct field
//	portfolioPayload.cash_amount of type float64
//
// which is English, and a description of the server rather than of anything the
// caller can act on. writeBindError exists for exactly this — it logs the detail
// and answers with a sentence — and its doc comment says so, but the screenshot
// import's text endpoint passed err.Error() through anyway, which is how the
// exemption turned into a hole.
func TestBindFailuresGoThroughWriteBindError(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	bindCall := regexp.MustCompile(`ShouldBind\w*\(`)
	var offenders []string
	checked := 0

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		body := string(raw)
		for _, loc := range bindCall.FindAllStringIndex(body, -1) {
			checked++
			// A bind failure is handled in the few lines right after the call;
			// past that and we are into unrelated code.
			end := loc[1] + 240
			if end > len(body) {
				end = len(body)
			}
			window := body[loc[1]:end]
			cut := strings.Index(window, "writeBindError")
			passthrough := strings.Index(window, "err.Error()")
			if passthrough >= 0 && (cut < 0 || passthrough < cut) {
				offenders = append(offenders, name)
			}
		}
	}

	if checked < 10 {
		t.Fatalf("expected to find the bind calls, only saw %d — the pattern has drifted", checked)
	}
	if len(offenders) > 0 {
		t.Fatalf("these hand the JSON decoder's own English to the user; call writeBindError instead:\n  %s",
			strings.Join(offenders, "\n  "))
	}
}
