package telegram

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/sirupsen/logrus"
	"github.com/tarun/trading-alert-backend/internal/patterns"
)

// TelegramNotifier sends alerts via Telegram
type TelegramNotifier struct {
	bot     *bot.Bot
	chatID  int64
	enabled bool
	log     *logrus.Logger
}

// NewTelegramNotifier creates a new Telegram notifier
func NewTelegramNotifier(botToken string, chatID int64, enabled bool) (*TelegramNotifier, error) {
	log := logrus.New()
	log.SetLevel(logrus.InfoLevel)

	if !enabled || botToken == "" || chatID == 0 {
		log.Warn("Telegram notifier is disabled or not configured")
		return &TelegramNotifier{
			enabled: false,
			log:     log,
		}, nil
	}

	b, err := bot.New(botToken)
	if err != nil {
		return nil, fmt.Errorf("failed to create telegram bot: %w", err)
	}

	return &TelegramNotifier{
		bot:     b,
		chatID:  chatID,
		enabled: true,
		log:     log,
	}, nil
}

// GetChannelName returns the channel name
func (t *TelegramNotifier) GetChannelName() string {
	return "telegram"
}

// IsEnabled returns true if the notifier is enabled
func (t *TelegramNotifier) IsEnabled() bool {
	return t.enabled
}

// SendPatternAlert sends an alert when a pattern is detected
func (t *TelegramNotifier) SendPatternAlert(ctx context.Context, pattern patterns.DetectedPattern) error {
	if !t.enabled {
		return nil
	}

	message := t.formatPatternMessage(pattern)

	// Use plain text to avoid Markdown escaping issues
	_, err := t.bot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: t.chatID,
		Text:   message,
	})

	if err != nil {
		t.log.Errorf("Failed to send Telegram alert: %v", err)
		return fmt.Errorf("failed to send telegram message: %w", err)
	}

	t.log.Infof("Telegram alert sent for pattern %s", pattern.ID)
	return nil
}

// SendPatternFilledAlert sends an alert when a pattern is filled (IFVG)
func (t *TelegramNotifier) SendPatternFilledAlert(ctx context.Context, pattern patterns.DetectedPattern) error {
	if !t.enabled {
		return nil
	}

	message := t.formatPatternFilledMessage(pattern)

	// Use plain text to avoid Markdown escaping issues
	_, err := t.bot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: t.chatID,
		Text:   message,
	})

	if err != nil {
		t.log.Errorf("Failed to send Telegram IFVG alert: %v", err)
		return fmt.Errorf("failed to send telegram message: %w", err)
	}

	t.log.Infof("Telegram IFVG alert sent for pattern %s", pattern.ID)
	return nil
}

// SendTestMessage sends a test message
func (t *TelegramNotifier) SendTestMessage(ctx context.Context) error {
	if !t.enabled {
		return fmt.Errorf("telegram notifier is not enabled")
	}

	message := fmt.Sprintf("🔔 Trading Alert System\n\n"+
		"✅ Telegram connection successful!\n\n"+
		"This is a test message from your Trading Alert System.\n"+
		"You will receive alerts here when FVG patterns are detected.\n\n"+
		"Sent at: %s", time.Now().Format("15:04:05"))

	_, err := t.bot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: t.chatID,
		Text:   message,
	})

	if err != nil {
		return fmt.Errorf("failed to send test message: %w", err)
	}

	return nil
}

