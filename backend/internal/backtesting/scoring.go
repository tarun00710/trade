package backtesting

import (
	"time"

	"github.com/tarun/trading-alert-backend/internal/indicators"
	"github.com/tarun/trading-alert-backend/internal/market"
	"github.com/tarun/trading-alert-backend/internal/patterns"
)

// QualityScorer calculates quality scores for FVG patterns
type QualityScorer struct {
	Weights      QualityWeights
	ATRPeriod    int
	VolumePeriod int
	TrendPeriod  int
	UseAPlusMode bool // Use A+ scoring weights
}

// NewQualityScorer creates a new scorer with default settings (legacy v1)
func NewQualityScorer() *QualityScorer {
	return &QualityScorer{
		Weights:      DefaultQualityWeights(),
		ATRPeriod:    14,
		VolumePeriod: 20,
		TrendPeriod:  20,
		UseAPlusMode: false,
	}
}

// NewAPlusQualityScorer creates a scorer with A+ FVG weights (v2)
func NewAPlusQualityScorer() *QualityScorer {
	return &QualityScorer{
		Weights:      DefaultAPlusQualityWeights(),
		ATRPeriod:    14,
		VolumePeriod: 20,
		TrendPeriod:  20,
		UseAPlusMode: true,
	}
}

// NewV3QualityScorer creates a scorer with v3 4-Factor ICT/SMC weights
func NewV3QualityScorer() *QualityScorer {
	return &QualityScorer{
		Weights:      DefaultV3QualityWeights(),
		ATRPeriod:    14,
		VolumePeriod: 20,
		TrendPeriod:  20,
		UseAPlusMode: true, // v3 is an evolution of A+ mode
	}
}

// ScoreResult contains the breakdown of quality score components
type ScoreResult struct {
	TotalScore     float64 `json:"total_score"`       // 0-100
	GapATRScore    float64 `json:"gap_atr_score"`     // 0-100
	VolumeScore    float64 `json:"volume_score"`      // 0-100
	TrendScore     float64 `json:"trend_score"`       // 0-100
	TimeOfDayScore float64 `json:"time_of_day_score"` // 0-100

	// A+ FVG Components (v2)
	BodyWickScore   float64 `json:"body_wick_score"`   // 0-100
	StructuralScore float64 `json:"structural_score"`  // 0-100
	FreshnessScore  float64 `json:"freshness_score"`   // 0-100

	// v3 4-Factor Components
	DisplacementScore float64 `json:"displacement_score"` // Body/Range > 0.8 (25%)
	ConfluenceScore   float64 `json:"confluence_score"`   // FVG + OB overlap (25%)
	MarketTideScore   float64 `json:"market_tide_score"`  // Nifty alignment (20%)

	// Raw values for analysis
	GapATRRatio    float64 `json:"gap_atr_ratio"`    // Gap size / ATR
	VolumeRatio    float64 `json:"volume_ratio"`     // Impulse volume / Avg volume
	TrendDirection int     `json:"trend_direction"`  // 1=up, -1=down, 0=sideways
	IsOptimalTime  bool    `json:"is_optimal_time"`

	// A+ FVG Raw values
	BodyWickRatio      float64 `json:"body_wick_ratio"`      // Body / Range ratio
	HasStructuralBreak bool    `json:"has_structural_break"` // MSS or BOS confirmed
	MitigationPercent  float64 `json:"mitigation_percent"`   // 0-100% how much gap poked
	IsAPlusFVG         bool    `json:"is_a_plus_fvg"`        // Passed all hard filters

	// v3 Raw values
	OBOverlapPercent float64 `json:"ob_overlap_percent"` // Order Block overlap %
	MarketTideValue  int     `json:"market_tide_value"`  // 1=bullish, -1=bearish, 0=neutral
	IsTideAligned    bool    `json:"is_tide_aligned"`    // Pattern aligns with Nifty
	ScoringVersion   string  `json:"scoring_version"`    // "v1", "v2", or "v3"
}

