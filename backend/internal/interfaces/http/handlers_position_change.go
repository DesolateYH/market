package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"

	"github.com/gin-gonic/gin"
)

type PositionChangeUseCase interface {
	Changes(ctx context.Context, userID, portfolioID, rng string) (application.PositionChangesView, error)
}

type PositionChangeHandler struct {
	useCase PositionChangeUseCase
}

func NewPositionChangeHandler(useCase PositionChangeUseCase) PositionChangeHandler {
	return PositionChangeHandler{useCase: useCase}
}

// Changes answers GET /portfolios/:id/changes?range=30d.
//
// An unknown range falls through to the whole history rather than 400: unlike the
// backtest horizon, the window here does not change what the numbers mean, only
// how far back they reach — and the response states the dates it actually
// compared, so a caller can always see what it got.
func (h PositionChangeHandler) Changes(c *gin.Context) {
	view, err := h.useCase.Changes(c.Request.Context(), currentUserID(c), c.Param("id"), c.Query("range"))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}
