package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/application/task"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/ai"
	"market-backend/internal/infrastructure/db"
	"market-backend/internal/infrastructure/marketdata"
	"market-backend/internal/infrastructure/news"
	"market-backend/internal/infrastructure/notifier"
	ocrinfra "market-backend/internal/infrastructure/ocr"
	"market-backend/internal/infrastructure/reportgen"
	"market-backend/internal/infrastructure/repository"
	"market-backend/internal/infrastructure/scheduler"
	"market-backend/internal/infrastructure/source"
	httpapi "market-backend/internal/interfaces/http"

	"github.com/gin-gonic/gin"
)

// Retention windows for the tables that only ever grow.
const (
	// Reads only ever ask for the newest one or two observations per code.
	marketCacheRetention = 30 * 24 * time.Hour
	// The audit board shows recent access; a trail from two years ago answers
	// no question anyone asks.
	loginEventRetention = 365 * 24 * time.Hour
)

func main() {
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	port := envOrDefault("PORT", "8000")
	allowedOrigins := allowedOriginsFromEnv(os.Getenv("ALLOWED_ORIGINS"))
	dbPath := envOrDefault("DB_PATH", "./data/app.db")

	conn, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}
	defer conn.Close()

	if err := db.Migrate(context.Background(), conn); err != nil {
		log.Fatalf("db migrate: %v", err)
	}

	authBootstrapCtx := context.Background()
	userRepo := repository.NewUserRepository(conn)
	sessionRepo := repository.NewSessionRepository(conn)
	loginEventRepo := repository.NewLoginEventRepository(conn)
	settingsRepo := repository.NewSettingsRepository(conn)
	authService := application.NewAuthService(application.AuthServiceArgs{
		Users:    userRepo,
		Sessions: sessionRepo,
		Events:   loginEventRepo,
		Flags:    settingsRepo,
	})
	// Short-lived credentials for requests that cannot set an Authorization header:
	// browser downloads and EventSource. Without it those would need the session
	// token in the query string, which nginx writes into its access log in full.
	streamTickets, err := application.NewStreamTickets()
	if err != nil {
		log.Fatalf("stream tickets: %v", err)
	}
	userAIRepo := repository.NewUserAIConfigRepository(conn)
	settingsService := application.NewSettingsService(settingsRepo, userAIRepo)

	accountService := application.NewAccountService(userRepo)
	// The bootstrap passphrase comes from the environment and is never written down
	// here. A literal in this file is one key handed to every deployment of a public
	// repository, and it is exactly the key the live server was still using.
	adminPassphrase := strings.TrimSpace(os.Getenv("ADMIN_PASSPHRASE"))
	adminID := application.BootstrapAdminID
	switch {
	case adminPassphrase != "":
		if adminID, err = application.EnsurePassphraseAdmin(authBootstrapCtx, userRepo, settingsRepo, adminPassphrase); err != nil {
			log.Fatalf("ensure admin: %v", err)
		}
	default:
		// An empty database with no passphrase to set has no way in, and starting
		// anyway would leave someone staring at a login screen no credential opens.
		// An existing database is fine: its accounts already work.
		users, err := userRepo.CountAll(authBootstrapCtx)
		if err != nil {
			log.Fatalf("count users: %v", err)
		}
		if users == 0 {
			log.Fatalf("ADMIN_PASSPHRASE is not set and there is no account yet — " +
				"set it in the environment (deploy/.env) and start again")
		}
		log.Printf("[bootstrap] ADMIN_PASSPHRASE not set; leaving the existing accounts alone")
	}
	// One bcrypt compare at boot, so the app can say whether the admin is still on the
	// passphrase the deployment was handed. Not fatal: a warning that fails to arm is
	// worth a log line, not a refusal to start.
	if adminPassphrase != "" {
		if err := application.DetectDefaultPassphrase(authBootstrapCtx, userRepo, settingsRepo, adminPassphrase); err != nil {
			log.Printf("default passphrase detection failed: %v", err)
		}
	}
	if err := repository.BackfillOwnership(authBootstrapCtx, conn, adminID); err != nil {
		log.Fatalf("ownership backfill: %v", err)
	}
	// Runs are executed by in-process workers, so nothing survives a restart
	// still running. Anything left in that state lost its owner — and without
	// this it spins on the page forever. Not fatal: a sweep that fails is worth
	// a line in the log, not a server that refuses to boot.
	if swept, err := repository.SweepOrphanRuns(authBootstrapCtx, conn); err != nil {
		log.Printf("orphan run sweep failed: %v", err)
	} else if swept > 0 {
		log.Printf("orphan run sweep: marked %d run(s) failed that were still 'running' at boot", swept)
	}

	marketProvider := marketdata.NewProvider(marketdata.ProviderArgs{Timeout: 10 * time.Second})
	nameResolver := marketdata.NewNameResolver(10 * time.Second)
	// Holds an uploaded screenshot until a task worker reads it, and the preview
	// afterwards, so a page reloaded mid-recognition can still collect its result.
	importStore := application.NewImportStore()
	importService := application.NewPortfolioImportService(application.PortfolioImportServiceArgs{
		Config:     settingsService,
		OCR:        ocrinfra.NewTencentRecognizer(),
		Structurer: ai.NewImportStructurer(),
		Vision:     ai.NewVisionImportStructurer(),
		Matcher:    marketdata.NewFundSearcher(10 * time.Second),
		Store:      importStore,
	})

	newsRepo := repository.NewNewsRepository(conn)
	portfolioRepo := repository.NewPortfolioRepository(conn)

	// Funds disclose their top holdings quarterly, so a week-old copy is the same
	// copy. The cache exists to stop a ten-fund portfolio from hitting the
	// upstream ten times per page load, not to chase data that does not move.
	fundPortfolios := marketdata.NewCachingFundPortfolio(
		marketdata.NewFundPortfolioProvider(marketdata.FundPortfolioArgs{}), marketdata.FundPortfolioTTL)
	lookThroughService := application.NewLookThroughService(portfolioRepo, fundPortfolios)
	// A listed company changes industry board about never, so the classification
	// is cached for as long as a fund disclosure is: the point is that looking
	// through a ten-fund book does not re-ask about the same hundred stocks.
	stockIndustries := marketdata.NewCachingStockIndustry(
		marketdata.NewStockIndustryProvider(marketdata.StockIndustryArgs{}), marketdata.StockIndustryTTL)
	industryMixService := application.NewIndustryMixService(lookThroughService, stockIndustries).
		WithPortfolios(portfolioRepo).
		WithOwnedBooks(portfolioRepo)

	verdictRepo := repository.NewVerdictRepository(conn)

	portfolioService := application.NewPortfolioService(application.PortfolioServiceArgs{
		MarketDataProvider: marketProvider,
		SourceCollector: source.NewCollector(source.CollectorArgs{
			Timeout:     10 * time.Second,
			WebSearcher: ai.NewOpenAIWebSearcher(20 * time.Second),
			News:        newsRepo,
		}),
		AIAnalyzer:  ai.NewAnalyzerDispatcher(),
		LookThrough: lookThroughService,
		IndustryMix: industryMixService,
		Debate:      ai.NewDebateAnalyzer(),
	})

	watchlistRepo := repository.NewWatchlistRepository(conn)
	runRepo := repository.NewAnalysisRunRepository(conn)
	marketCacheRepo := repository.NewMarketCacheRepository(conn)
	recommendationRepo := repository.NewRecommendationRepository(conn)
	alertRepo := repository.NewAlertRepository(conn)
	notificationRepo := repository.NewNotificationRepository(conn)
	snapshotRepo := repository.NewPortfolioSnapshotRepository(conn)
	tradeRepo := repository.NewTradeRepository(conn)

	smtpChannel := notifier.NewSMTPChannel(settingsService)
	notificationService := application.NewNotificationService(notificationRepo, smtpChannel)

	cronManager := scheduler.NewManager()
	scheduleRepo := repository.NewScheduleRepository(conn)
	jobRunRepo := repository.NewJobRunRepository(conn)

	// Index closes change once a day; without the cache every performance view —
	// and the detail page's comparison tile — hit the exchange again.
	indexHistory := marketdata.NewCachingIndexHistory(
		marketdata.NewIndexHistoryProvider(marketdata.IndexHistoryArgs{}), 30*time.Minute)
	performanceService := application.
		NewPerformanceService(runRepo, indexHistory).
		WithDailyValues(snapshotRepo)

	reportRepo := repository.NewReportRepository(conn)
	reportMailer := notifier.NewReportMailer(settingsService)
	reportsDir := envOrDefault("REPORTS_DIR", filepath.Join(filepath.Dir(dbPath), "reports"))
	reportService := application.NewReportService(application.ReportServiceArgs{
		Reports:    reportRepo,
		Portfolios: portfolioRepo,
		LatestRun:  runRepo,
		Perf:       performanceService,
		Alerts:     alertRepo,
		Trades:     tradeRepo,
		Industry:   industryMixService,
		Changes:    application.NewPositionChangeService(snapshotRepo),
		Renderers: []reportgen.Renderer{
			reportgen.NewMarkdownRenderer(),
			reportgen.NewHTMLRenderer(),
			reportgen.NewXLSXRenderer(),
		},
		ReportsDir: reportsDir,
		Mailer:     reportMailer,
	})

	// Sector flows change all session, but a burst of recommendation runs must
	// not turn into a burst of upstream requests; 15 minutes is fresh enough for
	// a 资金面 signal that itself is delayed data.
	sectorFlows := marketdata.NewCachingSectorFlow(
		marketdata.NewSectorFlowProvider(marketdata.SectorFlowArgs{}), 15*time.Minute)

	// Lets a rebalance reach sectors the portfolio has never held, using the same
	// real candidate pool the 基金发现 page builds instead of codes the model
	// recalls. Optional: without it the run is exactly what it was before.
	sectorExplorer := application.NewSectorExplorer(application.SectorExplorerArgs{
		AI: ai.NewSectorPickStructurer(),
		Shortlist: application.IndustryShortlistBuilder{
			Candidates: marketdata.NewFundSearcher(0),
			Quotes:     marketProvider,
			Cache:      marketCacheRepo,
		},
	})

	// A fund's net value history is ~400KB and gains one bar a day, and a backtest
	// walks every pick of a run — cache it like index closes. The verdict
	// scorecard, the rebalance scorecard and the track record the rebalance prompt
	// reads all walk the same histories, so they share one cache.
	fundNavHistory := marketdata.NewCachingFundNavHistory(marketProvider, 30*time.Minute)

	// Settles past 调仓建议 against what the prices did, so the confidence recorded
	// on every target since 2026-08-27 has something to check it against. Built
	// before the rebalance because the rebalance reads its track record.
	rebalanceScoreService := application.NewRebalanceScoreService(application.RebalanceScoreServiceArgs{
		Targets: recommendationRepo,
		Nav:     fundNavHistory,
		Index:   indexHistory,
	})

	recommendationService := application.NewRecommendationService(application.RecommendationServiceArgs{
		Portfolios:  portfolioRepo,
		Runs:        recommendationRepo,
		Config:      settingsService,
		AI:          ai.NewRecommendationStructurer(),
		Validator:   marketdata.NewFundETFValidator(marketProvider),
		Quotes:      marketProvider,
		Flows:       sectorFlows,
		IndexCloses: indexHistory,
		Explorer:    sectorExplorer,
		Names:       nameResolver,
		IndustryMix: industryMixService,
		Trades:      tradeRepo,
		// How the earlier advice actually turned out, so the model can calibrate the
		// confidence it puts on this round rather than assigning it from scratch
		// every time.
		TrackRecord: rebalanceScoreService,
	})

	industryRunRepo := repository.NewIndustryRunRepository(conn)
	industryFundService := application.NewIndustryFundService(application.IndustryFundServiceArgs{
		Candidates:  marketdata.NewFundSearcher(0),
		Quotes:      marketProvider,
		Cache:       marketCacheRepo,
		AI:          ai.NewIndustryFundStructurer(),
		Runs:        industryRunRepo,
		Config:      settingsService,
		Flows:       sectorFlows,
		IndexCloses: indexHistory,
	})

	backtestService := application.NewRecommendationBacktestService(application.RecommendationBacktestServiceArgs{
		Runs:     industryRunRepo,
		RunList:  industryRunRepo,
		Nav:      fundNavHistory,
		Outcomes: repository.NewRecommendationOutcomeRepository(conn),
	})

	// Compresses each finished report into judgements a later price can settle,
	// and scores the ones that have aged past their window.
	verdictService := application.NewVerdictService(application.VerdictServiceArgs{
		Store:     verdictRepo,
		Generator: ai.NewVerdictStructurer(),
		Nav:       fundNavHistory,
		Index:     indexHistory,
	})

	newsService := application.NewNewsService(application.NewsServiceArgs{
		Fetcher:    news.NewFetcher(10 * time.Second),
		Repo:       newsRepo,
		Portfolios: portfolioRepo,
	})

	// Gathers what the app already knew about one code but kept on four
	// different pages.
	assetDetailService := application.NewAssetDetailService(application.AssetDetailServiceArgs{
		Portfolios: portfolioRepo,
		Quotes:     marketProvider,
		Fund:       fundPortfolios,
		Verdicts:   verdictRepo,
		News:       newsService,
		Industries: stockIndustries,
		Trades:     tradeRepo,
		Scorer:     verdictService,
	})

	// Answers questions from a snapshot the server assembles, so the model is
	// held to data it was actually given rather than what it can recall.
	askAnswerer := ai.NewAskAnswerer()
	askService := application.NewAskService(application.AskServiceArgs{
		Portfolios:  portfolioRepo,
		Quotes:      marketProvider,
		LookThrough: lookThroughService,
		Config:      settingsService,
		Generator:   askAnswerer,
		News:        newsService,
		Verdicts:    verdictRepo,
		// The account scope reads every book and the whole ledger, and needs neither
		// quotes nor look-through: it answers questions about money already recorded.
		AccountGenerator: askAnswerer,
		AllPortfolios:    portfolioRepo,
		AccountTrades:    tradeRepo,
	})

	newsDigestService := application.NewNewsDigestService(application.NewsDigestServiceArgs{
		News:     newsRepo,
		Digests:  repository.NewNewsDigestRepository(conn),
		AI:       ai.NewNewsDigestStructurer(),
		Config:   settingsService,
		Users:    userRepo,
		Notifier: notificationService,
	})

	dashboardService := application.NewDashboardService(application.DashboardServiceArgs{
		Portfolios:    portfolioRepo,
		Runs:          runRepo,
		Notifications: notificationService,
		Alerts:        alertRepo,
		Schedules:     scheduleRepo,
		Reports:       reportRepo,
		DailyTotals:   snapshotRepo,
		Trades:        tradeRepo,
	})

	alertService := application.NewAlertService(application.AlertServiceArgs{
		Alerts:        alertRepo,
		Prices:        marketCacheRepo,
		Notifications: notificationService,
		Portfolios:    portfolioRepo,
		Quotes:        marketProvider,
		CacheWriter:   marketCacheRepo,
		Config:        settingsService,
		Performance:   performanceService,
		Industry:      industryMixService,
	})

	quoteBatchService := application.NewQuoteBatchService(application.QuoteBatchServiceArgs{
		Quotes: marketProvider,
		Cache:  marketCacheRepo,
		Config: settingsService,
	})

	// Rules used to be evaluated only by an analysis run or by an evaluate_alerts
	// schedule the user also had to create, so an account that set up a stop-loss
	// and nothing else was never alerted.
	alertService.WithAllPortfolios(portfolioRepo).WithQuoteRefresher(quoteBatchService)

	snapshotService := application.NewPortfolioSnapshotService(application.PortfolioSnapshotServiceArgs{
		Portfolios: portfolioRepo,
		Snapshots:  snapshotRepo,
		Quotes:     quoteBatchService,
	})

	// WithQuotes enables 按行情更新金额: the ledger knows the shares, the quote source
	// knows the price, and the amounts are otherwise typed in by hand.
	tradeService := application.NewTradeService(tradeRepo, portfolioRepo).
		WithQuotes(quoteBatchService).
		WithSnapshots(snapshotService)

	// WithSnapshots keeps the asset trend in step with an edit: the daily sweep runs
	// on a timer, so a book edited in the afternoon otherwise kept the morning's value
	// until tomorrow.
	portfolioMgmt := application.NewPortfolioManagementService(portfolioRepo, nameResolver).
		WithSnapshots(snapshotService)
	watchlistService := application.NewWatchlistService(watchlistRepo)
	orchestrator := application.NewAnalysisOrchestrator(application.AnalysisOrchestratorArgs{
		Portfolios:     portfolioRepo,
		Runs:           runRepo,
		MarketCache:    marketCacheRepo,
		Analyzer:       portfolioService,
		Config:         settingsService,
		AlertEvaluator: alertService,
		Verdicts:       verdictService,
		Trades:         tradeRepo,
		Flows:          sectorFlows,
		IndexCloses:    indexHistory,
	})

	taskRegistry := task.New(task.Config{
		// Four, not two: a screenshot import can hold a worker for minutes (eleven
		// slices, each its own vision call) and it used to run on the request
		// goroutine instead of here, so at two workers one import would park half
		// the pool and leave an analysis queued behind it. Workers spend that time
		// waiting on upstream calls, so the extra two cost goroutines, not CPU.
		Workers: 4,
		Executors: task.Executors{
			QuickAnalysis: func(ctx context.Context, userID string, spec task.QuickAnalysisSpec, onProgress func(domain.AnalysisProgress)) (string, error) {
				return orchestrator.RunQuickAndPersist(ctx, userID, application.AnalyzePortfolioCommand{
					Holdings:     spec.Holdings,
					AIConfig:     spec.AIConfig,
					SourceConfig: spec.SourceConfig,
				}, onProgress)
			},
			PortfolioAnalysis: func(ctx context.Context, userID, portfolioID string, mode domain.AnalysisMode, onProgress func(domain.AnalysisProgress)) (string, error) {
				return orchestrator.RunModeAndPersist(ctx, userID, portfolioID, domain.TriggeredByManual, mode, onProgress)
			},
			Recommendation: func(ctx context.Context, userID, portfolioID string) (string, error) {
				return recommendationService.Generate(ctx, userID, application.GenerateRecommendationArgs{
					PortfolioID: portfolioID,
					TriggeredBy: domain.TriggeredByManual,
				})
			},
			IndustryRecommendation: func(ctx context.Context, userID, industry string) (string, error) {
				return industryFundService.Generate(ctx, userID, industry)
			},
			PortfolioImport: func(ctx context.Context, userID string, spec task.PortfolioImportSpec, onProgress func(domain.AnalysisProgress)) (string, error) {
				return importService.RunImportTask(ctx, userID, application.ImportTaskSpec{
					ImportID:    spec.ImportID,
					TotalAmount: spec.TotalAmount,
				}, onProgress)
			},
			OnTerminal: func(v task.TaskView) {
				severity := domain.SeverityInfo
				title := v.Label + "完成"
				if v.Status == task.StatusFailed {
					severity = domain.SeverityWarning
					title = v.Label + "失败"
				} else if v.Status == task.StatusCanceled {
					title = v.Label + "已取消"
				}
				body := "任务已" + string(v.Status)
				if v.Error != "" {
					body = v.Error
				}
				payload, _ := json.Marshal(map[string]string{
					"task_type":     string(v.Type),
					"result_run_id": v.ResultRunID,
					"portfolio_id":  v.PortfolioID,
				})
				_, _ = notificationService.Dispatch(context.Background(), v.UserID, domain.Notification{
					Kind:     domain.NotificationKindSystem,
					Severity: severity,
					Title:    title,
					BodyMD:   body,
					Payload:  payload,
				}, []string{"inapp"})
			},
		},
	})
	// The assistant proposes; it never writes. Every writer below is the same service
	// the corresponding form calls, so the guards those services carry keep applying.
	assistantService := application.NewAssistantService(application.AssistantServiceArgs{
		Portfolios: portfolioRepo,
		Watchlists: watchlistService,
		Alerts:     alertService,
		Router:     ai.NewAssistantRouter(),
		Extractors: ai.NewAssistantExtractors(),
		Ask:        askService,
		AskAccount: askService,
		Config:     settingsService,
		// Read-only, for the duplicate warning. Writes still go through tradeService.
		Ledger:          tradeRepo,
		Trades:          tradeService,
		BookWriter:      portfolioMgmt,
		WatchlistWriter: watchlistService,
		AlertWriter:     alertService,
		Screenshots:     application.NewScreenshotQueue(importStore, taskRegistry),
		Vision:          ai.NewAssistantVision(),
	})

	taskRegistry.Start()
	scheduleService := application.NewScheduleService(application.ScheduleServiceArgs{
		Schedules:     scheduleRepo,
		JobRuns:       jobRunRepo,
		Cron:          cronManager,
		Notifications: notificationService,
	})
	scheduleService.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(ctx context.Context, job domain.ScheduledJob) (string, error) {
		var p domain.RunPortfolioAnalysisPayload
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return "", fmt.Errorf("bad payload: %w", err)
		}
		if p.PortfolioID == "" {
			return "", fmt.Errorf("payload missing portfolio_id")
		}
		if err := application.SkipIfArchived(ctx, portfolioRepo, job.UserID, p.PortfolioID); err != nil {
			return "", err
		}
		runID, err := orchestrator.RunAndPersist(ctx, job.UserID, p.PortfolioID, domain.TriggeredByScheduled)
		if err != nil {
			return "", asJobTargetGone(err, "组合", p.PortfolioID)
		}
		return "分析完成，运行 " + runID, nil
	})
	scheduleService.RegisterHandler(domain.JobKindEvaluateAlerts, func(ctx context.Context, job domain.ScheduledJob) (string, error) {
		var p domain.RunPortfolioAnalysisPayload
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return "", fmt.Errorf("bad payload: %w", err)
		}
		if p.PortfolioID == "" {
			return "", fmt.Errorf("payload missing portfolio_id")
		}
		if err := application.SkipIfArchived(ctx, portfolioRepo, job.UserID, p.PortfolioID); err != nil {
			return "", err
		}
		summary, err := alertService.RefreshAndEvaluate(ctx, job.UserID, p.PortfolioID)
		if err != nil {
			return "", asJobTargetGone(err, "组合", p.PortfolioID)
		}
		return summary.String(), nil
	})
	scheduleService.RegisterHandler(domain.JobKindGenerateReport, func(ctx context.Context, job domain.ScheduledJob) (string, error) {
		var p domain.GenerateReportPayload
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return "", fmt.Errorf("bad payload: %w", err)
		}
		if p.TemplateID == "" {
			return "", fmt.Errorf("payload missing template_id")
		}
		runID, err := reportService.Render(ctx, job.UserID, p.TemplateID, "scheduled")
		if err != nil {
			return "", asJobTargetGone(err, "报表模板", p.TemplateID)
		}
		return "已生成报表，运行 " + runID, nil
	})
	scheduleService.RegisterHandler(domain.JobKindGenerateRecommendation, func(ctx context.Context, job domain.ScheduledJob) (string, error) {
		var p domain.GenerateRecommendationPayload
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return "", fmt.Errorf("bad payload: %w", err)
		}
		if p.PortfolioID == "" {
			return "", fmt.Errorf("payload missing portfolio_id")
		}
		if err := application.SkipIfArchived(ctx, portfolioRepo, job.UserID, p.PortfolioID); err != nil {
			return "", err
		}
		runID, err := recommendationService.Generate(ctx, job.UserID, application.GenerateRecommendationArgs{
			PortfolioID: p.PortfolioID,
			TriggeredBy: domain.TriggeredByScheduled,
		})
		if err != nil {
			return "", asJobTargetGone(err, "组合", p.PortfolioID)
		}
		return "已生成调仓建议，运行 " + runID, nil
	})
	scheduleService.RegisterHandler(domain.JobKindRefreshBacktest, func(ctx context.Context, job domain.ScheduledJob) (string, error) {
		var p domain.RefreshBacktestPayload
		// An absent payload is valid here: both fields fall back to the service's
		// defaults, which is what the simplest schedule form sends.
		if len(job.Payload) > 0 {
			if err := json.Unmarshal(job.Payload, &p); err != nil {
				return "", fmt.Errorf("bad payload: %w", err)
			}
		}
		result, err := backtestService.BacktestRecent(ctx, job.UserID, p.HorizonDays, p.Runs)
		if err != nil {
			return "", err
		}
		// The measurements are upserted as a side effect of computing them, so the
		// useful thing to report is how much of the sample is now answerable.
		return fmt.Sprintf("已刷新 %d 轮推荐的回测：%d/%d 只已到评估时点",
			result.RunsCovered, result.Summary.EvaluatedCount, result.Summary.PicksTotal), nil
	})
	if err := scheduleService.LoadAll(context.Background()); err != nil {
		log.Fatalf("scheduler load: %v", err)
	}

	// 资讯解读：每日盘前/午间/盘后各生成一次。时区固定为 Asia/Shanghai，
	// 不依赖容器时区（生产容器运行在 UTC）。
	// 只读已缓存新闻，与 20 分钟抓取循环解耦。
	const digestCronExpr = "CRON_TZ=Asia/Shanghai 30 8,12,15 * * *"
	if err := cronManager.Schedule("news-digest", digestCronExpr, func() {
		id, err := newsDigestService.Generate(context.Background())
		if err != nil {
			log.Printf("news digest: %v", err)
			return
		}
		if id == "" {
			log.Printf("news digest: skipped (no config or no new articles)")
			return
		}
		log.Printf("news digest: generated %s", id)
	}); err != nil {
		log.Fatalf("schedule news digest: %v", err)
	}

	cronManager.Start()

	// Global financial-news refresh: seed once on startup, then on an interval.
	// This is global/public data, so it runs as one background loop rather than
	// per-user scheduled jobs. The context is cancelled on shutdown (deferred
	// before conn.Close), so an in-flight fetch unwinds before the db closes.
	newsCtx, stopNews := context.WithCancel(context.Background())
	defer stopNews()
	go func() {
		refresh := func() {
			// This loop is a bare goroutine: an unrecovered panic in a feed
			// parser would take the whole backend down with it.
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("news refresh panicked: %v\n%s", rec, debug.Stack())
				}
			}()
			n, warnings, err := newsService.RefreshAll(newsCtx)
			if err != nil {
				log.Printf("news refresh: %v", err)
				return
			}
			log.Printf("news refresh: fetched %d items (%d warnings)", n, len(warnings))
		}
		refresh()
		ticker := time.NewTicker(20 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-newsCtx.Done():
				return
			case <-ticker.C:
				refresh()
			}
		}
	}()

	// Housekeeping: the market-data cache gains a row every time any page
	// refreshes a quote (a dashboard with ten holdings adds ten rows every two
	// minutes), and nothing ever read an observation older than a couple of
	// days. Left alone the table — and the single SQLite file it lives in —
	// grows without bound.
	housekeeping := housekeepingDeps{
		marketCache: marketCacheRepo,
		sessions:    sessionRepo,
		loginEvents: loginEventRepo,
	}
	go func() {
		sweep := func() { runHousekeeping(newsCtx, housekeeping, time.Now()) }
		sweep()
		ticker := time.NewTicker(12 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-newsCtx.Done():
				return
			case <-ticker.C:
				sweep()
			}
		}
	}()

	// Alert sweep: every enabled rule, every account, on a timer. Per-rule cooldown
	// and quiet hours already bound how often a firing rule can reach anyone, so
	// the interval only decides how quickly a breach is noticed — not how noisy it
	// is. Portfolios with no rules are skipped before any quote is fetched.
	go func() {
		sweep := func() {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("alert sweep panicked: %v\n%s", rec, debug.Stack())
				}
			}()
			n, err := alertService.EvaluateAll(newsCtx)
			if err != nil {
				log.Printf("alert sweep: %v", err)
				return
			}
			if n > 0 {
				log.Printf("alert sweep: evaluated %d portfolio(s) with rules", n)
			}
		}
		sweep()
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-newsCtx.Done():
				return
			case <-ticker.C:
				sweep()
			}
		}
	}()

	// Daily value snapshots: the performance curve used to be built from
	// completed analysis runs, so it only moved when the user asked an AI to look
	// at the portfolio. This records every portfolio's market value once per
	// Shanghai trading day, independent of analyses. Hourly ticks with a
	// per-portfolio "already done today" guard means a restart or a machine that
	// was asleep at the scheduled hour still gets the day's point.
	go func() {
		sweep := func() {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("snapshot sweep panicked: %v\n%s", rec, debug.Stack())
				}
			}()
			n, err := snapshotService.RecordAll(newsCtx)
			if err != nil {
				log.Printf("snapshot sweep: %v", err)
				return
			}
			if n > 0 {
				log.Printf("snapshot sweep: recorded %d portfolio value points", n)
			}
			// Warmed on the back of the same hourly pass over live books: the mix is
			// the slowest thing in the app on a cold cache, and both of its caches
			// hold for as long as the underlying data actually moves — so this is a
			// no-op on almost every run and pays the real cost in the background
			// rather than inside whichever request came first after expiry.
			industryMixService.WarmAllLogged(newsCtx)
		}
		sweep()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-newsCtx.Done():
				return
			case <-ticker.C:
				sweep()
			}
		}
	}()

	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase:       portfolioService,
		SettingsUseCase:        settingsService,
		ACPProber:              ai.NewCachingProber(ai.NewACPAnalyzer(), 600),
		QuoteBatchHandler:      httpapi.NewQuoteBatchHandler(quoteBatchService),
		SMTPTester:             smtpChannel,
		AIConfigTester:         ai.NewAnalyzerDispatcher(),
		PortfolioHandler:       httpapi.NewPortfolioHandler(portfolioMgmt, orchestrator, runRepo),
		RecommendationHandler:  httpapi.NewRecommendationHandler(recommendationService, portfolioRepo),
		IndustryFundHandler:    httpapi.NewIndustryFundHandler(industryFundService),
		BacktestHandler:        httpapi.NewBacktestHandler(backtestService),
		NewsHandler:            httpapi.NewNewsHandler(newsService),
		NewsDigestHandler:      httpapi.NewNewsDigestHandler(newsDigestService),
		SecurityNameHandler:    httpapi.NewSecurityNameHandler(nameResolver),
		WatchlistHandler:       httpapi.NewWatchlistHandler(watchlistService),
		ScheduleHandler:        httpapi.NewScheduleHandler(scheduleService, jobRunRepo).WithBackground(newsCtx),
		AlertHandler:           httpapi.NewAlertHandler(alertService),
		NotificationHandler:    httpapi.NewNotificationHandler(notificationService),
		PerformanceHandler:     httpapi.NewPerformanceHandler(performanceService, portfolioRepo),
		DashboardHandler:       httpapi.NewDashboardHandler(dashboardService),
		ReportHandler:          httpapi.NewReportHandler(reportService, reportsDir),
		PortfolioImportHandler: httpapi.NewPortfolioImportHandler(importService, importStore, taskRegistry),
		TaskHandler:            httpapi.NewTaskHandler(taskRegistry, settingsService),
		Auth:                   authService,
		Tickets:                streamTickets,
		StreamTicketHandler:    httpapi.NewStreamTicketHandler(streamTickets),
		AuthHandler:            httpapi.NewAuthHandler(authService).WithFlags(settingsRepo),
		Accounts:               accountService,
		AccountHandler:         httpapi.NewAccountHandler(accountService),
		LoginEventHandler:      httpapi.NewLoginEventHandler(loginEventRepo),
		BackupHandler: httpapi.NewBackupHandler(portfolioMgmt, watchlistService, alertService, tradeRepo).
			WithConfig(reportService, scheduleService),
		RestoreHandler: httpapi.NewRestoreHandler(portfolioMgmt, watchlistService, alertService, tradeService).
			WithConfig(reportService, scheduleService),
		PositionChangeHandler: httpapi.NewPositionChangeHandler(application.NewPositionChangeService(snapshotRepo)),
		SnapshotHandler:       httpapi.NewSnapshotHandler(snapshotService),
		TradeHandler:          httpapi.NewTradeHandler(tradeService),
		LookThroughHandler:    httpapi.NewLookThroughHandler(lookThroughService),
		IndustryMixHandler:    httpapi.NewIndustryMixHandler(industryMixService),
		// The raw provider, not the 30-minute indexHistory cache: the board's last
		// bar is the live session, and the service keeps its own one-minute cache.
		SevereMoveHandler: httpapi.NewSevereMoveHandler(application.NewSevereMoveService(
			marketdata.NewSevereMoveCandidateProvider(0),
			marketdata.NewIndexHistoryProvider(marketdata.IndexHistoryArgs{}))),
		VerdictHandler:        httpapi.NewVerdictHandler(verdictService),
		RebalanceScoreHandler: httpapi.NewRebalanceScoreHandler(rebalanceScoreService),
		AskHandler:            httpapi.NewAskHandler(askService),
		AssetDetailHandler:    httpapi.NewAssetDetailHandler(assetDetailService),
		AssistantHandler:      httpapi.NewAssistantHandler(assistantService),
		AccountAIHandler:      httpapi.NewAccountAIHandler(settingsService, accountService),
		AllowedOrigins:        allowedOrigins,
	})

	server := &http.Server{
		Addr:    ":" + port,
		Handler: router,
		// Headers are small and instant; anything slower is a client dribbling
		// bytes to hold a connection open.
		ReadHeaderTimeout: 5 * time.Second,
		// Covers the body too. Generous because the screenshot upload is 8MB and
		// a phone on a bad connection is a legitimate slow client — but bounded,
		// so a request that stops sending mid-body eventually frees its slot
		// instead of occupying one until the process restarts.
		ReadTimeout: 2 * time.Minute,
		// Deliberately no WriteTimeout: the task stream is a long-lived SSE
		// response and a write deadline would cut it off at a fixed age, which is
		// exactly what it exists not to do. The screenshot import's own budget
		// (150s, under the browser's 180s) bounds the slow handler instead.
		//
		// IdleTimeout is what actually reclaims keep-alive connections; without
		// it Go falls back to ReadTimeout, so before this there was no bound at
		// all and an idle connection lived until the peer dropped it.
		IdleTimeout: 3 * time.Minute,
	}

	go func() {
		log.Printf("Server is running on :%s (db=%s)", port, dbPath)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server start failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server shutdown failed: %v", err)
	}
	// Stop accepting new background tasks. In-flight task goroutines finish on
	// their own (in-memory state, single-user local tool) and are not awaited.
	taskRegistry.Stop()
	// Stop the scheduler and give in-flight jobs a bounded window to finish
	// before the deferred conn.Close() runs (avoids "database is closed" on a
	// mid-flight scheduled analysis). Bounded so a slow job can't hang shutdown.
	stopCtx := cronManager.Stop()
	select {
	case <-stopCtx.Done():
	case <-time.After(5 * time.Second):
		log.Println("scheduler stop timed out; abandoning in-flight jobs")
	}
	log.Println("Server stopped")
}

