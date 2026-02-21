package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tarun/trading-alert-backend/internal/api/handlers"
)

// RouterConfig holds configuration for setting up the router
type RouterConfig struct {
	PatternHandler  *handlers.PatternHandler
	SymbolHandler   *handlers.SymbolHandler
	ConfigHandler   *handlers.ConfigHandler
	BacktestHandler *handlers.BacktestHandler
	Mode            string // "debug" or "release"
}

// SetupRouter creates and configures the Gin router
func SetupRouter(cfg RouterConfig) *gin.Engine {
	// Set Gin mode
	if cfg.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.Default()

	// Add CORS middleware
	r.Use(corsMiddleware())

	// Health check endpoint
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":    "healthy",
			"timestamp": time.Now().Format(time.RFC3339),
		})
	})

	// API v1 routes
	v1 := r.Group("/api/v1")
	{
		// Pattern endpoints
		patterns := v1.Group("/patterns")
		{
			patterns.GET("", cfg.PatternHandler.GetPatterns)
			patterns.GET("/active", cfg.PatternHandler.GetActivePatterns)
			patterns.GET("/:id", cfg.PatternHandler.GetPattern)
			patterns.GET("/symbol/:symbol", cfg.PatternHandler.GetPatternsBySymbol)
			patterns.GET("/timeframe/:timeframe", cfg.PatternHandler.GetPatternsByTimeframe)
			patterns.GET("/stats", cfg.PatternHandler.GetStats)
			patterns.DELETE("/:id", cfg.PatternHandler.DeletePattern)
		}

		// Symbol/Watchlist endpoints
		symbols := v1.Group("/symbols")
		{
			symbols.GET("", cfg.SymbolHandler.GetWatchlist)
			symbols.POST("", cfg.SymbolHandler.AddSymbol)
			symbols.DELETE("/:symbol", cfg.SymbolHandler.RemoveSymbol)
			symbols.GET("/:symbol/validate", cfg.SymbolHandler.ValidateSymbol)
		}

		// Configuration endpoints
		config := v1.Group("/config")
		{
			config.GET("", cfg.ConfigHandler.GetConfig)
			config.GET("/status", cfg.ConfigHandler.GetSystemStatus)
			config.POST("/run-now", cfg.ConfigHandler.RunNow)
		}

		// Test endpoints
		test := v1.Group("/test")
		{
			test.POST("/telegram", cfg.ConfigHandler.TestTelegram)
		}

		// Backtest endpoints
		if cfg.BacktestHandler != nil {
			backtest := v1.Group("/backtest")
			{
				backtest.POST("/run", cfg.BacktestHandler.RunBacktest)
				backtest.GET("/quick/:symbol/:timeframe", cfg.BacktestHandler.QuickBacktest)
				backtest.GET("/results", cfg.BacktestHandler.GetBacktestResults)
				backtest.GET("/results/:id", cfg.BacktestHandler.GetBacktestResult)
				backtest.GET("/trades", cfg.BacktestHandler.GetSimulatedTrades)
			}

			// Pattern quality and trade recommendation endpoints
			patterns.GET("/:id/score", cfg.BacktestHandler.GetPatternQualityScore)
			patterns.GET("/:id/trade", cfg.BacktestHandler.GetTradeRecommendation)
		}
	}

	return r
}

// corsMiddleware adds CORS headers for the React frontend
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}
