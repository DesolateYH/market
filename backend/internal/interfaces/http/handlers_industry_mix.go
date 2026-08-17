package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type IndustryMixUseCase interface {
	IndustryMix(ctx context.Context, userID, portfolioID string) (domain.IndustryMix, error)
}

type IndustryMixHandler struct {
	useCase IndustryMixUseCase
}

func NewIndustryMixHandler(useCase IndustryMixUseCase) IndustryMixHandler {
	return IndustryMixHandler{useCase: useCase}
}

// Get answers where the portfolio's money sits by industry.
//
// Like the look-through it is built on, a portfolio nothing could be classified
// in still answers 200: the uncategorised lines and their reasons are the answer.
func (h IndustryMixHandler) Get(c *gin.Context) {
	mix, err := h.useCase.IndustryMix(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(c, http.StatusNotFound, "NOT_FOUND", "组合不存在")
			return
		}
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, mix)
}
