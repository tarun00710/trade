package indicators

import (
	"github.com/tarun/trading-alert-backend/internal/market"
)

// MarketTide represents the overall market direction
type MarketTide int

const (
	TideBullish MarketTide = 1
	TideBearish MarketTide = -1
	TideNeutral MarketTide = 0
)

// MarketTideAnalyzer analyzes market-wide trend using index data
type MarketTideAnalyzer struct {
	IndexSymbol string // Default: ^NSEI (Nifty 50)
	TrendPeriod int    // SMA period for trend (default 20)
	EMAPeriod   int    // EMA period for momentum (default 9)
}

// NewMarketTideAnalyzer creates analyzer with default settings
func NewMarketTideAnalyzer() *MarketTideAnalyzer {
	return &MarketTideAnalyzer{
		IndexSymbol: "^NSEI",
		TrendPeriod: 20,
		EMAPeriod:   9,
	}
}

// TideResult contains market tide analysis
type TideResult struct {
	Tide           MarketTide `json:"tide"`             // 1=bullish, -1=bearish, 0=neutral
	TideLabel      string     `json:"tide_label"`       // "Bullish", "Bearish", "Neutral"
	IndexClose     float64    `json:"index_close"`      // Current index close
	SMA20          float64    `json:"sma_20"`           // 20-period SMA
	EMA9           float64    `json:"ema_9"`            // 9-period EMA
	RSI14          float64    `json:"rsi_14"`           // 14-period RSI
	AboveSMA       bool       `json:"above_sma"`        // Price > SMA
	EMAAboveSMA    bool       `json:"ema_above_sma"`    // EMA > SMA (momentum)
	TrendStrength  float64    `json:"trend_strength"`   // 0-100 strength score
	IsActivelyTrending bool   `json:"is_actively_trending"` // RSI > 60 for bulls or < 40 for bears
}

// AnalyzeTide determines market tide from index candles
func (mta *MarketTideAnalyzer) AnalyzeTide(indexCandles []market.Candle) TideResult {
	result := TideResult{
		Tide:      TideNeutral,
		TideLabel: "Neutral",
	}

	if len(indexCandles) < mta.TrendPeriod {
		return result
	}

	// Get latest close
	latestCandle := indexCandles[len(indexCandles)-1]
	result.IndexClose = latestCandle.Close

	// Calculate SMA, EMA, and RSI
	result.SMA20 = CalculateSMA(indexCandles, mta.TrendPeriod)
	result.EMA9 = CalculateEMA(indexCandles, mta.EMAPeriod)
	result.RSI14 = CalculateRSI(indexCandles, 14)

	// Determine position relative to moving averages
	result.AboveSMA = result.IndexClose > result.SMA20
	result.EMAAboveSMA = result.EMA9 > result.SMA20

	// Determine tide
	// Bullish: Price > SMA AND EMA > SMA
	// Bearish: Price < SMA AND EMA < SMA
	// Neutral: Mixed signals
	if result.AboveSMA && result.EMAAboveSMA {
		result.Tide = TideBullish
		result.TideLabel = "Bullish"
	} else if !result.AboveSMA && !result.EMAAboveSMA {
		result.Tide = TideBearish
		result.TideLabel = "Bearish"
	} else {
		result.Tide = TideNeutral
		result.TideLabel = "Neutral"
	}

	// Check if actively trending using RSI
	// For longs: RSI > 60 (strong bullish momentum)
	// For shorts: RSI < 40 (strong bearish momentum)
	if result.Tide == TideBullish && result.RSI14 > 60 {
		result.IsActivelyTrending = true
	} else if result.Tide == TideBearish && result.RSI14 < 40 {
		result.IsActivelyTrending = true
	} else {
		result.IsActivelyTrending = false
	}

	// Calculate trend strength (distance from SMA as % of ATR)
	atr := CalculateATR(indexCandles, 14)
	if atr > 0 {
		distance := abs(result.IndexClose - result.SMA20)
		result.TrendStrength = (distance / atr) * 25 // Scale to 0-100 range
		if result.TrendStrength > 100 {
			result.TrendStrength = 100
		}
	}

	return result
}

// CheckAlignment checks if a pattern direction aligns with market tide
// Returns alignment score (0-100) and whether it's aligned
// Tightened with RSI requirement: RSI > 60 for longs, RSI < 40 for shorts
func (mta *MarketTideAnalyzer) CheckAlignment(
	isBullishPattern bool,
	tideResult TideResult,
) (score float64, aligned bool) {
	// Full alignment: pattern direction matches tide AND RSI confirms momentum
	// Partial: tide aligned but RSI not confirming (weaker setup)
	// Counter: pattern against tide (risky)

	switch tideResult.Tide {
	case TideBullish:
		if isBullishPattern {
			// Bullish pattern in bullish market
			aligned = true
			if tideResult.IsActivelyTrending {
				// RSI > 60: Full score with strength bonus
				score = 90 + (tideResult.TrendStrength * 0.1) // 90-100
			} else {
				// RSI 40-60: Aligned but not actively trending
				score = 60 + (tideResult.TrendStrength * 0.2) // 60-80
			}
		} else {
			// Bearish pattern in bullish market = counter-trend
			aligned = false
			score = 15 // Very low score, swimming against strong tide
		}

	case TideBearish:
		if !isBullishPattern {
			// Bearish pattern in bearish market
			aligned = true
			if tideResult.IsActivelyTrending {
				// RSI < 40: Full score with strength bonus
				score = 90 + (tideResult.TrendStrength * 0.1) // 90-100
			} else {
				// RSI 40-60: Aligned but not actively trending
				score = 60 + (tideResult.TrendStrength * 0.2) // 60-80
			}
		} else {
			// Bullish pattern in bearish market = counter-trend
			aligned = false
			score = 15 // Very low score
		}

	case TideNeutral:
		// Neutral market - moderate score either direction
		aligned = true // Not against, just neutral
		score = 50     // Middle score
	}

	return score, aligned
}

// QuickTideCheck is a simplified tide check using just trend direction
func QuickTideCheck(indexCandles []market.Candle, isBullishPattern bool) (score float64, aligned bool) {
	if len(indexCandles) < 20 {
		return 50, true // Not enough data, neutral
	}

	// Use existing DetermineTrend function
	trend := DetermineTrend(indexCandles, 20)

	switch trend {
	case 1: // Uptrend
		if isBullishPattern {
			return 100, true
		}
		return 30, false

	case -1: // Downtrend
		if !isBullishPattern {
			return 100, true
		}
		return 30, false

	default: // Sideways
		return 60, true
	}
}

// Note: abs function is defined in atr.go
