package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/tarun/trading-alert-backend/internal/market"
	"github.com/tarun/trading-alert-backend/internal/patterns"
	"github.com/tarun/trading-alert-backend/internal/storage"
)

// SQLiteRepository implements storage.Repository using SQLite
type SQLiteRepository struct {
	db   *sql.DB
	path string
}

// NewSQLiteRepository creates a new SQLite repository
func NewSQLiteRepository(dbPath string) (*SQLiteRepository, error) {
	// Ensure the directory exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create database directory: %w", err)
	}

	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(1) // SQLite only supports one writer
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(time.Hour)

	repo := &SQLiteRepository{
		db:   db,
		path: dbPath,
	}

	return repo, nil
}

// Initialize creates the database schema
func (r *SQLiteRepository) Initialize(ctx context.Context) error {
	schema := `
	CREATE TABLE IF NOT EXISTS patterns (
		id TEXT PRIMARY KEY,
		symbol TEXT NOT NULL,
		timeframe TEXT NOT NULL,
		pattern_type TEXT NOT NULL,
		detected_at TIMESTAMP NOT NULL,
		gap_low REAL NOT NULL,
		gap_high REAL NOT NULL,
		gap_size REAL NOT NULL,
		gap_percentage REAL NOT NULL,
		is_filled BOOLEAN DEFAULT FALSE,
		filled_at TIMESTAMP,
		candle_data TEXT NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_patterns_symbol ON patterns(symbol);
	CREATE INDEX IF NOT EXISTS idx_patterns_timeframe ON patterns(timeframe);
	CREATE INDEX IF NOT EXISTS idx_patterns_type ON patterns(pattern_type);
	CREATE INDEX IF NOT EXISTS idx_patterns_detected_at ON patterns(detected_at DESC);
	CREATE INDEX IF NOT EXISTS idx_patterns_is_filled ON patterns(is_filled);
	CREATE INDEX IF NOT EXISTS idx_patterns_symbol_timeframe ON patterns(symbol, timeframe);

	CREATE TABLE IF NOT EXISTS watchlist (
		symbol TEXT PRIMARY KEY,
		exchange TEXT NOT NULL,
		company_name TEXT,
		is_active BOOLEAN DEFAULT TRUE,
		added_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS alert_history (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		pattern_id TEXT NOT NULL,
		alert_type TEXT NOT NULL,
		channel TEXT NOT NULL,
		status TEXT NOT NULL,
		error_message TEXT,
		sent_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (pattern_id) REFERENCES patterns(id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_alert_pattern_id ON alert_history(pattern_id);

	-- Simulated trades table for backtesting
	CREATE TABLE IF NOT EXISTS simulated_trades (
		id TEXT PRIMARY KEY,
		pattern_id TEXT NOT NULL,
		symbol TEXT NOT NULL,
		timeframe TEXT NOT NULL,
		direction TEXT NOT NULL,
		entry_price REAL NOT NULL,
		stop_loss REAL NOT NULL,
		target REAL NOT NULL,
		risk_amount REAL NOT NULL,
		reward_amount REAL NOT NULL,
		risk_reward_ratio REAL NOT NULL,
		quality_score REAL NOT NULL,
		gap_atr_ratio REAL,
		volume_spike REAL,
		trend_alignment REAL,
		time_of_day_score REAL,
		status TEXT NOT NULL,
		actual_exit_price REAL,
		r_multiple REAL,
		pattern_detected_at TIMESTAMP NOT NULL,
		entry_triggered_at TIMESTAMP,
		exit_at TIMESTAMP,
		candles_to_entry INTEGER,
		candles_to_exit INTEGER,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (pattern_id) REFERENCES patterns(id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_trades_symbol ON simulated_trades(symbol);
	CREATE INDEX IF NOT EXISTS idx_trades_timeframe ON simulated_trades(timeframe);
	CREATE INDEX IF NOT EXISTS idx_trades_status ON simulated_trades(status);
	CREATE INDEX IF NOT EXISTS idx_trades_quality ON simulated_trades(quality_score);
	CREATE INDEX IF NOT EXISTS idx_trades_pattern_id ON simulated_trades(pattern_id);

	-- Backtest results summary table
	CREATE TABLE IF NOT EXISTS backtest_results (
		id TEXT PRIMARY KEY,
		config_json TEXT NOT NULL,
		total_trades INTEGER NOT NULL,
		wins INTEGER NOT NULL,
		losses INTEGER NOT NULL,
		expired INTEGER NOT NULL,
		cancelled INTEGER NOT NULL,
		win_rate REAL NOT NULL,
		avg_r_multiple REAL NOT NULL,
		profit_factor REAL NOT NULL,
		expectancy REAL NOT NULL,
		avg_candles_to_entry REAL,
		avg_candles_to_exit REAL,
		by_symbol_json TEXT,
		by_timeframe_json TEXT,
		by_pattern_type_json TEXT,
		by_quality_bucket_json TEXT,
		run_at TIMESTAMP NOT NULL,
		duration_ms INTEGER NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_backtest_run_at ON backtest_results(run_at DESC);
	`

	_, err := r.db.ExecContext(ctx, schema)
	if err != nil {
		return fmt.Errorf("failed to create schema: %w", err)
	}

	// Run migrations to add new columns to existing tables
	if err := r.runMigrations(ctx); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	return nil
}

