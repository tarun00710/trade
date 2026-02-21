package storage

import (
	"context"
	"time"

	"github.com/tarun/trading-alert-backend/internal/market"
	"github.com/tarun/trading-alert-backend/internal/patterns"
)

// Repository defines the interface for data persistence.
// This abstraction allows easy switching between SQLite and PostgreSQL.
type Repository interface {
	// Pattern operations
	SavePattern(ctx context.Context, pattern *patterns.DetectedPattern) error
	GetPattern(ctx context.Context, id string) (*patterns.DetectedPattern, error)
	GetPatterns(ctx context.Context, filter patterns.PatternFilter) ([]patterns.DetectedPattern, error)
	GetActivePatterns(ctx context.Context, symbol string, timeframe market.Timeframe) ([]patterns.DetectedPattern, error)
	UpdatePattern(ctx context.Context, pattern *patterns.DetectedPattern) error
	MarkPatternFilled(ctx context.Context, patternID string) error
	DeletePattern(ctx context.Context, id string) error

	// Watchlist operations
	GetWatchlist(ctx context.Context) ([]WatchlistItem, error)
	AddToWatchlist(ctx context.Context, item *WatchlistItem) error
	RemoveFromWatchlist(ctx context.Context, symbol string) error
	IsInWatchlist(ctx context.Context, symbol string) (bool, error)

	// Alert history operations
	SaveAlertHistory(ctx context.Context, alert *AlertHistory) error
	GetAlertHistory(ctx context.Context, patternID string) ([]AlertHistory, error)
	HasAlertBeenSent(ctx context.Context, patternID string, alertType string) (bool, error)

	// Backtesting operations
	SaveSimulatedTrade(ctx context.Context, trade *SimulatedTrade) error
	SaveSimulatedTrades(ctx context.Context, trades []SimulatedTrade) error
	GetSimulatedTrades(ctx context.Context, filter TradeFilter) ([]SimulatedTrade, error)
	SaveBacktestResult(ctx context.Context, result *BacktestResult) error
	GetBacktestResults(ctx context.Context, limit int) ([]BacktestResult, error)
	GetBacktestResult(ctx context.Context, id string) (*BacktestResult, error)

	// Statistics
	GetPatternStats(ctx context.Context) (*patterns.PatternStats, error)

	// Database management
	Initialize(ctx context.Context) error
	Close() error
	Ping(ctx context.Context) error
}

// WatchlistItem represents a symbol in the watchlist
type WatchlistItem struct {
	Symbol      string `json:"symbol"`
	Exchange    string `json:"exchange"` // NSE or BSE
	CompanyName string `json:"company_name,omitempty"`
	IsActive    bool   `json:"is_active"`
}

// AlertHistory tracks sent alerts
type AlertHistory struct {
	ID           int64  `json:"id"`
	PatternID    string `json:"pattern_id"`
	AlertType    string `json:"alert_type"` // pattern_detected, pattern_filled
	Channel      string `json:"channel"`    // telegram, email, etc.
	Status       string `json:"status"`     // sent, failed, pending
	ErrorMessage string `json:"error_message,omitempty"`
	SentAt       string `json:"sent_at"`
}

// SimulatedTrade represents a backtested trade
type SimulatedTrade struct {
	ID              string     `json:"id"`
	PatternID       string     `json:"pattern_id"`
	Symbol          string     `json:"symbol"`
	Timeframe       string     `json:"timeframe"`
	Direction       string     `json:"direction"` // LONG, SHORT
	EntryPrice      float64    `json:"entry_price"`
	StopLoss        float64    `json:"stop_loss"`
	Target          float64    `json:"target"`
	RiskAmount      float64    `json:"risk_amount"`
	RewardAmount    float64    `json:"reward_amount"`
	RiskRewardRatio float64    `json:"risk_reward_ratio"`
	QualityScore    float64    `json:"quality_score"`
	GapATRRatio     float64    `json:"gap_atr_ratio"`
	VolumeSpike     float64    `json:"volume_spike"`
	TrendAlignment  float64    `json:"trend_alignment"`
	TimeOfDayScore  float64    `json:"time_of_day_score"`
	Status          string     `json:"status"` // WIN, LOSS, PENDING, EXPIRED, CANCELLED
	ActualExitPrice *float64   `json:"actual_exit_price,omitempty"`
	RMultiple       *float64   `json:"r_multiple,omitempty"`
	PatternDetectedAt time.Time  `json:"pattern_detected_at"`
	EntryTriggeredAt  *time.Time `json:"entry_triggered_at,omitempty"`
	ExitAt            *time.Time `json:"exit_at,omitempty"`
	CandlesToEntry    *int       `json:"candles_to_entry,omitempty"`
	CandlesToExit     *int       `json:"candles_to_exit,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

// TradeFilter contains filter criteria for querying trades
type TradeFilter struct {
	Symbol          string  `json:"symbol,omitempty"`
	Timeframe       string  `json:"timeframe,omitempty"`
	Status          string  `json:"status,omitempty"`
	MinQualityScore float64 `json:"min_quality_score,omitempty"`
	Limit           int     `json:"limit,omitempty"`
}

// BacktestConfig holds configuration for running backtests
type BacktestConfig struct {
	Symbols         []string `json:"symbols"`
	Timeframes      []string `json:"timeframes"`
	StartDate       string   `json:"start_date"`
	EndDate         string   `json:"end_date"`
	RiskRewardRatio float64  `json:"risk_reward_ratio"`
}

// BacktestResult contains aggregated results from a backtest run
type BacktestResult struct {
	ID                string              `json:"id"`
	Config            BacktestConfig      `json:"config"`
	TotalTrades       int                 `json:"total_trades"`
	Wins              int                 `json:"wins"`
	Losses            int                 `json:"losses"`
	Expired           int                 `json:"expired"`
	Cancelled         int                 `json:"cancelled"`
	WinRate           float64             `json:"win_rate"`
	AvgRMultiple      float64             `json:"avg_r_multiple"`
	ProfitFactor      float64             `json:"profit_factor"`
	Expectancy        float64             `json:"expectancy"`
	AvgCandlesToEntry float64             `json:"avg_candles_to_entry"`
	AvgCandlesToExit  float64             `json:"avg_candles_to_exit"`
	BySymbol          map[string]StatsBreakdown `json:"by_symbol,omitempty"`
	ByTimeframe       map[string]StatsBreakdown `json:"by_timeframe,omitempty"`
	ByPatternType     map[string]StatsBreakdown `json:"by_pattern_type,omitempty"`
	ByQualityBucket   map[string]StatsBreakdown `json:"by_quality_bucket,omitempty"`
	RunAt             time.Time           `json:"run_at"`
	DurationMs        int64               `json:"duration_ms"`
}

// StatsBreakdown contains win/loss statistics for a category
type StatsBreakdown struct {
	TotalTrades  int     `json:"total_trades"`
	Wins         int     `json:"wins"`
	Losses       int     `json:"losses"`
	WinRate      float64 `json:"win_rate"`
	AvgRMultiple float64 `json:"avg_r_multiple,omitempty"`
}
