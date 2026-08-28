package httpapi

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
)

/*
ndjsonStream writes one JSON object per line and flushes each, so the reader has
it now rather than at the end.

Two properties carry the design.

It stays uncommitted until the first line. A status code can only be sent once,
before the body, so every failure that lands before the model has written a word
— invalid config, a portfolio that does not exist, an agent that will not launch,
a stall with no output yet — keeps its real 4xx/5xx and the ordinary error body,
and the handler's existing error taxonomy needs no changes. Only a failure after
text is already on the wire has to be reported in-band.

The last line carries the same object the non-streaming endpoint returns. That is
what lets the client's success path stay as it was, and it means a proxy that
buffers the whole response degrades to the old behaviour — every line arrives at
once, the client reads `done`, nothing breaks.
*/
type ndjsonStream struct {
	c *gin.Context
	// mu guards started and the writer. Deltas arrive on the ACP SDK's reader
	// goroutine while the handler goroutine writes the final line; they do not
	// overlap in practice, but nothing in the types says so.
	mu      sync.Mutex
	started bool
}

func newNDJSONStream(c *gin.Context) *ndjsonStream {
	return &ndjsonStream{c: c}
}

// Delta writes one piece of answer text. Empty text is not a piece: committing on
// it would forfeit the real status code for a later failure and show the reader
// nothing in exchange.
func (s *ndjsonStream) Delta(text string) {
	if text == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeLocked(map[string]any{"type": "delta", "text": text})
}

// Thought writes one piece of the model's reasoning, on a wire type distinct
// from Delta so the reader can render it separately from the answer (or ignore
// it) rather than having it interleaved into the answer text.
func (s *ndjsonStream) Thought(text string) {
	if text == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeLocked(map[string]any{"type": "thought", "text": text})
}

// Done writes the final line, committing the stream if no delta ever arrived.
func (s *ndjsonStream) Done(result any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeLocked(map[string]any{"type": "done", "result": result})
}

// Fail reports a failure that arrived too late for a status code.
func (s *ndjsonStream) Fail(code, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeLocked(map[string]any{"type": "error", "code": code, "message": message})
}

// Started reports whether the response has been committed. Handlers branch on it
// to choose between a real status code and an in-band error.
func (s *ndjsonStream) Started() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

func (s *ndjsonStream) writeLocked(payload map[string]any) {
	if !s.started {
		s.started = true
		s.c.Header("Content-Type", "application/x-ndjson")
		// nginx buffers a proxied response by default, which would hold every line
		// until the end and make this an expensive no-op. It honours this header per
		// response — which is why it lives here rather than in nginx.conf, whose
		// directory the deploy flow does not sync.
		s.c.Header("X-Accel-Buffering", "no")
		s.c.Status(http.StatusOK)
	}
	line, err := json.Marshal(payload)
	if err != nil {
		// Only reachable if a result object contains something unmarshalable, which
		// would be a bug in the payload rather than in the transport. The reader
		// sees a short stream; the log says why.
		log.Printf("ndjson: cannot marshal %v line: %v", payload["type"], err)
		return
	}
	if _, err := s.c.Writer.Write(append(line, '\n')); err != nil {
		// A reader that went away mid-stream. The request context is already
		// cancelled by then and the model call is unwinding; nothing to add.
		return
	}
	s.c.Writer.Flush()
}
