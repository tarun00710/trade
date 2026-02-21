package patterns

import (
	"time"

	"github.com/google/uuid"
	"github.com/tarun/trading-alert-backend/internal/indicators"
	"github.com/tarun/trading-alert-backend/internal/market"
)

// FVGDetector handles detection of Fair Value Gap patterns
type FVGDetector struct {
	// MinGapPercentage is the minimum gap size as a percentage of price
	// to be considered a valid FVG. Default is 0.1 (0.1%)
	MinGapPercentage float64

	// A+ FVG Settings (Hard Filters)
	EnableAPlusFVG         bool    // Enable A+ quality filters
	ATRMultiplier          float64 // Volatility gate: body >= ATR × this (default 1.5)
	ATRPeriod              int     // Period for ATR calculation (default 14)
	SwingLookbackBars      int     // Bars on each side for swing detection (default 5)
	RequireStructuralBreak bool    // Must have MSS or BOS to alert

	// v3 4-Factor Settings (Hard Gates)
	UseV3Scoring      bool    // Use v3 4-Factor scoring system
	RequireKillZone   bool    // Hard gate: must be in kill zone (v3)
	RequireFreshness  bool    // Hard gate: must be 0% mitigated (v3)
	MinDisplacement   float64 // Minimum body/range ratio (default 0.8 for v3)

	// Kill Zone hours (IST)
	KillZoneStart1 int // Morning session start hour (default 9)
	KillZoneEnd1   int // Morning session end hour (default 11)
	KillZoneStart2 int // Afternoon session start hour (default 14)
	KillZoneEnd2   int // Afternoon session end hour (default 15)

	// Internal components
	swingDetector     *indicators.SwingDetector
	obDetector        *indicators.OrderBlockDetector
	liquidityDetector *indicators.LiquiditySweepDetector
}

// NewFVGDetector creates a new FVG detector with default settings (v2 A+)
func NewFVGDetector() *FVGDetector {
	return &FVGDetector{
		MinGapPercentage:       0.1,   // 0.1% minimum gap
		EnableAPlusFVG:         true,  // Enable A+ filters by default
		ATRMultiplier:          1.5,   // Body must be >= 1.5x ATR
		ATRPeriod:              14,    // 14-period ATR
		SwingLookbackBars:      5,     // 5 bars on each side
		RequireStructuralBreak: true,  // Require MSS/BOS
		UseV3Scoring:           false, // Default to v2 A+
		RequireKillZone:        false, // Not required in v2
		RequireFreshness:       false, // Not required in v2
		MinDisplacement:        0.70,  // 70% body/range for v2
		KillZoneStart1:         9,     // 9:15 AM IST
		KillZoneEnd1:           11,    // 11:30 AM IST
		KillZoneStart2:         14,    // 2:00 PM IST
		KillZoneEnd2:           15,    // 3:30 PM IST
		swingDetector:          indicators.NewSwingDetectorWithLookback(5),
		obDetector:             indicators.NewOrderBlockDetector(),
		liquidityDetector:      indicators.NewLiquiditySweepDetector(),
	}
}

// NewFVGDetectorV3 creates a detector with v3 4-Factor settings (strictest)
func NewFVGDetectorV3() *FVGDetector {
	return &FVGDetector{
		MinGapPercentage:       0.1,   // 0.1% minimum gap
		EnableAPlusFVG:         true,  // Enable A+ filters
		ATRMultiplier:          1.5,   // Body must be >= 1.5x ATR
		ATRPeriod:              14,    // 14-period ATR
		SwingLookbackBars:      5,     // 5 bars on each side
		RequireStructuralBreak: true,  // Require MSS/BOS
		UseV3Scoring:           true,  // Use v3 4-Factor scoring
		RequireKillZone:        false, // Soft gate: scorer handles non-kill zone
		RequireFreshness:       false, // Soft gate: scorer penalizes mitigation
		MinDisplacement:        0.70,  // 70% body/range (balanced)
		KillZoneStart1:         9,     // 9:15 AM IST
		KillZoneEnd1:           11,    // 11:30 AM IST
		KillZoneStart2:         14,    // 2:00 PM IST
		KillZoneEnd2:           15,    // 3:30 PM IST
		swingDetector:          indicators.NewSwingDetectorWithLookback(5),
		obDetector:             indicators.NewOrderBlockDetector(),
		liquidityDetector:      indicators.NewLiquiditySweepDetector(),
	}
}

