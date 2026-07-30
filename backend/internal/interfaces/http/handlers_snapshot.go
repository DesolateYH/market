package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

// SnapshotUseCase records today's value for one portfolio on demand.
type SnapshotUseCase interface {
	RecordPortfolio(ctx context.Context, userID, portfolioID string) (repository.PortfolioSnapshot, error)
}

type SnapshotHandler struct {
	snapshots SnapshotUseCase
}

func NewSnapshotHandler(s SnapshotUseCase) SnapshotHandler { return SnapshotHandler{snapshots: s} }

// Record writes (or corrects) today's value point. The background sweep only
// ticks hourly, so after editing holdings the curve would otherwise lag behind
// the book by up to an hour with no way to ask for it sooner.
func (h SnapshotHandler) Record(c *gin.Context) {
	snapshot, err := h.snapshots.RecordPortfolio(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(c, http.StatusNotFound, "NOT_FOUND", "组合不存在")
			return
		}
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"trade_date":  snapshot.TradeDate,
		"total_value": snapshot.TotalValue,
	})
}
