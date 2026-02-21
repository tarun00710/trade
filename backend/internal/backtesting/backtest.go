package backtesting

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/tarun/trading-alert-backend/internal/market"
	"github.com/tarun/trading-alert-backend/internal/patterns"
	"github.com/tarun/trading-alert-backend/internal/storage"
)

// BacktestEngine runs backtests on historical FVG patterns
type BacktestEngine struct {
	provider market.Provider
	repo     storage.Repository
	detector *patterns.FVGDetector
	scorer   *QualityScorer
	log      *logrus.Logger
}

// NewBacktestEngine creates a new backtesting engine
func NewBacktestEngine(
	provider market.Provider,
	repo storage.Repository,
	detector *patterns.FVGDetector,
	log *logrus.Logger,
) *BacktestEngine {
	if log == nil {
		log = logrus.New()
	}
	return &BacktestEngine{
		provider: provider,
		repo:     repo,
		detector: detector,
		scorer:   NewV3QualityScorer(),
		log:      log,
	}
}

// RunBacktest executes a backtest with the given configuration
func (be *BacktestEngine) RunBacktest(ctx context.Context, config BacktestConfig) (*BacktestResult, error) {
	startTime := time.Now()

	result := &BacktestResult{
		ID:              uuid.New().String(),
		Config:          config,
		BySymbol:        make(map[string]*SymbolStats),
		ByTimeframe:     make(map[string]*TimeframeStats),
		ByPatternType:   make(map[string]*PatternStats),
		ByQualityBucket: make(map[string]*QualityStats),
		Trades:          make([]SimulatedTrade, 0),
		RunAt:           startTime,
	}

	// Initialize quality buckets
	for _, bucket := range []string{"0-25", "25-50", "50-75", "75-100"} {
		result.ByQualityBucket[bucket] = &QualityStats{Bucket: bucket}
	}

	be.log.Infof("Starting backtest: %d symbols, %d timeframes, %s to %s",
		len(config.Symbols), len(config.Timeframes),
		config.StartDate.Format("2006-01-02"), config.EndDate.Format("2006-01-02"))

	// Process each symbol and timeframe combination
	for _, symbol := range config.Symbols {
		for _, tf := range config.Timeframes {
			trades, err := be.backtestSymbolTimeframe(ctx, symbol, tf, config)
			if err != nil {
				be.log.Errorf("Error backtesting %s %s: %v", symbol, tf, err)
				continue
			}
			result.Trades = append(result.Trades, trades...)
		}
	}

	// Calculate aggregate statistics
	be.calculateAggregateStats(result)

	result.DurationMs = time.Since(startTime).Milliseconds()

	be.log.Infof("Backtest completed: %d trades, %.1f%% win rate, %.2f avg R",
		result.TotalTrades, result.WinRate*100, result.AverageRMultiple)

	return result, nil
}

