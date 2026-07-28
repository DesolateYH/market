package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type NotificationUseCase interface {
	List(ctx context.Context, userID string, unreadOnly bool, limit int) ([]domain.Notification, error)
	UnreadCount(ctx context.Context, userID string) (int, error)
	MarkRead(ctx context.Context, userID, id string) error
	MarkAllRead(ctx context.Context, userID string) error
	Delete(ctx context.Context, userID, id string) error
	DeleteRead(ctx context.Context, userID string) (int64, error)
}

type NotificationHandler struct {
	notifications NotificationUseCase
}

func NewNotificationHandler(n NotificationUseCase) NotificationHandler {
	return NotificationHandler{notifications: n}
}

func (h NotificationHandler) List(c *gin.Context) {
	unreadOnly := c.Query("unread") == "true"
	limit := parseLimit(c.Query("limit"), 50)
	items, err := h.notifications.List(c.Request.Context(), currentUserID(c), unreadOnly, limit)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h NotificationHandler) UnreadCount(c *gin.Context) {
	n, err := h.notifications.UnreadCount(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": n})
}

func (h NotificationHandler) MarkRead(c *gin.Context) {
	if err := h.notifications.MarkRead(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		writeInternalError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h NotificationHandler) MarkAllRead(c *gin.Context) {
	if err := h.notifications.MarkAllRead(c.Request.Context(), currentUserID(c)); err != nil {
		writeInternalError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h NotificationHandler) Delete(c *gin.Context) {
	if err := h.notifications.Delete(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		writeInternalError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// DeleteRead clears the notifications the user has already read. Unread ones
// stay: the point is to empty a cluttered inbox, not to lose something unseen.
func (h NotificationHandler) DeleteRead(c *gin.Context) {
	deleted, err := h.notifications.DeleteRead(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": deleted})
}