// runMigrations applies schema migrations for new columns
func (r *SQLiteRepository) runMigrations(ctx context.Context) error {
	// Check if quality_score column exists in patterns table
	var count int
	err := r.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM pragma_table_info('patterns') WHERE name='quality_score'",
	).Scan(&count)
	if err != nil {
		return err
	}

	if count == 0 {
		// Add quality_score and gap_atr_ratio columns to patterns
		migrations := []string{
			"ALTER TABLE patterns ADD COLUMN quality_score REAL DEFAULT 0",
			"ALTER TABLE patterns ADD COLUMN gap_atr_ratio REAL DEFAULT 0",
			"ALTER TABLE patterns ADD COLUMN volume_spike REAL DEFAULT 0",
			"ALTER TABLE patterns ADD COLUMN trend_alignment REAL DEFAULT 0",
			"ALTER TABLE patterns ADD COLUMN time_of_day_score REAL DEFAULT 0",
		}

		for _, migration := range migrations {
			if _, err := r.db.ExecContext(ctx, migration); err != nil {
				// Ignore "duplicate column" errors
				continue
			}
		}
	}

	return nil
}

// Close closes the database connection
func (r *SQLiteRepository) Close() error {
	return r.db.Close()
}

// Ping checks the database connection
func (r *SQLiteRepository) Ping(ctx context.Context) error {
	return r.db.PingContext(ctx)
}