// backtestSymbolTimeframe runs backtest for a single symbol/timeframe
func (be *BacktestEngine) backtestSymbolTimeframe(
	ctx context.Context,
	symbol string,
	timeframe market.Timeframe,
	config BacktestConfig,
) ([]SimulatedTrade, error) {
	trades := make([]SimulatedTrade, 0)

	// Fetch historical candles for the entire period
	// Add buffer for ATR calculation (no buffer for 1m-based timeframes due to Yahoo 7-day limit)
	bufferDays := 30
	if timeframe == market.Timeframe3m || timeframe == market.Timeframe1m {
		// Yahoo only provides 1m data for ~7 days, can't add buffer
		bufferDays = 0
	}
	fetchStart := config.StartDate.AddDate(0, 0, -bufferDays)

	candles, err := be.provider.GetHistoricalCandles(ctx, symbol, timeframe, fetchStart, config.EndDate)
	if err != nil {
		be.log.Warnf("Failed to fetch candles for %s %s: %v", symbol, timeframe, err)
		return nil, fmt.Errorf("failed to fetch candles: %w", err)
	}

	be.log.Infof("Fetched %d candles for %s %s (from %s to %s)",
		len(candles), symbol, timeframe,
		fetchStart.Format("2006-01-02 15:04"),
		config.EndDate.Format("2006-01-02 15:04"))

	// For 3m timeframe with limited data, relax the minimum requirement
	minCandles := config.ATRPeriod + 3
	if timeframe == market.Timeframe3m || timeframe == market.Timeframe1m {
		minCandles = 20 // Just need enough for pattern detection
	}

	if len(candles) < minCandles {
		be.log.Warnf("Insufficient candle data for %s %s: got %d, need at least %d",
			symbol, timeframe, len(candles), minCandles)
		return nil, fmt.Errorf("insufficient candle data: got %d, need at least %d",
			len(candles), minCandles)
	}

	// Detect FVG patterns using sliding window
	detectedPatterns := be.detector.DetectFVG(candles)

	be.log.Debugf("Detected %d FVG patterns for %s %s", len(detectedPatterns), symbol, timeframe)

	// Simulate trades for each pattern
	for _, pattern := range detectedPatterns {
		// Skip patterns outside the backtest date range
		if pattern.DetectedAt.Before(config.StartDate) || pattern.DetectedAt.After(config.EndDate) {
			continue
		}

		// Find the index of the pattern's third candle in the candles slice
		patternIdx := be.findCandleIndex(candles, pattern.DetectedAt)
		if patternIdx < 0 {
			continue
		}

		// Calculate quality score using candles up to pattern formation (v3 4-Factor)
		scoreCandles := candles[:patternIdx+1]
		scoreResult := be.scorer.CalculateV3QualityScore(pattern, scoreCandles, nil)

		// Create simulated trade
		trade := be.createTrade(pattern, config, scoreResult)

		// Simulate the trade outcome using subsequent candles
		subsequentCandles := candles[patternIdx+1:]
		be.simulateTradeOutcome(&trade, subsequentCandles, config)

		trades = append(trades, trade)
	}

	return trades, nil
}

// createTrade creates a SimulatedTrade from a pattern using ICT R-Multiple method
// Entry: FVG edge (where price retraces)
// Stop Loss: Swing pivot (low/high of candle0 - the candle before displacement)
// R-Multiple = (Exit - Entry) / Risk, where Risk = |Entry - SL|
func (be *BacktestEngine) createTrade(
	pattern patterns.DetectedPattern,
	config BacktestConfig,
	score ScoreResult,
) SimulatedTrade {
	var entry, stopLoss, target float64
	var direction TradeDirection

	// Get swing pivot from pattern candles (candle0 is the swing reference)
	var swingPivotLow, swingPivotHigh float64
	if len(pattern.Candles) >= 3 {
		swingPivotLow = pattern.Candles[0].Low
		swingPivotHigh = pattern.Candles[0].High
	} else {
		// Fallback to gap edges if candles not available
		swingPivotLow = pattern.GapLow
		swingPivotHigh = pattern.GapHigh
	}

	// Calculate FVG midpoint (Consequent Encroachment - CE)
	// More conservative entry than edge - requires deeper retrace
	gapMidpoint := (pattern.GapHigh + pattern.GapLow) / 2

	if pattern.PatternType.IsBullish() {
		// Bullish FVG: Long trade
		direction = DirectionLong

		// Entry at FVG midpoint (CE) - wait for deeper retrace into gap
		// This filters out weak touches and requires commitment
		entry = gapMidpoint

		// Stop Loss at swing pivot low (candle0.Low) with small buffer
		stopLoss = swingPivotLow * (1 - config.StopLossBuffer)

		// Risk = Entry - Stop Loss
		risk := entry - stopLoss

		// Target = Entry + (Risk * RR ratio)
		target = entry + (risk * config.RiskRewardRatio)
	} else {
		// Bearish FVG: Short trade
		direction = DirectionShort

		// Entry at FVG midpoint (CE) - wait for deeper retrace into gap
		entry = gapMidpoint

		// Stop Loss at swing pivot high (candle0.High) with small buffer
		stopLoss = swingPivotHigh * (1 + config.StopLossBuffer)

		// Risk = Stop Loss - Entry
		risk := stopLoss - entry

		// Target = Entry - (Risk * RR ratio)
		target = entry - (risk * config.RiskRewardRatio)
	}

	riskAmount := abs(entry - stopLoss)
	rewardAmount := abs(target - entry)
	actualRR := 0.0
	if riskAmount > 0 {
		actualRR = rewardAmount / riskAmount
	}

	return SimulatedTrade{
		ID:                uuid.New().String(),
		PatternID:         pattern.ID,
		Symbol:            pattern.Symbol,
		Timeframe:         pattern.Timeframe,
		Direction:         direction,
		EntryPrice:        entry,
		StopLoss:          stopLoss,
		Target:            target,
		RiskAmount:        riskAmount,
		RewardAmount:      rewardAmount,
		RiskRewardRatio:   actualRR, // Use actual calculated RR, not config
		QualityScore:      score.TotalScore,
		GapATRRatio:       score.GapATRRatio,
		VolumeSpike:       score.VolumeRatio,
		TrendAlignment:    float64(score.TrendDirection),
		TimeOfDayScore:    score.TimeOfDayScore,
		Status:            StatusPending,
		PatternDetectedAt: pattern.DetectedAt,
		CreatedAt:         time.Now(),
	}
}

