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
	PortfolioUseCase       PortfolioUseCase
	SettingsUseCase        SettingsUseCase
	ACPProber              ACPProber
	QuoteBatchHandler      QuoteBatchHandler
	SMTPTester             SMTPTester
	AIConfigTester         AIConfigTester
	PortfolioHandler       PortfolioHandler
	RecommendationHandler  RecommendationHandler
	WatchlistHandler       WatchlistHandler
	ScheduleHandler        ScheduleHandler
	AlertHandler           AlertHandler
	NotificationHandler    NotificationHandler
	PerformanceHandler     PerformanceHandler
	DashboardHandler       DashboardHandler
	ReportHandler          ReportHandler
	PortfolioImportHandler PortfolioImportHandler
	TaskHandler            TaskHandler
	IndustryFundHandler    IndustryFundHandler
	BacktestHandler        BacktestHandler
	NewsHandler            NewsHandler
	NewsDigestHandler      NewsDigestHandler
	SecurityNameHandler    SecurityNameHandler
	Auth                   AuthUseCase
	// Tickets authorizes requests that cannot set a header (browser downloads,
	// EventSource). Optional: without it those requests simply need a session.
	Tickets TicketVerifier
	// StreamTicketHandler issues them.
	StreamTicketHandler   StreamTicketHandler
	AuthHandler           AuthHandler
	Accounts              AccountUseCase
	AccountHandler        AccountHandler
	LoginEventHandler     LoginEventHandler
	BackupHandler         BackupHandler
	RestoreHandler        RestoreHandler
	AccountAIHandler      AccountAIHandler
	SnapshotHandler       SnapshotHandler
	PositionChangeHandler PositionChangeHandler
	TradeHandler          TradeHandler
	LookThroughHandler    LookThroughHandler
	IndustryMixHandler    IndustryMixHandler
	SevereMoveHandler     SevereMoveHandler
	VerdictHandler        VerdictHandler
	RebalanceScoreHandler RebalanceScoreHandler
	AskHandler            AskHandler
	AssetDetailHandler    AssetDetailHandler
	AssistantHandler      AssistantHandler
	AllowedOrigins        []string
}

// trustedProxyCIDRs are the networks a reverse proxy may sit on (loopback,
// RFC1918, link-local, IPv6 ULA). Gin trusts every proxy by default, which
// makes X-Forwarded-For — and therefore the client IP behind the rate limiter
// and the login audit log — whatever the caller says it is. Trusting only
// private peers means the right-most public address in the chain wins.
var trustedProxyCIDRs = []string{
	"127.0.0.0/8",
	"::1/128",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"169.254.0.0/16",
	"fe80::/10",
	"fc00::/7",
}

// loginAttemptsPerMinute bounds passphrase guesses from one address.
//
// Deliberately far below the global limit: a browsing user never hits this route more
// than once or twice, so there is no reason for it to share the allowance that a
// dashboard's dozen requests need.
const loginAttemptsPerMinute = 10

// assistantTurnsPerMinute bounds chat turns from one address.
//
// Each turn is at least two model calls, and the drawer is global — a stray Enter is
// a call. The global 60 a minute is far too loose for something that may be spending a
// paid API's quota.
const assistantTurnsPerMinute = 12