// SavePattern saves a new pattern to the database
func (r *SQLiteRepository) SavePattern(ctx context.Context, pattern *patterns.DetectedPattern) error {
	candleData, err := json.Marshal(pattern.Candles)
	if err != nil {
		return fmt.Errorf("failed to marshal candles: %w", err)
	}

	query := `
		INSERT INTO patterns (id, symbol, timeframe, pattern_type, detected_at,
			gap_low, gap_high, gap_size, gap_percentage, is_filled, filled_at, candle_data, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err = r.db.ExecContext(ctx, query,
		pattern.ID,
		pattern.Symbol,
		string(pattern.Timeframe),
		string(pattern.PatternType),
		pattern.DetectedAt,
		pattern.GapLow,
		pattern.GapHigh,
		pattern.GapSize,
		pattern.GapPercentage,
		pattern.IsFilled,
		pattern.FilledAt,
		string(candleData),
		pattern.CreatedAt,
		pattern.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to insert pattern: %w", err)
	}

	return nil
}

// GetPattern retrieves a pattern by ID
func (r *SQLiteRepository) GetPattern(ctx context.Context, id string) (*patterns.DetectedPattern, error) {
	query := `
		SELECT id, symbol, timeframe, pattern_type, detected_at,
			gap_low, gap_high, gap_size, gap_percentage, is_filled, filled_at, candle_data, created_at, updated_at
		FROM patterns
		WHERE id = ?
	`

	row := r.db.QueryRowContext(ctx, query, id)
	return r.scanPattern(row)
}

// GetPatterns retrieves patterns based on filter criteria
func (r *SQLiteRepository) GetPatterns(ctx context.Context, filter patterns.PatternFilter) ([]patterns.DetectedPattern, error) {
	query := `
		SELECT id, symbol, timeframe, pattern_type, detected_at,
			gap_low, gap_high, gap_size, gap_percentage, is_filled, filled_at, candle_data, created_at, updated_at
		FROM patterns
		WHERE 1=1
	`
	args := make([]interface{}, 0)

	if filter.Symbol != "" {
		query += " AND symbol = ?"
		args = append(args, filter.Symbol)
	}

	if filter.Timeframe != "" {
		query += " AND timeframe = ?"
		args = append(args, string(filter.Timeframe))
	}

	if filter.PatternType != "" {
		query += " AND pattern_type = ?"
		args = append(args, string(filter.PatternType))
	}

	if filter.IsFilled != nil {
		query += " AND is_filled = ?"
		args = append(args, *filter.IsFilled)
	}

	if filter.FromDate != nil {
		query += " AND detected_at >= ?"
		args = append(args, *filter.FromDate)
	}

	if filter.ToDate != nil {
		query += " AND detected_at <= ?"
		args = append(args, *filter.ToDate)
	}

	query += " ORDER BY detected_at DESC"

	if filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", filter.Limit)
	}

	if filter.Offset > 0 {
		query += fmt.Sprintf(" OFFSET %d", filter.Offset)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query patterns: %w", err)
	}
	defer rows.Close()

	patternList := make([]patterns.DetectedPattern, 0)
	for rows.Next() {
		pattern, err := r.scanPatternRows(rows)
		if err != nil {
			return nil, err
		}
		patternList = append(patternList, *pattern)
	}

	return patternList, nil
}

// GetActivePatterns retrieves unfilled patterns for a symbol and timeframe
func (r *SQLiteRepository) GetActivePatterns(ctx context.Context, symbol string, timeframe market.Timeframe) ([]patterns.DetectedPattern, error) {
	isFilled := false
	filter := patterns.PatternFilter{
		Symbol:    symbol,
		Timeframe: timeframe,
		IsFilled:  &isFilled,
	}
	return r.GetPatterns(ctx, filter)
}

// UpdatePattern updates an existing pattern
func (r *SQLiteRepository) UpdatePattern(ctx context.Context, pattern *patterns.DetectedPattern) error {
	candleData, err := json.Marshal(pattern.Candles)
	if err != nil {
		return fmt.Errorf("failed to marshal candles: %w", err)
	}

	query := `
		UPDATE patterns
		SET symbol = ?, timeframe = ?, pattern_type = ?, detected_at = ?,
			gap_low = ?, gap_high = ?, gap_size = ?, gap_percentage = ?,
			is_filled = ?, filled_at = ?, candle_data = ?, updated_at = ?
		WHERE id = ?
	`

	pattern.UpdatedAt = time.Now()

	_, err = r.db.ExecContext(ctx, query,
		pattern.Symbol,
		string(pattern.Timeframe),
		string(pattern.PatternType),
		pattern.DetectedAt,
		pattern.GapLow,
		pattern.GapHigh,
		pattern.GapSize,
		pattern.GapPercentage,
		pattern.IsFilled,
		pattern.FilledAt,
		string(candleData),
		pattern.UpdatedAt,
		pattern.ID,
	)

	if err != nil {
		return fmt.Errorf("failed to update pattern: %w", err)
	}

	return nil
}

// MarkPatternFilled marks a pattern as filled
func (r *SQLiteRepository) MarkPatternFilled(ctx context.Context, patternID string) error {
	query := `
		UPDATE patterns
		SET is_filled = TRUE, filled_at = ?, updated_at = ?
		WHERE id = ?
	`

	now := time.Now()
	_, err := r.db.ExecContext(ctx, query, now, now, patternID)
	if err != nil {
		return fmt.Errorf("failed to mark pattern filled: %w", err)
	}

	return nil
}

// DeletePattern deletes a pattern by ID
func (r *SQLiteRepository) DeletePattern(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM patterns WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete pattern: %w", err)
	}
	return nil
}

// GetWatchlist retrieves all watchlist items
func (r *SQLiteRepository) GetWatchlist(ctx context.Context) ([]storage.WatchlistItem, error) {
	query := `SELECT symbol, exchange, company_name, is_active FROM watchlist ORDER BY symbol`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query watchlist: %w", err)
	}
	defer rows.Close()

	items := make([]storage.WatchlistItem, 0)
	for rows.Next() {
		var item storage.WatchlistItem
		var companyName sql.NullString

		if err := rows.Scan(&item.Symbol, &item.Exchange, &companyName, &item.IsActive); err != nil {
			return nil, fmt.Errorf("failed to scan watchlist row: %w", err)
		}

		if companyName.Valid {
			item.CompanyName = companyName.String
		}

		items = append(items, item)
	}

	return items, nil
}

// AddToWatchlist adds a symbol to the watchlist
func (r *SQLiteRepository) AddToWatchlist(ctx context.Context, item *storage.WatchlistItem) error {
	query := `
		INSERT OR REPLACE INTO watchlist (symbol, exchange, company_name, is_active)
		VALUES (?, ?, ?, ?)
	`

	_, err := r.db.ExecContext(ctx, query, item.Symbol, item.Exchange, item.CompanyName, item.IsActive)
	if err != nil {
		return fmt.Errorf("failed to add to watchlist: %w", err)
	}

	return nil
}

// RemoveFromWatchlist removes a symbol from the watchlist
func (r *SQLiteRepository) RemoveFromWatchlist(ctx context.Context, symbol string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM watchlist WHERE symbol = ?", symbol)
	if err != nil {
		return fmt.Errorf("failed to remove from watchlist: %w", err)
	}
	return nil
}

// IsInWatchlist checks if a symbol is in the watchlist
func (r *SQLiteRepository) IsInWatchlist(ctx context.Context, symbol string) (bool, error) {
	var count int
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM watchlist WHERE symbol = ?", symbol).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("failed to check watchlist: %w", err)
	}
	return count > 0, nil
}

// SaveAlertHistory saves an alert history record
func (r *SQLiteRepository) SaveAlertHistory(ctx context.Context, alert *storage.AlertHistory) error {
	query := `
		INSERT INTO alert_history (pattern_id, alert_type, channel, status, error_message)
		VALUES (?, ?, ?, ?, ?)
	`

	_, err := r.db.ExecContext(ctx, query, alert.PatternID, alert.AlertType, alert.Channel, alert.Status, alert.ErrorMessage)
	if err != nil {
		return fmt.Errorf("failed to save alert history: %w", err)
	}

	return nil
}

// GetAlertHistory retrieves alert history for a pattern
func (r *SQLiteRepository) GetAlertHistory(ctx context.Context, patternID string) ([]storage.AlertHistory, error) {
	query := `
		SELECT id, pattern_id, alert_type, channel, status, error_message, sent_at
		FROM alert_history
		WHERE pattern_id = ?
		ORDER BY sent_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, patternID)
	if err != nil {
		return nil, fmt.Errorf("failed to query alert history: %w", err)
	}
	defer rows.Close()

	alerts := make([]storage.AlertHistory, 0)
	for rows.Next() {
		var alert storage.AlertHistory
		var errorMessage sql.NullString

		if err := rows.Scan(&alert.ID, &alert.PatternID, &alert.AlertType, &alert.Channel, &alert.Status, &errorMessage, &alert.SentAt); err != nil {
			return nil, fmt.Errorf("failed to scan alert history row: %w", err)
		}

		if errorMessage.Valid {
			alert.ErrorMessage = errorMessage.String
		}

		alerts = append(alerts, alert)
	}

	return alerts, nil
}

