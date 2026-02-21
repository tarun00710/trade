package backtesting

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/tarun/trading-alert-backend/internal/indicators"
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

	// Fetch Nifty 50 candles for Market Tide analysis (HTF trend check)
	// This is used to reject bearish FVGs in bullish market conditions
	var niftyCandles []market.Candle
	if symbol != "^NSEI" {
		niftyCandles, err = be.provider.GetHistoricalCandles(ctx, "^NSEI", timeframe, fetchStart, config.EndDate)
		if err != nil {
			be.log.Warnf("Failed to fetch Nifty candles for Market Tide: %v", err)
			// Continue without Nifty data - Market Tide check will be skipped
		}
	} else {
		// If we're already trading Nifty, use same candles for tide
		niftyCandles = candles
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
		// Pass Nifty candles for Market Tide analysis (HTF trend check)
		scoreCandles := candles[:patternIdx+1]
		var indexCandles []market.Candle
		if len(niftyCandles) > patternIdx {
			indexCandles = niftyCandles[:patternIdx+1]
		}
		scoreResult := be.scorer.CalculateV3QualityScore(pattern, scoreCandles, indexCandles)

		// Skip patterns that failed hard gates (score = 0)
		// These are rejected by: Kill Zone, Mitigation, Structure, Market Tide, Gap-to-Body
		if scoreResult.TotalScore == 0 {
			continue
		}

		// Create simulated trade with ATR-based stop loss
		trade := be.createTrade(pattern, config, scoreResult, scoreCandles)

		// Simulate the trade outcome using subsequent candles
		subsequentCandles := candles[patternIdx+1:]
		be.simulateTradeOutcome(&trade, subsequentCandles, config)

		trades = append(trades, trade)
	}

	return trades, nil
}

