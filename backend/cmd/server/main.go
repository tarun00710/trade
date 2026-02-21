package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/sirupsen/logrus"
	"github.com/tarun/trading-alert-backend/internal/alerts"
	"github.com/tarun/trading-alert-backend/internal/alerts/telegram"
	"github.com/tarun/trading-alert-backend/internal/api"
	"github.com/tarun/trading-alert-backend/internal/api/handlers"
	"github.com/tarun/trading-alert-backend/internal/backtesting"
	"github.com/tarun/trading-alert-backend/internal/config"
	"github.com/tarun/trading-alert-backend/internal/market"
	_ "github.com/tarun/trading-alert-backend/internal/market/yahoo" // Register Yahoo provider
	"github.com/tarun/trading-alert-backend/internal/patterns"
	"github.com/tarun/trading-alert-backend/internal/scheduler"
	"github.com/tarun/trading-alert-backend/internal/storage/sqlite"
)

func main() {
	// Parse command line flags
	configPath := flag.String("config", "./configs/config.yaml", "Path to configuration file")
	flag.Parse()

	// Setup logger
	log := logrus.New()
	log.SetFormatter(&logrus.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02 15:04:05",
	})
	log.SetLevel(logrus.InfoLevel)

	log.Info("Starting Trading Alert System...")

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Set log level from config
	switch cfg.Logging.Level {
	case "debug":
		log.SetLevel(logrus.DebugLevel)
	case "warn":
		log.SetLevel(logrus.WarnLevel)
	case "error":
		log.SetLevel(logrus.ErrorLevel)
	default:
		log.SetLevel(logrus.InfoLevel)
	}

	log.Infof("Configuration loaded from %s", *configPath)
	log.Infof("Provider: %s", cfg.Market.Provider)
	log.Infof("Symbols: %v", cfg.Watchlist.Symbols)
	log.Infof("Timeframes: %v", cfg.Watchlist.Timeframes)

	// Initialize database
	repo, err := sqlite.NewSQLiteRepository(cfg.Database.SQLite.Path)
	if err != nil {
		log.Fatalf("Failed to create database repository: %v", err)
	}
	defer repo.Close()

	ctx := context.Background()
	if err := repo.Initialize(ctx); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	log.Info("Database initialized")

	// Initialize market data provider
	provider, err := market.NewProvider(
		market.ProviderType(cfg.Market.Provider),
		cfg.GetProviderConfig(),
	)
	if err != nil {
		log.Fatalf("Failed to create market provider: %v", err)
	}
	log.Infof("Market provider initialized: %s", provider.GetProviderName())

	// Initialize pattern detector with v3 settings (relaxed hard gates)
	detector := patterns.NewFVGDetectorV3()
	detector.MinGapPercentage = cfg.Patterns.MinGapPercentage
	log.Info("Pattern detector initialized (v3 relaxed)")

	// Initialize Telegram notifier
	var notifier alerts.Notifier
	telegramNotifier, err := telegram.NewTelegramNotifier(
		cfg.Telegram.BotToken,
		cfg.Telegram.ChatID,
		cfg.Telegram.Enabled,
	)
	if err != nil {
		log.Warnf("Failed to create Telegram notifier: %v", err)
	} else {
		notifier = telegramNotifier
		if telegramNotifier.IsEnabled() {
			log.Info("Telegram notifier initialized and enabled")
		} else {
			log.Warn("Telegram notifier disabled - configure bot_token and chat_id in config.yaml")
		}
	}

	// Initialize scheduler
	sched, err := scheduler.NewScheduler(scheduler.Config{
		Provider:    provider,
		Detector:    detector,
		Repository:  repo,
		Notifier:    notifier,
		Symbols:     cfg.Watchlist.Symbols,
		Timeframes:  cfg.GetTimeframes(),
		MarketHours: cfg.GetMarketHours(),
		Logger:      log,
	})
	if err != nil {
		log.Fatalf("Failed to create scheduler: %v", err)
	}
	log.Info("Scheduler initialized")

	// Initialize backtesting engine
	backtestEngine := backtesting.NewBacktestEngine(provider, repo, detector, log)
	log.Info("Backtesting engine initialized")

	// Initialize HTTP handlers
	patternHandler := handlers.NewPatternHandler(repo)
	symbolHandler := handlers.NewSymbolHandler(repo, provider)
	configHandler := handlers.NewConfigHandler(cfg, sched, notifier)
	backtestHandler := handlers.NewBacktestHandler(backtestEngine, repo, provider)

	// Setup router
	router := api.SetupRouter(api.RouterConfig{
		PatternHandler:  patternHandler,
		SymbolHandler:   symbolHandler,
		ConfigHandler:   configHandler,
		BacktestHandler: backtestHandler,
		Mode:            cfg.Server.Mode,
	})
	log.Info("HTTP router initialized")

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start scheduler
	if err := sched.Start(ctx); err != nil {
		log.Fatalf("Failed to start scheduler: %v", err)
	}
	log.Info("Scheduler started")

	// Start HTTP server in goroutine
	go func() {
		addr := fmt.Sprintf("%s:%s", cfg.Server.Host, cfg.Server.Port)
		log.Infof("Starting HTTP server on %s", addr)
		if err := router.Run(addr); err != nil {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}()

	// Print startup info
	log.Info("=================================")
	log.Info("Trading Alert System is running!")
	log.Infof("API: http://%s:%s/api/v1", cfg.Server.Host, cfg.Server.Port)
	log.Infof("Health: http://%s:%s/health", cfg.Server.Host, cfg.Server.Port)
	log.Info("Press Ctrl+C to stop")
	log.Info("=================================")

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("Shutting down...")

	// Stop scheduler
	if err := sched.Stop(); err != nil {
		log.Errorf("Error stopping scheduler: %v", err)
	}

	// Cancel context
	cancel()

	log.Info("Shutdown complete")
}
