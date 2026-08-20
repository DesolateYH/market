package httpapi

import (
	"context"
	"net/http"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// AuthUseCase 是 HTTP 层依赖的认证用例（由 application.AuthService 实现）。
type AuthUseCase interface {
	Login(ctx context.Context, passphrase string, meta application.LoginContext) (domain.User, string, error)
	Authenticate(ctx context.Context, token string) (domain.User, error)
	Logout(ctx context.Context, token string, meta application.LoginContext) error
	ChangePassphrase(ctx context.Context, userID, oldPassphrase, newPassphrase string) error
}

const (
	ctxUserID   = "auth.userID"
	ctxUserRole = "auth.role"
	ctxName     = "auth.name"
	// ctxViaTicket marks a request authorized by a short-lived stream ticket rather
	// than by a session. Such a request may read its own data; it may not act as an
	// administrator, because a ticket travels in URLs and therefore in logs.
	ctxViaTicket = "auth.viaTicket"
)

// bearerToken 只从 Authorization 头取会话 token。
//
// 不再接受 access_token 查询参数：nginx 默认把完整请求行写进 access log，所以每次
// 下载/SSE 都会在明文日志里留下一个 30 天有效的会话凭据。无法设请求头的场景
// （<a download>、EventSource）改用 ticket 查询参数，见 ticketUserID。
func bearerToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return ""
}

// TicketVerifier resolves a short-lived stream ticket to its account
// (application.StreamTickets).
type TicketVerifier interface {
	Verify(ticket string) (string, error)
}

// RequireAuth 校验会话并把用户身份写入 gin.Context。
func RequireAuth(auth AuthUseCase, tickets TicketVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c)
		if token == "" {
			// No header: the request may be a browser download or an EventSource,
			// neither of which can set one. Those carry a ticket instead.
			if userID, ok := ticketUserID(c, tickets); ok {
				c.Set(ctxUserID, userID)
				c.Set(ctxViaTicket, true)
				c.Next()
				return
			}
			writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录")
			c.Abort()
			return
		}
		user, err := auth.Authenticate(c.Request.Context(), token)
		if err != nil {
			writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "登录已失效，请重新登录")
			c.Abort()
			return
		}
		c.Set(ctxUserID, user.ID)
		c.Set(ctxUserRole, string(user.Role))
		c.Set(ctxName, user.Name)
		c.Next()
	}
}

// ticketUserID resolves a ticket from the query string.
//
// The parameter is named `ticket` rather than reusing `access_token`, so a leaked URL
// is visibly not a session token and an old client cannot accidentally keep working
// by sending the real one.
func ticketUserID(c *gin.Context, tickets TicketVerifier) (string, bool) {
	if tickets == nil {
		return "", false
	}
	raw := c.Query("ticket")
	if raw == "" {
		return "", false
	}
	userID, err := tickets.Verify(raw)
	if err != nil {
		return "", false
	}
	return userID, true
}

// RequireAdmin 必须在 RequireAuth 之后使用。
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		// A ticket is a URL-borne credential with no role attached. Refusing it here
		// means a ticket recovered from a log cannot be used to administer anything,
		// whatever it could otherwise read.
		if c.GetBool(ctxViaTicket) {
			writeError(c, http.StatusForbidden, "FORBIDDEN", "该操作需要重新登录后进行")
			c.Abort()
			return
		}
		if c.GetString(ctxUserRole) != string(domain.RoleAdmin) {
			writeError(c, http.StatusForbidden, "FORBIDDEN", "该操作需要管理员权限")
			c.Abort()
			return
		}
		c.Next()
	}
}

func currentUserID(c *gin.Context) string { return c.GetString(ctxUserID) }
func currentName(c *gin.Context) string   { return c.GetString(ctxName) }
func currentRole(c *gin.Context) string   { return c.GetString(ctxUserRole) }
