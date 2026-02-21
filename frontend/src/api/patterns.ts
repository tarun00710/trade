import apiClient from './client';
import {
  DetectedPattern,
  PatternFilter,
  PatternStats,
  PatternsResponse,
  WatchlistItem,
  WatchlistResponse,
  SystemStatus,
} from '@/types/pattern.types';

// Pattern APIs
export const patternApi = {
  // Get all patterns with optional filters
  async getPatterns(filter?: PatternFilter): Promise<PatternsResponse> {
    const params = new URLSearchParams();
    if (filter?.symbol) params.append('symbol', filter.symbol);
    if (filter?.timeframe) params.append('timeframe', filter.timeframe);
    if (filter?.pattern_type) params.append('type', filter.pattern_type);
    if (filter?.is_filled !== undefined) params.append('is_filled', String(filter.is_filled));
    if (filter?.limit) params.append('limit', String(filter.limit));
    if (filter?.offset) params.append('offset', String(filter.offset));

    const response = await apiClient.get<PatternsResponse>(`/patterns?${params}`);
    return response.data;
  },

  // Get active (unfilled) patterns
  async getActivePatterns(symbol?: string, timeframe?: string): Promise<PatternsResponse> {
    const params = new URLSearchParams();
    if (symbol) params.append('symbol', symbol);
    if (timeframe) params.append('timeframe', timeframe);

    const response = await apiClient.get<PatternsResponse>(`/patterns/active?${params}`);
    return response.data;
  },

  // Get single pattern by ID
  async getPattern(id: string): Promise<DetectedPattern> {
    const response = await apiClient.get<DetectedPattern>(`/patterns/${id}`);
    return response.data;
  },

  // Get patterns by symbol
  async getPatternsBySymbol(symbol: string, limit?: number): Promise<PatternsResponse> {
    const params = limit ? `?limit=${limit}` : '';
    const response = await apiClient.get<PatternsResponse>(`/patterns/symbol/${symbol}${params}`);
    return response.data;
  },

  // Get patterns by timeframe
  async getPatternsByTimeframe(timeframe: string, limit?: number): Promise<PatternsResponse> {
    const params = limit ? `?limit=${limit}` : '';
    const response = await apiClient.get<PatternsResponse>(`/patterns/timeframe/${timeframe}${params}`);
    return response.data;
  },

  // Get pattern statistics
  async getStats(): Promise<PatternStats> {
    const response = await apiClient.get<PatternStats>('/patterns/stats');
    return response.data;
  },

  // Delete pattern
  async deletePattern(id: string): Promise<void> {
    await apiClient.delete(`/patterns/${id}`);
  },
};

// Symbol/Watchlist APIs
export const symbolApi = {
  // Get all watchlist symbols
  async getWatchlist(): Promise<WatchlistResponse> {
    const response = await apiClient.get<WatchlistResponse>('/symbols');
    return response.data;
  },

  // Add symbol to watchlist
  async addSymbol(symbol: string, exchange?: string): Promise<WatchlistItem> {
    const response = await apiClient.post<{ symbol: WatchlistItem }>('/symbols', {
      symbol,
      exchange,
    });
    return response.data.symbol;
  },

  // Remove symbol from watchlist
  async removeSymbol(symbol: string): Promise<void> {
    await apiClient.delete(`/symbols/${encodeURIComponent(symbol)}`);
  },

  // Validate symbol
  async validateSymbol(symbol: string): Promise<{ valid: boolean; symbol?: WatchlistItem; quote?: unknown }> {
    const response = await apiClient.get(`/symbols/${encodeURIComponent(symbol)}/validate`);
    return response.data;
  },
};

