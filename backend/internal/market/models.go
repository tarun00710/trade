package market

import (
	"strings"
	"time"
)

// Timeframe represents different candlestick intervals
type Timeframe string

const (
	Timeframe1m  Timeframe = "1m"
	Timeframe3m  Timeframe = "3m" // Aggregated from 1m
	Timeframe5m  Timeframe = "5m"
	Timeframe15m Timeframe = "15m"
	Timeframe30m Timeframe = "30m"
	Timeframe1h  Timeframe = "1h"
	Timeframe4h  Timeframe = "4h"
	Timeframe1D  Timeframe = "1D"
)

// SymbolType represents the type of trading symbol
type SymbolType string

const (
	SymbolTypeStock SymbolType = "STOCK"
	SymbolTypeIndex SymbolType = "INDEX"
)

// KnownIndices maps common index names to their Yahoo Finance symbols
var KnownIndices = map[string]string{
	"NIFTY":      "^NSEI",
	"NIFTY50":    "^NSEI",
	"NIFTY 50":   "^NSEI",
	"BANKNIFTY":  "^NSEBANK",
	"BANK NIFTY": "^NSEBANK",
	"SENSEX":     "^BSESN",
}

// IsIndexSymbol checks if a symbol is an index (starts with ^)
func IsIndexSymbol(symbol string) bool {
	return len(symbol) > 0 && symbol[0] == '^'
}

// GetSymbolType determines the type of symbol
func GetSymbolType(symbol string) SymbolType {
	if IsIndexSymbol(symbol) {
		return SymbolTypeIndex
	}
	return SymbolTypeStock
}

// NormalizeIndexSymbol converts common index names to Yahoo Finance symbols
func NormalizeIndexSymbol(input string) string {
	// Check if already a Yahoo index symbol
	if IsIndexSymbol(input) {
		return input
	}

	// Uppercase and remove spaces for lookup
	normalized := strings.ToUpper(strings.TrimSpace(input))
	// Also try without spaces
	noSpaces := strings.ReplaceAll(normalized, " ", "")

	if yahooSymbol, ok := KnownIndices[normalized]; ok {
		return yahooSymbol
	}
	if yahooSymbol, ok := KnownIndices[noSpaces]; ok {
		return yahooSymbol
	}

	return input // Return as-is if not found
}

// GetExchangeForSymbol determines the exchange based on symbol format
func GetExchangeForSymbol(symbol string) string {
	if IsIndexSymbol(symbol) {
		if symbol == "^NSEI" || symbol == "^NSEBANK" {
			return "NSE"
		}
		if symbol == "^BSESN" {
			return "BSE"
		}
		return "INDEX"
	}
	if strings.HasSuffix(symbol, ".BO") {
		return "BSE"
	}
	return "NSE" // Default to NSE
}

// RequiresAggregation returns true if the timeframe needs candle aggregation
func RequiresAggregation(tf Timeframe) bool {
	return tf == Timeframe3m || tf == Timeframe4h
}

// GetAggregationFactor returns how many source candles make one target candle
func GetAggregationFactor(tf Timeframe) int {
	switch tf {
	case Timeframe3m:
		return 3 // 3 x 1m = 3m
	case Timeframe4h:
		return 4 // 4 x 1h = 4h
	default:
		return 1
	}
}

// GetSourceTimeframe returns the source timeframe for aggregation
func GetSourceTimeframe(tf Timeframe) Timeframe {
	switch tf {
	case Timeframe3m:
		return Timeframe1m
	case Timeframe4h:
		return Timeframe1h
	default:
		return tf
	}
}

// Candle represents a single candlestick (OHLCV data)
type Candle struct {
	Timestamp time.Time `json:"timestamp"`
	Open      float64   `json:"open"`
	High      float64   `json:"high"`
	Low       float64   `json:"low"`
	Close     float64   `json:"close"`
	Volume    int64     `json:"volume"`
	Symbol    string    `json:"symbol"`
	Timeframe Timeframe `json:"timeframe"`
}

// Quote represents the current price quote for a symbol
type Quote struct {
	Symbol        string    `json:"symbol"`
	LastPrice     float64   `json:"last_price"`
	Change        float64   `json:"change"`
	ChangePercent float64   `json:"change_percent"`
	High          float64   `json:"high"`
	Low           float64   `json:"low"`
	Open          float64   `json:"open"`
	PrevClose     float64   `json:"prev_close"`
	Volume        int64     `json:"volume"`
	Timestamp     time.Time `json:"timestamp"`
}