// formatPatternMessage formats a pattern detection alert message with institutional markers
func (t *TelegramNotifier) formatPatternMessage(pattern patterns.DetectedPattern) string {
	tradeType := "LONG"
	if pattern.PatternType.IsBearish() {
		tradeType = "SHORT"
	}

	// Clean symbol name (remove exchange suffix for display)
	displaySymbol := cleanSymbol(pattern.Symbol)

	var sb strings.Builder

	// Header with quality score and priority
	breakEmoji := pattern.BreakType.GetEmoji()
	priorityLabel := ""
	if pattern.AlertPriority == 1 {
		priorityLabel = "P1 HOLY GRAIL"
	} else if pattern.AlertPriority == 2 {
		priorityLabel = "P2 TREND"
	}

	// Calculate quality score for display (simplified estimation)
	qualityScore := t.estimateQualityScore(pattern)
	qualityLabel := "Medium"
	if qualityScore >= 75 {
		qualityLabel = "High"
	} else if qualityScore < 50 {
		qualityLabel = "Low"
	}

	sb.WriteString(fmt.Sprintf("🎯 V3 A+ Signal: %s %s\n\n", displaySymbol, breakEmoji))
	sb.WriteString(fmt.Sprintf("Quality: %.0f%% (%s)\n", qualityScore, qualityLabel))
	if priorityLabel != "" {
		sb.WriteString(fmt.Sprintf("Priority: %s\n", priorityLabel))
	}
	sb.WriteString("\n")

	// Trade Setup Section
	sb.WriteString("📊 Trade Setup:\n")

	// Calculate proper entry/SL/target for display
	var entry, stopLoss, target, risk float64
	if len(pattern.Candles) >= 3 {
		swingPivot := pattern.Candles[0]
		if pattern.PatternType.IsBullish() {
			entry = pattern.GapHigh
			stopLoss = swingPivot.Low * 0.999
			risk = entry - stopLoss
			target = entry + (risk * 2.5)
		} else {
			entry = pattern.GapLow
			stopLoss = swingPivot.High * 1.001
			risk = stopLoss - entry
			target = entry - (risk * 2.5)
		}

		sb.WriteString(fmt.Sprintf("Direction: %s\n", tradeType))
		sb.WriteString(fmt.Sprintf("Entry: %.2f\n", entry))
		sb.WriteString(fmt.Sprintf("Stop Loss: %.2f\n", stopLoss))
		sb.WriteString(fmt.Sprintf("Target (2.5R): %.2f\n", target))
		sb.WriteString(fmt.Sprintf("Risk: %.2f pts\n", risk))
	} else {
		sb.WriteString(fmt.Sprintf("Direction: %s\n", tradeType))
		sb.WriteString(fmt.Sprintf("Gap High: %.2f\n", pattern.GapHigh))
		sb.WriteString(fmt.Sprintf("Gap Low: %.2f\n", pattern.GapLow))
	}
	sb.WriteString("\n")

	// Institutional Markers Section
	sb.WriteString("🏛️ Institutional Markers:\n")

	// Market Tide alignment
	if pattern.MarketTideAligned {
		sb.WriteString("✅ Nifty Tide Aligned\n")
	} else {
		sb.WriteString("⚠️ Against Nifty Tide\n")
	}

	// OB Confluence
	if pattern.OBOverlapPercent >= 50 {
		sb.WriteString(fmt.Sprintf("✅ OB Confluence: %.0f%%\n", pattern.OBOverlapPercent))
	} else if pattern.OBOverlapPercent > 0 {
		sb.WriteString(fmt.Sprintf("⚠️ Weak OB Confluence: %.0f%%\n", pattern.OBOverlapPercent))
	} else {
		sb.WriteString("❌ No OB Confluence\n")
	}

	// Structure break
	if pattern.BreakType == patterns.BreakTypeMSS {
		sb.WriteString("✅ Structure: MSS Confirmed\n")
	} else if pattern.BreakType == patterns.BreakTypeBOS {
		sb.WriteString("✅ Structure: BOS Confirmed\n")
	} else {
		sb.WriteString("❌ No Structure Break\n")
	}

	// Kill Zone
	if pattern.InKillZone {
		// Determine which session
		hour := pattern.DetectedAt.Hour()
		session := "Morning Session"
		if hour >= 14 {
			session = "Afternoon Session"
		}
		sb.WriteString(fmt.Sprintf("✅ Kill Zone: %s\n", session))
	} else {
		sb.WriteString("⚠️ Outside Kill Zone\n")
	}

	// Liquidity Sweep (especially important for bearish)
	if pattern.HasLiquiditySweep {
		sb.WriteString(fmt.Sprintf("✅ Liquidity Sweep: %.2f\n", pattern.SweptLevel))
	} else if pattern.PatternType.IsBearish() {
		sb.WriteString("⚠️ No Liquidity Sweep\n")
	}

	// Displacement
	if pattern.BodyWickRatio >= 0.80 {
		sb.WriteString(fmt.Sprintf("✅ Strong Displacement: %.0f%%\n", pattern.BodyWickRatio*100))
	} else if pattern.BodyWickRatio >= 0.70 {
		sb.WriteString(fmt.Sprintf("⚠️ Moderate Displacement: %.0f%%\n", pattern.BodyWickRatio*100))
	}

	sb.WriteString("\n")

	// Metadata
	sb.WriteString(fmt.Sprintf("Symbol: %s | TF: %s\n", displaySymbol, pattern.Timeframe))
	sb.WriteString(fmt.Sprintf("Time: %s\n", pattern.DetectedAt.Format("15:04:05")))
	sb.WriteString(fmt.Sprintf("\nID: %s", pattern.ID[:8]))

	return sb.String()
}