// createTrade creates a SimulatedTrade from a pattern using ICT R-Multiple method
// Entry: FVG midpoint (Consequent Encroachment)
// Stop Loss: Volatility-adjusted using 1.5 × ATR (prevents stop hunts)
// R-Multiple = (Exit - Entry) / Risk, where Risk = |Entry - SL|
func (be *BacktestEngine) createTrade(
	pattern patterns.DetectedPattern,
	config BacktestConfig,
	score ScoreResult,
	candles []market.Candle,
) SimulatedTrade {
	var entry, stopLoss, target float64
	var direction TradeDirection

	// Calculate ATR for volatility-adjusted stop loss
	// Use 1.5 × ATR to prevent "stop hunts" in Indian markets
	atr := indicators.CalculateATR(candles, config.ATRPeriod)
	atrMultiplier := 1.5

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
		entry = gapMidpoint

		// Stop Loss: Use the WIDER of swing pivot or ATR-based
		// This prevents stop hunts while respecting structure
		swingBasedSL := swingPivotLow * (1 - config.StopLossBuffer)
		atrBasedSL := entry - (atr * atrMultiplier)

		// Use the lower (wider) stop loss
		if atrBasedSL < swingBasedSL {
			stopLoss = atrBasedSL
		} else {
			stopLoss = swingBasedSL
		}

		// Risk = Entry - Stop Loss
		risk := entry - stopLoss

		// Target = Entry + (Risk * RR ratio)
		target = entry + (risk * config.RiskRewardRatio)
	} else {
		// Bearish FVG: Short trade
		direction = DirectionShort

		// Entry at FVG midpoint (CE)
		entry = gapMidpoint

		// Stop Loss: Use the WIDER of swing pivot or ATR-based
		swingBasedSL := swingPivotHigh * (1 + config.StopLossBuffer)
		atrBasedSL := entry + (atr * atrMultiplier)

		// Use the higher (wider) stop loss
		if atrBasedSL > swingBasedSL {
			stopLoss = atrBasedSL
		} else {
			stopLoss = swingBasedSL
		}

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
// Includes: Time-based exit at 15:15 IST, Trailing stop at 1.5R
func (be *BacktestEngine) simulateTradeOutcome(
	trade *SimulatedTrade,
	candles []market.Candle,
	config BacktestConfig,
) {
	if len(candles) == 0 {
		trade.Status = StatusExpired
		return
	}

	// Load IST timezone for time-based exit
	istLoc, _ := time.LoadLocation("Asia/Kolkata")

	entryTriggered := false
	candlesToEntry := 0
	actualEntryPrice := trade.EntryPrice // May be adjusted for gaps
	trailingStopActive := false
	currentSL := trade.StopLoss

	for i, candle := range candles {
		// ========== TIME-BASED EXIT: 15:15 IST ==========
		// Close all positions before market close to avoid overnight gaps
		candleTime := candle.Timestamp.In(istLoc)
		if candleTime.Hour() == 15 && candleTime.Minute() >= 15 {
			if entryTriggered {
				// Exit at current candle's close
				be.markTimeExit(trade, candle, i-candlesToEntry+1)
				return
			} else {
				// Never entered, expired
				trade.Status = StatusExpired
				return
			}
		}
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
					if candle.Low < currentSL {
						trade.Status = StatusCancelled
						return
					}
				} else {
					if candle.High > currentSL {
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
				// ========== TRAILING STOP at 1.5R ==========
				// If price reaches 1.5R profit, move SL to Break Even + 0.2R
				currentProfit := candle.High - trade.EntryPrice
				profitInR := currentProfit / trade.RiskAmount
				if !trailingStopActive && profitInR >= 1.5 {
					trailingStopActive = true
					// Move SL to BE + 0.2R (covers slippage/fees)
					currentSL = trade.EntryPrice + (trade.RiskAmount * 0.2)
				}

				slHit := candle.Low <= currentSL
				tpHit := candle.High >= trade.Target

				// Same-candle SL/TP resolution using OHLC structure
				if slHit && tpHit {
					isBullishCandle := candle.Close > candle.Open
					if isBullishCandle {
						be.markLossWithSL(trade, candle, candlesSinceEntry, currentSL, trailingStopActive)
					} else {
						be.markWin(trade, candle, candlesSinceEntry)
					}
					return
				}

				// Only SL hit
				if slHit {
					be.markLossWithSL(trade, candle, candlesSinceEntry, currentSL, trailingStopActive)
					return
				}
				// Only TP hit
				if tpHit {
					be.markWin(trade, candle, candlesSinceEntry)
					return
				}
			} else {
				// Short trade
				// ========== TRAILING STOP at 1.5R ==========
				currentProfit := trade.EntryPrice - candle.Low
				profitInR := currentProfit / trade.RiskAmount
				if !trailingStopActive && profitInR >= 1.5 {
					trailingStopActive = true
					// Move SL to BE - 0.2R (covers slippage/fees)
					currentSL = trade.EntryPrice - (trade.RiskAmount * 0.2)
				}

				slHit := candle.High >= currentSL
				tpHit := candle.Low <= trade.Target

				// Same-candle SL/TP resolution
				if slHit && tpHit {
					isBearishCandle := candle.Close < candle.Open
					if isBearishCandle {
						be.markLossShortWithSL(trade, candle, candlesSinceEntry, currentSL, trailingStopActive)
					} else {
						be.markWinShort(trade, candle, candlesSinceEntry)
					}
					return
				}

				// Only SL hit
				if slHit {
					be.markLossShortWithSL(trade, candle, candlesSinceEntry, currentSL, trailingStopActive)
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

// markLossWithSL marks a long trade as loss/win at trailing stop level
func (be *BacktestEngine) markLossWithSL(trade *SimulatedTrade, candle market.Candle, candlesSinceEntry int, slPrice float64, isTrailing bool) {
	exitPrice := slPrice
	trade.ActualExitPrice = &exitPrice
	rMult := (exitPrice - trade.EntryPrice) / trade.RiskAmount

	// If trailing stop was active and SL is above entry, it's actually a win
	if isTrailing && rMult > 0 {
		trade.Status = StatusWin
	} else {
		trade.Status = StatusLoss
	}

	trade.RMultiple = &rMult
	exitTime := candle.Timestamp
	trade.ExitAt = &exitTime
	trade.CandlesToExit = &candlesSinceEntry
}

// markLossShortWithSL marks a short trade as loss/win at trailing stop level
func (be *BacktestEngine) markLossShortWithSL(trade *SimulatedTrade, candle market.Candle, candlesSinceEntry int, slPrice float64, isTrailing bool) {
	exitPrice := slPrice
	trade.ActualExitPrice = &exitPrice
	rMult := (trade.EntryPrice - exitPrice) / trade.RiskAmount

	// If trailing stop was active and SL is below entry, it's actually a win
	if isTrailing && rMult > 0 {
		trade.Status = StatusWin
	} else {
		trade.Status = StatusLoss
	}

	trade.RMultiple = &rMult
	exitTime := candle.Timestamp
	trade.ExitAt = &exitTime
	trade.CandlesToExit = &candlesSinceEntry
}

// markTimeExit marks a trade as exited at end of day (15:15 IST)
func (be *BacktestEngine) markTimeExit(trade *SimulatedTrade, candle market.Candle, candlesSinceEntry int) {
	exitPrice := candle.Close
	trade.ActualExitPrice = &exitPrice

	var rMult float64
	if trade.Direction == DirectionLong {
		rMult = (exitPrice - trade.EntryPrice) / trade.RiskAmount
	} else {
		rMult = (trade.EntryPrice - exitPrice) / trade.RiskAmount
	}

	// Determine win/loss based on R-multiple
	if rMult > 0 {
		trade.Status = StatusWin
	} else {
		trade.Status = StatusLoss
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

	// Pass empty candles - createTrade will use swing-based SL as fallback
	trade := be.createTrade(pattern, config, score, nil)
	return &trade
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