// SymbolInfo contains metadata about a trading symbol
type SymbolInfo struct {
	Symbol      string `json:"symbol"`
	Name        string `json:"name"`
	Exchange    string `json:"exchange"` // NSE or BSE
	Type        string `json:"type"`     // EQ (equity), etc.
	IsActive    bool   `json:"is_active"`
	Description string `json:"description,omitempty"`
}

// TimeframeToDuration converts a Timeframe to time.Duration
func TimeframeToDuration(tf Timeframe) time.Duration {
	switch tf {
	case Timeframe1m:
		return 1 * time.Minute
	case Timeframe3m:
		return 3 * time.Minute
	case Timeframe5m:
		return 5 * time.Minute
	case Timeframe15m:
		return 15 * time.Minute
	case Timeframe30m:
		return 30 * time.Minute
	case Timeframe1h:
		return 1 * time.Hour
	case Timeframe4h:
		return 4 * time.Hour
	case Timeframe1D:
		return 24 * time.Hour
	default:
		return 5 * time.Minute
	}
}

// TimeframeToLookback returns how far back to fetch data for pattern detection
func TimeframeToLookback(tf Timeframe) time.Duration {
	switch tf {
	case Timeframe1m:
		return 2 * time.Hour
	case Timeframe3m:
		return 4 * time.Hour // ~80 candles for pattern detection
	case Timeframe5m:
		return 8 * time.Hour
	case Timeframe15m:
		return 24 * time.Hour
	case Timeframe30m:
		return 48 * time.Hour
	case Timeframe1h:
		return 5 * 24 * time.Hour
	case Timeframe4h:
		return 20 * 24 * time.Hour
	case Timeframe1D:
		return 90 * 24 * time.Hour
	default:
		return 24 * time.Hour
	}
}

// TimeframeToYahooInterval converts our timeframe to Yahoo Finance interval format
func TimeframeToYahooInterval(tf Timeframe) string {
	switch tf {
	case Timeframe1m:
		return "1m"
	case Timeframe3m:
		return "1m" // Fetch 1m and aggregate to 3m
	case Timeframe5m:
		return "5m"
	case Timeframe15m:
		return "15m"
	case Timeframe30m:
		return "30m"
	case Timeframe1h:
		return "60m"
	case Timeframe4h:
		return "1h" // Yahoo doesn't have 4h, we'll aggregate
	case Timeframe1D:
		return "1d"
	default:
		return "5m"
	}
}

// ValidTimeframes returns all valid timeframe values
func ValidTimeframes() []Timeframe {
	return []Timeframe{
		Timeframe1m,
		Timeframe3m,
		Timeframe5m,
		Timeframe15m,
		Timeframe30m,
		Timeframe1h,
		Timeframe4h,
		Timeframe1D,
	}
}

// IsValidTimeframe checks if a string is a valid timeframe
func IsValidTimeframe(s string) bool {
	for _, tf := range ValidTimeframes() {
		if string(tf) == s {
			return true
		}
	}
	return false
}

// AggregateCandles combines multiple candles into fewer candles of a larger timeframe.
// sourceCandles must be sorted by timestamp (oldest first).
// factor determines how many source candles make one aggregated candle.
func AggregateCandles(sourceCandles []Candle, factor int, targetTimeframe Timeframe) []Candle {
	if factor <= 1 || len(sourceCandles) == 0 {
		return sourceCandles
	}

	aggregated := make([]Candle, 0, len(sourceCandles)/factor)

	for i := 0; i < len(sourceCandles); i += factor {
		end := i + factor
		if end > len(sourceCandles) {
			// Don't include incomplete candles
			break
		}

		batch := sourceCandles[i:end]

		// Aggregate OHLCV
		agg := Candle{
			Timestamp: batch[0].Timestamp, // Use first candle's timestamp
			Open:      batch[0].Open,      // Open from first candle
			High:      batch[0].High,
			Low:       batch[0].Low,
			Close:     batch[len(batch)-1].Close, // Close from last candle
			Volume:    0,
			Symbol:    batch[0].Symbol,
			Timeframe: targetTimeframe,
		}

		// Calculate High, Low, and Volume across all candles in batch
		for _, c := range batch {
			if c.High > agg.High {
				agg.High = c.High
			}
			if c.Low < agg.Low {
				agg.Low = c.Low
			}
			agg.Volume += c.Volume
		}

		aggregated = append(aggregated, agg)
	}

	return aggregated
}
