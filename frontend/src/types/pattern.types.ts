// Timeframe enum matching backend
export type Timeframe = '1m' | '5m' | '15m' | '30m' | '1h' | '4h' | '1D';

// Pattern type enum matching backend
export type PatternType = 'BULLISH_FVG' | 'BEARISH_FVG' | 'BULLISH_IFVG' | 'BEARISH_IFVG';

// Candle data structure
export interface Candle {
  timestamp: string;
  open: number;
  high: number;
  low: number;
  close: number;
  volume: number;
  symbol: string;
  timeframe: Timeframe;
}

// Detected pattern from backend
export interface DetectedPattern {
  id: string;
  symbol: string;
  timeframe: Timeframe;
  pattern_type: PatternType;
  detected_at: string;
  candles: Candle[];
  gap_low: number;
  gap_high: number;
  gap_size: number;
  gap_percentage: number;
  is_filled: boolean;
  filled_at?: string;
  created_at: string;
  updated_at: string;
}

// Pattern filter for API queries
export interface PatternFilter {
  symbol?: string;
  timeframe?: Timeframe;
  pattern_type?: PatternType;
  is_filled?: boolean;
  limit?: number;
  offset?: number;
}

// Pattern statistics from backend
export interface PatternStats {
  total_patterns: number;
  active_patterns: number;
  filled_patterns: number;
  by_type: Record<string, number>;
  by_symbol: Record<string, number>;
  by_timeframe: Record<string, number>;
  last_detected_at?: string;
  fill_rate: number;
}

// Watchlist item
export interface WatchlistItem {
  symbol: string;
  exchange: string;
  company_name?: string;
  is_active: boolean;
}

// Quote data
export interface Quote {
  symbol: string;
  last_price: number;
  change: number;
  change_percent: number;
  high: number;
  low: number;
  open: number;
  prev_close: number;
  volume: number;
  timestamp: string;
}

// System status
export interface SystemStatus {
  status: string;
  timestamp: string;
  market_open: boolean;
  scheduler: {
    running: boolean;
    symbols: string[];
    timeframes: Timeframe[];
    job_count: number;
  };
  telegram_enabled: boolean;
  provider: string;
}

// API response types
export interface PatternsResponse {
  patterns: DetectedPattern[];
  count: number;
  limit: number;
  offset: number;
}

export interface WatchlistResponse {
  symbols: WatchlistItem[];
  count: number;
}

// Alert for UI notifications
export interface PatternAlert {
  id: string;
  pattern: DetectedPattern;
  timestamp: string;
  read: boolean;
}

// Helper functions
export const isPatternBullish = (type: PatternType): boolean => {
  return type === 'BULLISH_FVG' || type === 'BULLISH_IFVG';
};

export const isPatternBearish = (type: PatternType): boolean => {
  return type === 'BEARISH_FVG' || type === 'BEARISH_IFVG';
};

export const isPatternFVG = (type: PatternType): boolean => {
  return type === 'BULLISH_FVG' || type === 'BEARISH_FVG';
};

export const isPatternIFVG = (type: PatternType): boolean => {
  return type === 'BULLISH_IFVG' || type === 'BEARISH_IFVG';
};

export const getPatternEmoji = (type: PatternType): string => {
  switch (type) {
    case 'BULLISH_FVG': return '🟢';
    case 'BEARISH_FVG': return '🔴';
    case 'BULLISH_IFVG': return '🟡';
    case 'BEARISH_IFVG': return '🟠';
    default: return '📊';
  }
};

export const getPatternColor = (type: PatternType): string => {
  return isPatternBullish(type) ? '#22c55e' : '#ef4444';
};

export const formatSymbol = (symbol: string): string => {
  // Remove .NS or .BO suffix for display
  if (symbol.endsWith('.NS')) {
    return symbol.slice(0, -3);
  }
  if (symbol.endsWith('.BO')) {
    return symbol.slice(0, -3);
  }
  return symbol;
};

export const getExchange = (symbol: string): string => {
  if (symbol.endsWith('.NS')) return 'NSE';
  if (symbol.endsWith('.BO')) return 'BSE';
  return 'Unknown';
};

// All valid timeframes
export const TIMEFRAMES: Timeframe[] = ['1m', '5m', '15m', '30m', '1h', '4h', '1D'];

// Pattern type display names
export const PATTERN_NAMES: Record<PatternType, string> = {
  'BULLISH_FVG': 'Bullish FVG',
  'BEARISH_FVG': 'Bearish FVG',
  'BULLISH_IFVG': 'Bullish IFVG',
  'BEARISH_IFVG': 'Bearish IFVG',
};