// estimateQualityScore provides a simplified quality score estimate for display
func (t *TelegramNotifier) estimateQualityScore(pattern patterns.DetectedPattern) float64 {
	score := 50.0

	// Structure factor (30%)
	if pattern.BreakType == patterns.BreakTypeMSS {
		score += 30
	} else if pattern.BreakType == patterns.BreakTypeBOS {
		score += 24
	}

	// Displacement factor (25%)
	if pattern.BodyWickRatio >= 0.80 {
		score += 25
	} else if pattern.BodyWickRatio >= 0.70 {
		score += 15
	}

	// Confluence factor (25%)
	if pattern.OBOverlapPercent >= 50 {
		score += 25
	} else if pattern.OBOverlapPercent >= 25 {
		score += 12
	}

	// Apply penalties
	if !pattern.InKillZone {
		score *= 0.7
	}
	if pattern.MitigationPercent > 25 {
		score *= 0.5
	}
	if pattern.PatternType.IsBearish() && !pattern.HasLiquiditySweep {
		score *= 0.85
	}

	if score > 100 {
		score = 100
	}
	return score
}

// formatPatternFilledMessage formats an IFVG (pattern filled) alert message
func (t *TelegramNotifier) formatPatternFilledMessage(pattern patterns.DetectedPattern) string {
	emoji := pattern.PatternType.GetEmoji()
	direction := "Bullish"
	if pattern.PatternType.IsBearish() {
		direction = "Bearish"
	}

	displaySymbol := cleanSymbol(pattern.Symbol)

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%s %s FVG Filled (IFVG)\n\n", emoji, direction))
	sb.WriteString(fmt.Sprintf("Symbol: %s\n", displaySymbol))
	sb.WriteString(fmt.Sprintf("Timeframe: %s\n", pattern.Timeframe))
	sb.WriteString(fmt.Sprintf("Filled at: %s\n\n", pattern.DetectedAt.Format("15:04:05")))

	sb.WriteString("Gap Zone (Filled):\n")
	sb.WriteString(fmt.Sprintf("  High: %.2f\n", pattern.GapHigh))
	sb.WriteString(fmt.Sprintf("  Low: %.2f\n", pattern.GapLow))
	sb.WriteString(fmt.Sprintf("  Midpoint: %.2f\n\n", pattern.GetMidpoint()))

	sb.WriteString("Gap has been mitigated. Watch for reaction.")

	return sb.String()
}

// cleanSymbol removes exchange suffix from symbol for display
func cleanSymbol(symbol string) string {
	// Remove .NS or .BO suffix
	if strings.HasSuffix(symbol, ".NS") {
		return strings.TrimSuffix(symbol, ".NS") + " (NSE)"
	}
	if strings.HasSuffix(symbol, ".BO") {
		return strings.TrimSuffix(symbol, ".BO") + " (BSE)"
	}
	return symbol
}