func envOrDefault(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func allowedOriginsFromEnv(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	}

	parts := strings.Split(value, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		origins = append(origins, origin)
	}
	return origins
}

// housekeepingDeps are the tables that only ever grow. Grouped so the sweep can
// be exercised without standing up the whole process.
type housekeepingDeps struct {
	marketCache interface {
		Prune(ctx context.Context, before int64) (int64, error)
	}
	sessions interface {
		DeleteExpired(ctx context.Context, now time.Time) (int64, error)
	}
	loginEvents interface {
		Prune(ctx context.Context, before time.Time) (int64, error)
	}
}

// runHousekeeping expires what nothing reads any more. Every step is
// best-effort and independent: one failing table must not stop the others, and
// a panic here must not take the process down (this runs on a bare goroutine).
func runHousekeeping(ctx context.Context, deps housekeepingDeps, now time.Time) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("housekeeping panicked: %v\n%s", rec, debug.Stack())
		}
	}()

	if deps.marketCache != nil {
		if n, err := deps.marketCache.Prune(ctx, now.Add(-marketCacheRetention).Unix()); err != nil {
			log.Printf("market cache prune: %v", err)
		} else if n > 0 {
			log.Printf("market cache prune: removed %d observations older than %s", n, marketCacheRetention)
		}
	}
	// Expired sessions are dead rows that also happen to be stale credentials;
	// the repository could always delete them, nothing ever called it.
	if deps.sessions != nil {
		if n, err := deps.sessions.DeleteExpired(ctx, now); err != nil {
			log.Printf("session prune: %v", err)
		} else if n > 0 {
			log.Printf("session prune: removed %d expired sessions", n)
		}
	}
	if deps.loginEvents != nil {
		if n, err := deps.loginEvents.Prune(ctx, now.Add(-loginEventRetention)); err != nil {
			log.Printf("login event prune: %v", err)
		} else if n > 0 {
			log.Printf("login event prune: removed %d events older than %s", n, loginEventRetention)
		}
	}
}

// asJobTargetGone turns a "the thing this job points at is gone" repository
// error into the sentinel ScheduleService retires the job on. Without it a
// schedule whose portfolio was deleted fails on every tick, forever.
func asJobTargetGone(err error, what, id string) error {
	if errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("%w：%s %s 已删除", application.ErrJobTargetGone, what, id)
	}
	return err
}