// Config APIs
export const configApi = {
  // Get current config
  async getConfig(): Promise<unknown> {
    const response = await apiClient.get('/config');
    return response.data;
  },

  // Get system status
  async getSystemStatus(): Promise<SystemStatus> {
    const response = await apiClient.get<SystemStatus>('/config/status');
    return response.data;
  },

  // Trigger immediate analysis
  async runNow(): Promise<{ message: string; timestamp: string }> {
    const response = await apiClient.post('/config/run-now');
    return response.data;
  },

  // Test Telegram connection
  async testTelegram(): Promise<{ message: string; channel: string }> {
    const response = await apiClient.post('/test/telegram');
    return response.data;
  },
};

// Health check
export const healthApi = {
  async check(): Promise<{ status: string; timestamp: string }> {
    const response = await apiClient.get('/health', { baseURL: '' });
    return response.data;
  },
};

// Backtest types
export interface BacktestConfig {
  symbols: string[];
  timeframes: string[];
  start_date: string;
  end_date: string;
  risk_reward_ratio?: number;
  stop_loss_buffer?: number;
}

export interface StatsBreakdown {
  total_trades: number;
  wins: number;
  losses: number;
  win_rate: number;
  avg_r_multiple?: number;
}

export interface BacktestResult {
  id: string;
  config: BacktestConfig;
  total_trades: number;
  wins: number;
  losses: number;
  expired: number;
  cancelled: number;
  win_rate: number;
  average_r_multiple: number;  // Backend field name
  profit_factor: number;
  expectancy_per_trade: number;  // Backend field name
  avg_candles_to_entry: number;
  avg_candles_to_exit: number;
  by_symbol?: Record<string, StatsBreakdown>;
  by_timeframe?: Record<string, StatsBreakdown>;
  by_pattern_type?: Record<string, StatsBreakdown>;
  by_quality_bucket?: Record<string, StatsBreakdown>;
  run_at: string;
  duration_ms: number;
}

export interface QualityScore {
  pattern_id: string;
  symbol: string;
  timeframe: string;
  total_score: number;
  quality_label: string;
  gap_atr_score: number;
  gap_atr_ratio: number;
  volume_score: number;
  volume_ratio: number;
  trend_score: number;
  trend_direction: number;
  time_of_day_score: number;
  is_optimal_time: boolean;
}

export interface TradeRecommendation {
  pattern_id: string;
  symbol: string;
  timeframe: string;
  pattern_type: string;
  direction: string;
  entry: number;
  stop_loss: number;
  target: number;
  risk_amount: number;
  reward_amount: number;
  risk_reward_ratio: number;
  gap_high: number;
  gap_low: number;
}

// Backtest APIs
export const backtestApi = {
  // Run a full backtest
  async runBacktest(config: BacktestConfig): Promise<BacktestResult> {
    const response = await apiClient.post<BacktestResult>('/backtest/run', config);
    return response.data;
  },

  // Run quick 30-day backtest for a symbol/timeframe
  async quickBacktest(symbol: string, timeframe: string): Promise<BacktestResult> {
    const response = await apiClient.get<BacktestResult>(
      `/backtest/quick/${encodeURIComponent(symbol)}/${timeframe}`
    );
    return response.data;
  },

  // Get recent backtest results
  async getResults(limit?: number): Promise<{ results: BacktestResult[]; count: number }> {
    const params = limit ? `?limit=${limit}` : '';
    const response = await apiClient.get(`/backtest/results${params}`);
    return response.data;
  },

  // Get specific backtest result
  async getResult(id: string): Promise<BacktestResult> {
    const response = await apiClient.get<BacktestResult>(`/backtest/results/${id}`);
    return response.data;
  },

  // Get pattern quality score
  async getPatternScore(patternId: string): Promise<QualityScore> {
    const response = await apiClient.get<QualityScore>(`/patterns/${patternId}/score`);
    return response.data;
  },

  // Get trade recommendation for a pattern
  async getTradeRecommendation(patternId: string, rr?: number): Promise<TradeRecommendation> {
    const params = rr ? `?rr=${rr}` : '';
    const response = await apiClient.get<TradeRecommendation>(`/patterns/${patternId}/trade${params}`);
    return response.data;
  },
};