// CalculateQualityScore computes the quality score for an FVG pattern
func (qs *QualityScorer) CalculateQualityScore(
	pattern patterns.DetectedPattern,
	candles []market.Candle,
) ScoreResult {
	result := ScoreResult{}

	// 1. Gap Size relative to ATR
	result.GapATRScore, result.GapATRRatio = qs.calculateGapATRScore(pattern, candles)

	// 2. Volume Spike on impulse candle
	result.VolumeScore, result.VolumeRatio = qs.calculateVolumeScore(pattern, candles)

	// 3. Trend Alignment
	result.TrendScore, result.TrendDirection = qs.calculateTrendScore(pattern, candles)

	// 4. Time of Day
	result.TimeOfDayScore, result.IsOptimalTime = qs.calculateTimeOfDayScore(pattern)

	// 5. A+ Components (if A+ mode enabled)
	if qs.UseAPlusMode {
		result.BodyWickScore, result.BodyWickRatio = qs.calculateBodyWickScore(pattern)
		result.StructuralScore, result.HasStructuralBreak = qs.calculateStructuralScore(pattern)
		result.FreshnessScore, result.MitigationPercent = qs.calculateFreshnessScore(pattern)
		result.IsAPlusFVG = pattern.IsAPlusFVG
	}

	// Calculate weighted total
	result.TotalScore = (result.GapATRScore * qs.Weights.GapSizeATR) +
		(result.VolumeScore * qs.Weights.VolumeSpike) +
		(result.TrendScore * qs.Weights.TrendAlignment) +
		(result.TimeOfDayScore * qs.Weights.TimeOfDay)

	// Add A+ component weights
	if qs.UseAPlusMode {
		result.TotalScore += (result.BodyWickScore * qs.Weights.BodyWickRatio) +
			(result.StructuralScore * qs.Weights.StructuralTrigger) +
			(result.FreshnessScore * qs.Weights.FreshnessScore)
	}

	return result
}

// calculateGapATRScore scores the gap size relative to ATR
// Gap >= 1.5x ATR = 100%, Gap = ATR = 60%, Gap < 0.5x ATR = 20%
func (qs *QualityScorer) calculateGapATRScore(
	pattern patterns.DetectedPattern,
	candles []market.Candle,
) (score float64, ratio float64) {
	atr := indicators.CalculateATR(candles, qs.ATRPeriod)
	if atr == 0 {
		return 50, 0 // Default if not enough data
	}

	ratio = pattern.GapSize / atr

	// Score mapping:
	// ratio >= 2.0 = 100
	// ratio = 1.5 = 90
	// ratio = 1.0 = 60
	// ratio = 0.5 = 30
	// ratio <= 0.25 = 10
	switch {
	case ratio >= 2.0:
		score = 100
	case ratio >= 1.5:
		score = 90 + (ratio-1.5)*20 // 90-100
	case ratio >= 1.0:
		score = 60 + (ratio-1.0)*60 // 60-90
	case ratio >= 0.5:
		score = 30 + (ratio-0.5)*60 // 30-60
	case ratio >= 0.25:
		score = 10 + (ratio-0.25)*80 // 10-30
	default:
		score = 10
	}

	return score, ratio
}

// calculateVolumeScore scores volume spike on the impulse candle (middle candle)
func (qs *QualityScorer) calculateVolumeScore(
	pattern patterns.DetectedPattern,
	candles []market.Candle,
) (score float64, ratio float64) {
	avgVolume := indicators.CalculateAverageVolume(candles, qs.VolumePeriod)
	if avgVolume == 0 || len(pattern.Candles) < 3 {
		return 50, 0
	}

	// The impulse candle is the middle candle (index 1)
	impulseVolume := float64(pattern.Candles[1].Volume)
	ratio = impulseVolume / avgVolume

	// Score mapping:
	// ratio >= 2.5 = 100 (very high volume spike)
	// ratio = 2.0 = 90
	// ratio = 1.5 = 70
	// ratio = 1.0 = 50 (average volume)
	// ratio < 0.8 = 30 (below average)
	switch {
	case ratio >= 2.5:
		score = 100
	case ratio >= 2.0:
		score = 90 + (ratio-2.0)*20
	case ratio >= 1.5:
		score = 70 + (ratio-1.5)*40
	case ratio >= 1.0:
		score = 50 + (ratio-1.0)*40
	case ratio >= 0.8:
		score = 30 + (ratio-0.8)*100
	default:
		score = 30
	}

	return score, ratio
}

