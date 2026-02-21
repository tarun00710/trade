package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tarun/trading-alert-backend/internal/backtesting"
	"github.com/tarun/trading-alert-backend/internal/market"
	"github.com/tarun/trading-alert-backend/internal/storage"
)

// BacktestHandler handles backtest-related HTTP requests
type BacktestHandler struct {
	engine   *backtesting.BacktestEngine
	repo     storage.Repository
	provider market.Provider
}

// NewBacktestHandler creates a new backtest handler
func NewBacktestHandler(engine *backtesting.BacktestEngine, repo storage.Repository, provider market.Provider) *BacktestHandler {
	return &BacktestHandler{
		engine:   engine,
		repo:     repo,
		provider: provider,
	}
}

// BacktestRequest represents the request body for running a backtest
type BacktestRequest struct {
	Symbols         []string `json:"symbols" binding:"required"`
	Timeframes      []string `json:"timeframes" binding:"required"`
	StartDate       string   `json:"start_date" binding:"required"`
	EndDate         string   `json:"end_date" binding:"required"`
	RiskRewardRatio float64  `json:"risk_reward_ratio"`
	StopLossBuffer  float64  `json:"stop_loss_buffer"`
}

// RunBacktest executes a backtest with the given configuration
func (h *BacktestHandler) RunBacktest(c *gin.Context) {
	var req BacktestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Parse dates - calculate days back from now (like quick backtest)
	now := time.Now()

	reqStart, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid start_date format, use YYYY-MM-DD"})
		return
	}

	reqEnd, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid end_date format, use YYYY-MM-DD"})
		return
	}

	// Check if 3m timeframe is included (requires 1m data, limited to 7 days)
	has3mTimeframe := false
	for _, tf := range req.Timeframes {
		if tf == "3m" || tf == "1m" {
			has3mTimeframe = true
			break
		}
	}

	// Calculate how many days back from today
	daysBack := int(now.Sub(reqStart).Hours() / 24)

	// Apply limits based on timeframe
	if has3mTimeframe {
		// Yahoo only provides 1m data for ~7 days, use 6 to be safe with buffer
		if daysBack > 6 {
			daysBack = 6
		}
	} else if daysBack > 59 {
		daysBack = 59 // Yahoo limit for intraday (5m, 15m, 1h)
	}

	if daysBack < 1 {
		daysBack = 6 // Default to 6 days for 3m, will be capped above anyway
	}

	// Use same approach as quick backtest
	endDate := now
	startDate := now.AddDate(0, 0, -daysBack)

	// If requested end date is before today, adjust
	if reqEnd.Before(now.Truncate(24*time.Hour)) {
		daysDiff := int(now.Sub(reqEnd).Hours() / 24)
		endDate = now.AddDate(0, 0, -daysDiff)
		startDate = endDate.AddDate(0, 0, -daysBack)
	}

	// Validate timeframes
	timeframes := make([]market.Timeframe, 0, len(req.Timeframes))
	for _, tf := range req.Timeframes {
		if !market.IsValidTimeframe(tf) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid timeframe: " + tf})
			return
		}
		timeframes = append(timeframes, market.Timeframe(tf))
	}

	// Normalize symbols (handle index symbols)
	symbols := make([]string, 0, len(req.Symbols))
	for _, s := range req.Symbols {
		normalized := market.NormalizeIndexSymbol(s)
		symbols = append(symbols, normalized)
	}

	// Build config
	config := backtesting.DefaultBacktestConfig()
	config.Symbols = symbols
	config.Timeframes = timeframes
	config.StartDate = startDate
	config.EndDate = endDate

	if req.RiskRewardRatio > 0 {
		config.RiskRewardRatio = req.RiskRewardRatio
	}
	if req.StopLossBuffer > 0 {
		config.StopLossBuffer = req.StopLossBuffer
	}

	// Run backtest
	result, err := h.engine.RunBacktest(c.Request.Context(), config)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Convert and save result to storage
	storageResult := convertBacktestResultToStorage(result)
	if err := h.repo.SaveBacktestResult(c.Request.Context(), storageResult); err != nil {
		// Log but don't fail the request
		// Just return the result without saving
	}

	c.JSON(http.StatusOK, result)
}

