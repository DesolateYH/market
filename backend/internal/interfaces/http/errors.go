package httpapi

import (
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

// writeInternalError logs the real error server-side and returns a generic
// message so internal details (SQL text, driver errors) never reach the client.
func writeInternalError(c *gin.Context, err error) {
	log.Printf("internal error: %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "服务器内部错误，请稍后重试")
}

func writeMappedError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidHolding), errors.Is(err, domain.ErrInvalidAIConfig), errors.Is(err, domain.ErrInvalidSourceConfig):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeError(c, http.StatusBadGateway, "UPSTREAM_ERROR", err.Error())
	}
}
