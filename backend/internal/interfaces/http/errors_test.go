package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"market-backend/internal/domain"
)

func TestWriteInternalErrorHidesInternalDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/whatever", nil)

	writeInternalError(c, errors.New("sql: secret table detail"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "secret") {
		t.Fatalf("internal error detail leaked to client: %s", body)
	}
	if !strings.Contains(body, "INTERNAL_ERROR") {
		t.Fatalf("expected INTERNAL_ERROR code in body, got %s", body)
	}
	if !strings.Contains(body, "服务器内部错误") {
		t.Fatalf("expected generic message in body, got %s", body)
	}
}

func testContext() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/assets/quote", nil)
	return c, rec
}

// The 502 branch used to hand the upstream's own error text to the browser:
// English, technical, and occasionally quoting whatever a third-party API
// wrote back. The user needs to know their own input was fine and to try
// again; the detail belongs in the log.
func TestUpstreamFailuresGetAReadableMessage(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"yahoo status", errors.New("Yahoo Finance returned status 502"), "行情数据源"},
		{"tushare error", errors.New("TuShare API returned error: token expired"), "行情数据源"},
		{"parse failure", errors.New("EastMoney response parse failed: unexpected end of JSON input"), "行情数据源"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := testContext()
			writeMappedError(c, tc.err)

			if rec.Code != http.StatusBadGateway {
				t.Fatalf("status = %d, want 502", rec.Code)
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.want) {
				t.Fatalf("body = %s, want it to mention %q", body, tc.want)
			}
			if strings.Contains(body, "Yahoo") || strings.Contains(body, "TuShare") || strings.Contains(body, "JSON") {
				t.Fatalf("upstream internals leaked to the client: %s", body)
			}
		})
	}
}

// An unrecognised code is the caller's mistake and already reads well in
// Chinese — that one must survive intact, and as a 400.
func TestAnUnrecognisedCodeKeepsItsOwnMessage(t *testing.T) {
	c, rec := testContext()
	writeMappedError(c, fmt.Errorf("%w: 未找到标的 \"BOGUS\"（请确认代码是否正确）", domain.ErrUnrecognizedCode))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 — a bad code is not an upstream failure", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "请确认代码是否正确") {
		t.Fatalf("the specific guidance was lost: %s", body)
	}
	// The sentinel's own text is prefixed onto every wrapped message, so an
	// English sentinel leaks into a Chinese sentence the user reads.
	if strings.Contains(body, "unrecognized code") {
		t.Fatalf("the English sentinel text reached the user: %s", body)
	}
}
