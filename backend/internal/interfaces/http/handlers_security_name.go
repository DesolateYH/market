package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// SecurityNameResolver resolves a security code to its Chinese display name.
// Satisfied by marketdata.NameResolver.
type SecurityNameResolver interface {
	ResolveName(ctx context.Context, code string) (string, error)
}

type SecurityNameHandler struct {
	resolver SecurityNameResolver
}

func NewSecurityNameHandler(resolver SecurityNameResolver) SecurityNameHandler {
	return SecurityNameHandler{resolver: resolver}
}

// Resolve 供前端录入持仓时实时回显中文名；解析不到时 name 为空字符串。
func (h SecurityNameHandler) Resolve(c *gin.Context) {
	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "code is required")
		return
	}
	name, err := h.resolver.ResolveName(c.Request.Context(), code)
	if err != nil {
		writeError(c, http.StatusBadGateway, "UPSTREAM_ERROR", "name resolution failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"name": name})
}
