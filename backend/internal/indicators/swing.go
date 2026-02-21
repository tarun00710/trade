package indicators

import (
	"time"

	"github.com/tarun/trading-alert-backend/internal/market"
)

// SwingType represents the type of swing point
type SwingType string

const (
	SwingHigh SwingType = "HIGH"
	SwingLow  SwingType = "LOW"
)

// SwingPoint represents a detected swing high or low
type SwingPoint struct {
	Index     int       `json:"index"`
	Price     float64   `json:"price"`
	Timestamp time.Time `json:"timestamp"`
	Type      SwingType `json:"type"`
}

// SwingDetector detects swing highs and lows using the fractal method
type SwingDetector struct {
	LookbackPeriod int // Number of candles on each side (default: 5)
}

// NewSwingDetector creates a new swing detector with default 5-bar lookback
func NewSwingDetector() *SwingDetector {
	return &SwingDetector{
		LookbackPeriod: 5,
	}
}

// NewSwingDetectorWithLookback creates a swing detector with custom lookback
func NewSwingDetectorWithLookback(lookback int) *SwingDetector {
	if lookback < 1 {
		lookback = 5
	}
	return &SwingDetector{
		LookbackPeriod: lookback,
	}
}

// DetectSwingPoints finds all swing highs and lows in candle data
// Uses fractal method: a swing high/low must be higher/lower than all neighbors
func (sd *SwingDetector) DetectSwingPoints(candles []market.Candle) []SwingPoint {
	points := make([]SwingPoint, 0)
	n := sd.LookbackPeriod

	// Need at least 2*n+1 candles for valid swing detection
	if len(candles) < 2*n+1 {
		return points
	}

	for i := n; i < len(candles)-n; i++ {
		isSwingHigh := true
		isSwingLow := true

		// Check left neighbors
		for j := i - n; j < i; j++ {
			if candles[j].High >= candles[i].High {
				isSwingHigh = false
			}
			if candles[j].Low <= candles[i].Low {
				isSwingLow = false
			}
		}

		// Check right neighbors
		for j := i + 1; j <= i+n; j++ {
			if candles[j].High >= candles[i].High {
				isSwingHigh = false
			}
			if candles[j].Low <= candles[i].Low {
				isSwingLow = false
			}
		}

		if isSwingHigh {
			points = append(points, SwingPoint{
				Index:     i,
				Price:     candles[i].High,
				Timestamp: candles[i].Timestamp,
				Type:      SwingHigh,
			})
		}
		if isSwingLow {
			points = append(points, SwingPoint{
				Index:     i,
				Price:     candles[i].Low,
				Timestamp: candles[i].Timestamp,
				Type:      SwingLow,
			})
		}
	}

	return points
}

// GetPreviousSwingHigh returns the most recent swing high before the given index
// Returns nil if no swing high found
func (sd *SwingDetector) GetPreviousSwingHigh(candles []market.Candle, beforeIndex int) *SwingPoint {
	if beforeIndex <= sd.LookbackPeriod*2 {
		return nil
	}

	// Only analyze candles before the pattern
	relevantCandles := candles[:beforeIndex]
	points := sd.DetectSwingPoints(relevantCandles)

	// Find the most recent swing high
	for i := len(points) - 1; i >= 0; i-- {
		if points[i].Type == SwingHigh {
			return &points[i]
		}
	}
	return nil
}

// GetPreviousSwingLow returns the most recent swing low before the given index
// Returns nil if no swing low found
func (sd *SwingDetector) GetPreviousSwingLow(candles []market.Candle, beforeIndex int) *SwingPoint {
	if beforeIndex <= sd.LookbackPeriod*2 {
		return nil
	}

	// Only analyze candles before the pattern
	relevantCandles := candles[:beforeIndex]
	points := sd.DetectSwingPoints(relevantCandles)

	// Find the most recent swing low
	for i := len(points) - 1; i >= 0; i-- {
		if points[i].Type == SwingLow {
			return &points[i]
		}
	}
	return nil
}

// GetRecentSwingHigh returns the most recent swing high within N candles before the index
func (sd *SwingDetector) GetRecentSwingHigh(candles []market.Candle, beforeIndex int, withinBars int) *SwingPoint {
	if beforeIndex <= sd.LookbackPeriod*2 {
		return nil
	}

	// Only analyze candles before the pattern, limited to withinBars
	startIdx := beforeIndex - withinBars
	if startIdx < 0 {
		startIdx = 0
	}

	relevantCandles := candles[startIdx:beforeIndex]
	points := sd.DetectSwingPoints(relevantCandles)

	// Find the most recent swing high
	for i := len(points) - 1; i >= 0; i-- {
		if points[i].Type == SwingHigh {
			// Adjust index to original candle array
			adjustedPoint := points[i]
			adjustedPoint.Index += startIdx
			return &adjustedPoint
		}
	}
	return nil
}

// GetRecentSwingLow returns the most recent swing low within N candles before the index
func (sd *SwingDetector) GetRecentSwingLow(candles []market.Candle, beforeIndex int, withinBars int) *SwingPoint {
	if beforeIndex <= sd.LookbackPeriod*2 {
		return nil
	}

	// Only analyze candles before the pattern, limited to withinBars
	startIdx := beforeIndex - withinBars
	if startIdx < 0 {
		startIdx = 0
	}

	relevantCandles := candles[startIdx:beforeIndex]
	points := sd.DetectSwingPoints(relevantCandles)

	// Find the most recent swing low
	for i := len(points) - 1; i >= 0; i-- {
		if points[i].Type == SwingLow {
			// Adjust index to original candle array
			adjustedPoint := points[i]
			adjustedPoint.Index += startIdx
			return &adjustedPoint
		}
	}
	return nil
}