// QuickBacktest runs a quick 30-day backtest for a single symbol/timeframe
func (h *BacktestHandler) QuickBacktest(c *gin.Context) {
	symbol := c.Param("symbol")
	timeframe := c.Param("timeframe")

	if !market.IsValidTimeframe(timeframe) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid timeframe"})
		return
	}

	// Normalize symbol
	symbol = market.NormalizeIndexSymbol(symbol)

	// Last 30 days
	endDate := time.Now()
	startDate := endDate.AddDate(0, 0, -30)

	config := backtesting.DefaultBacktestConfig()
	config.Symbols = []string{symbol}
	config.Timeframes = []market.Timeframe{market.Timeframe(timeframe)}
	config.StartDate = startDate
	config.EndDate = endDate

	result, err := h.engine.RunBacktest(c.Request.Context(), config)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, result)
}

// GetTradeRecommendation returns trade entry/SL/target for a pattern
func (h *BacktestHandler) GetTradeRecommendation(c *gin.Context) {
	patternID := c.Param("id")

	pattern, err := h.repo.GetPattern(c.Request.Context(), patternID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if pattern == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pattern not found"})
		return
	}

	// Default risk-reward ratio
	rrRatio := 2.5
	if rrStr := c.Query("rr"); rrStr != "" {
		if rr, err := strconv.ParseFloat(rrStr, 64); err == nil && rr > 0 {
			rrRatio = rr
		}
	}

	// Calculate trade levels
	entry := (pattern.GapHigh + pattern.GapLow) / 2 // Midpoint
	var stopLoss, target float64
	var direction string

	if pattern.PatternType.IsBullish() {
		direction = "LONG"
		stopLoss = pattern.GapLow * 0.999 // 0.1% below gap low
		risk := entry - stopLoss
		target = entry + (risk * rrRatio)
	} else {
		direction = "SHORT"
		stopLoss = pattern.GapHigh * 1.001 // 0.1% above gap high
		risk := stopLoss - entry
		target = entry - (risk * rrRatio)
	}

	riskAmount := entry - stopLoss
	if riskAmount < 0 {
		riskAmount = -riskAmount
	}
	rewardAmount := riskAmount * rrRatio

	c.JSON(http.StatusOK, gin.H{
		"pattern_id":        patternID,
		"symbol":            pattern.Symbol,
		"timeframe":         pattern.Timeframe,
		"pattern_type":      pattern.PatternType,
		"direction":         direction,
		"entry":             entry,
		"stop_loss":         stopLoss,
		"target":            target,
		"risk_amount":       riskAmount,
		"reward_amount":     rewardAmount,
		"risk_reward_ratio": rrRatio,
		"gap_high":          pattern.GapHigh,
		"gap_low":           pattern.GapLow,
	})
}

// GetPatternQualityScore returns the quality score for a pattern
func (h *BacktestHandler) GetPatternQualityScore(c *gin.Context) {
	patternID := c.Param("id")

	pattern, err := h.repo.GetPattern(c.Request.Context(), patternID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if pattern == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pattern not found"})
		return
	}

	// Fetch candles for quality scoring
	candles, err := h.provider.GetLatestCandles(c.Request.Context(), pattern.Symbol, pattern.Timeframe, 50)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch candle data: " + err.Error()})
		return
	}

	// Calculate quality score
	scorer := backtesting.NewQualityScorer()
	score := scorer.CalculateQualityScore(*pattern, candles)

	c.JSON(http.StatusOK, gin.H{
		"pattern_id":       patternID,
		"symbol":           pattern.Symbol,
		"timeframe":        pattern.Timeframe,
		"total_score":      score.TotalScore,
		"quality_label":    backtesting.GetQualityLabel(score.TotalScore),
		"gap_atr_score":    score.GapATRScore,
		"gap_atr_ratio":    score.GapATRRatio,
		"volume_score":     score.VolumeScore,
		"volume_ratio":     score.VolumeRatio,
		"trend_score":      score.TrendScore,
		"trend_direction":  score.TrendDirection,
		"time_of_day_score": score.TimeOfDayScore,
		"is_optimal_time":  score.IsOptimalTime,
	})
}

