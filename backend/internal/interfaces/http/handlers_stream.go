package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// sseStream writes Server-Sent Events to the response. Events are written and
// flushed on the request goroutine, so no synchronization is needed.
type sseStream struct {
	c *gin.Context
}

func newSSEStream(c *gin.Context) sseStream {
	header := c.Writer.Header()
	header.Set("Content-Type", "text/event-stream; charset=utf-8")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	// Prevent proxies (nginx, vite dev server) from buffering the stream.
	header.Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)
	c.Writer.Flush()
	return sseStream{c: c}
}

func (s sseStream) send(event string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	fmt.Fprintf(s.c.Writer, "event: %s\ndata: %s\n\n", event, data)
	s.c.Writer.Flush()
}

// sendError emits a terminal error event; the HTTP status is already 200 by
// the time the stream is open, so errors travel in-band.
func (s sseStream) sendError(err error) {
	code := "UPSTREAM_ERROR"
	switch {
	case errors.Is(err, domain.ErrInvalidHolding),
		errors.Is(err, domain.ErrInvalidAIConfig),
		errors.Is(err, domain.ErrInvalidSourceConfig),
		errors.Is(err, domain.ErrInvalidPortfolio):
		code = "VALIDATION_ERROR"
	}
	s.send("error", errorResponse{Code: code, Message: err.Error()})
}
