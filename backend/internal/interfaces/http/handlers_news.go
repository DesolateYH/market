package httpapi

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// maxNewsKeywordLen caps the search text so a pathological pattern can't be
// pushed into the LIKE scan.
const maxNewsKeywordLen = 64

// NewsUseCase serves the global financial-news feed.
type NewsUseCase interface {
	List(ctx context.Context, source, category, keyword string, limit int) ([]domain.NewsItem, error)
	ListRelevantFor(ctx context.Context, userID, portfolioID string, limit int) ([]domain.NewsItem, error)
	Sources() ([]domain.NewsSource, []string)
	RefreshAll(ctx context.Context) (int, []string, error)
}

type NewsHandler struct {
	useCase NewsUseCase
}

func NewNewsHandler(useCase NewsUseCase) NewsHandler {
	return NewsHandler{useCase: useCase}
}

// List returns cached news, optionally filtered by ?source=, ?category= and a
// ?q= keyword matched against the title and summary.
func (h NewsHandler) List(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	keyword := strings.TrimSpace(c.Query("q"))
	if utf8.RuneCountInString(keyword) > maxNewsKeywordLen {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "keyword too long")
		return
	}
	items, err := h.useCase.List(c.Request.Context(), c.Query("source"), c.Query("category"), keyword, limit)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// ListRelevant returns cached news mentioning one of the caller's holdings,
// optionally narrowed to a single portfolio with ?portfolio_id=.
func (h NewsHandler) ListRelevant(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 20)
	items, err := h.useCase.ListRelevantFor(c.Request.Context(), currentUserID(c), c.Query("portfolio_id"), limit)
	if err != nil {
		writeInternalError(c, err)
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
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"fetched": count, "warnings": warnings})
}
