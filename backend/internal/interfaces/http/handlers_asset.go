package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"

	"github.com/gin-gonic/gin"
)

type AssetDetailUseCase interface {
	Detail(ctx context.Context, userID, code string) (application.AssetDetail, error)
}

type AssetDetailHandler struct {
	useCase AssetDetailUseCase
}

func NewAssetDetailHandler(useCase AssetDetailUseCase) AssetDetailHandler {
	return AssetDetailHandler{useCase: useCase}
}

// Detail gathers what the app knows about one code.
//
// A code nobody holds still answers 200 with empty sections. "You do not hold
// this" is the answer to that question, not a 404 — the page is reachable from
// the watchlist and from a recommendation, neither of which implies a position.
func (h AssetDetailHandler) Detail(c *gin.Context) {
	code := c.Param("code")
	if code == "" {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "请提供代码")
		return
	}
	detail, err := h.useCase.Detail(c.Request.Context(), currentUserID(c), code)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}
