package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type RebalanceScoreUseCase interface {
	Scorecard(ctx context.Context, userID string, args application.RebalanceScorecardArgs) (application.RebalanceScorecardResult, error)
}

type RebalanceScoreHandler struct {
	useCase RebalanceScoreUseCase
}

func NewRebalanceScoreHandler(useCase RebalanceScoreUseCase) RebalanceScoreHandler {
	return RebalanceScoreHandler{useCase: useCase}
}

// Scorecard settles every rebalance target in the window against what the price
// did.
//
// Both parameters are refused rather than repaired when they are nonsense: the
// window and the horizon are part of what the answer means, and quietly
// answering a different question is worse than refusing this one.
func (h RebalanceScoreHandler) Scorecard(c *gin.Context) {
	windowDays, err := optionalPositiveInt(c.Query("days"))
	if err != nil {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "days 需为正整数")
		return
	}
	horizonDays, err := optionalPositiveInt(c.Query("horizon"))
	if err != nil {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "horizon 需为正整数")
		return
	}
	result, err := h.useCase.Scorecard(c.Request.Context(), currentUserID(c), application.RebalanceScorecardArgs{
		WindowDays: windowDays, HorizonDays: horizonDays,
	})
	if err != nil {
		if errors.Is(err, domain.ErrInvalidBacktest) {
			writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
			return
		}
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
