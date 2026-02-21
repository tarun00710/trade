package patterns

import (
	"time"

	"github.com/tarun/trading-alert-backend/internal/market"
)

// PatternType represents different pattern types
type PatternType string

const (
	PatternBullishFVG  PatternType = "BULLISH_FVG"
	PatternBearishFVG  PatternType = "BEARISH_FVG"
	PatternBullishIFVG PatternType = "BULLISH_IFVG"
	PatternBearishIFVG PatternType = "BEARISH_IFVG"
)

// String returns the string representation of the pattern type
func (pt PatternType) String() string {
	return string(pt)
}

// IsBullish returns true if this is a bullish pattern
func (pt PatternType) IsBullish() bool {
	return pt == PatternBullishFVG || pt == PatternBullishIFVG
}

// IsBearish returns true if this is a bearish pattern
func (pt PatternType) IsBearish() bool {
	return pt == PatternBearishFVG || pt == PatternBearishIFVG
}

// IsFVG returns true if this is an FVG (not IFVG)
func (pt PatternType) IsFVG() bool {
	return pt == PatternBullishFVG || pt == PatternBearishFVG
}

// IsIFVG returns true if this is an IFVG (inverse/filled FVG)
func (pt PatternType) IsIFVG() bool {
	return pt == PatternBullishIFVG || pt == PatternBearishIFVG
}

// GetEmoji returns an emoji for the pattern type (for Telegram alerts)
func (pt PatternType) GetEmoji() string {
	switch pt {
	case PatternBullishFVG:
		return "🟢"
	case PatternBearishFVG:
		return "🔴"
	case PatternBullishIFVG:
		return "🟡"
	case PatternBearishIFVG:
		return "🟠"
	default:
		return "📊"
	}
}

// BreakType represents the type of structural break
type BreakType string

const (
	BreakTypeNone BreakType = "NONE" // No structural break - pattern rejected
	BreakTypeMSS  BreakType = "MSS"  // Market Structure Shift (counter-trend) - Priority 1
	BreakTypeBOS  BreakType = "BOS"  // Break of Structure (with-trend) - Priority 2
)

// String returns the string representation of the break type
func (bt BreakType) String() string {
	return string(bt)
}

// IsValid returns true if this is a valid structural break (MSS or BOS)
func (bt BreakType) IsValid() bool {
	return bt == BreakTypeMSS || bt == BreakTypeBOS
}

// GetPriority returns the alert priority (1 = highest, 2 = trend, 0 = no alert)
func (bt BreakType) GetPriority() int {
	switch bt {
	case BreakTypeMSS:
		return 1 // Holy Grail when combined with Kill Zone
	case BreakTypeBOS:
		return 2 // Trend continuation
	default:
		return 0 // No alert
	}
}

// GetEmoji returns an emoji for the break type
func (bt BreakType) GetEmoji() string {
	switch bt {
	case BreakTypeMSS:
		return "⚡" // Market Structure Shift
	case BreakTypeBOS:
		return "📈" // Break of Structure
	default:
		return ""
	}
}

// DetectedPattern represents a detected FVG or IFVG pattern
type DetectedPattern struct {
	// Unique identifier
	ID string `json:"id"`

	// Symbol and timeframe
	Symbol    string           `json:"symbol"`
	Timeframe market.Timeframe `json:"timeframe"`

	// Pattern classification
	PatternType PatternType `json:"pattern_type"`

	// When the pattern was detected
	DetectedAt time.Time `json:"detected_at"`

	// The 3 candles that form the pattern
	Candles []market.Candle `json:"candles"`

	// Gap boundaries (price levels)
	GapLow  float64 `json:"gap_low"`  // Lower bound of the gap
	GapHigh float64 `json:"gap_high"` // Upper bound of the gap

	// Gap metrics
	GapSize       float64 `json:"gap_size"`       // Absolute size: GapHigh - GapLow
	GapPercentage float64 `json:"gap_percentage"` // Percentage of price

	// IFVG tracking
	IsFilled bool       `json:"is_filled"` // Whether the gap has been filled
	FilledAt *time.Time `json:"filled_at,omitempty"`

	// A+ FVG Metrics (ICT/SMC quality indicators)
	MiddleCandleBodyATR float64   `json:"middle_candle_body_atr"` // Body / ATR ratio (>1.5 required)
	BodyWickRatio       float64   `json:"body_wick_ratio"`        // Body / Range ratio (>0.80 for v3)
	BreakType           BreakType `json:"break_type"`             // MSS, BOS, or NONE
	BrokenSwingPrice    float64   `json:"broken_swing_price"`     // The swing level that was broken
	MitigationPercent   float64   `json:"mitigation_percent"`     // How much gap was poked (0-100)
	IsAPlusFVG          bool      `json:"is_a_plus_fvg"`          // Passed all hard filters
	AlertPriority       int       `json:"alert_priority"`         // 1=Holy Grail, 2=Trend, 0=No alert
	InKillZone          bool      `json:"in_kill_zone"`           // Detected during optimal trading hours

	// v3 4-Factor Metrics
	OBOverlapPercent float64 `json:"ob_overlap_percent"` // Order Block overlap percentage (confluence)
	MarketTideAligned bool   `json:"market_tide_aligned"` // Aligned with Nifty 50 trend
	ScoringVersion   string  `json:"scoring_version"`     // "v1", "v2", or "v3"

	// Liquidity Sweep (required for high-quality Bearish FVGs)
	HasLiquiditySweep bool    `json:"has_liquidity_sweep"` // Buy-side sweep for bearish, sell-side for bullish
	SweptLevel        float64 `json:"swept_level"`         // The price level that was swept

	// Metadata
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// GetMidpoint returns the midpoint price of the gap
func (dp *DetectedPattern) GetMidpoint() float64 {
	return (dp.GapLow + dp.GapHigh) / 2
}

// IsValid checks if the pattern data is valid
func (dp *DetectedPattern) IsValid() bool {
	if dp.ID == "" || dp.Symbol == "" || len(dp.Candles) != 3 {
		return false
	}
	if dp.GapLow >= dp.GapHigh {
		return false
	}
	return true
}

// PatternFilter defines filtering options for querying patterns
type PatternFilter struct {
	Symbol      string           `json:"symbol,omitempty"`
	Timeframe   market.Timeframe `json:"timeframe,omitempty"`
	PatternType PatternType      `json:"pattern_type,omitempty"`
	IsFilled    *bool            `json:"is_filled,omitempty"`
	FromDate    *time.Time       `json:"from_date,omitempty"`
	ToDate      *time.Time       `json:"to_date,omitempty"`
	Limit       int              `json:"limit,omitempty"`
	Offset      int              `json:"offset,omitempty"`
}

// PatternStats contains statistics about detected patterns
type PatternStats struct {
	TotalPatterns    int            `json:"total_patterns"`
	ActivePatterns   int            `json:"active_patterns"`
	FilledPatterns   int            `json:"filled_patterns"`
	ByType           map[string]int `json:"by_type"`
	BySymbol         map[string]int `json:"by_symbol"`
	ByTimeframe      map[string]int `json:"by_timeframe"`
	LastDetectedAt   *time.Time     `json:"last_detected_at,omitempty"`
	FillRate         float64        `json:"fill_rate"` // Percentage of patterns that got filled
}

// NewPatternStats creates a new PatternStats with initialized maps
func NewPatternStats() *PatternStats {
	return &PatternStats{
		ByType:      make(map[string]int),
		BySymbol:    make(map[string]int),
		ByTimeframe: make(map[string]int),
	}
}
