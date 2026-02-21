package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
	"github.com/tarun/trading-alert-backend/internal/market"
)

// Config holds all application configuration
type Config struct {
	Server      ServerConfig      `mapstructure:"server"`
	Market      MarketConfig      `mapstructure:"market"`
	Watchlist   WatchlistConfig   `mapstructure:"watchlist"`
	Patterns    PatternsConfig    `mapstructure:"patterns"`
	Telegram    TelegramConfig    `mapstructure:"telegram"`
	Database    DatabaseConfig    `mapstructure:"database"`
	Logging     LoggingConfig     `mapstructure:"logging"`
	MarketHours MarketHoursConfig `mapstructure:"market_hours"`
	RateLimit   RateLimitConfig   `mapstructure:"rate_limit"`
}

// ServerConfig holds HTTP server configuration
type ServerConfig struct {
	Port string `mapstructure:"port"`
	Host string `mapstructure:"host"`
	Mode string `mapstructure:"mode"` // debug or release
}

// MarketConfig holds market data provider configuration
type MarketConfig struct {
	Provider string      `mapstructure:"provider"` // yahoo or kite
	Yahoo    YahooConfig `mapstructure:"yahoo"`
	Kite     KiteConfig  `mapstructure:"kite"`
}

// YahooConfig holds Yahoo Finance API configuration
type YahooConfig struct {
	BaseURL string `mapstructure:"base_url"`
	Timeout int    `mapstructure:"timeout"`
}

// KiteConfig holds Zerodha Kite Connect configuration
type KiteConfig struct {
	APIKey      string `mapstructure:"api_key"`
	APISecret   string `mapstructure:"api_secret"`
	AccessToken string `mapstructure:"access_token"`
	BaseURL     string `mapstructure:"base_url"`
}

// WatchlistConfig holds symbols and timeframes to monitor
type WatchlistConfig struct {
	Symbols    []string `mapstructure:"symbols"`
	Timeframes []string `mapstructure:"timeframes"`
}

// PatternsConfig holds pattern detection settings
type PatternsConfig struct {
	EnableFVG        bool    `mapstructure:"enable_fvg"`
	EnableIFVG       bool    `mapstructure:"enable_ifvg"`
	MinGapPercentage float64 `mapstructure:"min_gap_percentage"`
}

// TelegramConfig holds Telegram bot configuration
type TelegramConfig struct {
	Enabled  bool   `mapstructure:"enabled"`
	BotToken string `mapstructure:"bot_token"`
	ChatID   int64  `mapstructure:"chat_id"`
}

// DatabaseConfig holds database configuration
type DatabaseConfig struct {
	Type     string         `mapstructure:"type"` // sqlite or postgres
	SQLite   SQLiteConfig   `mapstructure:"sqlite"`
	Postgres PostgresConfig `mapstructure:"postgres"`
}

// SQLiteConfig holds SQLite configuration
type SQLiteConfig struct {
	Path string `mapstructure:"path"`
}