// calculateTrendScore checks if FVG aligns with overall trend
func (qs *QualityScorer) calculateTrendScore(
	pattern patterns.DetectedPattern,
	candles []market.Candle,
) (score float64, trendDirection int) {
	trendDirection = indicators.DetermineTrend(candles, qs.TrendPeriod)

	isBullishPattern := pattern.PatternType.IsBullish()

	// Full score if pattern aligns with trend
	// Partial score for counter-trend (can still be valid)
	// Medium score for sideways market
	switch trendDirection {
	case 1: // Uptrend
		if isBullishPattern {
			score = 100 // Bullish FVG in uptrend = highest probability
		} else {
			score = 40 // Bearish FVG in uptrend = counter-trend, lower probability
		}
	case -1: // Downtrend
		if !isBullishPattern {
			score = 100 // Bearish FVG in downtrend = highest probability
		} else {
			score = 40 // Bullish FVG in downtrend = counter-trend
		}
	default: // Sideways
		score = 60 // Either direction possible in ranging market
	}

	return score, trendDirection
}

// calculateTimeOfDayScore checks if pattern formed during optimal trading hours
func (qs *QualityScorer) calculateTimeOfDayScore(
	pattern patterns.DetectedPattern,
) (score float64, isOptimal bool) {
	// Load IST timezone
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return 50, false
	}

	patternTime := pattern.DetectedAt.In(loc)
	hour := patternTime.Hour()
	minute := patternTime.Minute()
	totalMinutes := hour*60 + minute

	sessions := OptimalTradingSessions()

	for _, session := range sessions {
		sessionStart := session.StartHour*60 + session.StartMinute
		sessionEnd := session.EndHour*60 + session.EndMinute

		if totalMinutes >= sessionStart && totalMinutes <= sessionEnd {
			isOptimal = true
			score = 100
			return
		}
	}

	// Check if within market hours but outside optimal windows
	marketOpen := 9*60 + 15  // 9:15 IST
	marketClose := 15*60 + 30 // 15:30 IST

	if totalMinutes >= marketOpen && totalMinutes <= marketClose {
		// During market hours but not optimal: 50-70 based on proximity to optimal windows
		morningEnd := 11*60 + 30
		afternoonStart := 14 * 60

		if totalMinutes > morningEnd && totalMinutes < afternoonStart {
			// Lunch hour: lowest score within market hours
			score = 50
		} else {
			score = 65
		}
	} else {
		// Outside market hours (pre/post market)
		score = 30
	}

	return score, isOptimal
}

// calculateBodyWickScore scores the body-to-wick ratio of the middle candle
// 70%+ = high commitment (clean body), <50% = indecision (wicky)
func (qs *QualityScorer) calculateBodyWickScore(
	pattern patterns.DetectedPattern,
) (score float64, ratio float64) {
	// Use pre-calculated ratio from pattern if available
	ratio = pattern.BodyWickRatio

	if ratio == 0 && len(pattern.Candles) >= 3 {
		// Calculate from candle data
		middle := pattern.Candles[1]
		body := abs(middle.Close - middle.Open)
		range_ := middle.High - middle.Low
		if range_ > 0 {
			ratio = body / range_
		}
	}

	// Score mapping:
	// ratio >= 0.80 = 100 (very clean body)
	// ratio = 0.70 = 85
	// ratio = 0.60 = 60
	// ratio = 0.50 = 40
	// ratio < 0.40 = 20
	switch {
	case ratio >= 0.80:
		score = 100
	case ratio >= 0.70:
		score = 85 + (ratio-0.70)*150 // 85-100
	case ratio >= 0.60:
		score = 60 + (ratio-0.60)*250 // 60-85
	case ratio >= 0.50:
		score = 40 + (ratio-0.50)*200 // 40-60
	case ratio >= 0.40:
		score = 20 + (ratio-0.40)*200 // 20-40
	default:
		score = 20
	}

	return score, ratio
}

// calculateStructuralScore scores the structural break (MSS/BOS)
// MSS = 100 (counter-trend shift), BOS = 80 (with-trend break), None = 40
func (qs *QualityScorer) calculateStructuralScore(
	pattern patterns.DetectedPattern,
) (score float64, hasBreak bool) {
	hasBreak = pattern.BreakType.IsValid()

	switch pattern.BreakType {
	case patterns.BreakTypeMSS:
		score = 100 // Market Structure Shift = highest priority
	case patterns.BreakTypeBOS:
		score = 80 // Break of Structure = trend continuation
	default:
		score = 40 // No structural break
	}

	return score, hasBreak
}

