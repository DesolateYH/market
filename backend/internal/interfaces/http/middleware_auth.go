package httpapi

import (
	"context"
	"net/http"
	"strings"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// AuthUseCase 是 HTTP 层依赖的认证用例（由 application.AuthService 实现）。
type AuthUseCase interface {
	Register(ctx context.Context, username, password string) (domain.User, string, error)
	Login(ctx context.Context, username, password string) (domain.User, string, error)
	Authenticate(ctx context.Context, token string) (domain.User, error)
	Logout(ctx context.Context, token string) error
	ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error
}

const (
	ctxUserID   = "auth.userID"
	ctxUserRole = "auth.role"
	ctxUsername = "auth.username"
)

// bearerToken 优先从 Authorization 头取 token；为支持 SSE（EventSource 无法设头），
// 退而从 access_token 查询参数取。
func bearerToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return c.Query("access_token")
}

// RequireAuth 校验会话并把用户身份写入 gin.Context。
func RequireAuth(auth AuthUseCase) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c)
		if token == "" {
			writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing bearer token")
			c.Abort()
			return
		}
		user, err := auth.Authenticate(c.Request.Context(), token)
		if err != nil {
			writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired session")
			c.Abort()
			return
		}
		c.Set(ctxUserID, user.ID)
		c.Set(ctxUserRole, string(user.Role))
		c.Set(ctxUsername, user.Username)
		c.Next()
	}
}

// RequireAdmin 必须在 RequireAuth 之后使用。
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString(ctxUserRole) != string(domain.RoleAdmin) {
			writeError(c, http.StatusForbidden, "FORBIDDEN", "admin role required")
			c.Abort()
			return
		}
		c.Next()
	}
}

func currentUserID(c *gin.Context) string   { return c.GetString(ctxUserID) }
func currentUsername(c *gin.Context) string { return c.GetString(ctxUsername) }
func currentRole(c *gin.Context) string     { return c.GetString(ctxUserRole) }