// NewFVGDetectorLegacy creates a detector without A+ filters (for backward compatibility)
func NewFVGDetectorLegacy() *FVGDetector {
	return &FVGDetector{
		MinGapPercentage:       0.1,
		EnableAPlusFVG:         false, // Disable A+ filters
		RequireStructuralBreak: false,
		UseV3Scoring:           false,
		RequireKillZone:        false,
		RequireFreshness:       false,
		MinDisplacement:        0.0,
		swingDetector:          indicators.NewSwingDetector(),
		obDetector:             indicators.NewOrderBlockDetector(),
		liquidityDetector:      indicators.NewLiquiditySweepDetector(),
	}
}

// isIndexSymbol checks if the symbol is an index (Nifty, BankNifty, etc.)
// Kill Zone is mandatory for index trading due to noise outside optimal hours
func isIndexSymbol(symbol string) bool {
	indexSymbols := map[string]bool{
		"^NSEI":    true, // Nifty 50
		"^NSEBANK": true, // Bank Nifty
		"^BSESN":   true, // Sensex
		"^NIFTY":   true, // Alternative Nifty symbol
	}
	return indexSymbols[symbol]
}

// DetectFVG analyzes a slice of candles and returns all FVG patterns found.
//
// FVG (Fair Value Gap) Definition:
// - Bullish FVG: A 3-candle pattern where candle[0].High < candle[2].Low
//   This creates a gap between the first candle's high and the third candle's low,
//   indicating strong bullish momentum that left an unfilled price zone.
//
// - Bearish FVG: A 3-candle pattern where candle[0].Low > candle[2].High
//   This creates a gap between the first candle's low and the third candle's high,
//   indicating strong bearish momentum that left an unfilled price zone.
//
// A+ FVG Filters (when enabled):
// - Volatility Gate: Middle candle body must be >= ATR(14) × 1.5
// - Structural Break: Must break previous swing high (bullish) or swing low (bearish)
//
// The function uses a sliding window of 3 candles to detect patterns.
// Candles should be sorted by timestamp (oldest first).
func (d *FVGDetector) DetectFVG(candles []market.Candle) []DetectedPattern {
	patterns := make([]DetectedPattern, 0)

	// Need at least 3 candles for FVG detection
	if len(candles) < 3 {
		return patterns
	}

	// Pre-calculate ATR for A+ volatility gate
	var atr float64
	if d.EnableAPlusFVG && len(candles) >= d.ATRPeriod {
		atr = indicators.CalculateATR(candles, d.ATRPeriod)
	}

	// Pre-calculate trend direction for MSS vs BOS classification
	trendDirection := 0
	if d.EnableAPlusFVG && len(candles) >= 20 {
		trendDirection = indicators.DetermineTrend(candles, 20)
	}

	// Sliding window of 3 candles
	for i := 0; i <= len(candles)-3; i++ {
		candle0 := candles[i]   // First candle
		candle1 := candles[i+1] // Middle candle (the gap candle)
		candle2 := candles[i+2] // Third candle

		// Calculate middle candle metrics (needed for A+ filters)
		middleBody := abs(candle1.Close - candle1.Open)
		middleRange := candle1.High - candle1.Low
		bodyWickRatio := 0.0
		if middleRange > 0 {
			bodyWickRatio = middleBody / middleRange
		}

		// A+ Filter 1: Volatility Gate (Hard Filter)
		if d.EnableAPlusFVG && atr > 0 {
			requiredBody := atr * d.ATRMultiplier
			if middleBody < requiredBody {
				continue // Skip - fails volatility gate
			}
		}

		// Check for Bullish FVG: candle[0].High < candle[2].Low
		if candle0.High < candle2.Low {
			gapLow := candle0.High
			gapHigh := candle2.Low
			gapSize := gapHigh - gapLow
			gapPercentage := (gapSize / candle1.Close) * 100

			// Only record if gap meets minimum threshold
			if gapPercentage >= d.MinGapPercentage {
				pattern := d.createBullishPattern(candles, i, candle0, candle1, candle2, gapLow, gapHigh, gapSize, gapPercentage, atr, middleBody, bodyWickRatio, trendDirection)

				// A+ Filter 2: Structural Break (Hard Filter)
				if d.EnableAPlusFVG && d.RequireStructuralBreak {
					if !pattern.BreakType.IsValid() {
						continue // Skip - no structural break
					}
				}

				// v3 Hard Gate: Kill Zone (must be in optimal trading hours)
				if d.UseV3Scoring && d.RequireKillZone {
					if !pattern.InKillZone {
						continue // Skip - not in kill zone
					}
				}

				// v3 Hard Gate: Freshness (must be 0% mitigated)
				if d.UseV3Scoring && d.RequireFreshness {
					if pattern.MitigationPercent > 0 {
						continue // Skip - already mitigated
					}
				}

				// v3 Hard Gate: Displacement (body/range > 0.8)
				if d.UseV3Scoring && d.MinDisplacement > 0 {
					if bodyWickRatio < d.MinDisplacement {
						continue // Skip - not enough displacement
					}
				}

				patterns = append(patterns, pattern)
			}
		}

		// Check for Bearish FVG: candle[0].Low > candle[2].High
		if candle0.Low > candle2.High {
			gapLow := candle2.High
			gapHigh := candle0.Low
			gapSize := gapHigh - gapLow
			gapPercentage := (gapSize / candle1.Close) * 100

			// Only record if gap meets minimum threshold
			if gapPercentage >= d.MinGapPercentage {
				pattern := d.createBearishPattern(candles, i, candle0, candle1, candle2, gapLow, gapHigh, gapSize, gapPercentage, atr, middleBody, bodyWickRatio, trendDirection)

				// A+ Filter 2: Structural Break (Hard Filter)
				if d.EnableAPlusFVG && d.RequireStructuralBreak {
					if !pattern.BreakType.IsValid() {
						continue // Skip - no structural break
					}
				}

				// v3 Hard Gate: Kill Zone (must be in optimal trading hours)
				if d.UseV3Scoring && d.RequireKillZone {
					if !pattern.InKillZone {
						continue // Skip - not in kill zone
					}
				}

				// v3 Hard Gate: Freshness (must be 0% mitigated)
				if d.UseV3Scoring && d.RequireFreshness {
					if pattern.MitigationPercent > 0 {
						continue // Skip - already mitigated
					}
				}

				// v3 Hard Gate: Displacement (body/range > 0.8)
				if d.UseV3Scoring && d.MinDisplacement > 0 {
					if bodyWickRatio < d.MinDisplacement {
						continue // Skip - not enough displacement
					}
				}

				patterns = append(patterns, pattern)
			}
		}
	}

	return patterns
}

