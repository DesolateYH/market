package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// AccountAIUseCase is implemented by application.SettingsService.
type AccountAIUseCase interface {
	AIConfigViewFor(ctx context.Context, userID string) (application.AIConfigView, error)
	UpdateAIConfig(ctx context.Context, userID string, patch application.AIConfigUpdate) error
}

// AIConfigTester runs one tiny completion against a config so an admin can tell
// a working setup from a wrong key without waiting for an analysis to fail
// (ai.AnalyzerDispatcher satisfies it).
type AIConfigTester interface {
	GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error)
}

// AccountExistence answers whether an account id is real
// (application.AccountService). Every route below takes the id from the path,
// and the AI settings store happily reads defaults for — and writes rows keyed
// to — an id that was never an account.
type AccountExistence interface {
	Exists(ctx context.Context, id string) (bool, error)
}

type AccountAIHandler struct {
	useCase  AccountAIUseCase
	accounts AccountExistence
}

func NewAccountAIHandler(useCase AccountAIUseCase, accounts AccountExistence) AccountAIHandler {
	return AccountAIHandler{useCase: useCase, accounts: accounts}
}

// accountMissing writes 404 and reports true when the path id is not an account.
func (h AccountAIHandler) accountMissing(c *gin.Context) bool {
	if h.accounts == nil {
		return false
	}
	ok, err := h.accounts.Exists(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeInternalError(c, err)
		return true
	}
	if !ok {
		writeError(c, http.StatusNotFound, "NOT_FOUND", "账号不存在")
		return true
	}
	return false
}

// aiTestTimeout bounds the probe: a misconfigured endpoint often hangs, and the
// caller is a settings page waiting on the response.
const aiTestTimeout = 30 * time.Second

// TestConfig sends a trivial prompt with the account's stored (unmasked) AI
// config and reports the model's reply, or the upstream error verbatim.
func (h AccountAIHandler) TestConfig(settings SettingsUseCase, tester AIConfigTester) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.accountMissing(c) {
			return
		}
		cfg, err := settings.GetAIConfig(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeInternalError(c, err)
			return
		}
		writeAIProbeResult(c, tester, cfg)
	}
}

// writeAIProbeResult runs the shared "does this config answer?" probe and
// writes the response: 503 with no channel, 400 for an incomplete config, 502
// with the upstream reason, else the (truncated) reply.
func writeAIProbeResult(c *gin.Context, tester AIConfigTester, cfg domain.AIConfig) {
	if tester == nil {
		writeError(c, http.StatusServiceUnavailable, "AI_UNAVAILABLE", "AI 通道未启用")
		return
	}
	if err := cfg.Validate(); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), aiTestTimeout)
	defer cancel()
	reply, err := tester.GenerateText(ctx, "You are a connectivity probe. Answer with one short word.", "ping", cfg)
	if err != nil {
		writeError(c, http.StatusBadGateway, "AI_TEST_FAILED", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "model": cfg.ModelLabel(), "reply": truncateRunes(reply, 80)})
}

// truncateRunes keeps a reply short without splitting a multi-byte character.
func truncateRunes(s string, max int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max]) + "…"
}

func (h AccountAIHandler) Get(c *gin.Context) {
	if h.accountMissing(c) {
		return
	}
	view, err := h.useCase.AIConfigViewFor(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h AccountAIHandler) Put(c *gin.Context) {
	if h.accountMissing(c) {
		return
	}
	var patch application.AIConfigUpdate
	if err := c.ShouldBindJSON(&patch); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := h.useCase.UpdateAIConfig(c.Request.Context(), c.Param("id"), patch); err != nil {
		writeSettingsError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
