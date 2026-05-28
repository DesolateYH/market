package httpapi

import (
	"net/http"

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
	AIConfig     domain.AIConfig     `json:"ai_config" binding:"required"`
	SourceConfig domain.SourceConfig `json:"source_config"`
}

type holdingRequest struct {
	Code   string  `json:"code" binding:"required"`
	Amount float64 `json:"amount" binding:"required"`
}

func (h Handler) AnalyzePortfolio(c *gin.Context) {
	var req analyzePortfolioRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if len(req.Holdings) == 0 {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "holdings are required")
		return
	}

	holdings := make([]domain.Holding, 0, len(req.Holdings))
	for _, input := range req.Holdings {
		holding, err := domain.NewHolding(input.Code, input.Amount)
		if err != nil {
			writeMappedError(c, err)
			return
		}
		holdings = append(holdings, holding)
	}

	aiConfig := req.AIConfig
	if (aiConfig.APIKey == "" || aiConfig.BaseURL == "") && h.settingsUseCase != nil {
		if stored, err := h.settingsUseCase.GetAIConfig(c.Request.Context()); err == nil {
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
		}
	}

	analysis, err := h.portfolioUseCase.AnalyzePortfolio(c.Request.Context(), application.AnalyzePortfolioCommand{
		Holdings:     holdings,
		AIConfig:     aiConfig,
		SourceConfig: req.SourceConfig,
	})
	if err != nil {
		writeMappedError(c, err)
		return
	}

	c.JSON(http.StatusOK, analysis)
}
