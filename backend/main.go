package main

import (
	"log"
	"market-backend/api"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.Default()

	// 允许跨域
	r.Use(cors.Default())

	apiGroup := r.Group("/api")
	{
		apiGroup.GET("/health", api.HealthCheck)
		apiGroup.GET("/fund/info", api.GetFundInfo)
		apiGroup.POST("/analyze", api.AnalyzePortfolio)
	}

	log.Println("Server is running on :8000")
	if err := r.Run(":8000"); err != nil {
		log.Fatalf("Server start failed: %v", err)
	}
}
