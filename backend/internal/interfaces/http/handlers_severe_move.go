package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type SevereMoveUseCase interface {
	Board(ctx context.Context) (domain.SevereMoveBoard, error)
}

type SevereMoveHandler struct {
	useCase SevereMoveUseCase
}

func NewSevereMoveHandler(useCase SevereMoveUseCase) SevereMoveHandler {
	return SevereMoveHandler{useCase: useCase}
}

// Board answers the 卡异动看板. An upstream failure is a 502, never an empty
// board: an empty board reads as "nothing is near the line today".
func (h SevereMoveHandler) Board(c *gin.Context) {
	board, err := h.useCase.Board(c.Request.Context())
	if err != nil {
		if writeCanceled(c, err) {
			return
		}
		writeError(c, http.StatusBadGateway, "UPSTREAM_ERROR", "行情没取到，卡异动看板暂时算不出来："+err.Error())
		return
	}
	c.JSON(http.StatusOK, board)
}