// simulateTradeOutcome simulates what would happen to the trade
// Uses OHLC structure to determine order of price movements within candles
func (be *BacktestEngine) simulateTradeOutcome(
	trade *SimulatedTrade,
	candles []market.Candle,
	config BacktestConfig,
) {
	if len(candles) == 0 {
		trade.Status = StatusExpired
		return
	}

	entryTriggered := false
	candlesToEntry := 0
	actualEntryPrice := trade.EntryPrice // May be adjusted for gaps

	for i, candle := range candles {
		// Check if we exceed max wait time for entry
		if !entryTriggered && i >= config.MaxCandlesToWait {
			trade.Status = StatusExpired
			return
		}

		// Check for entry trigger (price reaches entry level)
		if !entryTriggered {
			if trade.Direction == DirectionLong {
				// For long: check if price came down to entry (or gapped past it)

				// Case 1: Candle gaps below entry - use Open as entry (slippage)
				if candle.Open <= trade.EntryPrice {
					actualEntryPrice = candle.Open
					entryTriggered = true
				} else if candle.Low <= trade.EntryPrice {
					// Case 2: Price retraced to entry within candle
					actualEntryPrice = trade.EntryPrice
					entryTriggered = true
				}

				if entryTriggered {
					// Check race condition: Did SL get hit BEFORE entry in same candle?
					// For bullish entry, if candle.Low < SL AND candle opened above entry,
					// the sequence was: Open -> retrace to SL -> invalid
					if candle.Open > trade.EntryPrice && candle.Low < trade.StopLoss {
						// SL was hit during the retrace before reaching entry
						trade.Status = StatusCancelled
						return
					}

					candlesToEntry = i + 1
					trade.Status = StatusActive
					trade.EntryPrice = actualEntryPrice // Update with actual fill
					entryTime := candle.Timestamp
					trade.EntryTriggeredAt = &entryTime
					trade.CandlesToEntry = &candlesToEntry

					// Recalculate risk/reward with actual entry
					trade.RiskAmount = abs(actualEntryPrice - trade.StopLoss)
					trade.RewardAmount = abs(trade.Target - actualEntryPrice)
					if trade.RiskAmount > 0 {
						trade.RiskRewardRatio = trade.RewardAmount / trade.RiskAmount
					}
				}
			} else {
				// For short: check if price came up to entry (or gapped past it)

				// Case 1: Candle gaps above entry - use Open as entry (slippage)
				if candle.Open >= trade.EntryPrice {
					actualEntryPrice = candle.Open
					entryTriggered = true
				} else if candle.High >= trade.EntryPrice {
					// Case 2: Price rallied to entry within candle
					actualEntryPrice = trade.EntryPrice
					entryTriggered = true
				}

				if entryTriggered {
					// Check race condition: Did SL get hit BEFORE entry in same candle?
					if candle.Open < trade.EntryPrice && candle.High > trade.StopLoss {
						// SL was hit during the rally before reaching entry
						trade.Status = StatusCancelled
						return
					}

					candlesToEntry = i + 1
					trade.Status = StatusActive
					trade.EntryPrice = actualEntryPrice
					entryTime := candle.Timestamp
					trade.EntryTriggeredAt = &entryTime
					trade.CandlesToEntry = &candlesToEntry

					// Recalculate risk/reward with actual entry
					trade.RiskAmount = abs(trade.StopLoss - actualEntryPrice)
					trade.RewardAmount = abs(actualEntryPrice - trade.Target)
					if trade.RiskAmount > 0 {
						trade.RiskRewardRatio = trade.RewardAmount / trade.RiskAmount
					}
				}
			}

			// Check if FVG was invalidated before entry (only if entry NOT triggered)
			if !entryTriggered {
				if trade.Direction == DirectionLong {
					if candle.Low < trade.StopLoss {
						trade.Status = StatusCancelled
						return
					}
				} else {
					if candle.High > trade.StopLoss {
						trade.Status = StatusCancelled
						return
					}
				}
			}
		}

		// If entry triggered, check for SL or Target hit
		if entryTriggered {
			candlesSinceEntry := i - candlesToEntry + 1

			if trade.Direction == DirectionLong {
				slHit := candle.Low <= trade.StopLoss
				tpHit := candle.High >= trade.Target

				// Same-candle SL/TP resolution using OHLC structure
				if slHit && tpHit {
					// Both hit in same candle - use candle structure to determine order
					// Heuristic: Use Open-to-Close direction as guide
					// Bullish candle (Close > Open): Price likely went DOWN first, then UP
					// Bearish candle (Close < Open): Price likely went UP first, then DOWN
					isBullishCandle := candle.Close > candle.Open

					if isBullishCandle {
						// Bullish candle: Assume price dipped to Low first, then rallied to High
						// So SL was hit first if Low <= SL
						be.markLoss(trade, candle, candlesSinceEntry)
					} else {
						// Bearish candle: Assume price rallied to High first, then dropped to Low
						// So TP was hit first if High >= Target
						be.markWin(trade, candle, candlesSinceEntry)
					}
					return
				}

				// Only SL hit
				if slHit {
					be.markLoss(trade, candle, candlesSinceEntry)
					return
				}
				// Only TP hit
				if tpHit {
					be.markWin(trade, candle, candlesSinceEntry)
					return
				}
			} else {
				// Short trade
				slHit := candle.High >= trade.StopLoss
				tpHit := candle.Low <= trade.Target

				// Same-candle SL/TP resolution
				if slHit && tpHit {
					isBearishCandle := candle.Close < candle.Open

					if isBearishCandle {
						// Bearish candle: Price rallied to High first, then dropped to Low
						// So SL was hit first if High >= SL
						be.markLossShort(trade, candle, candlesSinceEntry)
					} else {
						// Bullish candle: Price dropped to Low first, then rallied to High
						// So TP was hit first if Low <= Target
						be.markWinShort(trade, candle, candlesSinceEntry)
					}
					return
				}

				// Only SL hit
				if slHit {
					be.markLossShort(trade, candle, candlesSinceEntry)
					return
				}
				// Only TP hit
				if tpHit {
					be.markWinShort(trade, candle, candlesSinceEntry)
					return
				}
			}
		}
	}

	// Ran out of candles without resolution
	if entryTriggered {
		trade.Status = StatusExpired
	} else {
		trade.Status = StatusCancelled
	}
}

