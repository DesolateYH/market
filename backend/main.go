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
	"market-backend/internal/infrastructure/marketdata"
	httpapi "market-backend/internal/interfaces/http"

	"github.com/gin-gonic/gin"
)

func main() {
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	port := envOrDefault("PORT", "8000")
	allowedOrigins := strings.Split(envOrDefault("ALLOWED_ORIGINS", "http://localhost:5173"), ",")

	portfolioService := application.NewPortfolioService(application.PortfolioServiceArgs{
		MarketDataProvider: marketdata.NewProvider(marketdata.ProviderArgs{Timeout: 10 * time.Second}),
		AIAnalyzer:         ai.NewOpenAIAnalyzer(),
	})
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: portfolioService,
		AllowedOrigins:   allowedOrigins,
	})

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("Server is running on :%s", port)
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
