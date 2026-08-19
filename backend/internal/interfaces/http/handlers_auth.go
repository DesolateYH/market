package httpapi

import (
	"errors"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// clientMeta 从请求提取审计元数据：IP 交给 gin 按可信代理网段解析
// （见 trustedProxyCIDRs），X-Forwarded-For 首段是调用方可伪造的，不能直接用。
func clientMeta(c *gin.Context) application.LoginContext {
	return application.LoginContext{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}
}

type AuthHandler struct {
	useCase AuthUseCase
	// flags is optional; without it /me simply never raises the warning.
	flags application.FlagStore
}

func NewAuthHandler(useCase AuthUseCase) AuthHandler {
	return AuthHandler{useCase: useCase}
}

// WithFlags enables the default-passphrase warning on /me.
func (h AuthHandler) WithFlags(flags application.FlagStore) AuthHandler {
	h.flags = flags
	return h
}

type accountResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
	// UsingDefaultPassphrase is only ever set for an admin, and only on /me: it
	// says the bootstrap admin still uses the passphrase this app prints into its
	// own logs at first boot.
	UsingDefaultPassphrase bool `json:"using_default_passphrase,omitempty"`
}

func toAccountResponse(u domain.User) accountResponse {
	return accountResponse{ID: u.ID, Name: u.Name, Role: string(u.Role.Normalized())}
}

type authResponse struct {
	Account accountResponse `json:"account"`
	Token   string          `json:"token"`
}

type loginRequest struct {
	Passphrase string `json:"passphrase"`
}

func (h AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	user, token, err := h.useCase.Login(c.Request.Context(), req.Passphrase, clientMeta(c))
	if err != nil {
		writeAuthError(c, err)
		return
	}
	c.JSON(http.StatusOK, authResponse{Account: toAccountResponse(user), Token: token})
}

// Me 直接用中间件写入 context 的身份，避免再查库。
// Me answers who is logged in, and whether the deployment is still open to
// anyone who has read its own README.
//
// The flag is a cheap key read, not a bcrypt compare: the expensive check runs
// once at startup. Admins only — a normal user can neither see nor fix the
// bootstrap admin's passphrase, so telling them is noise they cannot act on.
func (h AuthHandler) Me(c *gin.Context) {
	resp := accountResponse{
		ID:   currentUserID(c),
		Name: currentName(c),
		Role: currentRole(c),
	}
	if h.flags != nil && currentRole(c) == string(domain.RoleAdmin) {
		resp.UsingDefaultPassphrase = application.UsingDefaultPassphrase(c.Request.Context(), h.flags)
	}
	c.JSON(http.StatusOK, resp)
}

func (h AuthHandler) Logout(c *gin.Context) {
	if err := h.useCase.Logout(c.Request.Context(), bearerToken(c), clientMeta(c)); err != nil {
		writeInternalError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type changePassphraseRequest struct {
	OldPassphrase string `json:"old_passphrase"`
	NewPassphrase string `json:"new_passphrase"`
}

func (h AuthHandler) ChangePassphrase(c *gin.Context) {
	var req changePassphraseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	if err := h.useCase.ChangePassphrase(c.Request.Context(), currentUserID(c), req.OldPassphrase, req.NewPassphrase); err != nil {
		writeAuthError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeAuthError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidName), errors.Is(err, domain.ErrInvalidPassphrase):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, domain.ErrPassphraseTaken):
		writeError(c, http.StatusConflict, "CONFLICT", "口令已被占用")
	case errors.Is(err, domain.ErrLastAdmin):
		writeError(c, http.StatusConflict, "CONFLICT", "不能删除或降级最后一个管理员")
	case errors.Is(err, domain.ErrUserNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "账号不存在")
	case errors.Is(err, domain.ErrInvalidCredentials):
		writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "口令错误")
	default:
		writeInternalError(c, err)
	}
}