// markWin marks a long trade as won at target
func (be *BacktestEngine) markWin(trade *SimulatedTrade, candle market.Candle, candlesSinceEntry int) {
	trade.Status = StatusWin
	exitPrice := trade.Target
	trade.ActualExitPrice = &exitPrice
	rMult := trade.RiskRewardRatio
	if trade.RiskAmount > 0 {
		rMult = (exitPrice - trade.EntryPrice) / trade.RiskAmount
	}
	trade.RMultiple = &rMult
	exitTime := candle.Timestamp
	trade.ExitAt = &exitTime
	trade.CandlesToExit = &candlesSinceEntry
}

// markLoss marks a long trade as lost at stop loss
func (be *BacktestEngine) markLoss(trade *SimulatedTrade, candle market.Candle, candlesSinceEntry int) {
	trade.Status = StatusLoss
	exitPrice := trade.StopLoss
	trade.ActualExitPrice = &exitPrice
	rMult := -1.0
	if trade.RiskAmount > 0 {
		rMult = (exitPrice - trade.EntryPrice) / trade.RiskAmount
	}
	trade.RMultiple = &rMult
	exitTime := candle.Timestamp
	trade.ExitAt = &exitTime
	trade.CandlesToExit = &candlesSinceEntry
}

// markWinShort marks a short trade as won at target
func (be *BacktestEngine) markWinShort(trade *SimulatedTrade, candle market.Candle, candlesSinceEntry int) {
	trade.Status = StatusWin
	exitPrice := trade.Target
	trade.ActualExitPrice = &exitPrice
	rMult := trade.RiskRewardRatio
	if trade.RiskAmount > 0 {
		rMult = (trade.EntryPrice - exitPrice) / trade.RiskAmount
	}
	trade.RMultiple = &rMult
	exitTime := candle.Timestamp
	trade.ExitAt = &exitTime
	trade.CandlesToExit = &candlesSinceEntry
}

