package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type errorResponse struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func writeError(c *gin.Context, status int, code string, message string) {
	c.JSON(status, errorResponse{
		Code:    code,
		Message: message,
	})
}

// writeBindError answers a body the server could not decode at all. The
// decoder's own message names the Go struct field and its type
// ("json: cannot unmarshal string into Go struct field
// portfolioPayload.cash_amount of type float64") — English, and a description of
// the server rather than of anything the caller can act on. The detail goes to
// the log; the caller gets told the request was malformed.
//
// Domain validation errors are a different thing and still pass through: those
// name the field and the limit and are written to be read.
func writeBindError(c *gin.Context, err error) {
	log.Printf("bad request body: %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "请求内容格式不正确，请检查后重试")
}

// statusClientClosedRequest is nginx's 499. Go has no constant for it because
// it is not in the RFCs — it exists because a status still has to be recorded
// for a request whose client is gone, and 499 is what every log-reader in front
// of this service already understands.
const statusClientClosedRequest = 499

// writeCanceled answers a request the client abandoned, and reports whether it
// did.
//
// Pressing 停止 in the browser drops the connection; Go cancels the request
// context; the AI call unwinds with context.Canceled and the ACP subprocess is
// killed with it. That is the feature working, not the server failing — but
// without this it arrived as `internal error: ... context canceled` in the log
// and a 500 written into a socket nobody holds. On the one path where a healthy
// server is expected to be interrupted several times a day, that reads as a
// fault every time.
//
// The body reaches nobody. The status is the point: it is what lands in the
// access log, and therefore the only evidence on this side that a stop actually
// stopped something.
func writeCanceled(c *gin.Context, err error) bool {
	if !errors.Is(err, context.Canceled) {
		return false
	}
	log.Printf("canceled by client: %s %s", c.Request.Method, c.Request.URL.Path)
	writeError(c, statusClientClosedRequest, "CLIENT_CLOSED_REQUEST", "请求已停止")
	return true
}

// writeInternalError logs the real error server-side and returns a generic
// message so internal details (SQL text, driver errors) never reach the client.
func writeInternalError(c *gin.Context, err error) {
	// Checked here rather than at each call site: every default branch in this
	// package funnels through one of these two, so this is the narrowest place
	// that covers all of them — and a new endpoint gets it without knowing.
	if writeCanceled(c, err) {
		return
	}
	log.Printf("internal error: %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "服务器内部错误，请稍后重试")
}

func writeMappedError(c *gin.Context, err error) {
	if writeCanceled(c, err) {
		return
	}
	switch {
	case errors.Is(err, domain.ErrInvalidHolding), errors.Is(err, domain.ErrInvalidAIConfig), errors.Is(err, domain.ErrInvalidSourceConfig):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, domain.ErrUnrecognizedCode):
		// The caller's own input, and the message already explains what a valid
		// code looks like — pass it through, as a 400 rather than a 502.
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		// Whatever a third-party API wrote back ("Yahoo Finance returned status
		// 502", a JSON parse failure) is English, technical, and none of the
		// user's business. Log it, tell them their input was fine.
		log.Printf("upstream error: %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		writeError(c, http.StatusBadGateway, "UPSTREAM_ERROR", "行情数据源暂时不可用，请稍后重试")
	}
}