// HasAlertBeenSent checks if an alert has already been sent for a pattern
func (r *SQLiteRepository) HasAlertBeenSent(ctx context.Context, patternID string, alertType string) (bool, error) {
	var count int
	err := r.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM alert_history WHERE pattern_id = ? AND alert_type = ? AND status = 'sent'",
		patternID, alertType,
	).Scan(&count)

	if err != nil {
		return false, fmt.Errorf("failed to check alert history: %w", err)
	}

	return count > 0, nil
}

// GetPatternStats retrieves pattern statistics
func (r *SQLiteRepository) GetPatternStats(ctx context.Context) (*patterns.PatternStats, error) {
	stats := patterns.NewPatternStats()

	// Total patterns
	r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM patterns").Scan(&stats.TotalPatterns)

	// Active patterns
	r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM patterns WHERE is_filled = FALSE").Scan(&stats.ActivePatterns)

	// Filled patterns
	stats.FilledPatterns = stats.TotalPatterns - stats.ActivePatterns

	// Fill rate
	if stats.TotalPatterns > 0 {
		stats.FillRate = float64(stats.FilledPatterns) / float64(stats.TotalPatterns) * 100
	}

	// By type
	rows, _ := r.db.QueryContext(ctx, "SELECT pattern_type, COUNT(*) FROM patterns GROUP BY pattern_type")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var patternType string
			var count int
			rows.Scan(&patternType, &count)
			stats.ByType[patternType] = count
		}
	}

	// By symbol
	rows, _ = r.db.QueryContext(ctx, "SELECT symbol, COUNT(*) FROM patterns GROUP BY symbol")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var symbol string
			var count int
			rows.Scan(&symbol, &count)
			stats.BySymbol[symbol] = count
		}
	}

	// By timeframe
	rows, _ = r.db.QueryContext(ctx, "SELECT timeframe, COUNT(*) FROM patterns GROUP BY timeframe")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var timeframe string
			var count int
			rows.Scan(&timeframe, &count)
			stats.ByTimeframe[timeframe] = count
		}
	}

	// Last detected
	var lastDetectedAt sql.NullTime
	r.db.QueryRowContext(ctx, "SELECT MAX(detected_at) FROM patterns").Scan(&lastDetectedAt)
	if lastDetectedAt.Valid {
		stats.LastDetectedAt = &lastDetectedAt.Time
	}

	return stats, nil
}

