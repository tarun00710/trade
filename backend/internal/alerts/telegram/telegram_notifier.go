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

// formatPatternMessage formats a pattern detection alert message as Trade Card
func (t *TelegramNotifier) formatPatternMessage(pattern patterns.DetectedPattern) string {
	tradeType := "BULLISH"
	tradeEmoji := "🟢"
	if pattern.PatternType.IsBearish() {
		tradeType = "BEARISH"
		tradeEmoji = "🔴"
	}

	// Clean symbol name (remove exchange suffix for display)
	displaySymbol := cleanSymbol(pattern.Symbol)

	var sb strings.Builder

	// Calculate quality score for display
	qualityScore := t.estimateQualityScore(pattern)
	qualityLabel := "Standard"
	if qualityScore >= 85 {
		qualityLabel = "A+ Setup"
	} else if qualityScore >= 70 {
		qualityLabel = "High Quality"
	}

	// Determine tide alignment
	tideStatus := ""
	if pattern.MarketTideAligned {
		tideStatus = " (Aligned with Market Tide 🌊)"
	} else {
		tideStatus = " (Against Tide ⚠️)"
	}

	// Header
	sb.WriteString(fmt.Sprintf("🚀 FVG V3 SIGNAL: %s\n", displaySymbol))
	sb.WriteString("⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯\n")

	// Type with tide
	sb.WriteString(fmt.Sprintf("%s Type: %s%s\n", tradeEmoji, tradeType, tideStatus))
	sb.WriteString(fmt.Sprintf("⭐ Score: %.0f/100 (%s)\n\n", qualityScore, qualityLabel))

	// Calculate proper entry/SL/target using CE (midpoint)
	var entry, stopLoss, target, risk float64
	if len(pattern.Candles) >= 3 {
		swingPivot := pattern.Candles[0]
		// Entry at CE (Consequent Encroachment - midpoint)
		entry = (pattern.GapHigh + pattern.GapLow) / 2

		if pattern.PatternType.IsBullish() {
			stopLoss = swingPivot.Low * 0.999
			risk = entry - stopLoss
			target = entry + (risk * 2.5)
		} else {
			stopLoss = swingPivot.High * 1.001
			risk = stopLoss - entry
			target = entry - (risk * 2.5)
		}

		sb.WriteString(fmt.Sprintf("🎯 Entry (CE): %.2f\n", entry))
		sb.WriteString(fmt.Sprintf("🛑 Stop (1.5x ATR): %.2f\n", stopLoss))
		sb.WriteString(fmt.Sprintf("🏁 Target (2.5R): %.2f\n", target))
		sb.WriteString(fmt.Sprintf("📏 Risk: %.2f pts\n", risk))
	} else {
		sb.WriteString(fmt.Sprintf("Gap Zone: %.2f - %.2f\n", pattern.GapLow, pattern.GapHigh))
	}

	sb.WriteString("⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯\n")

	// Kill Zone info with multiplier
	if pattern.InKillZone {
		hour := pattern.DetectedAt.Hour()
		minute := pattern.DetectedAt.Minute()
		totalMinutes := hour*60 + minute

		// Opening Range: 9:15-10:30, European Open: 14:00-14:30
		session := "Afternoon Session"
		multiplierNote := ""
		if totalMinutes >= 9*60+15 && totalMinutes <= 10*60+30 {
			session = "Opening Range"
			multiplierNote = " (1.2x Multiplier)"
		} else if totalMinutes >= 14*60 && totalMinutes <= 14*60+30 {
			session = "European Open"
			multiplierNote = " (1.2x Multiplier)"
		} else if totalMinutes < 14*60 {
			session = "Morning Session"
		}
		sb.WriteString(fmt.Sprintf("🕒 Kill Zone: %s%s\n", session, multiplierNote))
	} else {
		sb.WriteString("🕒 Outside Kill Zone\n")
	}

	// Structure break
	if pattern.BreakType == patterns.BreakTypeMSS {
		sb.WriteString("🔥 Structure: MSS (Holy Grail)\n")
	} else if pattern.BreakType == patterns.BreakTypeBOS {
		sb.WriteString("✅ Structure: BOS Confirmed\n")
	}

	// Displacement
	if pattern.BodyWickRatio >= 0.80 {
		sb.WriteString(fmt.Sprintf("💪 Displacement: %.0f%% (Marubozu)\n", pattern.BodyWickRatio*100))
	}

	// Liquidity Sweep
	if pattern.HasLiquiditySweep {
		sb.WriteString("💧 Liquidity Swept\n")
	}

	sb.WriteString("\n")
	sb.WriteString(fmt.Sprintf("📊 %s | %s | %s\n", displaySymbol, pattern.Timeframe, pattern.DetectedAt.Format("15:04")))
	sb.WriteString(fmt.Sprintf("🆔 %s", pattern.ID[:8]))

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
