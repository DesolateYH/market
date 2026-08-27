package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// ndjsonLines splits a recorded body into the JSON objects it carried.
func ndjsonLines(t *testing.T, body string) []map[string]any {
	t.Helper()
	out := []map[string]any{}
	for _, line := range strings.Split(strings.TrimRight(body, "\n"), "\n") {
		if line == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("line %q is not JSON: %v", line, err)
		}
		out = append(out, obj)
	}
	return out
}

func recordingStream(t *testing.T) (*ndjsonStream, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/x", nil)
	return newNDJSONStream(c), rec
}

func TestNDJSONStreamWritesDeltasThenDone(t *testing.T) {
	stream, rec := recordingStream(t)
	stream.Delta("甲")
	stream.Delta("乙")
	stream.Done(map[string]any{"answer": "甲乙"})

	lines := ndjsonLines(t, rec.Body.String())
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3: %q", len(lines), rec.Body.String())
	}
	if lines[0]["type"] != "delta" || lines[0]["text"] != "甲" {
		t.Fatalf("line 0 = %v", lines[0])
	}
	if lines[1]["type"] != "delta" || lines[1]["text"] != "乙" {
		t.Fatalf("line 1 = %v", lines[1])
	}
	if lines[2]["type"] != "done" {
		t.Fatalf("line 2 = %v", lines[2])
	}
	result, ok := lines[2]["result"].(map[string]any)
	if !ok || result["answer"] != "甲乙" {
		t.Fatalf("done must carry the whole result object, got %v", lines[2]["result"])
	}
}

// nginx buffers proxied responses by default, which would hold every line until
// the end and turn this feature into an expensive no-op. It honours this header
// per response, which is why the header is here and not in nginx.conf — the
// deploy flow does not sync deploy/, so a config change there silently diverges.
func TestNDJSONStreamSetsTheHeadersProxiesNeed(t *testing.T) {
	stream, rec := recordingStream(t)
	stream.Delta("甲")

	if got := rec.Header().Get("Content-Type"); got != "application/x-ndjson" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("X-Accel-Buffering = %q, want no", got)
	}
}

/*
Nothing is written until there is something to stream.

A status code can only be sent once, before the body. Every failure that lands
before the model has written a word — bad config, missing portfolio, an agent
that will not launch, a stall with no output yet — therefore keeps its real
4xx/5xx and the ordinary error body. This is the entire basis for that, so it is
asserted directly.
*/
func TestNDJSONStreamStaysUncommittedUntilTheFirstDelta(t *testing.T) {
	stream, rec := recordingStream(t)

	if stream.Started() {
		t.Fatal("a fresh stream must not have committed the response")
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("body already has %q", rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "" {
		t.Fatalf("Content-Type already set to %q", got)
	}
}

// An empty delta is not something to stream. Committing on one would forfeit the
// real status code for a later failure while showing the reader nothing.
func TestNDJSONStreamSkipsEmptyDeltas(t *testing.T) {
	stream, rec := recordingStream(t)
	stream.Delta("")

	if stream.Started() || rec.Body.Len() != 0 {
		t.Fatalf("an empty delta committed the response: started=%v body=%q", stream.Started(), rec.Body.String())
	}
}

// A successful turn with nothing to stream — a proposal intent, or a provider
// that returned empty text — still answers in NDJSON, so the client has one
// format to parse.
func TestNDJSONStreamDoneWithoutAnyDeltaStillWritesNDJSON(t *testing.T) {
	stream, rec := recordingStream(t)
	stream.Done(map[string]any{"reply": "好了"})

	lines := ndjsonLines(t, rec.Body.String())
	if len(lines) != 1 || lines[0]["type"] != "done" {
		t.Fatalf("got %q, want exactly one done line", rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/x-ndjson" {
		t.Fatalf("Content-Type = %q", got)
	}
}

// Once text is on the wire the status is already 200, so a failure can only be
// reported in-band.
func TestNDJSONStreamFailAfterADeltaIsReportedInBand(t *testing.T) {
	stream, rec := recordingStream(t)
	stream.Delta("已经写了一半")
	stream.Fail("INTERNAL_ERROR", "上游断了")

	lines := ndjsonLines(t, rec.Body.String())
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2: %q", len(lines), rec.Body.String())
	}
	last := lines[1]
	if last["type"] != "error" || last["code"] != "INTERNAL_ERROR" || last["message"] != "上游断了" {
		t.Fatalf("last line = %v", last)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 — the header was already sent", rec.Code)
	}
}
