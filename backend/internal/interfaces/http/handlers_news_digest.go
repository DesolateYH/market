package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// NewsDigestUseCase 服务全局资讯解读。
type NewsDigestUseCase interface {
	Latest(ctx context.Context) (domain.NewsDigest, bool, error)
	ListRecent(ctx context.Context, limit int) ([]domain.NewsDigest, error)
	Generate(ctx context.Context) (string, error)
}

type NewsDigestHandler struct {
	useCase NewsDigestUseCase
}

func NewNewsDigestHandler(useCase NewsDigestUseCase) NewsDigestHandler {
	return NewsDigestHandler{useCase: useCase}
}

// GetLatest 返回最新一条解读（无则 digest=null）。
func (h NewsDigestHandler) GetLatest(c *gin.Context) {
	d, found, err := h.useCase.Latest(c.Request.Context())
	if err != nil {
		writeInternalError(c, err)
		return
	}
	if !found {
		c.JSON(http.StatusOK, gin.H{"digest": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"digest": d})
}

// List 返回历史解读列表。
func (h NewsDigestHandler) List(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 20)
	items, err := h.useCase.ListRecent(c.Request.Context(), limit)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// Refresh 立即生成一份解读（admin-only）。skipped＝因未配置/无新文章而未生成。
func (h NewsDigestHandler) Refresh(c *gin.Context) {
	id, err := h.useCase.Generate(c.Request.Context())
	if err != nil {
		if errors.Is(err, application.ErrDigestUpstream) {
			writeError(c, http.StatusBadGateway, "UPSTREAM_ERROR", err.Error())
		} else {
			writeInternalError(c, err)
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": id, "skipped": id == ""})
}
