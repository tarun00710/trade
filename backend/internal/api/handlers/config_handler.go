package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tarun/trading-alert-backend/internal/alerts"
	"github.com/tarun/trading-alert-backend/internal/config"
	"github.com/tarun/trading-alert-backend/internal/market"
	"github.com/tarun/trading-alert-backend/internal/scheduler"
)

// ConfigHandler handles configuration-related HTTP requests
type ConfigHandler struct {
	config    *config.Config
	scheduler *scheduler.Scheduler
	notifier  alerts.Notifier
}

// NewConfigHandler creates a new config handler
func NewConfigHandler(cfg *config.Config, sched *scheduler.Scheduler, notifier alerts.Notifier) *ConfigHandler {
	return &ConfigHandler{
		config:    cfg,
		scheduler: sched,
		notifier:  notifier,
	}
}

// GetConfig returns the current configuration (safe fields only)
func (h *ConfigHandler) GetConfig(c *gin.Context) {
	// Return only safe configuration fields (no secrets)
	c.JSON(http.StatusOK, gin.H{
		"server": gin.H{
			"port": h.config.Server.Port,
			"host": h.config.Server.Host,
			"mode": h.config.Server.Mode,
		},
		"market": gin.H{
			"provider": h.config.Market.Provider,
		},
		"watchlist": gin.H{
			"symbols":    h.config.Watchlist.Symbols,
			"timeframes": h.config.Watchlist.Timeframes,
		},
		"patterns": gin.H{
			"enable_fvg":          h.config.Patterns.EnableFVG,
			"enable_ifvg":         h.config.Patterns.EnableIFVG,
			"min_gap_percentage":  h.config.Patterns.MinGapPercentage,
		},
		"telegram": gin.H{
			"enabled":   h.config.Telegram.Enabled,
			"connected": h.config.IsTelegramEnabled(),
		},
		"market_hours": gin.H{
			"timezone":      h.config.MarketHours.Timezone,
			"open_time":     h.config.MarketHours.OpenTime,
			"close_time":    h.config.MarketHours.CloseTime,
			"skip_weekends": h.config.MarketHours.SkipWeekends,
		},
	})
}

// GetSystemStatus returns the current system status
func (h *ConfigHandler) GetSystemStatus(c *gin.Context) {
	// Check market hours
	isMarketOpen, _ := market.IsWithinMarketHours(h.config.GetMarketHours())

	// Get scheduler status
	schedStatus := h.scheduler.GetStatus()

	c.JSON(http.StatusOK, gin.H{
		"status":         "running",
		"timestamp":      time.Now().Format(time.RFC3339),
		"market_open":    isMarketOpen,
		"scheduler":      schedStatus,
		"telegram_enabled": h.notifier != nil && h.notifier.IsEnabled(),
		"provider":       h.config.Market.Provider,
	})
}

// RunNow triggers an immediate analysis
func (h *ConfigHandler) RunNow(c *gin.Context) {
	if h.scheduler == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "scheduler not available"})
		return
	}

	// Run in background
	go h.scheduler.RunNow(c.Request.Context())

	c.JSON(http.StatusOK, gin.H{
		"message": "analysis triggered",
		"timestamp": time.Now().Format(time.RFC3339),
	})
}

// TestTelegram sends a test Telegram message
func (h *ConfigHandler) TestTelegram(c *gin.Context) {
	if h.notifier == nil || !h.notifier.IsEnabled() {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "telegram is not configured or enabled",
			"help":  "Update config.yaml with your bot_token and chat_id",
		})
		return
	}

	err := h.notifier.SendTestMessage(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "failed to send test message",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "test message sent successfully",
		"channel": h.notifier.GetChannelName(),
	})
}