// Helper functions

func (r *SQLiteRepository) scanPattern(row *sql.Row) (*patterns.DetectedPattern, error) {
	var pattern patterns.DetectedPattern
	var timeframe, patternType string
	var candleData string
	var filledAt sql.NullTime

	err := row.Scan(
		&pattern.ID,
		&pattern.Symbol,
		&timeframe,
		&patternType,
		&pattern.DetectedAt,
		&pattern.GapLow,
		&pattern.GapHigh,
		&pattern.GapSize,
		&pattern.GapPercentage,
		&pattern.IsFilled,
		&filledAt,
		&candleData,
		&pattern.CreatedAt,
		&pattern.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to scan pattern: %w", err)
	}

	pattern.Timeframe = market.Timeframe(timeframe)
	pattern.PatternType = patterns.PatternType(patternType)

	if filledAt.Valid {
		pattern.FilledAt = &filledAt.Time
	}

	if err := json.Unmarshal([]byte(candleData), &pattern.Candles); err != nil {
		return nil, fmt.Errorf("failed to unmarshal candles: %w", err)
	}

	return &pattern, nil
}

func (r *SQLiteRepository) scanPatternRows(rows *sql.Rows) (*patterns.DetectedPattern, error) {
	var pattern patterns.DetectedPattern
	var timeframe, patternType string
	var candleData string
	var filledAt sql.NullTime

	err := rows.Scan(
		&pattern.ID,
		&pattern.Symbol,
		&timeframe,
		&patternType,
		&pattern.DetectedAt,
		&pattern.GapLow,
		&pattern.GapHigh,
		&pattern.GapSize,
		&pattern.GapPercentage,
		&pattern.IsFilled,
		&filledAt,
		&candleData,
		&pattern.CreatedAt,
		&pattern.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to scan pattern row: %w", err)
	}

	pattern.Timeframe = market.Timeframe(timeframe)
	pattern.PatternType = patterns.PatternType(patternType)

	if filledAt.Valid {
		pattern.FilledAt = &filledAt.Time
	}

	if err := json.Unmarshal([]byte(candleData), &pattern.Candles); err != nil {
		return nil, fmt.Errorf("failed to unmarshal candles: %w", err)
	}

	return &pattern, nil
}

