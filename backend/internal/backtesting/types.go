package backtesting

import (
	"time"

	"github.com/tarun/trading-alert-backend/internal/market"
)

// TradeDirection indicates whether trade is long or short
type TradeDirection string

const (
	DirectionLong  TradeDirection = "LONG"
	DirectionShort TradeDirection = "SHORT"
)

// TradeStatus represents the current state of a trade
type TradeStatus string

const (
	StatusPending   TradeStatus = "PENDING"   // Waiting for entry
	StatusActive    TradeStatus = "ACTIVE"    // Trade is open
	StatusWin       TradeStatus = "WIN"       // Target hit
	StatusLoss      TradeStatus = "LOSS"      // Stop loss hit
	StatusExpired   TradeStatus = "EXPIRED"   // No resolution within time limit
	StatusCancelled TradeStatus = "CANCELLED" // FVG invalidated before entry
)

// SimulatedTrade represents a single trade based on an FVG pattern
type SimulatedTrade struct {
	ID        string           `json:"id" db:"id"`
	PatternID string           `json:"pattern_id" db:"pattern_id"`
	Symbol    string           `json:"symbol" db:"symbol"`
	Timeframe market.Timeframe `json:"timeframe" db:"timeframe"`
	Direction TradeDirection   `json:"direction" db:"direction"`

	// Price levels
	EntryPrice      float64 `json:"entry_price" db:"entry_price"`
	StopLoss        float64 `json:"stop_loss" db:"stop_loss"`
	Target          float64 `json:"target" db:"target"`
	RiskAmount      float64 `json:"risk_amount" db:"risk_amount"`           // Entry - SL (absolute)
	RewardAmount    float64 `json:"reward_amount" db:"reward_amount"`       // Target - Entry (absolute)
	RiskRewardRatio float64 `json:"risk_reward_ratio" db:"risk_reward_ratio"` // Should be 2.5

	// Quality scoring
	QualityScore   float64 `json:"quality_score" db:"quality_score"`
	GapATRRatio    float64 `json:"gap_atr_ratio" db:"gap_atr_ratio"`
	VolumeSpike    float64 `json:"volume_spike" db:"volume_spike"`
	TrendAlignment float64 `json:"trend_alignment" db:"trend_alignment"`
	TimeOfDayScore float64 `json:"time_of_day_score" db:"time_of_day_score"`

	// Outcome tracking
	Status          TradeStatus `json:"status" db:"status"`
	ActualExitPrice *float64    `json:"actual_exit_price,omitempty" db:"actual_exit_price"`
	RMultiple       *float64    `json:"r_multiple,omitempty" db:"r_multiple"` // (Exit - Entry) / Risk

	// Timing
	PatternDetectedAt time.Time  `json:"pattern_detected_at" db:"pattern_detected_at"`
	EntryTriggeredAt  *time.Time `json:"entry_triggered_at,omitempty" db:"entry_triggered_at"`
	ExitAt            *time.Time `json:"exit_at,omitempty" db:"exit_at"`
	CandlesToEntry    *int       `json:"candles_to_entry,omitempty" db:"candles_to_entry"`
	CandlesToExit     *int       `json:"candles_to_exit,omitempty" db:"candles_to_exit"`

	// Metadata
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// BacktestConfig holds configuration for running backtests
type BacktestConfig struct {
	Symbols          []string           `json:"symbols"`
	Timeframes       []market.Timeframe `json:"timeframes"`
	StartDate        time.Time          `json:"start_date"`
	EndDate          time.Time          `json:"end_date"`
	RiskRewardRatio  float64            `json:"risk_reward_ratio"`   // Default 2.5
	StopLossBuffer   float64            `json:"stop_loss_buffer"`    // Default 0.001 (0.1%)
	MaxCandlesToWait int                `json:"max_candles_to_wait"` // Max candles to wait for entry
	ATRPeriod        int                `json:"atr_period"`          // Default 14
}

// BacktestResult contains aggregated results from a backtest run
type BacktestResult struct {
	ID     string         `json:"id" db:"id"`
	Config BacktestConfig `json:"config"`

	// Overall statistics
	TotalTrades int `json:"total_trades"`
	Wins        int `json:"wins"`
	Losses      int `json:"losses"`
	Expired     int `json:"expired"`
	Cancelled   int `json:"cancelled"`

	// Performance metrics
	WinRate            float64 `json:"win_rate"`             // Wins / (Wins + Losses)
	AverageRMultiple   float64 `json:"average_r_multiple"`
	ProfitFactor       float64 `json:"profit_factor"`        // Total gains / Total losses
	ExpectancyPerTrade float64 `json:"expectancy_per_trade"` // (WinRate * AvgWin) - (LossRate * AvgLoss)

	// Time-based metrics
	AvgCandlesToEntry float64 `json:"avg_candles_to_entry"`
	AvgCandlesToExit  float64 `json:"avg_candles_to_exit"`

	// Breakdown by criteria
	BySymbol        map[string]*SymbolStats    `json:"by_symbol"`
	ByTimeframe     map[string]*TimeframeStats `json:"by_timeframe"`
	ByPatternType   map[string]*PatternStats   `json:"by_pattern_type"`
	ByQualityBucket map[string]*QualityStats   `json:"by_quality_bucket"` // 0-25, 25-50, 50-75, 75-100

	// Individual trades
	Trades []SimulatedTrade `json:"trades,omitempty"`

	// Metadata
	RunAt      time.Time `json:"run_at"`
	DurationMs int64     `json:"duration_ms"`
}

// SymbolStats holds statistics for a specific symbol
type SymbolStats struct {
	Symbol       string  `json:"symbol"`
	TotalTrades  int     `json:"total_trades"`
	Wins         int     `json:"wins"`
	Losses       int     `json:"losses"`
	WinRate      float64 `json:"win_rate"`
	AvgRMultiple float64 `json:"avg_r_multiple"`
	ProfitFactor float64 `json:"profit_factor"`
	// Internal tracking (not serialized)
	totalWinR  float64
	totalLossR float64
}

// TimeframeStats holds statistics for a specific timeframe
type TimeframeStats struct {
	Timeframe    string  `json:"timeframe"`
	TotalTrades  int     `json:"total_trades"`
	Wins         int     `json:"wins"`
	Losses       int     `json:"losses"`
	WinRate      float64 `json:"win_rate"`
	AvgRMultiple float64 `json:"avg_r_multiple"`
	ProfitFactor float64 `json:"profit_factor"`
	// Internal tracking (not serialized)
	totalWinR  float64
	totalLossR float64
}

// PatternStats holds statistics for bullish vs bearish patterns
type PatternStats struct {
	PatternType  string  `json:"pattern_type"`
	TotalTrades  int     `json:"total_trades"`
	Wins         int     `json:"wins"`
	Losses       int     `json:"losses"`
	WinRate      float64 `json:"win_rate"`
	AvgRMultiple float64 `json:"avg_r_multiple"`
	ProfitFactor float64 `json:"profit_factor"`
	// Internal tracking (not serialized)
	totalWinR  float64
	totalLossR float64
}

// QualityStats holds statistics by quality score buckets
type QualityStats struct {
	Bucket          string  `json:"bucket"` // "0-25", "25-50", "50-75", "75-100"
	TotalTrades     int     `json:"total_trades"`
	Wins            int     `json:"wins"`
	Losses          int     `json:"losses"`
	WinRate         float64 `json:"win_rate"`
	AvgQualityScore float64 `json:"avg_quality_score"`
}

// QualityWeights defines the weight for each scoring component
type QualityWeights struct {
	// Legacy components (v1/v2)
	GapSizeATR     float64 // Weight for gap size relative to ATR
	VolumeSpike    float64 // Weight for volume spike
	TrendAlignment float64 // Weight for trend direction match
	TimeOfDay      float64 // Weight for optimal trading hours
	BodyWickRatio  float64 // Weight for body-to-wick ratio (commitment)
	FreshnessScore float64 // Weight for gap freshness (mitigation penalty)

	// v3 4-Factor System (ICT/SMC)
	StructuralTrigger float64 // Weight for MSS/BOS structural break (30%)
	Displacement      float64 // Weight for body/range ratio > 0.8 (25%)
	Confluence        float64 // Weight for FVG + Order Block overlap (25%)
	MarketTide        float64 // Weight for Nifty 50 alignment (20%)
}

// DefaultQualityWeights returns the legacy scoring weights (v1)
func DefaultQualityWeights() QualityWeights {
	return QualityWeights{
		GapSizeATR:        0.30,
		VolumeSpike:       0.25,
		TrendAlignment:    0.25,
		TimeOfDay:         0.20,
		BodyWickRatio:     0.0, // Not used in v1
		StructuralTrigger: 0.0, // Not used in v1
		FreshnessScore:    0.0, // Not used in v1
	}
}

// DefaultAPlusQualityWeights returns the A+ FVG scoring weights (v2)
func DefaultAPlusQualityWeights() QualityWeights {
	return QualityWeights{
		GapSizeATR:        0.20, // Reduced from 0.30
		VolumeSpike:       0.20, // Reduced from 0.25
		TrendAlignment:    0.15, // Reduced from 0.25
		TimeOfDay:         0.10, // Reduced from 0.20
		BodyWickRatio:     0.15, // NEW: Body commitment
		StructuralTrigger: 0.15, // NEW: MSS/BOS bonus
		FreshnessScore:    0.05, // NEW: Freshness penalty
		// v3 components not used in v2
		Displacement: 0.0,
		Confluence:   0.0,
		MarketTide:   0.0,
	}
}

// DefaultV3QualityWeights returns the v3 4-Factor ICT/SMC weights
// This is the refined system with hard gates + 4 scoring factors
// Optimized: Displacement increased (institutional intent signal)
func DefaultV3QualityWeights() QualityWeights {
	return QualityWeights{
		// Legacy components (not used in v3 scoring, become hard gates)
		GapSizeATR:     0.0, // Now a hard gate (volatility gate)
		VolumeSpike:    0.0, // Dropped
		TrendAlignment: 0.0, // Replaced by MarketTide
		TimeOfDay:      0.0, // Now a hard gate (kill zone)
		BodyWickRatio:  0.0, // Replaced by Displacement
		FreshnessScore: 0.0, // Now a hard gate

		// v3 4-Factor System (100% total)
		StructuralTrigger: 0.30, // MSS/BOS break - most important predictor
		Displacement:      0.30, // Body/Range > 0.8 - institutional commitment (INCREASED)
		Confluence:        0.20, // FVG overlaps with Order Block (DECREASED)
		MarketTide:        0.20, // Alignment with Nifty 50 trend
	}
}

// TradingSession defines an optimal trading time window
type TradingSession struct {
	StartHour   int
	StartMinute int
	EndHour     int
	EndMinute   int
}

// OptimalTradingSessions returns the optimal trading windows for Indian market (IST)
// Morning session: 9:15 - 11:30 (first 2.25 hours)
// Afternoon session: 14:00 - 15:30 (last 1.5 hours)
func OptimalTradingSessions() []TradingSession {
	return []TradingSession{
		{StartHour: 9, StartMinute: 15, EndHour: 11, EndMinute: 30},  // Morning
		{StartHour: 14, StartMinute: 0, EndHour: 15, EndMinute: 30}, // Afternoon
	}
}

// DefaultBacktestConfig returns a default configuration
func DefaultBacktestConfig() BacktestConfig {
	return BacktestConfig{
		RiskRewardRatio:  2.5,
		StopLossBuffer:   0.001, // 0.1%
		MaxCandlesToWait: 20,    // Max 20 candles to wait for entry
		ATRPeriod:        14,
	}
}
