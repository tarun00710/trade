package market

import (
	"context"
	"errors"
	"time"
)

// Common errors
var (
	ErrSymbolNotFound   = errors.New("symbol not found")
	ErrInvalidTimeframe = errors.New("invalid timeframe")
	ErrMarketClosed     = errors.New("market is closed")
	ErrRateLimited      = errors.New("rate limited by provider")
	ErrProviderError    = errors.New("provider returned an error")
)

// Provider defines the interface for market data providers.
// This abstraction allows easy switching between Yahoo Finance (free) and
// Zerodha Kite Connect (paid, real-time) without changing other code.
type Provider interface {
	// GetHistoricalCandles fetches historical candlestick data for a symbol.
	// Returns candles sorted by timestamp (oldest first).
	GetHistoricalCandles(ctx context.Context, symbol string, timeframe Timeframe, from, to time.Time) ([]Candle, error)

	// GetLatestCandles fetches the most recent N candles for a symbol.
	// Useful for pattern detection where we need the last few candles.
	GetLatestCandles(ctx context.Context, symbol string, timeframe Timeframe, count int) ([]Candle, error)

	// GetQuote fetches the current price quote for a symbol.
	GetQuote(ctx context.Context, symbol string) (*Quote, error)

	// ValidateSymbol checks if a symbol exists and is tradable.
	ValidateSymbol(ctx context.Context, symbol string) (*SymbolInfo, error)

	// IsMarketOpen checks if the market is currently open.
	IsMarketOpen(ctx context.Context) (bool, error)

	// GetProviderName returns the name of this provider (e.g., "yahoo", "kite")
	GetProviderName() string
}

// ProviderConfig holds configuration for creating providers
type ProviderConfig struct {
	// Yahoo Finance configuration
	YahooBaseURL string
	YahooTimeout int // seconds

	// Kite Connect configuration
	KiteAPIKey      string
	KiteAPISecret   string
	KiteAccessToken string
	KiteBaseURL     string
}

// ProviderType represents available provider types
type ProviderType string

const (
	ProviderYahoo ProviderType = "yahoo"
	ProviderKite  ProviderType = "kite"
)

// NewProvider creates a new market data provider based on the specified type.
// This factory function makes it easy to switch providers via configuration.
func NewProvider(providerType ProviderType, config ProviderConfig) (Provider, error) {
	switch providerType {
	case ProviderYahoo:
		return NewYahooProvider(config)
	case ProviderKite:
		return NewKiteProvider(config)
	default:
		// Default to Yahoo Finance
		return NewYahooProvider(config)
	}
}

// NewYahooProvider is a forward declaration - implemented in yahoo/yahoo_provider.go
// This allows the provider.go file to reference it without circular imports.
var NewYahooProvider func(config ProviderConfig) (Provider, error)

// NewKiteProvider is a forward declaration - implemented in kite/kite_provider.go
// When you're ready to add Kite Connect support, implement this.
var NewKiteProvider func(config ProviderConfig) (Provider, error)

func init() {
	// Set default Kite provider to return error until implemented
	if NewKiteProvider == nil {
		NewKiteProvider = func(config ProviderConfig) (Provider, error) {
			return nil, errors.New("kite provider not yet implemented - use yahoo for now")
		}
	}
}

// MarketHours represents market trading hours
type MarketHours struct {
	Timezone     string
	OpenTime     string // HH:MM format
	CloseTime    string // HH:MM format
	SkipWeekends bool
}

// DefaultIndianMarketHours returns the default NSE/BSE market hours
func DefaultIndianMarketHours() MarketHours {
	return MarketHours{
		Timezone:     "Asia/Kolkata",
		OpenTime:     "09:15",
		CloseTime:    "15:30",
		SkipWeekends: true,
	}
}

// IsWithinMarketHours checks if the current time is within market hours
func IsWithinMarketHours(hours MarketHours) (bool, error) {
	loc, err := time.LoadLocation(hours.Timezone)
	if err != nil {
		return false, err
	}

	now := time.Now().In(loc)

	// Check weekends
	if hours.SkipWeekends {
		weekday := now.Weekday()
		if weekday == time.Saturday || weekday == time.Sunday {
			return false, nil
		}
	}

	// Parse open and close times
	openTime, err := time.ParseInLocation("15:04", hours.OpenTime, loc)
	if err != nil {
		return false, err
	}
	closeTime, err := time.ParseInLocation("15:04", hours.CloseTime, loc)
	if err != nil {
		return false, err
	}

	// Set to today's date
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	openTime = today.Add(time.Duration(openTime.Hour())*time.Hour + time.Duration(openTime.Minute())*time.Minute)
	closeTime = today.Add(time.Duration(closeTime.Hour())*time.Hour + time.Duration(closeTime.Minute())*time.Minute)

	return now.After(openTime) && now.Before(closeTime), nil
}