func NewRouter(args RouterArgs) *gin.Engine {
	router := gin.New()
	// The list is a compile-time constant; TestTrustedProxyCIDRsParse pins that
	// it stays parseable.
	_ = router.SetTrustedProxies(trustedProxyCIDRs)
	router.Use(gin.Recovery())
	router.Use(simpleRateLimit(browseRequestsPerMinute, time.Minute))
	router.Use(cors.New(cors.Config{
		AllowOrigins:     args.AllowedOrigins,
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "X-Request-ID", "Authorization"},
		ExposeHeaders:    []string{"X-Request-ID"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}))

	handler := Handler{
		portfolioUseCase: args.PortfolioUseCase,
		settingsUseCase:  args.SettingsUseCase,
	}
	settings := SettingsHandler{useCase: args.SettingsUseCase, prober: args.ACPProber, smtp: args.SMTPTester, aiTester: args.AIConfigTester}

	api := router.Group("/api")
	{
		// 公开（无需登录）
		api.GET("/health", handler.Health)
		// A stricter limit than the global one, on this route only. Passphrases are
		// bcrypt-hashed, so each guess costs the server real time — but the global
		// ceiling is a bound on hammering, not on guessing, and a fresh deployment
		// ships with a known default. A handful a minute leaves a mistyping human
		// unbothered and makes walking a wordlist pointless.
		api.POST("/auth/login", simpleRateLimit(loginAttemptsPerMinute, time.Minute),
			requireJSONContentType(), args.AuthHandler.Login)

		// 以下所有路由都需要登录
		api.Use(RequireAuth(args.Auth, args.Tickets))
		// A ticket exists so the session token stops travelling in query strings, and
		// asking for one is the only thing a session is strictly needed for here.
		api.POST("/stream-tickets", args.StreamTicketHandler.Issue)

		api.GET("/auth/me", args.AuthHandler.Me)
		api.GET("/me/ai-model", settings.MyAIModel)
		api.POST("/auth/logout", args.AuthHandler.Logout)
		api.POST("/auth/change-passphrase", requireJSONContentType(), args.AuthHandler.ChangePassphrase)

		// 账号管理（仅管理员）
		accounts := api.Group("/accounts")
		accounts.Use(RequireAdmin())
		accounts.GET("", args.AccountHandler.List)
		accounts.POST("", requireJSONContentType(), args.AccountHandler.Create)
		accounts.PATCH("/:id", requireJSONContentType(), args.AccountHandler.Update)
		accounts.DELETE("/:id", args.AccountHandler.Delete)
		accounts.GET("/:id/ai-config", args.AccountAIHandler.Get)
		accounts.PUT("/:id/ai-config", requireJSONContentType(), args.AccountAIHandler.Put)
		accounts.POST("/:id/ai-config/test", args.AccountAIHandler.TestConfig(args.SettingsUseCase, args.AIConfigTester))

		// 访问记录（仅管理员）
		loginEvents := api.Group("/login-events")
		loginEvents.Use(RequireAdmin())
		loginEvents.GET("", args.LoginEventHandler.List)

		api.POST("/portfolio-imports/screenshot", requestSizeLimit(screenshotUploadBodyLimit), args.PortfolioImportHandler.UploadScreenshot)
		api.POST("/portfolio-imports/text", args.PortfolioImportHandler.ImportText)
		// The upload answers with a task id; this is where its result is collected,
		// including by a page that was reloaded while recognition was still running.
		api.GET("/portfolio-imports/:id", args.PortfolioImportHandler.Preview)
		api.Use(requestSizeLimit(1 << 20))
		api.GET("/assets/quote", handler.GetQuote)
		api.GET("/assets/quotes", args.QuoteBatchHandler.List)
		api.GET("/assets/:code/detail", args.AssetDetailHandler.Detail)
		api.GET("/securities/resolve-name", args.SecurityNameHandler.Resolve)
		// The three below have no caller left in this app (checked 2026-08-17):
		// /fund/info duplicates /assets/quote, and both analyze routes are the
		// synchronous predecessors of /portfolio/analyze/async — the frontend's
		// lib/api.ts analyzePortfolio is itself referenced only by its own test.
		// Left in place rather than removed: they are a documented public surface
		// someone may be scripting against, and a synchronous analysis that holds
		// a connection for two minutes is a cost, not a hazard. Delete them once
		// the access log shows nobody is calling them.
		api.GET("/fund/info", handler.GetQuote)
		api.POST("/portfolio/analyze", requireJSONContentType(), handler.AnalyzePortfolio)
		api.POST("/analyze", requireJSONContentType(), handler.AnalyzePortfolio)
		// Settings (global SMTP/OCR/source + ACP probe) are admin-only. Per-user
		// AI config lives under /accounts/:id/ai-config; the read-only model
		// badge uses /me/ai-model (registered above, available to any user).
		adminSettings := api.Group("/settings")
		adminSettings.Use(RequireAdmin())
		adminSettings.GET("", settings.Get)
		adminSettings.PUT("", requireJSONContentType(), settings.Put)
		adminSettings.POST("/acp/probe", requireJSONContentType(), settings.ProbeACP)
		adminSettings.POST("/smtp/test", settings.SendTestEmail)
		adminSettings.POST("/digest-ai/test", settings.TestDigestAI)

		api.GET("/portfolios", args.PortfolioHandler.List)
		api.POST("/portfolios", requireJSONContentType(), args.PortfolioHandler.Create)
		api.GET("/portfolios/:id", args.PortfolioHandler.Get)
		api.PUT("/portfolios/:id", requireJSONContentType(), args.PortfolioHandler.Update)
		api.DELETE("/portfolios/:id", args.PortfolioHandler.Delete)
		api.POST("/portfolios/:id/archive", requireJSONContentType(), args.PortfolioHandler.SetArchived)
		api.POST("/portfolios/:id/holdings", requireJSONContentType(), args.PortfolioHandler.AddHolding)
		api.POST("/portfolios/:id/analyze", args.PortfolioHandler.Analyze)
		api.POST("/portfolios/:id/recommendations", args.RecommendationHandler.Generate)
		api.GET("/portfolios/:id/recommendations", args.RecommendationHandler.ListByPortfolio)
		api.GET("/portfolios/:id/look-through", args.LookThroughHandler.Get)
		api.GET("/portfolios/:id/industry-mix", args.IndustryMixHandler.Get)
		api.GET("/industry-mix", args.IndustryMixHandler.Account)
		api.GET("/stocks/severe-move-board", args.SevereMoveHandler.Board)
		api.POST("/portfolios/:id/ask", requireJSONContentType(), args.AskHandler.Ask)
		// No requireJSONContentType here: a screenshot arrives as multipart, and the
		// handler branches on the content type itself. The size limit is the guard
		// that matters for an upload route.
		api.POST("/assistant/turn", simpleRateLimit(assistantTurnsPerMinute, time.Minute),
			requestSizeLimit(screenshotUploadBodyLimit), args.AssistantHandler.Turn)
		api.POST("/assistant/apply", requireJSONContentType(), args.AssistantHandler.Apply)
		api.GET("/portfolios/:id/runs", args.PortfolioHandler.ListRuns)
		api.GET("/portfolios/:id/export", args.PortfolioHandler.Export)
		api.GET("/portfolios/:id/trades", args.TradeHandler.List)
		api.POST("/portfolios/:id/trades", requireJSONContentType(), args.TradeHandler.Create)
		api.GET("/portfolios/:id/trades/export", args.TradeHandler.ExportCSV)
		// 2MB is several times the biggest ledger the cap allows, so the limit only
		// ever catches a wrong file rather than a long history.
		api.POST("/portfolios/:id/trades/import", requestSizeLimit(2<<20), requireJSONContentType(), args.TradeHandler.ImportCSV)
		api.POST("/portfolios/:id/trades/apply-cost", args.TradeHandler.ApplyCostBasis)
		api.GET("/portfolios/:id/mark-to-market", args.TradeHandler.MarkToMarketPreview)
		api.POST("/portfolios/:id/mark-to-market", args.TradeHandler.ApplyMarkToMarket)
		// Account-wide, so it hangs off /trades rather than a portfolio: the point
		// is to fill in every card on the list without one request per book.
		api.GET("/trades/realized", args.TradeHandler.Realized)
		// Account-wide, for the same reason: one download instead of one per book.
		api.GET("/trades/export", args.TradeHandler.ExportAllCSV)
		api.GET("/trades/by-code", args.TradeHandler.RealizedByCodeList)
		api.PUT("/trades/:tradeId", requireJSONContentType(), args.TradeHandler.Update)
		api.DELETE("/trades/:tradeId", args.TradeHandler.Delete)
		api.GET("/backup", args.BackupHandler.Export)
		api.POST("/backup/restore", requireJSONContentType(), args.RestoreHandler.Restore)
		api.GET("/analysis-runs", args.PortfolioHandler.ListQuickRuns)
		api.GET("/analysis-runs/:runId", args.PortfolioHandler.GetRun)
		api.GET("/analysis-runs/:runId/verdicts", args.VerdictHandler.ListByRun)
		api.DELETE("/analysis-runs/:runId", args.PortfolioHandler.DeleteRun)
		api.GET("/recommendation-runs/:id", args.RecommendationHandler.Get)
		api.POST("/recommendation-runs/:id/execute", args.RecommendationHandler.Execute)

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
		api.POST("/schedules/:id/run", args.ScheduleHandler.RunNow)
		api.GET("/schedules/:id/runs", args.ScheduleHandler.ListRuns)

		api.GET("/alerts", args.AlertHandler.List)
		api.POST("/alerts", requireJSONContentType(), args.AlertHandler.Create)
		api.GET("/alerts/:id", args.AlertHandler.Get)
		api.PUT("/alerts/:id", requireJSONContentType(), args.AlertHandler.Update)
		api.DELETE("/alerts/:id", args.AlertHandler.Delete)
		api.POST("/alerts/:id/test", args.AlertHandler.Test)
		api.GET("/alert-events", args.AlertHandler.ListEvents)
		api.GET("/alert-events/export", args.AlertHandler.ExportEventsCSV)

		api.GET("/notifications", args.NotificationHandler.List)
		api.GET("/notifications/unread-count", args.NotificationHandler.UnreadCount)
		api.POST("/notifications/mark-all-read", args.NotificationHandler.MarkAllRead)
		api.DELETE("/notifications/read", args.NotificationHandler.DeleteRead)
		api.POST("/notifications/:id/read", args.NotificationHandler.MarkRead)
		api.DELETE("/notifications/:id", args.NotificationHandler.Delete)

		api.GET("/portfolios/:id/performance", args.PerformanceHandler.Get)
		api.GET("/portfolios/:id/changes", args.PositionChangeHandler.Changes)
		api.POST("/portfolios/:id/snapshot", args.SnapshotHandler.Record)
		api.GET("/portfolios/:id/performance/export", args.PerformanceHandler.ExportCSV)
		api.GET("/benchmarks", args.PerformanceHandler.ListBenchmarks)
		api.GET("/verdicts", args.VerdictHandler.ListByCode)
		api.GET("/verdict-scorecard", args.VerdictHandler.Scorecard)
		api.GET("/rebalance-scorecard", args.RebalanceScoreHandler.Scorecard)
		api.GET("/dashboard/overview", args.DashboardHandler.Overview)

		api.GET("/report-templates", args.ReportHandler.ListTemplates)
		api.POST("/report-templates", requireJSONContentType(), args.ReportHandler.CreateTemplate)
		api.GET("/report-templates/:id", args.ReportHandler.GetTemplate)
		api.PUT("/report-templates/:id", requireJSONContentType(), args.ReportHandler.UpdateTemplate)
		api.DELETE("/report-templates/:id", args.ReportHandler.DeleteTemplate)
		api.POST("/report-templates/:id/render", args.ReportHandler.Render)
		api.GET("/report-runs", args.ReportHandler.ListRuns)
		api.GET("/report-runs/:id", args.ReportHandler.GetRun)
		api.GET("/report-runs/:id/download", args.ReportHandler.Download)
		api.DELETE("/report-runs/:id", args.ReportHandler.DeleteRun)

		api.GET("/industries", args.IndustryFundHandler.ListIndustries)
		api.POST("/industry-recommendations/async", requireJSONContentType(), args.TaskHandler.EnqueueIndustryRecommendation)
		api.GET("/industry-recommendation-runs", args.IndustryFundHandler.ListRecent)
		api.GET("/industry-recommendation-runs/:id", args.IndustryFundHandler.Get)
		api.GET("/industry-recommendation-runs/backtest", args.BacktestHandler.Overview)
		api.GET("/industry-recommendation-runs/:id/backtest", args.BacktestHandler.Get)

		api.GET("/news", args.NewsHandler.List)
		api.GET("/news/relevant", args.NewsHandler.ListRelevant)
		api.GET("/news/sources", args.NewsHandler.Sources)
		api.GET("/news/digest", args.NewsDigestHandler.GetLatest)
		api.GET("/news/digests", args.NewsDigestHandler.List)
		newsAdmin := api.Group("/news")
		newsAdmin.Use(RequireAdmin())
		newsAdmin.POST("/refresh", args.NewsHandler.Refresh)
		newsAdmin.POST("/digest/refresh", args.NewsDigestHandler.Refresh)

		api.POST("/portfolio/analyze/async", requireJSONContentType(), args.TaskHandler.EnqueueQuickAnalysis)
		api.POST("/portfolios/:id/analyze/async", args.TaskHandler.EnqueuePortfolioAnalysis)
		api.POST("/portfolios/:id/recommendations/async", args.TaskHandler.EnqueueRecommendation)
		api.GET("/tasks", args.TaskHandler.List)
		api.GET("/tasks/stream", args.TaskHandler.Stream)
		api.POST("/tasks/clear-finished", args.TaskHandler.ClearFinished)
		api.POST("/tasks/:id/cancel", args.TaskHandler.Cancel)
		api.POST("/tasks/:id/retry", args.TaskHandler.Retry)
		api.DELETE("/tasks/:id", args.TaskHandler.Clear)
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
			writeError(c, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "请求头 Content-Type 必须是 application/json")
			c.Abort()
			return
		}
		c.Next()
	}
}
