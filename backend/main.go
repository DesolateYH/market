package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/infrastructure/ai"
	"market-backend/internal/infrastructure/db"
	"market-backend/internal/infrastructure/marketdata"
	"market-backend/internal/infrastructure/repository"
	"market-backend/internal/infrastructure/source"
	httpapi "market-backend/internal/interfaces/http"

	"github.com/gin-gonic/gin"
)

func main() {
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	port := envOrDefault("PORT", "8000")
	allowedOrigins := strings.Split(envOrDefault("ALLOWED_ORIGINS", "http://localhost:5173"), ",")
	dbPath := envOrDefault("DB_PATH", "./data/app.db")

	conn, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}
	defer conn.Close()

	if err := db.Migrate(context.Background(), conn); err != nil {
		log.Fatalf("db migrate: %v", err)
	}

	settingsRepo := repository.NewSettingsRepository(conn)
	settingsService := application.NewSettingsService(settingsRepo)

	portfolioService := application.NewPortfolioService(application.PortfolioServiceArgs{
		MarketDataProvider: marketdata.NewProvider(marketdata.ProviderArgs{Timeout: 10 * time.Second}),
		SourceCollector: source.NewCollector(source.CollectorArgs{
			Timeout:     10 * time.Second,
			WebSearcher: ai.NewOpenAIWebSearcher(20 * time.Second),
		}),
		AIAnalyzer: ai.NewOpenAIAnalyzer(),
	})

	portfolioRepo := repository.NewPortfolioRepository(conn)
	watchlistRepo := repository.NewWatchlistRepository(conn)
	runRepo := repository.NewAnalysisRunRepository(conn)
	marketCacheRepo := repository.NewMarketCacheRepository(conn)

	portfolioMgmt := application.NewPortfolioManagementService(portfolioRepo)
	watchlistService := application.NewWatchlistService(watchlistRepo)
	orchestrator := application.NewAnalysisOrchestrator(application.AnalysisOrchestratorArgs{
		Portfolios:  portfolioRepo,
		Runs:        runRepo,
		MarketCache: marketCacheRepo,
		Analyzer:    portfolioService,
		Config:      settingsService,
	})

	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: portfolioService,
		SettingsUseCase:  settingsService,
		PortfolioHandler: httpapi.NewPortfolioHandler(portfolioMgmt, orchestrator, runRepo),
		WatchlistHandler: httpapi.NewWatchlistHandler(watchlistService),
		AllowedOrigins:   allowedOrigins,
	})

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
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
	log.Println("Server stopped")
}

func envOrDefault(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}