// SaveSimulatedTrade saves a simulated trade to the database
func (r *SQLiteRepository) SaveSimulatedTrade(ctx context.Context, trade *storage.SimulatedTrade) error {
	query := `
		INSERT INTO simulated_trades (
			id, pattern_id, symbol, timeframe, direction,
			entry_price, stop_loss, target, risk_amount, reward_amount, risk_reward_ratio,
			quality_score, gap_atr_ratio, volume_spike, trend_alignment, time_of_day_score,
			status, actual_exit_price, r_multiple,
			pattern_detected_at, entry_triggered_at, exit_at, candles_to_entry, candles_to_exit,
			created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err := r.db.ExecContext(ctx, query,
		trade.ID, trade.PatternID, trade.Symbol, trade.Timeframe, trade.Direction,
		trade.EntryPrice, trade.StopLoss, trade.Target, trade.RiskAmount, trade.RewardAmount, trade.RiskRewardRatio,
		trade.QualityScore, trade.GapATRRatio, trade.VolumeSpike, trade.TrendAlignment, trade.TimeOfDayScore,
		trade.Status, trade.ActualExitPrice, trade.RMultiple,
		trade.PatternDetectedAt, trade.EntryTriggeredAt, trade.ExitAt, trade.CandlesToEntry, trade.CandlesToExit,
		trade.CreatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to save simulated trade: %w", err)
	}

	return nil
}

// SaveSimulatedTrades saves multiple simulated trades in a transaction
func (r *SQLiteRepository) SaveSimulatedTrades(ctx context.Context, trades []storage.SimulatedTrade) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	query := `
		INSERT INTO simulated_trades (
			id, pattern_id, symbol, timeframe, direction,
			entry_price, stop_loss, target, risk_amount, reward_amount, risk_reward_ratio,
			quality_score, gap_atr_ratio, volume_spike, trend_alignment, time_of_day_score,
			status, actual_exit_price, r_multiple,
			pattern_detected_at, entry_triggered_at, exit_at, candles_to_entry, candles_to_exit,
			created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to prepare statement: %w", err)
	}
	defer stmt.Close()

	for _, trade := range trades {
		_, err := stmt.ExecContext(ctx,
			trade.ID, trade.PatternID, trade.Symbol, trade.Timeframe, trade.Direction,
			trade.EntryPrice, trade.StopLoss, trade.Target, trade.RiskAmount, trade.RewardAmount, trade.RiskRewardRatio,
			trade.QualityScore, trade.GapATRRatio, trade.VolumeSpike, trade.TrendAlignment, trade.TimeOfDayScore,
			trade.Status, trade.ActualExitPrice, trade.RMultiple,
			trade.PatternDetectedAt, trade.EntryTriggeredAt, trade.ExitAt, trade.CandlesToEntry, trade.CandlesToExit,
			trade.CreatedAt,
		)
		if err != nil {
			return fmt.Errorf("failed to insert trade: %w", err)
		}
	}

	return tx.Commit()
}

