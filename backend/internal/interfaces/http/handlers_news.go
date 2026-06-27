package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// NewsUseCase serves the global financial-news feed.
type NewsUseCase interface {
	List(ctx context.Context, source, category string, limit int) ([]domain.NewsItem, error)
	Sources() ([]domain.NewsSource, []string)
	RefreshAll(ctx context.Context) (int, []string, error)
}

type NewsHandler struct {
	useCase NewsUseCase
}

func NewNewsHandler(useCase NewsUseCase) NewsHandler {
	return NewsHandler{useCase: useCase}
}

// List returns cached news, optionally filtered by ?source= and ?category=.
func (h NewsHandler) List(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	items, err := h.useCase.List(c.Request.Context(), c.Query("source"), c.Query("category"), limit)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// Sources returns the source + category filter options.
func (h NewsHandler) Sources(c *gin.Context) {
	sources, categories := h.useCase.Sources()
	c.JSON(http.StatusOK, gin.H{"sources": sources, "categories": categories})
}

// Refresh triggers an immediate fetch (admin-only). Useful for manual refresh
// and first-run seeding without waiting for the background ticker.
func (h NewsHandler) Refresh(c *gin.Context) {
	count, warnings, err := h.useCase.RefreshAll(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"fetched": count, "warnings": warnings})
}
