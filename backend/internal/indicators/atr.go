package indicators

import (
	"github.com/tarun/trading-alert-backend/internal/market"
)

// CalculateATR computes the Average True Range for a series of candles.
// Period is typically 14 for standard ATR.
// Returns the ATR value using Wilder's smoothing method.
func CalculateATR(candles []market.Candle, period int) float64 {
	if len(candles) < period+1 {
		return 0
	}

	// Calculate True Range for each candle
	trueRanges := make([]float64, 0, len(candles)-1)

	for i := 1; i < len(candles); i++ {
		current := candles[i]
		previous := candles[i-1]

		// True Range = max(High-Low, |High-PrevClose|, |Low-PrevClose|)
		highLow := current.High - current.Low
		highPrevClose := abs(current.High - previous.Close)
		lowPrevClose := abs(current.Low - previous.Close)

		tr := max(highLow, max(highPrevClose, lowPrevClose))
		trueRanges = append(trueRanges, tr)
	}

	if len(trueRanges) < period {
		return 0
	}

	// Calculate initial ATR as simple average of first 'period' true ranges
	var sum float64
	for i := 0; i < period; i++ {
		sum += trueRanges[i]
	}
	atr := sum / float64(period)

	// Use Wilder's smoothing for remaining periods
	// ATR = ((Prior ATR * (period - 1)) + Current TR) / period
	for i := period; i < len(trueRanges); i++ {
		atr = ((atr * float64(period-1)) + trueRanges[i]) / float64(period)
	}

	return atr
}

// CalculateSMA computes Simple Moving Average for close prices
func CalculateSMA(candles []market.Candle, period int) float64 {
	if len(candles) < period {
		return 0
	}

	var sum float64
	startIdx := len(candles) - period
	for i := startIdx; i < len(candles); i++ {
		sum += candles[i].Close
	}

	return sum / float64(period)
}

// CalculateAverageVolume computes average volume over a period
func CalculateAverageVolume(candles []market.Candle, period int) float64 {
	if len(candles) < period {
		return 0
	}

	var sum float64
	startIdx := len(candles) - period
	for i := startIdx; i < len(candles); i++ {
		sum += float64(candles[i].Volume)
	}

	return sum / float64(period)
}

// DetermineTrend returns 1 for uptrend, -1 for downtrend, 0 for sideways
// Uses 20-period SMA comparison with current price
func DetermineTrend(candles []market.Candle, period int) int {
	if len(candles) < period {
		return 0
	}

	sma := CalculateSMA(candles, period)
	currentPrice := candles[len(candles)-1].Close

	threshold := 0.002 // 0.2% threshold for trend determination

	if currentPrice > sma*(1+threshold) {
		return 1 // Uptrend
	} else if currentPrice < sma*(1-threshold) {
		return -1 // Downtrend
	}
	return 0 // Sideways
}

// CalculateEMA computes Exponential Moving Average for close prices
func CalculateEMA(candles []market.Candle, period int) float64 {
	if len(candles) < period {
		return 0
	}

	// Calculate initial SMA for first period
	var sum float64
	for i := 0; i < period; i++ {
		sum += candles[i].Close
	}
	ema := sum / float64(period)

	// Calculate multiplier
	multiplier := 2.0 / float64(period+1)

	// Apply EMA formula for remaining candles
	for i := period; i < len(candles); i++ {
		ema = (candles[i].Close-ema)*multiplier + ema
	}

	return ema
}

// CalculateRSI computes Relative Strength Index
// RSI = 100 - (100 / (1 + RS))
// where RS = Average Gain / Average Loss over period
func CalculateRSI(candles []market.Candle, period int) float64 {
	if len(candles) < period+1 {
		return 50 // Default neutral
	}

	// Calculate gains and losses
	var gains, losses []float64
	for i := 1; i < len(candles); i++ {
		change := candles[i].Close - candles[i-1].Close
		if change > 0 {
			gains = append(gains, change)
			losses = append(losses, 0)
		} else {
			gains = append(gains, 0)
			losses = append(losses, abs(change))
		}
	}

	if len(gains) < period {
		return 50
	}

	// Calculate initial average gain and loss (SMA)
	var avgGain, avgLoss float64
	for i := 0; i < period; i++ {
		avgGain += gains[i]
		avgLoss += losses[i]
	}
	avgGain /= float64(period)
	avgLoss /= float64(period)

	// Apply Wilder's smoothing for remaining periods
	for i := period; i < len(gains); i++ {
		avgGain = ((avgGain * float64(period-1)) + gains[i]) / float64(period)
		avgLoss = ((avgLoss * float64(period-1)) + losses[i]) / float64(period)
	}

	// Calculate RSI
	if avgLoss == 0 {
		return 100 // All gains, no losses
	}

	rs := avgGain / avgLoss
	rsi := 100 - (100 / (1 + rs))

	return rsi
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
