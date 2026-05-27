package api

import (
	"net/http"

	"market-backend/models"
	"market-backend/services"

	"github.com/gin-gonic/gin"
)

func HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func GetFundInfo(c *gin.Context) {
	code := c.Query("code")
	if code == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "基金或股票代码不能为空"})
		return
	}
	tushareToken := c.Query("tushare_token")

	fetcher := services.NewDataFetcher(tushareToken)
	data := fetcher.GetFundData(code)

	if data.Error != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": data.Error})
		return
	}

	c.JSON(http.StatusOK, data)
}

func AnalyzePortfolio(c *gin.Context) {
	var req models.AnalyzeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	fetcher := services.NewDataFetcher(req.AIConfig.TushareToken)

	var portfolioData []map[string]interface{}
	totalAmount := 0.0

	for _, holding := range req.Holdings {
		fundData := fetcher.GetFundData(holding.Code)
		totalAmount += holding.Amount
		
		portfolioData = append(portfolioData, map[string]interface{}{
			"input_code":   holding.Code,
			"input_amount": holding.Amount,
			"market_data":  fundData,
		})
	}

	analyzer := services.NewAIAnalyzer(
		req.AIConfig.APIKey,
		req.AIConfig.BaseURL,
		req.AIConfig.ModelName,
	)

	report := analyzer.AnalyzePortfolio(portfolioData, totalAmount)

	c.JSON(http.StatusOK, models.AnalyzeResponse{
		MarkdownReport: report,
		PortfolioSummary: map[string]interface{}{
			"total_amount":   totalAmount,
			"holdings_count": len(req.Holdings),
		},
	})
}
