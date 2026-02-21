-- Trading Alert System Database Schema
-- SQLite initialization script

-- Patterns table: stores all detected FVG/IFVG patterns
CREATE TABLE IF NOT EXISTS patterns (
    id TEXT PRIMARY KEY,
    symbol TEXT NOT NULL,
    timeframe TEXT NOT NULL,
    pattern_type TEXT NOT NULL,  -- BULLISH_FVG, BEARISH_FVG, BULLISH_IFVG, BEARISH_IFVG
    detected_at TIMESTAMP NOT NULL,

    -- Gap boundaries
    gap_low REAL NOT NULL,
    gap_high REAL NOT NULL,

    -- Status tracking
    is_filled BOOLEAN DEFAULT FALSE,
    filled_at TIMESTAMP,

    -- Store the 3 candles that formed the pattern (as JSON)
    candle_data TEXT NOT NULL,

    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    -- Indexes for fast queries
    CHECK (gap_low < gap_high),
    CHECK (pattern_type IN ('BULLISH_FVG', 'BEARISH_FVG', 'BULLISH_IFVG', 'BEARISH_IFVG'))
);

CREATE INDEX IF NOT EXISTS idx_patterns_symbol ON patterns(symbol);
CREATE INDEX IF NOT EXISTS idx_patterns_timeframe ON patterns(timeframe);
CREATE INDEX IF NOT EXISTS idx_patterns_type ON patterns(pattern_type);
CREATE INDEX IF NOT EXISTS idx_patterns_detected_at ON patterns(detected_at DESC);
CREATE INDEX IF NOT EXISTS idx_patterns_is_filled ON patterns(is_filled);
CREATE INDEX IF NOT EXISTS idx_patterns_symbol_timeframe ON patterns(symbol, timeframe);

-- Watchlist table: symbols to monitor
CREATE TABLE IF NOT EXISTS watchlist (
    symbol TEXT PRIMARY KEY,
    exchange TEXT NOT NULL,  -- NSE or BSE
    company_name TEXT,
    added_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    is_active BOOLEAN DEFAULT TRUE,

    CHECK (exchange IN ('NSE', 'BSE'))
);

-- Insert default watchlist symbols
INSERT OR IGNORE INTO watchlist (symbol, exchange, company_name) VALUES
    ('RELIANCE.NS', 'NSE', 'Reliance Industries Limited'),
    ('TCS.NS', 'NSE', 'Tata Consultancy Services Limited'),
    ('INFY.NS', 'NSE', 'Infosys Limited'),
    ('HDFCBANK.NS', 'NSE', 'HDFC Bank Limited');

-- Alert history: tracks sent alerts to prevent duplicates
CREATE TABLE IF NOT EXISTS alert_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    pattern_id TEXT NOT NULL,
    alert_type TEXT NOT NULL,  -- pattern_detected, pattern_filled
    channel TEXT NOT NULL,      -- telegram, email, etc.
    status TEXT NOT NULL,       -- sent, failed, pending
    error_message TEXT,
    sent_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (pattern_id) REFERENCES patterns(id) ON DELETE CASCADE,
    CHECK (alert_type IN ('pattern_detected', 'pattern_filled')),
    CHECK (channel IN ('telegram', 'email', 'webhook')),
    CHECK (status IN ('sent', 'failed', 'pending'))
);

CREATE INDEX IF NOT EXISTS idx_alert_pattern_id ON alert_history(pattern_id);
CREATE INDEX IF NOT EXISTS idx_alert_sent_at ON alert_history(sent_at DESC);

-- Configuration table: stores system settings
CREATE TABLE IF NOT EXISTS config (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    description TEXT,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Insert default configuration
INSERT OR IGNORE INTO config (key, value, description) VALUES
    ('last_check_timestamp', '0', 'Unix timestamp of last pattern check'),
    ('system_status', 'active', 'System status: active, paused, maintenance'),
    ('total_patterns_detected', '0', 'Total number of patterns detected since start');

-- Candle cache table (optional): cache recent candles to reduce API calls
CREATE TABLE IF NOT EXISTS candle_cache (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    symbol TEXT NOT NULL,
    timeframe TEXT NOT NULL,
    timestamp TIMESTAMP NOT NULL,
    open REAL NOT NULL,
    high REAL NOT NULL,
    low REAL NOT NULL,
    close REAL NOT NULL,
    volume INTEGER NOT NULL,
    cached_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    UNIQUE(symbol, timeframe, timestamp)
);

CREATE INDEX IF NOT EXISTS idx_candle_symbol_timeframe ON candle_cache(symbol, timeframe, timestamp DESC);

-- View for active patterns (not filled)
CREATE VIEW IF NOT EXISTS active_patterns AS
SELECT * FROM patterns
WHERE is_filled = FALSE
ORDER BY detected_at DESC;

-- View for pattern statistics
CREATE VIEW IF NOT EXISTS pattern_stats AS
SELECT
    symbol,
    timeframe,
    pattern_type,
    COUNT(*) as total_count,
    SUM(CASE WHEN is_filled THEN 1 ELSE 0 END) as filled_count,
    SUM(CASE WHEN is_filled THEN 0 ELSE 1 END) as active_count,
    MAX(detected_at) as last_detected
FROM patterns
GROUP BY symbol, timeframe, pattern_type;
