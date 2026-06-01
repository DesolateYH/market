package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

type PortfolioUseCase interface {
	GetQuote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error)
	AnalyzePortfolio(ctx context.Context, command application.AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error)
}

type RouterArgs struct {
	PortfolioUseCase PortfolioUseCase
	SettingsUseCase  SettingsUseCase
	PortfolioHandler PortfolioHandler
	WatchlistHandler WatchlistHandler
	ScheduleHandler  ScheduleHandler
	AllowedOrigins   []string
}

func NewRouter(args RouterArgs) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(requestSizeLimit(1 << 20))
	router.Use(simpleRateLimit(60, time.Minute))
	router.Use(cors.New(cors.Config{
		AllowOrigins:     args.AllowedOrigins,
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "X-Request-ID"},
		ExposeHeaders:    []string{"X-Request-ID"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}))

	handler := Handler{
		portfolioUseCase: args.PortfolioUseCase,
		settingsUseCase:  args.SettingsUseCase,
	}
	settings := SettingsHandler{useCase: args.SettingsUseCase}

	api := router.Group("/api")
	{
		api.GET("/health", handler.Health)
		api.GET("/assets/quote", handler.GetQuote)
		api.GET("/fund/info", handler.GetQuote)
		api.POST("/portfolio/analyze", requireJSONContentType(), handler.AnalyzePortfolio)
		api.POST("/analyze", requireJSONContentType(), handler.AnalyzePortfolio)
		api.GET("/settings", settings.Get)
		api.PUT("/settings", requireJSONContentType(), settings.Put)

		api.GET("/portfolios", args.PortfolioHandler.List)
		api.POST("/portfolios", requireJSONContentType(), args.PortfolioHandler.Create)
		api.GET("/portfolios/:id", args.PortfolioHandler.Get)
		api.PUT("/portfolios/:id", requireJSONContentType(), args.PortfolioHandler.Update)
		api.DELETE("/portfolios/:id", args.PortfolioHandler.Delete)
		api.POST("/portfolios/:id/analyze", args.PortfolioHandler.Analyze)
		api.GET("/portfolios/:id/runs", args.PortfolioHandler.ListRuns)
		api.GET("/analysis-runs/:runId", args.PortfolioHandler.GetRun)
		api.DELETE("/analysis-runs/:runId", args.PortfolioHandler.DeleteRun)

		api.GET("/watchlists", args.WatchlistHandler.List)
		api.POST("/watchlists", requireJSONContentType(), args.WatchlistHandler.Create)
		api.GET("/watchlists/:id", args.WatchlistHandler.Get)
		api.PUT("/watchlists/:id", requireJSONContentType(), args.WatchlistHandler.Update)
		api.DELETE("/watchlists/:id", args.WatchlistHandler.Delete)

		api.GET("/schedules", args.ScheduleHandler.List)
		api.POST("/schedules", requireJSONContentType(), args.ScheduleHandler.Create)
		api.GET("/schedules/:id", args.ScheduleHandler.Get)
		api.PUT("/schedules/:id", requireJSONContentType(), args.ScheduleHandler.Update)
		api.DELETE("/schedules/:id", args.ScheduleHandler.Delete)
		api.POST("/schedules/:id/enable", args.ScheduleHandler.Enable)
		api.POST("/schedules/:id/disable", args.ScheduleHandler.Disable)
		api.GET("/schedules/:id/runs", args.ScheduleHandler.ListRuns)
	}

	return router
}

func requestSizeLimit(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}

func requireJSONContentType() gin.HandlerFunc {
	return func(c *gin.Context) {
		contentType := c.GetHeader("Content-Type")
		if !strings.HasPrefix(contentType, "application/json") {
			writeError(c, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json")
			c.Abort()
			return
		}
		c.Next()
	}
}