// calculateFreshnessScore scores how "fresh" the gap is (not mitigated)
// 0% mitigated = 100, >50% mitigated = 10
func (qs *QualityScorer) calculateFreshnessScore(
	pattern patterns.DetectedPattern,
) (score float64, mitigationPct float64) {
	mitigationPct = pattern.MitigationPercent

	// Score mapping:
	// 0% mitigated = 100 (pristine gap)
	// <25% = 80
	// 25-50% = 50
	// 50-75% = 25
	// >75% = 10 (nearly filled)
	switch {
	case mitigationPct == 0:
		score = 100
	case mitigationPct < 25:
		score = 80 + (25-mitigationPct)*0.8 // 80-100
	case mitigationPct < 50:
		score = 50 + (50-mitigationPct)*1.2 // 50-80
	case mitigationPct < 75:
		score = 25 + (75-mitigationPct)*1.0 // 25-50
	default:
		score = 10
	}

	return score, mitigationPct
}

// GetQualityBucket returns the quality bucket label for a score
func GetQualityBucket(score float64) string {
	switch {
	case score < 25:
		return "0-25"
	case score < 50:
		return "25-50"
	case score < 75:
		return "50-75"
	default:
		return "75-100"
	}
}

// GetQualityLabel returns a human-readable label for a quality score
func GetQualityLabel(score float64) string {
	switch {
	case score >= 75:
		return "High"
	case score >= 50:
		return "Medium"
	case score >= 25:
		return "Low"
	default:
		return "Very Low"
	}
}

// CalculateV3QualityScore computes the v3 4-Factor quality score
// Factors: Structure (30%), Displacement (25%), Confluence (25%), Market Tide (20%)
// Also calculates legacy component scores for tracking/debugging
func (qs *QualityScorer) CalculateV3QualityScore(
	pattern patterns.DetectedPattern,
	candles []market.Candle,
	indexCandles []market.Candle, // Nifty 50 candles for market tide
) ScoreResult {
	result := ScoreResult{
		ScoringVersion: "v3",
	}

	// Calculate legacy component scores for tracking (even if not used in v3 total)
	// These help debug and understand trade quality breakdown
	if len(candles) > 0 {
		result.GapATRScore, result.GapATRRatio = qs.calculateGapATRScore(pattern, candles)
		result.VolumeScore, result.VolumeRatio = qs.calculateVolumeScore(pattern, candles)
		result.TrendScore, result.TrendDirection = qs.calculateTrendScore(pattern, candles)
	}
	result.TimeOfDayScore, result.IsOptimalTime = qs.calculateTimeOfDayScore(pattern)

	// Gate 1: Kill Zone check
	isKillZone := result.IsOptimalTime
	if !isKillZone && pattern.InKillZone {
		isKillZone = pattern.InKillZone // Use pattern's pre-calculated value
	}

	// Gate 2: Freshness tracking
	result.MitigationPercent = pattern.MitigationPercent

	// Gate 3: Structural Break - must have MSS or BOS
	if !pattern.BreakType.IsValid() {
		result.HasStructuralBreak = false
		result.TotalScore = 0
		return result
	}
	result.HasStructuralBreak = true

	// Calculate the 4 v3 scoring factors
	// 1. Structural Trigger (30%) - MSS = 100, BOS = 80
	result.StructuralScore, _ = qs.calculateStructuralScore(pattern)

	// 2. Displacement (25%) - Body/Range > 0.8 = 100
	result.DisplacementScore, result.BodyWickRatio = qs.calculateDisplacementScore(pattern)

	// 3. Confluence (25%) - FVG + Order Block overlap
	result.ConfluenceScore, result.OBOverlapPercent = qs.calculateConfluenceScore(pattern, candles)

	// 4. Market Tide (20%) - Alignment with Nifty 50
	result.MarketTideScore, result.MarketTideValue, result.IsTideAligned = qs.calculateMarketTideScore(pattern, indexCandles)

	// Calculate weighted total (4-factor system)
	result.TotalScore = (result.StructuralScore * 0.30) +
		(result.DisplacementScore * 0.25) +
		(result.ConfluenceScore * 0.25) +
		(result.MarketTideScore * 0.20)

	// SOFT PENALTIES (Subtractive, not Multiplicative)
	// Small nudges that don't crush high-quality setups
	if !isKillZone {
		result.TotalScore -= 10 // Small nudge down for off-hours
	}
	if pattern.MitigationPercent > 25 {
		result.TotalScore -= 15 // Only penalize if >25% mitigated
	}

	// Liquidity Sweep bonus/penalty (fixed points)
	if pattern.PatternType.IsBearish() {
		if pattern.HasLiquiditySweep {
			result.TotalScore += 10
		} else {
			result.TotalScore -= 8
		}
	} else if pattern.HasLiquiditySweep {
		result.TotalScore += 8
	}

	// Cap total score at 100, floor at 0
	if result.TotalScore > 100 {
		result.TotalScore = 100
	}
	if result.TotalScore < 0 {
		result.TotalScore = 0
	}

	result.IsAPlusFVG = pattern.IsAPlusFVG
	result.IsOptimalTime = isKillZone

	return result
}