// PostgresConfig holds PostgreSQL configuration
type PostgresConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Database string `mapstructure:"database"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	SSLMode  string `mapstructure:"ssl_mode"`
}

// LoggingConfig holds logging configuration
type LoggingConfig struct {
	Level  string `mapstructure:"level"`  // debug, info, warn, error
	Format string `mapstructure:"format"` // text or json
	Output string `mapstructure:"output"` // stdout or file path
}

// MarketHoursConfig holds market trading hours
type MarketHoursConfig struct {
	Timezone     string `mapstructure:"timezone"`
	OpenTime     string `mapstructure:"open_time"`
	CloseTime    string `mapstructure:"close_time"`
	SkipWeekends bool   `mapstructure:"skip_weekends"`
	SkipHolidays bool   `mapstructure:"skip_holidays"`
}

// RateLimitConfig holds rate limiting settings
type RateLimitConfig struct {
	YahooRequestsPerMinute int `mapstructure:"yahoo_requests_per_minute"`
	KiteRequestsPerSecond  int `mapstructure:"kite_requests_per_second"`
}

// Load loads configuration from the specified path
func Load(configPath string) (*Config, error) {
	viper.SetConfigFile(configPath)
	viper.SetConfigType("yaml")

	// Set defaults
	setDefaults()

	// Read environment variables
	viper.AutomaticEnv()
	viper.SetEnvPrefix("TRADING")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// Read config file
	if err := viper.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	if err := viper.Unmarshal(&config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// Validate config
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return &config, nil
}

// setDefaults sets default configuration values
func setDefaults() {
	// Server defaults
	viper.SetDefault("server.port", "8080")
	viper.SetDefault("server.host", "localhost")
	viper.SetDefault("server.mode", "debug")

	// Market defaults
	viper.SetDefault("market.provider", "yahoo")
	viper.SetDefault("market.yahoo.base_url", "https://query1.finance.yahoo.com")
	viper.SetDefault("market.yahoo.timeout", 10)

	// Patterns defaults
	viper.SetDefault("patterns.enable_fvg", true)
	viper.SetDefault("patterns.enable_ifvg", true)
	viper.SetDefault("patterns.min_gap_percentage", 0.1)

	// Database defaults
	viper.SetDefault("database.type", "sqlite")
	viper.SetDefault("database.sqlite.path", "./data/trading_alerts.db")

	// Logging defaults
	viper.SetDefault("logging.level", "info")
	viper.SetDefault("logging.format", "text")
	viper.SetDefault("logging.output", "stdout")

	// Market hours defaults (IST)
	viper.SetDefault("market_hours.timezone", "Asia/Kolkata")
	viper.SetDefault("market_hours.open_time", "09:15")
	viper.SetDefault("market_hours.close_time", "15:30")
	viper.SetDefault("market_hours.skip_weekends", true)

	// Rate limit defaults
	viper.SetDefault("rate_limit.yahoo_requests_per_minute", 60)
	viper.SetDefault("rate_limit.kite_requests_per_second", 3)
}

// Validate validates the configuration
func (c *Config) Validate() error {
	// Validate server config
	if c.Server.Port == "" {
		return fmt.Errorf("server port is required")
	}

	// Validate market provider
	if c.Market.Provider != "yahoo" && c.Market.Provider != "kite" {
		return fmt.Errorf("invalid market provider: %s (must be 'yahoo' or 'kite')", c.Market.Provider)
	}

	// Validate Kite config if using Kite
	if c.Market.Provider == "kite" {
		if c.Market.Kite.APIKey == "" {
			return fmt.Errorf("kite api_key is required when using kite provider")
		}
	}

	// Validate watchlist
	if len(c.Watchlist.Symbols) == 0 {
		return fmt.Errorf("at least one symbol is required in watchlist")
	}
	if len(c.Watchlist.Timeframes) == 0 {
		return fmt.Errorf("at least one timeframe is required in watchlist")
	}

	// Validate timeframes
	for _, tf := range c.Watchlist.Timeframes {
		if !market.IsValidTimeframe(tf) {
			return fmt.Errorf("invalid timeframe: %s", tf)
		}
	}

	// Validate database config
	if c.Database.Type == "sqlite" && c.Database.SQLite.Path == "" {
		return fmt.Errorf("sqlite path is required")
	}

	return nil
}

// GetTimeframes returns the configured timeframes as market.Timeframe slice
func (c *Config) GetTimeframes() []market.Timeframe {
	timeframes := make([]market.Timeframe, 0, len(c.Watchlist.Timeframes))
	for _, tf := range c.Watchlist.Timeframes {
		timeframes = append(timeframes, market.Timeframe(tf))
	}
	return timeframes
}

// GetMarketHours returns the market hours configuration
func (c *Config) GetMarketHours() market.MarketHours {
	return market.MarketHours{
		Timezone:     c.MarketHours.Timezone,
		OpenTime:     c.MarketHours.OpenTime,
		CloseTime:    c.MarketHours.CloseTime,
		SkipWeekends: c.MarketHours.SkipWeekends,
	}
}

// GetProviderConfig returns the market provider configuration
func (c *Config) GetProviderConfig() market.ProviderConfig {
	return market.ProviderConfig{
		YahooBaseURL:    c.Market.Yahoo.BaseURL,
		YahooTimeout:    c.Market.Yahoo.Timeout,
		KiteAPIKey:      c.Market.Kite.APIKey,
		KiteAPISecret:   c.Market.Kite.APISecret,
		KiteAccessToken: c.Market.Kite.AccessToken,
		KiteBaseURL:     c.Market.Kite.BaseURL,
	}
}

// IsTelegramEnabled returns true if Telegram alerts are enabled
func (c *Config) IsTelegramEnabled() bool {
	return c.Telegram.Enabled && c.Telegram.BotToken != "" && c.Telegram.ChatID != 0
}
