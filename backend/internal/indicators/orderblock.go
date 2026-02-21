package indicators

import (
	"time"

	"github.com/tarun/trading-alert-backend/internal/market"
)

// OrderBlockType represents the type of order block
type OrderBlockType string

const (
	BullishOB OrderBlockType = "BULLISH_OB" // Last bearish candle before bullish move
	BearishOB OrderBlockType = "BEARISH_OB" // Last bullish candle before bearish move
)

// OrderBlock represents an ICT Order Block zone
type OrderBlock struct {
	Type      OrderBlockType
	Index     int       // Candle index in the series
	High      float64   // OB zone high
	Low       float64   // OB zone low
	Open      float64   // OB candle open
	Close     float64   // OB candle close
	Timestamp time.Time // When OB formed
	Mitigated bool      // Has price returned to OB
}

// OrderBlockDetector finds Order Blocks in price data
type OrderBlockDetector struct {
	LookbackBars       int     // How far back to search for OB (default 10)
	MinDisplacementATR float64 // Min ATR multiple for displacement (default 1.5)
}

// NewOrderBlockDetector creates a detector with default settings
func NewOrderBlockDetector() *OrderBlockDetector {
	return &OrderBlockDetector{
		LookbackBars:       10,
		MinDisplacementATR: 1.5,
	}
}

// DetectOrderBlocks finds all Order Blocks in a candle series
func (obd *OrderBlockDetector) DetectOrderBlocks(candles []market.Candle) []OrderBlock {
	if len(candles) < 5 {
		return nil
	}

	var orderBlocks []OrderBlock
	atr := CalculateATR(candles, 14)

	// Look for displacement moves and find the OB that caused them
	for i := 2; i < len(candles); i++ {
		current := candles[i]
		prev := candles[i-1]

		// Check for bullish displacement (big green candle)
		currentBody := current.Close - current.Open
		if currentBody > 0 && currentBody >= atr*obd.MinDisplacementATR {
			// Found bullish displacement - look for bearish OB before it
			ob := obd.findBearishCandleBefore(candles, i-1)
			if ob != nil {
				orderBlocks = append(orderBlocks, *ob)
			}
		}

		// Check for bearish displacement (big red candle)
		prevBody := prev.Open - prev.Close
		_ = prevBody // Will use in more complex detection

		currentBearishBody := current.Open - current.Close
		if currentBearishBody > 0 && currentBearishBody >= atr*obd.MinDisplacementATR {
			// Found bearish displacement - look for bullish OB before it
			ob := obd.findBullishCandleBefore(candles, i-1)
			if ob != nil {
				orderBlocks = append(orderBlocks, *ob)
			}
		}
	}

	return orderBlocks
}

// findBearishCandleBefore finds the last bearish candle before index
// This becomes a Bullish Order Block (demand zone)
func (obd *OrderBlockDetector) findBearishCandleBefore(candles []market.Candle, beforeIndex int) *OrderBlock {
	searchStart := beforeIndex
	searchEnd := beforeIndex - obd.LookbackBars
	if searchEnd < 0 {
		searchEnd = 0
	}

	for i := searchStart; i >= searchEnd; i-- {
		candle := candles[i]
		// Bearish candle: close < open
		if candle.Close < candle.Open {
			return &OrderBlock{
				Type:      BullishOB, // Bearish candle creates bullish OB (demand)
				Index:     i,
				High:      candle.High,
				Low:       candle.Low,
				Open:      candle.Open,
				Close:     candle.Close,
				Timestamp: candle.Timestamp,
				Mitigated: false,
			}
		}
	}
	return nil
}

// findBullishCandleBefore finds the last bullish candle before index
// This becomes a Bearish Order Block (supply zone)
func (obd *OrderBlockDetector) findBullishCandleBefore(candles []market.Candle, beforeIndex int) *OrderBlock {
	searchStart := beforeIndex
	searchEnd := beforeIndex - obd.LookbackBars
	if searchEnd < 0 {
		searchEnd = 0
	}

	for i := searchStart; i >= searchEnd; i-- {
		candle := candles[i]
		// Bullish candle: close > open
		if candle.Close > candle.Open {
			return &OrderBlock{
				Type:      BearishOB, // Bullish candle creates bearish OB (supply)
				Index:     i,
				High:      candle.High,
				Low:       candle.Low,
				Open:      candle.Open,
				Close:     candle.Close,
				Timestamp: candle.Timestamp,
				Mitigated: false,
			}
		}
	}
	return nil
}

// FindNearestOrderBlock finds the most recent OB before a given index
// that matches the expected type for an FVG
func (obd *OrderBlockDetector) FindNearestOrderBlock(
	candles []market.Candle,
	beforeIndex int,
	isBullishFVG bool,
) *OrderBlock {
	if isBullishFVG {
		// Bullish FVG needs Bullish OB (demand zone)
		return obd.findBearishCandleBefore(candles, beforeIndex)
	}
	// Bearish FVG needs Bearish OB (supply zone)
	return obd.findBullishCandleBefore(candles, beforeIndex)
}

// CheckFVGOrderBlockOverlap checks if an FVG zone overlaps with an Order Block
// Returns overlap percentage (0-100) and the overlapping OB
func (obd *OrderBlockDetector) CheckFVGOrderBlockOverlap(
	fvgHigh float64,
	fvgLow float64,
	isBullishFVG bool,
	candles []market.Candle,
	fvgIndex int,
) (overlapPercent float64, ob *OrderBlock) {
	// Find nearest matching OB
	ob = obd.FindNearestOrderBlock(candles, fvgIndex-1, isBullishFVG)
	if ob == nil {
		return 0, nil
	}

	// Calculate overlap between FVG zone and OB zone
	overlapHigh := min(fvgHigh, ob.High)
	overlapLow := max(fvgLow, ob.Low)

	if overlapHigh <= overlapLow {
		// No overlap
		return 0, ob
	}

	// Calculate overlap as percentage of FVG size
	fvgSize := fvgHigh - fvgLow
	overlapSize := overlapHigh - overlapLow

	if fvgSize > 0 {
		overlapPercent = (overlapSize / fvgSize) * 100
	}

	return overlapPercent, ob
}

// Note: min and max functions are defined in atr.go
