package indicators

import (
	"github.com/tarun/trading-alert-backend/internal/market"
)

// LiquiditySweepType represents the type of liquidity sweep
type LiquiditySweepType string

const (
	SweepNone     LiquiditySweepType = "NONE"
	SweepBuySide  LiquiditySweepType = "BUY_SIDE"  // Swept highs (for bearish setup)
	SweepSellSide LiquiditySweepType = "SELL_SIDE" // Swept lows (for bullish setup)
)

// LiquiditySweep represents a detected liquidity sweep event
type LiquiditySweep struct {
	Type           LiquiditySweepType
	SweptLevel     float64 // The high/low that was swept
	SweepCandle    int     // Index of candle that swept the liquidity
	SweepHigh      float64 // How far above the level it went (for buy-side)
	SweepLow       float64 // How far below the level it went (for sell-side)
	SweepMagnitude float64 // Percentage of sweep beyond level
}

// LiquiditySweepDetector detects liquidity sweeps before FVG formations
type LiquiditySweepDetector struct {
	LookbackBars int     // How many bars to look back for liquidity levels
	MinSweepPct  float64 // Minimum sweep beyond level (as % of price)
}

// NewLiquiditySweepDetector creates a detector with default settings
func NewLiquiditySweepDetector() *LiquiditySweepDetector {
	return &LiquiditySweepDetector{
		LookbackBars: 10,    // Look back 10 bars for recent highs/lows
		MinSweepPct:  0.001, // 0.1% minimum sweep
	}
}

// DetectBuySideSweep checks if price swept a previous high before the given index
// This is required for high-quality Bearish FVGs (took out buy-side liquidity)
func (lsd *LiquiditySweepDetector) DetectBuySideSweep(
	candles []market.Candle,
	beforeIndex int,
) *LiquiditySweep {
	if beforeIndex < lsd.LookbackBars+2 {
		return nil
	}

	// Find the highest high in the lookback period (excluding recent candles)
	searchStart := beforeIndex - lsd.LookbackBars
	searchEnd := beforeIndex - 2 // Exclude the FVG candles themselves

	var previousHigh float64
	var highIndex int

	for i := searchStart; i < searchEnd; i++ {
		if candles[i].High > previousHigh {
			previousHigh = candles[i].High
			highIndex = i
		}
	}

	if previousHigh == 0 {
		return nil
	}

	// Check if any candle between highIndex and beforeIndex swept this high
	// but then closed below it (classic liquidity sweep pattern)
	for i := highIndex + 1; i < beforeIndex; i++ {
		candle := candles[i]

		// Candle wicked above the previous high (swept buy-side liquidity)
		if candle.High > previousHigh {
			// But closed below the high (reversal signal)
			if candle.Close < previousHigh {
				sweepMagnitude := ((candle.High - previousHigh) / previousHigh) * 100

				if sweepMagnitude >= lsd.MinSweepPct*100 {
					return &LiquiditySweep{
						Type:           SweepBuySide,
						SweptLevel:     previousHigh,
						SweepCandle:    i,
						SweepHigh:      candle.High,
						SweepMagnitude: sweepMagnitude,
					}
				}
			}
		}
	}

	return nil
}

// DetectSellSideSweep checks if price swept a previous low before the given index
// This is used for Bullish FVGs (took out sell-side liquidity)
func (lsd *LiquiditySweepDetector) DetectSellSideSweep(
	candles []market.Candle,
	beforeIndex int,
) *LiquiditySweep {
	if beforeIndex < lsd.LookbackBars+2 {
		return nil
	}

	// Find the lowest low in the lookback period
	searchStart := beforeIndex - lsd.LookbackBars
	searchEnd := beforeIndex - 2

	var previousLow float64 = candles[searchStart].Low
	var lowIndex int = searchStart

	for i := searchStart; i < searchEnd; i++ {
		if candles[i].Low < previousLow {
			previousLow = candles[i].Low
			lowIndex = i
		}
	}

	// Check if any candle swept this low but then closed above it
	for i := lowIndex + 1; i < beforeIndex; i++ {
		candle := candles[i]

		// Candle wicked below the previous low (swept sell-side liquidity)
		if candle.Low < previousLow {
			// But closed above the low (reversal signal)
			if candle.Close > previousLow {
				sweepMagnitude := ((previousLow - candle.Low) / previousLow) * 100

				if sweepMagnitude >= lsd.MinSweepPct*100 {
					return &LiquiditySweep{
						Type:           SweepSellSide,
						SweptLevel:     previousLow,
						SweepCandle:    i,
						SweepLow:       candle.Low,
						SweepMagnitude: sweepMagnitude,
					}
				}
			}
		}
	}

	return nil
}

// CheckLiquiditySweepForFVG determines if appropriate liquidity was swept for the FVG type
// - Bearish FVG: Should have buy-side sweep (swept highs)
// - Bullish FVG: Should have sell-side sweep (swept lows)
func (lsd *LiquiditySweepDetector) CheckLiquiditySweepForFVG(
	candles []market.Candle,
	fvgIndex int,
	isBullish bool,
) (hasSweep bool, sweep *LiquiditySweep) {
	if isBullish {
		// Bullish FVG benefits from sell-side sweep (stops hunted below)
		sweep = lsd.DetectSellSideSweep(candles, fvgIndex)
	} else {
		// Bearish FVG requires buy-side sweep (stops hunted above)
		sweep = lsd.DetectBuySideSweep(candles, fvgIndex)
	}

	if sweep != nil {
		hasSweep = true
	}
	return hasSweep, sweep
}