// GetBacktestResults returns recent backtest results
func (h *BacktestHandler) GetBacktestResults(c *gin.Context) {
	limit := 10
	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	results, err := h.repo.GetBacktestResults(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"results": results,
		"count":   len(results),
	})
}

// GetBacktestResult returns a specific backtest result
func (h *BacktestHandler) GetBacktestResult(c *gin.Context) {
	id := c.Param("id")

	result, err := h.repo.GetBacktestResult(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if result == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "backtest result not found"})
		return
	}

	c.JSON(http.StatusOK, result)
}

// GetSimulatedTrades returns simulated trades with optional filters
func (h *BacktestHandler) GetSimulatedTrades(c *gin.Context) {
	filter := storage.TradeFilter{
		Limit: 100,
	}

	if symbol := c.Query("symbol"); symbol != "" {
		filter.Symbol = market.NormalizeIndexSymbol(symbol)
	}

	if timeframe := c.Query("timeframe"); timeframe != "" {
		filter.Timeframe = timeframe
	}

	if status := c.Query("status"); status != "" {
		filter.Status = status
	}

	if minQuality := c.Query("min_quality"); minQuality != "" {
		if q, err := strconv.ParseFloat(minQuality, 64); err == nil {
			filter.MinQualityScore = q
		}
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			filter.Limit = l
		}
	}

	trades, err := h.repo.GetSimulatedTrades(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"trades": trades,
		"count":  len(trades),
	})
}

// convertBacktestResultToStorage converts backtesting.BacktestResult to storage.BacktestResult
func convertBacktestResultToStorage(result *backtesting.BacktestResult) *storage.BacktestResult {
	storageResult := &storage.BacktestResult{
		ID: result.ID,
		Config: storage.BacktestConfig{
			Symbols:         result.Config.Symbols,
			RiskRewardRatio: result.Config.RiskRewardRatio,
		},
		TotalTrades:       result.TotalTrades,
		Wins:              result.Wins,
		Losses:            result.Losses,
		Expired:           result.Expired,
		Cancelled:         result.Cancelled,
		WinRate:           result.WinRate,
		AvgRMultiple:      result.AverageRMultiple,
		ProfitFactor:      result.ProfitFactor,
		Expectancy:        result.ExpectancyPerTrade,
		AvgCandlesToEntry: result.AvgCandlesToEntry,
		AvgCandlesToExit:  result.AvgCandlesToExit,
		RunAt:             result.RunAt,
		DurationMs:        result.DurationMs,
	}

	// Convert timeframes
	for _, tf := range result.Config.Timeframes {
		storageResult.Config.Timeframes = append(storageResult.Config.Timeframes, string(tf))
	}

	// Convert stats breakdowns
	storageResult.BySymbol = make(map[string]storage.StatsBreakdown)
	for k, v := range result.BySymbol {
		storageResult.BySymbol[k] = storage.StatsBreakdown{
			TotalTrades:  v.TotalTrades,
			Wins:         v.Wins,
			Losses:       v.Losses,
			WinRate:      v.WinRate,
			AvgRMultiple: v.AvgRMultiple,
		}
	}

	storageResult.ByTimeframe = make(map[string]storage.StatsBreakdown)
	for k, v := range result.ByTimeframe {
		storageResult.ByTimeframe[k] = storage.StatsBreakdown{
			TotalTrades:  v.TotalTrades,
			Wins:         v.Wins,
			Losses:       v.Losses,
			WinRate:      v.WinRate,
			AvgRMultiple: v.AvgRMultiple,
		}
	}

	storageResult.ByPatternType = make(map[string]storage.StatsBreakdown)
	for k, v := range result.ByPatternType {
		storageResult.ByPatternType[k] = storage.StatsBreakdown{
			TotalTrades:  v.TotalTrades,
			Wins:         v.Wins,
			Losses:       v.Losses,
			WinRate:      v.WinRate,
			AvgRMultiple: v.AvgRMultiple,
		}
	}

	storageResult.ByQualityBucket = make(map[string]storage.StatsBreakdown)
	for k, v := range result.ByQualityBucket {
		storageResult.ByQualityBucket[k] = storage.StatsBreakdown{
			TotalTrades: v.TotalTrades,
			Wins:        v.Wins,
			Losses:      v.Losses,
			WinRate:     v.WinRate,
		}
	}

	return storageResult
}