// markLossShort marks a short trade as lost at stop loss
func (be *BacktestEngine) markLossShort(trade *SimulatedTrade, candle market.Candle, candlesSinceEntry int) {
	trade.Status = StatusLoss
	exitPrice := trade.StopLoss
	trade.ActualExitPrice = &exitPrice
	rMult := -1.0
	if trade.RiskAmount > 0 {
		rMult = (trade.EntryPrice - exitPrice) / trade.RiskAmount
	}
	trade.RMultiple = &rMult
	exitTime := candle.Timestamp
	trade.ExitAt = &exitTime
	trade.CandlesToExit = &candlesSinceEntry
}

// calculateAggregateStats computes all aggregate statistics
func (be *BacktestEngine) calculateAggregateStats(result *BacktestResult) {
	var totalWinR, totalLossR float64
	var totalCandlesToEntry, totalCandlesToExit float64
	var entryCount, exitCount int

	for _, trade := range result.Trades {
		result.TotalTrades++

		// Update by status
		switch trade.Status {
		case StatusWin:
			result.Wins++
			if trade.RMultiple != nil {
				totalWinR += *trade.RMultiple
			}
		case StatusLoss:
			result.Losses++
			if trade.RMultiple != nil {
				totalLossR += abs(*trade.RMultiple)
			}
		case StatusExpired:
			result.Expired++
		case StatusCancelled:
			result.Cancelled++
		}

		// Timing metrics
		if trade.CandlesToEntry != nil {
			totalCandlesToEntry += float64(*trade.CandlesToEntry)
			entryCount++
		}
		if trade.CandlesToExit != nil {
			totalCandlesToExit += float64(*trade.CandlesToExit)
			exitCount++
		}

		// Update symbol stats
		be.updateSymbolStats(result, trade)

		// Update timeframe stats
		be.updateTimeframeStats(result, trade)

		// Update pattern type stats
		be.updatePatternTypeStats(result, trade)

		// Update quality bucket stats
		be.updateQualityStats(result, trade)
	}

	// Calculate derived metrics
	completedTrades := result.Wins + result.Losses
	if completedTrades > 0 {
		result.WinRate = float64(result.Wins) / float64(completedTrades)
		result.AverageRMultiple = (totalWinR - totalLossR) / float64(completedTrades)
	}

	// Profit Factor = Total Wins / Total Losses
	if totalLossR > 0 {
		result.ProfitFactor = totalWinR / totalLossR
	} else if totalWinR > 0 {
		result.ProfitFactor = 99.9 // Infinite PF for zero losses (cap at 99.9)
	}

	// Expectancy = (WinRate * AvgWin) - (LossRate * AvgLoss)
	if completedTrades > 0 {
		avgWin := 0.0
		avgLoss := 0.0
		if result.Wins > 0 {
			avgWin = totalWinR / float64(result.Wins)
		}
		if result.Losses > 0 {
			avgLoss = totalLossR / float64(result.Losses)
		}
		result.ExpectancyPerTrade = (result.WinRate * avgWin) - ((1 - result.WinRate) * avgLoss)
	}

	if entryCount > 0 {
		result.AvgCandlesToEntry = totalCandlesToEntry / float64(entryCount)
	}
	if exitCount > 0 {
		result.AvgCandlesToExit = totalCandlesToExit / float64(exitCount)
	}
}

func (be *BacktestEngine) updateSymbolStats(result *BacktestResult, trade SimulatedTrade) {
	stats, ok := result.BySymbol[trade.Symbol]
	if !ok {
		stats = &SymbolStats{Symbol: trade.Symbol}
		result.BySymbol[trade.Symbol] = stats
	}
	stats.TotalTrades++

	// Track R-Multiples for wins and losses
	if trade.Status == StatusWin {
		stats.Wins++
		if trade.RMultiple != nil {
			stats.totalWinR += *trade.RMultiple
		}
	} else if trade.Status == StatusLoss {
		stats.Losses++
		if trade.RMultiple != nil {
			stats.totalLossR += abs(*trade.RMultiple)
		}
	}

	completed := stats.Wins + stats.Losses
	if completed > 0 {
		stats.WinRate = float64(stats.Wins) / float64(completed)
		stats.AvgRMultiple = (stats.totalWinR - stats.totalLossR) / float64(completed)
	}
	if stats.totalLossR > 0 {
		stats.ProfitFactor = stats.totalWinR / stats.totalLossR
	} else if stats.totalWinR > 0 {
		stats.ProfitFactor = 99.9
	}
}

