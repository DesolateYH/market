package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type AskUseCase interface {
	Ask(ctx context.Context, userID string, command application.AskCommand) (application.AskResult, error)
}

type AskHandler struct {
	useCase AskUseCase
}

func NewAskHandler(useCase AskUseCase) AskHandler {
	return AskHandler{useCase: useCase}
}

// Ask answers one question about the portfolio from a server-assembled snapshot.
//
// The conversation is carried by the client rather than stored. These are
// one-off explorations — "哪个最危险", "那第二个呢" — and persisting them would
// build a list nobody returns to, with the account-scoping and retention
// questions that come with it.
func (h AskHandler) Ask(c *gin.Context) {
	var command application.AskCommand
	if err := c.ShouldBindJSON(&command); err != nil {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "请求格式不正确")
		return
	}
	command.PortfolioID = c.Param("id")

	result, err := h.useCase.Ask(c.Request.Context(), currentUserID(c), command)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeError(c, http.StatusNotFound, "NOT_FOUND", "组合不存在")
		case errors.Is(err, domain.ErrInvalidPortfolio), errors.Is(err, domain.ErrInvalidAIConfig):
			writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
		default:
			writeInternalError(c, err)
		}
		return
	}
	c.JSON(http.StatusOK, result)
}
