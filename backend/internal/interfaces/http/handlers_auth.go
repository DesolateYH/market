package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// clientMeta 从请求提取审计元数据：IP 优先取 X-Forwarded-For 首段（部署在 nginx 之后），否则退回 ClientIP。
func clientMeta(c *gin.Context) application.LoginContext {
	ip := ""
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		ip = strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	if ip == "" {
		ip = c.ClientIP()
	}
	return application.LoginContext{IP: ip, UserAgent: c.Request.UserAgent()}
}

type AuthHandler struct {
	useCase AuthUseCase
}

func NewAuthHandler(useCase AuthUseCase) AuthHandler {
	return AuthHandler{useCase: useCase}
}

type accountResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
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
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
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
func (h AuthHandler) Me(c *gin.Context) {
	c.JSON(http.StatusOK, accountResponse{
		ID:   currentUserID(c),
		Name: currentName(c),
		Role: currentRole(c),
	})
}

func (h AuthHandler) Logout(c *gin.Context) {
	if err := h.useCase.Logout(c.Request.Context(), bearerToken(c), clientMeta(c)); err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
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
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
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
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}