// calculateDisplacementScore scores body/range ratio (Marubozu = commitment)
// Body/Range > 0.8 = 100 (full commitment, clean body)
func (qs *QualityScorer) calculateDisplacementScore(
	pattern patterns.DetectedPattern,
) (score float64, ratio float64) {
	ratio = pattern.BodyWickRatio

	if ratio == 0 && len(pattern.Candles) >= 3 {
		// Calculate from candle data
		middle := pattern.Candles[1]
		body := abs(middle.Close - middle.Open)
		range_ := middle.High - middle.Low
		if range_ > 0 {
			ratio = body / range_
		}
	}

	// v3 Scoring: stricter than v2
	// ratio >= 0.85 = 100 (near-marubozu)
	// ratio = 0.80 = 90
	// ratio = 0.70 = 60
	// ratio = 0.60 = 30
	// ratio < 0.50 = 10
	switch {
	case ratio >= 0.85:
		score = 100
	case ratio >= 0.80:
		score = 90 + (ratio-0.80)*200 // 90-100
	case ratio >= 0.70:
		score = 60 + (ratio-0.70)*300 // 60-90
	case ratio >= 0.60:
		score = 30 + (ratio-0.60)*300 // 30-60
	case ratio >= 0.50:
		score = 10 + (ratio-0.50)*200 // 10-30
	default:
		score = 10
	}

	return score, ratio
}

// calculateConfluenceScore scores FVG + Order Block overlap
// Higher overlap = better confluence = higher score
func (qs *QualityScorer) calculateConfluenceScore(
	pattern patterns.DetectedPattern,
	candles []market.Candle,
) (score float64, overlapPct float64) {
	// Use pre-calculated OB overlap from pattern if available
	overlapPct = pattern.OBOverlapPercent

	if overlapPct == 0 && len(candles) > 0 {
		// Calculate OB overlap
		obDetector := indicators.NewOrderBlockDetector()
		fvgIndex := len(candles) - 1 // Assume FVG is at end of candles
		if len(pattern.Candles) >= 3 {
			// Try to find actual FVG index
			for i, c := range candles {
				if c.Timestamp.Equal(pattern.Candles[1].Timestamp) {
					fvgIndex = i
					break
				}
			}
		}

		overlapPct, _ = obDetector.CheckFVGOrderBlockOverlap(
			pattern.GapHigh,
			pattern.GapLow,
			pattern.PatternType.IsBullish(),
			candles,
			fvgIndex,
		)
	}

	// Optimized "Sweet Spot" mapping for Nifty/BankNifty:
	// In Indian markets, best trades often occur when FVG is JUST ABOVE the OB
	// 10-60% overlap is the "Goldilocks zone" - not too deep, not too shallow
	switch {
	case overlapPct >= 10 && overlapPct <= 60:
		score = 100 // The "Sweet Spot" for Nifty/BankNifty
	case overlapPct > 60:
		score = 85 // Slightly less ideal (too deep in OB) but still strong
	case overlapPct > 0:
		score = 70 // Minimal touch - still valid confluence
	default:
		score = 30 // No confluence - baseline for structure only
	}

	return score, overlapPct
}

// calculateMarketTideScore scores alignment with Nifty 50 trend
// Swimming with the tide = 100, against = 20, neutral = 60
func (qs *QualityScorer) calculateMarketTideScore(
	pattern patterns.DetectedPattern,
	indexCandles []market.Candle,
) (score float64, tideValue int, aligned bool) {
	if len(indexCandles) < 20 {
		// Not enough index data - don't penalize, assume favorable
		// This prevents dragging down A+ trades when index data unavailable
		return 85, 0, true
	}

	// Use market tide analyzer
	analyzer := indicators.NewMarketTideAnalyzer()
	tideResult := analyzer.AnalyzeTide(indexCandles)

	tideValue = int(tideResult.Tide)
	score, aligned = analyzer.CheckAlignment(pattern.PatternType.IsBullish(), tideResult)

	return score, tideValue, aligned
}

// Note: abs function is defined in backtest.go
