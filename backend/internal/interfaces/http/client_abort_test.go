package httpapi

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

/*
A stopped request is not a server fault.

When the reader presses 停止 the browser drops the connection, Go cancels the
request context, and the AI call below it unwinds with context.Canceled. Today
that lands in writeInternalError, which logs

	internal error: POST /api/portfolios/x/ask: context canceled

and then writes a 500 into a socket nobody is holding. The log line reads like
the server broke, on the one path where a healthy server is expected to be
interrupted several times a day.
*/
func TestCanceledRequestIsNotLoggedAsAnInternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/stop", func(c *gin.Context) {
		writeMappedError(c, context.Canceled)
	})

	var logged bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logged)
	defer log.SetOutput(previous)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stop", nil))

	// 499 is nginx's "client closed request". The body reaches nobody — the
	// status is the point, because it is what lands in the access log and is
	// therefore the only evidence on the server that a stop actually stopped
	// something.
	if rec.Code != 499 {
		t.Fatalf("expected 499, got %d", rec.Code)
	}
	if strings.Contains(logged.String(), "internal error") {
		t.Fatalf("a client abort must not be logged as an internal error: %s", logged.String())
	}
	if !strings.Contains(logged.String(), "canceled") {
		t.Fatalf("the abort should still leave a trace, got %q", logged.String())
	}
}

// A wrapped cancel is the normal case: the AI layer decorates it on the way up.
func TestCanceledRequestIsRecognizedThroughAWrap(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/stop", func(c *gin.Context) {
		writeMappedError(c, wrapped{context.Canceled})
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stop", nil))
	if rec.Code != 499 {
		t.Fatalf("expected 499 through a wrap, got %d", rec.Code)
	}
}

type wrapped struct{ err error }

func (w wrapped) Error() string { return "截图识别失败：" + w.err.Error() }
func (w wrapped) Unwrap() error { return w.err }

/*
The one line the whole stop feature rests on.

Everything else about stopping is in the browser; on the server the only thing
that makes it work is that these handlers pass the *request's* context down, so
that a dropped connection unwinds the AI call and kills the ACP subprocess with
it. Swapping in context.Background() compiles, passes every other test, answers
every request correctly — and silently turns 停止 into a button that only hides
the answer while the model keeps running and billing.

Scanned rather than asserted per handler, for the same reason the error-language
rule is scanned: the next AI endpoint will be written the same way, and the rule
is what has to survive, not the three instances of it.
*/
func TestAIHandlersPassTheRequestContext(t *testing.T) {
	// Handlers whose work is a model call the reader can stop.
	files := []string{"handlers_ask.go", "handlers_assistant.go"}
	// A use-case call takes a context as its first argument; these are the ones
	// that must not be detached from the request.
	detached := regexp.MustCompile(`\.(Ask|AskAccount|Turn|TurnWithImage)\(context\.(Background|TODO)\(\)`)

	for _, name := range files {
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if loc := detached.FindString(string(source)); loc != "" {
			t.Fatalf("%s detaches an AI call from the request context (%s): a dropped "+
				"connection would no longer stop the model, and 停止 would only hide the answer",
				name, loc)
		}
		if !strings.Contains(string(source), "c.Request.Context()") {
			t.Fatalf("%s no longer passes the request context anywhere — stopping an "+
				"answer depends entirely on it", name)
		}
	}
}
