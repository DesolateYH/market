package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// TicketIssuer mints a short-lived credential for one account
// (application.StreamTickets).
type TicketIssuer interface {
	Issue(userID string) (string, time.Time)
}

type StreamTicketHandler struct{ tickets TicketIssuer }

func NewStreamTicketHandler(tickets TicketIssuer) StreamTicketHandler {
	return StreamTicketHandler{tickets: tickets}
}

// Issue hands out a ticket for the signed-in account.
//
// It exists so a download link or an EventSource URL never has to carry the session
// token. nginx logs the full request line, so anything in a query string ends up in a
// plaintext file — a ticket found there is worth two minutes and nothing else.
//
// A POST because it creates a credential; that also keeps it out of any cache.
func (h StreamTicketHandler) Issue(c *gin.Context) {
	if h.tickets == nil {
		writeError(c, http.StatusServiceUnavailable, "UNAVAILABLE", "本服务未启用下载凭据")
		return
	}
	// Never issued off a ticket: that would let a ticket recovered from a log renew
	// itself indefinitely, which is the entire thing the short life prevents.
	if c.GetBool(ctxViaTicket) {
		writeError(c, http.StatusForbidden, "FORBIDDEN", "请重新登录后再试")
		return
	}
	ticket, expires := h.tickets.Issue(currentUserID(c))
	c.JSON(http.StatusOK, gin.H{
		"ticket":     ticket,
		"expires_at": expires.UTC().Format(time.RFC3339),
	})
}
