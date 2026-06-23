package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type WatchlistUseCase interface {
	Create(ctx context.Context, userID string, cmd application.WatchlistCommand) (string, error)
	Get(ctx context.Context, userID, id string) (domain.Watchlist, error)
	List(ctx context.Context, userID string) ([]domain.Watchlist, error)
	Update(ctx context.Context, userID, id string, cmd application.WatchlistCommand) error
	Delete(ctx context.Context, userID, id string) error
}

type WatchlistHandler struct {
	watchlists WatchlistUseCase
}

func NewWatchlistHandler(w WatchlistUseCase) WatchlistHandler {
	return WatchlistHandler{watchlists: w}
}

type watchlistItemPayload struct {
	Code string `json:"code"`
	Note string `json:"note"`
}

type watchlistPayload struct {
	Name  string                 `json:"name"`
	Items []watchlistItemPayload `json:"items"`
}

func toDomainItems(in []watchlistItemPayload) []domain.WatchlistItem {
	out := make([]domain.WatchlistItem, 0, len(in))
	for _, it := range in {
		out = append(out, domain.WatchlistItem{Code: it.Code, Note: it.Note})
	}
	return out
}

func (h WatchlistHandler) List(c *gin.Context) {
	items, err := h.watchlists.List(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h WatchlistHandler) Create(c *gin.Context) {
	var req watchlistPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	id, err := h.watchlists.Create(c.Request.Context(), currentUserID(c), application.WatchlistCommand{
		Name: req.Name, Items: toDomainItems(req.Items),
	})
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h WatchlistHandler) Get(c *gin.Context) {
	w, err := h.watchlists.Get(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, w)
}

func (h WatchlistHandler) Update(c *gin.Context) {
	var req watchlistPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	err := h.watchlists.Update(c.Request.Context(), currentUserID(c), c.Param("id"), application.WatchlistCommand{
		Name: req.Name, Items: toDomainItems(req.Items),
	})
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h WatchlistHandler) Delete(c *gin.Context) {
	if err := h.watchlists.Delete(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
