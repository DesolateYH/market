package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

// LoginEventReader 由 repository.LoginEventRepository 实现。
type LoginEventReader interface {
	List(ctx context.Context, f repository.LoginEventFilter) ([]repository.LoginEventRow, int, error)
}

type LoginEventHandler struct {
	reader LoginEventReader
}

func NewLoginEventHandler(reader LoginEventReader) LoginEventHandler {
	return LoginEventHandler{reader: reader}
}

type loginEventResponse struct {
	ID        string  `json:"id"`
	UserID    *string `json:"userId"`
	UserName  *string `json:"userName"`
	EventType string  `json:"eventType"`
	IP        string  `json:"ip"`
	UserAgent string  `json:"userAgent"`
	CreatedAt string  `json:"createdAt"`
}

func (h LoginEventHandler) List(c *gin.Context) {
	f := repository.LoginEventFilter{
		Limit:  atoiDefault(c.Query("limit"), 50),
		Offset: atoiDefault(c.Query("offset"), 0),
	}
	if v := c.Query("user_id"); v != "" {
		f.UserID = &v
	}
	if c.Query("only_failures") == "true" {
		f.OnlyFailures = true
	}
	if t, ok := parseUnixOrRFC3339(c.Query("from")); ok {
		f.From = &t
	}
	if t, ok := parseUnixOrRFC3339(c.Query("to")); ok {
		f.To = &t
	}

	rows, total, err := h.reader.List(c.Request.Context(), f)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	items := make([]loginEventResponse, 0, len(rows))
	for _, row := range rows {
		resp := loginEventResponse{
			ID:        row.Event.ID,
			UserName:  row.UserName,
			EventType: string(row.Event.EventType),
			IP:        row.Event.IP,
			UserAgent: row.Event.UserAgent,
			CreatedAt: row.Event.CreatedAt.UTC().Format(time.RFC3339),
		}
		if row.Event.UserID != "" {
			uid := row.Event.UserID
			resp.UserID = &uid
		}
		items = append(items, resp)
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// parseUnixOrRFC3339 接受 Unix 秒或 RFC3339 字符串。
func parseUnixOrRFC3339(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.Unix(n, 0).UTC(), true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}
