package httpapi

import (
	"context"
	"net/http"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	portfolioUseCase PortfolioUseCase
	settingsUseCase  SettingsUseCase // may be nil in tests
}

func (h Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"service": "market-backend",
	})
}

func (h Handler) GetQuote(c *gin.Context) {
	code := domain.NormalizeCode(c.Query("code"))
	tushareToken := c.Query("tushare_token")

	quote, err := h.portfolioUseCase.GetQuote(c.Request.Context(), code, tushareToken)
	if err != nil {
		writeMappedError(c, err)
		return
	}

	c.JSON(http.StatusOK, quote)
}

type analyzePortfolioRequest struct {
	Holdings     []holdingRequest    `json:"holdings" binding:"required"`
	AIConfig     domain.AIConfig     `json:"ai_config"`
	SourceConfig domain.SourceConfig `json:"source_config"`
}

type holdingRequest struct {
	Code   string  `json:"code" binding:"required"`
	Amount float64 `json:"amount" binding:"required"`
}

// bindAnalyzeCommand parses the analyze request and merges stored AI settings.
// On failure it writes the error response and returns ok=false.
func bindAnalyzeCommand(c *gin.Context, settings SettingsUseCase, userID string) (application.AnalyzePortfolioCommand, bool) {
	var req analyzePortfolioRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return application.AnalyzePortfolioCommand{}, false
	}
	if len(req.Holdings) == 0 {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "请至少填写一个持仓")
		return application.AnalyzePortfolioCommand{}, false
	}

	holdings := make([]domain.Holding, 0, len(req.Holdings))
	for _, input := range req.Holdings {
		holding, err := domain.NewHolding(input.Code, input.Amount)
		if err != nil {
			writeMappedError(c, err)
			return application.AnalyzePortfolioCommand{}, false
		}
		holdings = append(holdings, holding)
	}

	// AI config + source config are per-user / global and managed server-side. The
	// client may send partial fields (legacy callers); anything left empty is
	// filled from the caller's stored config so regular users — who can no longer
	// read /settings — still get a fully-resolved config.
	aiConfig := req.AIConfig
	sourceConfig := req.SourceConfig
	if settings != nil {
		if stored, err := settings.GetAIConfig(c.Request.Context(), userID); err == nil {
			if aiConfig.Provider == "" {
				aiConfig.Provider = stored.Provider
			}
			if aiConfig.APIKey == "" {
				aiConfig.APIKey = stored.APIKey
			}
			if aiConfig.BaseURL == "" {
				aiConfig.BaseURL = stored.BaseURL
			}
			if aiConfig.ModelName == "" {
				aiConfig.ModelName = stored.ModelName
			}
			if aiConfig.TushareToken == "" {
				aiConfig.TushareToken = stored.TushareToken
			}
			if aiConfig.ACPConfig.Agent == "" {
				aiConfig.ACPConfig = stored.ACPConfig
			}
		}
		// Source config is global/admin-managed; always resolve it server-side.
		if src, err := settings.GetSourceConfig(c.Request.Context()); err == nil {
			sourceConfig = src
		}
	}

	return application.AnalyzePortfolioCommand{
		Holdings:     holdings,
		AIConfig:     aiConfig,
		SourceConfig: sourceConfig,
	}, true
}

func (h Handler) AnalyzePortfolio(c *gin.Context) {
	command, ok := bindAnalyzeCommand(c, h.settingsUseCase, currentUserID(c))
	if !ok {
		return
	}

	analysis, err := h.portfolioUseCase.AnalyzePortfolio(c.Request.Context(), command)
	if err != nil {
		writeMappedError(c, err)
		return
	}

	c.JSON(http.StatusOK, analysis)
}

// QuoteBatchUseCase resolves several quotes in one call (application.QuoteBatchService).
type QuoteBatchUseCase interface {
	Resolve(ctx context.Context, userID string, codes []string) application.QuoteBatch
}

type QuoteBatchHandler struct {
	useCase QuoteBatchUseCase
}

func NewQuoteBatchHandler(u QuoteBatchUseCase) QuoteBatchHandler {
	return QuoteBatchHandler{useCase: u}
}

// List resolves ?codes=a,b,c in one round trip, sharing the market cache. The
// per-code endpoint stays for single lookups.
func (h QuoteBatchHandler) List(c *gin.Context) {
	raw := strings.Split(c.Query("codes"), ",")
	batch := h.useCase.Resolve(c.Request.Context(), currentUserID(c), raw)
	// "skipped" travels beside "failed" rather than inside it: those codes were
	// never asked upstream, so re-sending this request skips them again. A page
	// holding more than the per-request cap has to ask for the rest separately,
	// and until it does it can at least say so instead of showing them unpriced.
	c.JSON(http.StatusOK, gin.H{"quotes": batch.Quotes, "failed": batch.Failed, "skipped": batch.Skipped})
}