// GetSimulatedTrades retrieves simulated trades with optional filters
func (r *SQLiteRepository) GetSimulatedTrades(ctx context.Context, filter storage.TradeFilter) ([]storage.SimulatedTrade, error) {
	query := `
		SELECT id, pattern_id, symbol, timeframe, direction,
			entry_price, stop_loss, target, risk_amount, reward_amount, risk_reward_ratio,
			quality_score, gap_atr_ratio, volume_spike, trend_alignment, time_of_day_score,
			status, actual_exit_price, r_multiple,
			pattern_detected_at, entry_triggered_at, exit_at, candles_to_entry, candles_to_exit,
			created_at
		FROM simulated_trades WHERE 1=1
	`
	args := make([]interface{}, 0)

	if filter.Symbol != "" {
		query += " AND symbol = ?"
		args = append(args, filter.Symbol)
	}

	if filter.Timeframe != "" {
		query += " AND timeframe = ?"
		args = append(args, filter.Timeframe)
	}

	if filter.Status != "" {
		query += " AND status = ?"
		args = append(args, filter.Status)
	}

	if filter.MinQualityScore > 0 {
		query += " AND quality_score >= ?"
		args = append(args, filter.MinQualityScore)
	}

	query += " ORDER BY pattern_detected_at DESC"

	if filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", filter.Limit)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query trades: %w", err)
	}
	defer rows.Close()

	trades := make([]storage.SimulatedTrade, 0)
	for rows.Next() {
		var trade storage.SimulatedTrade
		var actualExitPrice, rMultiple sql.NullFloat64
		var entryTriggeredAt, exitAt sql.NullTime
		var candlesToEntry, candlesToExit sql.NullInt64

		err := rows.Scan(
			&trade.ID, &trade.PatternID, &trade.Symbol, &trade.Timeframe, &trade.Direction,
			&trade.EntryPrice, &trade.StopLoss, &trade.Target, &trade.RiskAmount, &trade.RewardAmount, &trade.RiskRewardRatio,
			&trade.QualityScore, &trade.GapATRRatio, &trade.VolumeSpike, &trade.TrendAlignment, &trade.TimeOfDayScore,
			&trade.Status, &actualExitPrice, &rMultiple,
			&trade.PatternDetectedAt, &entryTriggeredAt, &exitAt, &candlesToEntry, &candlesToExit,
			&trade.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trade row: %w", err)
		}

		if actualExitPrice.Valid {
			trade.ActualExitPrice = &actualExitPrice.Float64
		}
		if rMultiple.Valid {
			trade.RMultiple = &rMultiple.Float64
		}
		if entryTriggeredAt.Valid {
			trade.EntryTriggeredAt = &entryTriggeredAt.Time
		}
		if exitAt.Valid {
			trade.ExitAt = &exitAt.Time
		}
		if candlesToEntry.Valid {
			val := int(candlesToEntry.Int64)
			trade.CandlesToEntry = &val
		}
		if candlesToExit.Valid {
			val := int(candlesToExit.Int64)
			trade.CandlesToExit = &val
		}

		trades = append(trades, trade)
	}

	return trades, nil
}

