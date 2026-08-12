package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type LookThroughUseCase interface {
	LookThrough(ctx context.Context, userID, portfolioID string) (domain.LookThroughResult, error)
}

type LookThroughHandler struct {
	useCase LookThroughUseCase
}

func NewLookThroughHandler(useCase LookThroughUseCase) LookThroughHandler {
	return LookThroughHandler{useCase: useCase}
}

// Get resolves the portfolio's funds down to the stocks underneath them.
//
// A portfolio nothing could be seen through still answers 200: the response
// carries the uncovered funds and their reasons, and that is the answer. An
// error here would read as "the feature is broken" when the truth is "these
// three funds do not disclose".
func (h LookThroughHandler) Get(c *gin.Context) {
	result, err := h.useCase.LookThrough(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(c, http.StatusNotFound, "NOT_FOUND", "组合不存在")
			return
		}
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
