package httpapi

import (
	"errors"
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

func writeMappedError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidHolding), errors.Is(err, domain.ErrInvalidAIConfig), errors.Is(err, domain.ErrInvalidSourceConfig):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeError(c, http.StatusBadGateway, "UPSTREAM_ERROR", err.Error())
	}
}
