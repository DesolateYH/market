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

// askStreamUseCase is the optional streaming half of AskUseCase.
//
// Asserted rather than added to the interface: a use case that answers all at
// once must keep working, which is also what makes the backend and the frontend
// independently deployable — an old client reading a plain JSON body and a new
// one reading NDJSON both get a correct answer.
type askStreamUseCase interface {
	AskStream(ctx context.Context, userID string, command application.AskCommand,
		onDelta func(string)) (application.AskResult, error)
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

	streamer, ok := h.useCase.(askStreamUseCase)
	if !ok {
		result, err := h.useCase.Ask(c.Request.Context(), currentUserID(c), command)
		if err != nil {
			h.writeAskError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
		return
	}

	stream := newNDJSONStream(c)
	result, err := streamer.AskStream(c.Request.Context(), currentUserID(c), command, stream.Delta)
	if err != nil {
		// Nothing on the wire yet means the status code is still ours to choose, so
		// the failure keeps its real one and the ordinary error body.
		if !stream.Started() {
			h.writeAskError(c, err)
			return
		}
		stream.Fail("INTERNAL_ERROR", "回答中断了，请重试")
		return
	}
	stream.Done(result)
}

func (h AskHandler) writeAskError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "组合不存在")
	case errors.Is(err, domain.ErrInvalidPortfolio), errors.Is(err, domain.ErrInvalidAIConfig):
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
	default:
		writeInternalError(c, err)
	}
}