func (be *BacktestEngine) updateTimeframeStats(result *BacktestResult, trade SimulatedTrade) {
	tf := string(trade.Timeframe)
	stats, ok := result.ByTimeframe[tf]
	if !ok {
		stats = &TimeframeStats{Timeframe: tf}
		result.ByTimeframe[tf] = stats
	}
	stats.TotalTrades++

	// Track R-Multiples for wins and losses
	if trade.Status == StatusWin {
		stats.Wins++
		if trade.RMultiple != nil {
			stats.totalWinR += *trade.RMultiple
		}
	} else if trade.Status == StatusLoss {
		stats.Losses++
		if trade.RMultiple != nil {
			stats.totalLossR += abs(*trade.RMultiple)
		}
	}

	completed := stats.Wins + stats.Losses
	if completed > 0 {
		stats.WinRate = float64(stats.Wins) / float64(completed)
		stats.AvgRMultiple = (stats.totalWinR - stats.totalLossR) / float64(completed)
	}
	if stats.totalLossR > 0 {
		stats.ProfitFactor = stats.totalWinR / stats.totalLossR
	} else if stats.totalWinR > 0 {
		stats.ProfitFactor = 99.9
	}
}

func (be *BacktestEngine) updatePatternTypeStats(result *BacktestResult, trade SimulatedTrade) {
	var patternType string
	if trade.Direction == DirectionLong {
		patternType = "BULLISH_FVG"
	} else {
		patternType = "BEARISH_FVG"
	}
	stats, ok := result.ByPatternType[patternType]
	if !ok {
		stats = &PatternStats{PatternType: patternType}
		result.ByPatternType[patternType] = stats
	}
	stats.TotalTrades++

	// Track R-Multiples for wins and losses
	if trade.Status == StatusWin {
		stats.Wins++
		if trade.RMultiple != nil {
			stats.totalWinR += *trade.RMultiple
		}
	} else if trade.Status == StatusLoss {
		stats.Losses++
		if trade.RMultiple != nil {
			stats.totalLossR += abs(*trade.RMultiple)
		}
	}

	completed := stats.Wins + stats.Losses
	if completed > 0 {
		stats.WinRate = float64(stats.Wins) / float64(completed)
		stats.AvgRMultiple = (stats.totalWinR - stats.totalLossR) / float64(completed)
	}
	if stats.totalLossR > 0 {
		stats.ProfitFactor = stats.totalWinR / stats.totalLossR
	} else if stats.totalWinR > 0 {
		stats.ProfitFactor = 99.9
	}
}

func (be *BacktestEngine) updateQualityStats(result *BacktestResult, trade SimulatedTrade) {
	bucket := GetQualityBucket(trade.QualityScore)
	stats := result.ByQualityBucket[bucket]
	stats.TotalTrades++
	if trade.Status == StatusWin {
		stats.Wins++
	} else if trade.Status == StatusLoss {
		stats.Losses++
	}
	completed := stats.Wins + stats.Losses
	if completed > 0 {
		stats.WinRate = float64(stats.Wins) / float64(completed)
	}
}

func (be *BacktestEngine) findCandleIndex(candles []market.Candle, timestamp time.Time) int {
	for i, c := range candles {
		if c.Timestamp.Equal(timestamp) || c.Timestamp.After(timestamp) {
			return i
		}
	}
	return -1
}

// GetTradeRecommendation returns entry, SL, and target for a pattern
func (be *BacktestEngine) GetTradeRecommendation(pattern patterns.DetectedPattern, rrRatio float64) *SimulatedTrade {
	config := DefaultBacktestConfig()
	config.RiskRewardRatio = rrRatio

	// Calculate quality score (without historical candles, use defaults)
	score := ScoreResult{TotalScore: 50} // Default score without candles

	trade := be.createTrade(pattern, config, score)
	return &trade
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