// createBullishPattern creates a bullish FVG pattern with A+ metrics
func (d *FVGDetector) createBullishPattern(candles []market.Candle, idx int, candle0, candle1, candle2 market.Candle, gapLow, gapHigh, gapSize, gapPercentage, atr, middleBody, bodyWickRatio float64, trendDirection int) DetectedPattern {
	now := time.Now()

	// Determine scoring version
	scoringVersion := "v1"
	if d.EnableAPlusFVG {
		scoringVersion = "v2"
	}
	if d.UseV3Scoring {
		scoringVersion = "v3"
	}

	pattern := DetectedPattern{
		ID:                  uuid.New().String(),
		Symbol:              candle0.Symbol,
		Timeframe:           candle0.Timeframe,
		PatternType:         PatternBullishFVG,
		DetectedAt:          candle2.Timestamp,
		Candles:             []market.Candle{candle0, candle1, candle2},
		GapLow:              gapLow,
		GapHigh:             gapHigh,
		GapSize:             gapSize,
		GapPercentage:       gapPercentage,
		IsFilled:            false,
		BodyWickRatio:       bodyWickRatio,
		BreakType:           BreakTypeNone,
		MitigationPercent:   0,
		IsAPlusFVG:          false,
		AlertPriority:       0,
		InKillZone:          d.isInKillZone(candle2.Timestamp),
		OBOverlapPercent:    0,
		MarketTideAligned:   true, // Default true, will be set later with index data
		ScoringVersion:      scoringVersion,
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	// Calculate body/ATR ratio
	if atr > 0 {
		pattern.MiddleCandleBodyATR = middleBody / atr
	}

	// Calculate mitigation (how much the third candle wicked into the gap)
	if gapSize > 0 && candle2.Low < gapHigh {
		wickIntoGap := gapHigh - candle2.Low
		pattern.MitigationPercent = (wickIntoGap / gapSize) * 100
		if pattern.MitigationPercent > 100 {
			pattern.MitigationPercent = 100
		}
	}

	// Check structural break for bullish FVG
	if d.EnableAPlusFVG && d.swingDetector != nil && idx+2 > d.SwingLookbackBars*2 {
		swingHigh := d.swingDetector.GetPreviousSwingHigh(candles, idx+2)
		if swingHigh != nil && candle2.Close > swingHigh.Price {
			pattern.BrokenSwingPrice = swingHigh.Price
			// MSS if breaking counter-trend, BOS if with-trend
			if trendDirection == -1 || trendDirection == 0 {
				pattern.BreakType = BreakTypeMSS // Counter-trend break = Market Structure Shift
			} else {
				pattern.BreakType = BreakTypeBOS // With-trend break = Break of Structure
			}
		}
	}

	// Calculate Order Block confluence (v3)
	if d.obDetector != nil && len(candles) > 0 {
		overlapPct, _ := d.obDetector.CheckFVGOrderBlockOverlap(
			gapHigh, gapLow, true, candles, idx+2,
		)
		pattern.OBOverlapPercent = overlapPct
	}

	// Check for sell-side liquidity sweep (optional bonus for bullish FVGs)
	if d.liquidityDetector != nil && idx+2 >= d.liquidityDetector.LookbackBars+2 {
		hasSweep, sweep := d.liquidityDetector.CheckLiquiditySweepForFVG(candles, idx+2, true)
		pattern.HasLiquiditySweep = hasSweep
		if sweep != nil {
			pattern.SweptLevel = sweep.SweptLevel
		}
	}

	// Determine A+ status and alert priority
	pattern.IsAPlusFVG = d.isAPlusFVG(pattern)
	pattern.AlertPriority = d.calculateAlertPriority(pattern)

	return pattern
}

// createBearishPattern creates a bearish FVG pattern with A+ metrics
func (d *FVGDetector) createBearishPattern(candles []market.Candle, idx int, candle0, candle1, candle2 market.Candle, gapLow, gapHigh, gapSize, gapPercentage, atr, middleBody, bodyWickRatio float64, trendDirection int) DetectedPattern {
	now := time.Now()

	// Determine scoring version
	scoringVersion := "v1"
	if d.EnableAPlusFVG {
		scoringVersion = "v2"
	}
	if d.UseV3Scoring {
		scoringVersion = "v3"
	}

	pattern := DetectedPattern{
		ID:                  uuid.New().String(),
		Symbol:              candle0.Symbol,
		Timeframe:           candle0.Timeframe,
		PatternType:         PatternBearishFVG,
		DetectedAt:          candle2.Timestamp,
		Candles:             []market.Candle{candle0, candle1, candle2},
		GapLow:              gapLow,
		GapHigh:             gapHigh,
		GapSize:             gapSize,
		GapPercentage:       gapPercentage,
		IsFilled:            false,
		BodyWickRatio:       bodyWickRatio,
		BreakType:           BreakTypeNone,
		MitigationPercent:   0,
		IsAPlusFVG:          false,
		AlertPriority:       0,
		InKillZone:          d.isInKillZone(candle2.Timestamp),
		OBOverlapPercent:    0,
		MarketTideAligned:   true, // Default true, will be set later with index data
		ScoringVersion:      scoringVersion,
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	// Calculate body/ATR ratio
	if atr > 0 {
		pattern.MiddleCandleBodyATR = middleBody / atr
	}

	// Calculate mitigation (how much the third candle wicked into the gap)
	if gapSize > 0 && candle2.High > gapLow {
		wickIntoGap := candle2.High - gapLow
		pattern.MitigationPercent = (wickIntoGap / gapSize) * 100
		if pattern.MitigationPercent > 100 {
			pattern.MitigationPercent = 100
		}
	}

	// Check structural break for bearish FVG
	if d.EnableAPlusFVG && d.swingDetector != nil && idx+2 > d.SwingLookbackBars*2 {
		swingLow := d.swingDetector.GetPreviousSwingLow(candles, idx+2)
		if swingLow != nil && candle2.Close < swingLow.Price {
			pattern.BrokenSwingPrice = swingLow.Price
			// MSS if breaking counter-trend, BOS if with-trend
			if trendDirection == 1 || trendDirection == 0 {
				pattern.BreakType = BreakTypeMSS // Counter-trend break = Market Structure Shift
			} else {
				pattern.BreakType = BreakTypeBOS // With-trend break = Break of Structure
			}
		}
	}

	// Calculate Order Block confluence (v3)
	if d.obDetector != nil && len(candles) > 0 {
		overlapPct, _ := d.obDetector.CheckFVGOrderBlockOverlap(
			gapHigh, gapLow, false, candles, idx+2,
		)
		pattern.OBOverlapPercent = overlapPct
	}

	// Check for buy-side liquidity sweep (required for high-quality bearish FVGs)
	if d.liquidityDetector != nil && idx+2 >= d.liquidityDetector.LookbackBars+2 {
		hasSweep, sweep := d.liquidityDetector.CheckLiquiditySweepForFVG(candles, idx+2, false)
		pattern.HasLiquiditySweep = hasSweep
		if sweep != nil {
			pattern.SweptLevel = sweep.SweptLevel
		}
	}

	// Determine A+ status and alert priority
	pattern.IsAPlusFVG = d.isAPlusFVG(pattern)
	pattern.AlertPriority = d.calculateAlertPriority(pattern)

	return pattern
}

// isInKillZone checks if the timestamp falls within optimal trading hours (IST)
func (d *FVGDetector) isInKillZone(t time.Time) bool {
	// Use the timestamp directly - Yahoo provides IST for Indian markets
	// If timestamp is UTC, this will still work for approximate filtering
	hour := t.Hour()
	minute := t.Minute()

	// Morning Kill Zone: 9:15 - 11:30 IST
	if hour == 9 && minute >= 15 {
		return true
	}
	if hour == 10 {
		return true
	}
	if hour == 11 && minute <= 30 {
		return true
	}

	// Afternoon Kill Zone: 14:00 - 15:30 IST
	if hour == 14 {
		return true
	}
	if hour == 15 && minute <= 30 {
		return true
	}

	return false
}

// isAPlusFVG checks if the pattern passes all A+ quality criteria
func (d *FVGDetector) isAPlusFVG(pattern DetectedPattern) bool {
	if !d.EnableAPlusFVG {
		return false
	}

	// Check volatility gate (body >= ATR * 1.5)
	if pattern.MiddleCandleBodyATR < d.ATRMultiplier {
		return false
	}

	// Check structural break
	if !pattern.BreakType.IsValid() {
		return false
	}

	return true
}

// calculateAlertPriority determines the alert priority based on pattern quality
func (d *FVGDetector) calculateAlertPriority(pattern DetectedPattern) int {
	if !pattern.IsAPlusFVG {
		return 0 // No alert
	}

	// Priority 1: MSS + Kill Zone (Holy Grail)
	if pattern.BreakType == BreakTypeMSS && pattern.InKillZone {
		return 1
	}

	// Priority 1: MSS without Kill Zone (still high priority)
	if pattern.BreakType == BreakTypeMSS {
		return 1
	}

	// Priority 2: BOS (Trend continuation)
	if pattern.BreakType == BreakTypeBOS {
		return 2
	}

	return 0
}

// CheckIFVG checks if any active FVGs have been filled by the latest candle.
// Returns a list of patterns that transitioned from FVG to IFVG.
//
// An FVG is considered filled (becomes IFVG) when:
// - For Bullish FVG: Price trades back down into the gap zone
//   (latestCandle.Low <= GapHigh && latestCandle.High >= GapLow)
// - For Bearish FVG: Price trades back up into the gap zone
//   (latestCandle.High >= GapLow && latestCandle.Low <= GapHigh)
func (d *FVGDetector) CheckIFVG(activeFVGs []DetectedPattern, latestCandle market.Candle) []DetectedPattern {
	filledPatterns := make([]DetectedPattern, 0)
	now := time.Now()

	for _, fvg := range activeFVGs {
		// Skip if already filled or different symbol/timeframe
		if fvg.IsFilled {
			continue
		}
		if fvg.Symbol != latestCandle.Symbol || fvg.Timeframe != latestCandle.Timeframe {
			continue
		}

		isFilled := false

		switch fvg.PatternType {
		case PatternBullishFVG:
			// Bullish FVG is filled when price comes back down into the gap
			// The candle must touch or enter the gap zone
			isFilled = latestCandle.Low <= fvg.GapHigh && latestCandle.High >= fvg.GapLow

		case PatternBearishFVG:
			// Bearish FVG is filled when price comes back up into the gap
			// The candle must touch or enter the gap zone
			isFilled = latestCandle.High >= fvg.GapLow && latestCandle.Low <= fvg.GapHigh
		}

		if isFilled {
			// Create IFVG pattern based on the original FVG
			ifvgPattern := DetectedPattern{
				ID:            uuid.New().String(),
				Symbol:        fvg.Symbol,
				Timeframe:     fvg.Timeframe,
				PatternType:   convertToIFVG(fvg.PatternType),
				DetectedAt:    latestCandle.Timestamp,
				Candles:       append(fvg.Candles, latestCandle), // Add the filling candle
				GapLow:        fvg.GapLow,
				GapHigh:       fvg.GapHigh,
				GapSize:       fvg.GapSize,
				GapPercentage: fvg.GapPercentage,
				IsFilled:      true,
				FilledAt:      &now,
				CreatedAt:     time.Now(),
				UpdatedAt:     time.Now(),
			}
			filledPatterns = append(filledPatterns, ifvgPattern)
		}
	}

	return filledPatterns
}

// convertToIFVG converts an FVG pattern type to its corresponding IFVG type
func convertToIFVG(pt PatternType) PatternType {
	switch pt {
	case PatternBullishFVG:
		return PatternBullishIFVG
	case PatternBearishFVG:
		return PatternBearishIFVG
	default:
		return pt
	}
}

// DetectNewPatterns detects new patterns that haven't been seen before.
// It compares detected patterns against existing patterns to avoid duplicates.
// A pattern is considered duplicate if it has the same symbol, timeframe,
// pattern type, and similar gap levels (within tolerance).
func (d *FVGDetector) DetectNewPatterns(candles []market.Candle, existingPatterns []DetectedPattern) []DetectedPattern {
	detected := d.DetectFVG(candles)
	newPatterns := make([]DetectedPattern, 0)

	for _, pattern := range detected {
		if !d.patternExists(pattern, existingPatterns) {
			newPatterns = append(newPatterns, pattern)
		}
	}

	return newPatterns
}

// patternExists checks if a similar pattern already exists
func (d *FVGDetector) patternExists(pattern DetectedPattern, existing []DetectedPattern) bool {
	tolerance := 0.001 // 0.1% tolerance for price comparison

	for _, ep := range existing {
		// Check same symbol, timeframe, and pattern type
		if ep.Symbol != pattern.Symbol ||
			ep.Timeframe != pattern.Timeframe ||
			ep.PatternType != pattern.PatternType {
			continue
		}

		// Check if gap levels are similar (within tolerance)
		gapLowDiff := abs(ep.GapLow-pattern.GapLow) / pattern.GapLow
		gapHighDiff := abs(ep.GapHigh-pattern.GapHigh) / pattern.GapHigh

		if gapLowDiff < tolerance && gapHighDiff < tolerance {
			// Similar pattern exists
			return true
		}

		// Also check if detected at the same time (same candle)
		if ep.DetectedAt.Equal(pattern.DetectedAt) {
			return true
		}
	}

	return false
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// AnalyzeCandles performs a complete analysis of candles for both FVG and IFVG.
// It detects new FVGs and checks if any existing FVGs have been filled.
func (d *FVGDetector) AnalyzeCandles(candles []market.Candle, activeFVGs []DetectedPattern) (newFVGs []DetectedPattern, newIFVGs []DetectedPattern) {
	// Detect new FVGs
	newFVGs = d.DetectNewPatterns(candles, activeFVGs)

	// Check for IFVG (filled FVGs) using the latest candle
	if len(candles) > 0 {
		latestCandle := candles[len(candles)-1]
		newIFVGs = d.CheckIFVG(activeFVGs, latestCandle)
	}

	return newFVGs, newIFVGs
}