// SaveBacktestResult saves a backtest result summary
func (r *SQLiteRepository) SaveBacktestResult(ctx context.Context, result *storage.BacktestResult) error {
	configJSON, _ := json.Marshal(result.Config)
	bySymbolJSON, _ := json.Marshal(result.BySymbol)
	byTimeframeJSON, _ := json.Marshal(result.ByTimeframe)
	byPatternTypeJSON, _ := json.Marshal(result.ByPatternType)
	byQualityBucketJSON, _ := json.Marshal(result.ByQualityBucket)

	query := `
		INSERT INTO backtest_results (
			id, config_json, total_trades, wins, losses, expired, cancelled,
			win_rate, avg_r_multiple, profit_factor, expectancy,
			avg_candles_to_entry, avg_candles_to_exit,
			by_symbol_json, by_timeframe_json, by_pattern_type_json, by_quality_bucket_json,
			run_at, duration_ms
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err := r.db.ExecContext(ctx, query,
		result.ID, string(configJSON), result.TotalTrades, result.Wins, result.Losses, result.Expired, result.Cancelled,
		result.WinRate, result.AvgRMultiple, result.ProfitFactor, result.Expectancy,
		result.AvgCandlesToEntry, result.AvgCandlesToExit,
		string(bySymbolJSON), string(byTimeframeJSON), string(byPatternTypeJSON), string(byQualityBucketJSON),
		result.RunAt, result.DurationMs,
	)

	if err != nil {
		return fmt.Errorf("failed to save backtest result: %w", err)
	}

	return nil
}

// GetBacktestResults retrieves recent backtest results
func (r *SQLiteRepository) GetBacktestResults(ctx context.Context, limit int) ([]storage.BacktestResult, error) {
	query := `
		SELECT id, config_json, total_trades, wins, losses, expired, cancelled,
			win_rate, avg_r_multiple, profit_factor, expectancy,
			avg_candles_to_entry, avg_candles_to_exit,
			by_symbol_json, by_timeframe_json, by_pattern_type_json, by_quality_bucket_json,
			run_at, duration_ms
		FROM backtest_results
		ORDER BY run_at DESC
		LIMIT ?
	`

	rows, err := r.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query backtest results: %w", err)
	}
	defer rows.Close()

	results := make([]storage.BacktestResult, 0)
	for rows.Next() {
		var result storage.BacktestResult
		var configJSON, bySymbolJSON, byTimeframeJSON, byPatternTypeJSON, byQualityBucketJSON string

		err := rows.Scan(
			&result.ID, &configJSON, &result.TotalTrades, &result.Wins, &result.Losses, &result.Expired, &result.Cancelled,
			&result.WinRate, &result.AvgRMultiple, &result.ProfitFactor, &result.Expectancy,
			&result.AvgCandlesToEntry, &result.AvgCandlesToExit,
			&bySymbolJSON, &byTimeframeJSON, &byPatternTypeJSON, &byQualityBucketJSON,
			&result.RunAt, &result.DurationMs,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan backtest result row: %w", err)
		}

		json.Unmarshal([]byte(configJSON), &result.Config)
		json.Unmarshal([]byte(bySymbolJSON), &result.BySymbol)
		json.Unmarshal([]byte(byTimeframeJSON), &result.ByTimeframe)
		json.Unmarshal([]byte(byPatternTypeJSON), &result.ByPatternType)
		json.Unmarshal([]byte(byQualityBucketJSON), &result.ByQualityBucket)

		results = append(results, result)
	}

	return results, nil
}

// GetBacktestResult retrieves a specific backtest result by ID
func (r *SQLiteRepository) GetBacktestResult(ctx context.Context, id string) (*storage.BacktestResult, error) {
	query := `
		SELECT id, config_json, total_trades, wins, losses, expired, cancelled,
			win_rate, avg_r_multiple, profit_factor, expectancy,
			avg_candles_to_entry, avg_candles_to_exit,
			by_symbol_json, by_timeframe_json, by_pattern_type_json, by_quality_bucket_json,
			run_at, duration_ms
		FROM backtest_results
		WHERE id = ?
	`

	var result storage.BacktestResult
	var configJSON, bySymbolJSON, byTimeframeJSON, byPatternTypeJSON, byQualityBucketJSON string

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&result.ID, &configJSON, &result.TotalTrades, &result.Wins, &result.Losses, &result.Expired, &result.Cancelled,
		&result.WinRate, &result.AvgRMultiple, &result.ProfitFactor, &result.Expectancy,
		&result.AvgCandlesToEntry, &result.AvgCandlesToExit,
		&bySymbolJSON, &byTimeframeJSON, &byPatternTypeJSON, &byQualityBucketJSON,
		&result.RunAt, &result.DurationMs,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get backtest result: %w", err)
	}

	json.Unmarshal([]byte(configJSON), &result.Config)
	json.Unmarshal([]byte(bySymbolJSON), &result.BySymbol)
	json.Unmarshal([]byte(byTimeframeJSON), &result.ByTimeframe)
	json.Unmarshal([]byte(byPatternTypeJSON), &result.ByPatternType)
	json.Unmarshal([]byte(byQualityBucketJSON), &result.ByQualityBucket)

	return &result, nil
}
