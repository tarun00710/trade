import { useState } from 'react';
import {
  TrendingUp,
  TrendingDown,
  PlayCircle,
  BarChart3,
  Target,
  Clock,
  Percent,
} from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Input } from '@/components/ui/input';
import { backtestApi, BacktestResult } from '@/api/patterns';
import { formatDate, cn } from '@/lib/utils';
import { toast } from 'sonner';

const AVAILABLE_SYMBOLS = [
  { value: '^NSEI', label: 'NIFTY 50' },
  { value: '^NSEBANK', label: 'BANK NIFTY' },
  { value: 'RELIANCE.NS', label: 'Reliance' },
  { value: 'TCS.NS', label: 'TCS' },
  { value: 'HDFCBANK.NS', label: 'HDFC Bank' },
];

const AVAILABLE_TIMEFRAMES = [
  { value: '3m', label: '3 min (7 days max)' },
  { value: '5m', label: '5 min' },
  { value: '15m', label: '15 min' },
  { value: '1h', label: '1 hour' },
];

export function Backtest() {
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<BacktestResult | null>(null);

  // Form state
  const [selectedSymbols, setSelectedSymbols] = useState<string[]>(['^NSEI', '^NSEBANK']);
  const [selectedTimeframes, setSelectedTimeframes] = useState<string[]>(['5m', '15m']);
  const [startDate, setStartDate] = useState(() => {
    const d = new Date();
    d.setDate(d.getDate() - 30);
    return d.toISOString().split('T')[0];
  });
  const [endDate, setEndDate] = useState(() => new Date().toISOString().split('T')[0]);
  const [riskReward, setRiskReward] = useState('2.5');

  // Check if only 3m is selected (date picker should be disabled)
  const only3mSelected = selectedTimeframes.length === 1 && selectedTimeframes[0] === '3m';
  const has3mSelected = selectedTimeframes.includes('3m');

  const toggleSymbol = (symbol: string) => {
    setSelectedSymbols((prev) =>
      prev.includes(symbol) ? prev.filter((s) => s !== symbol) : [...prev, symbol]
    );
  };

  const toggleTimeframe = (tf: string) => {
    setSelectedTimeframes((prev) =>
      prev.includes(tf) ? prev.filter((t) => t !== tf) : [...prev, tf]
    );
  };

  const runBacktest = async () => {
    if (selectedSymbols.length === 0 || selectedTimeframes.length === 0) {
      toast.error('Select at least one symbol and timeframe');
      return;
    }

    // If 3m is selected, use last 7 days regardless of date picker
    let effectiveStartDate = startDate;
    let effectiveEndDate = endDate;
    if (has3mSelected) {
      const now = new Date();
      effectiveEndDate = now.toISOString().split('T')[0];
      const sevenDaysAgo = new Date();
      sevenDaysAgo.setDate(sevenDaysAgo.getDate() - 7);
      effectiveStartDate = sevenDaysAgo.toISOString().split('T')[0];
    }

    setLoading(true);
    try {
      const res = await backtestApi.runBacktest({
        symbols: selectedSymbols,
        timeframes: selectedTimeframes,
        start_date: effectiveStartDate,
        end_date: effectiveEndDate,
        risk_reward_ratio: parseFloat(riskReward),
      });
      setResult(res);
      toast.success(`Backtest complete: ${res.total_trades} trades analyzed`);
    } catch {
      toast.error('Failed to run backtest');
    } finally {
      setLoading(false);
    }
  };

  const runQuickBacktest = async (symbol: string, tf: string) => {
    setLoading(true);
    try {
      const res = await backtestApi.quickBacktest(symbol, tf);
      setResult(res);
      toast.success(`Quick backtest complete: ${res.total_trades} trades`);
    } catch {
      toast.error('Failed to run quick backtest');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="space-y-6">
      {/* Header */}
      <div>
        <h1 className="text-2xl font-bold">Backtesting</h1>
        <p className="text-muted-foreground">
          Simulate FVG trades with historical data
        </p>
      </div>

      {/* Configuration */}
      <Card>
        <CardHeader>
          <CardTitle>Backtest Configuration</CardTitle>
          <CardDescription>Configure your backtest parameters</CardDescription>
        </CardHeader>
        <CardContent className="space-y-6">
          {/* Symbols */}
          <div className="space-y-2">
            <label className="text-sm font-medium">Symbols</label>
            <div className="flex flex-wrap gap-2">
              {AVAILABLE_SYMBOLS.map((sym) => (
                <Badge
                  key={sym.value}
                  variant={selectedSymbols.includes(sym.value) ? 'default' : 'outline'}
                  className="cursor-pointer"
                  onClick={() => toggleSymbol(sym.value)}
                >
                  {sym.label}
                </Badge>
              ))}
            </div>
          </div>

          {/* Timeframes */}
          <div className="space-y-2">
            <label className="text-sm font-medium">Timeframes</label>
            <div className="flex flex-wrap gap-2">
              {AVAILABLE_TIMEFRAMES.map((tf) => (
                <Badge
                  key={tf.value}
                  variant={selectedTimeframes.includes(tf.value) ? 'default' : 'outline'}
                  className="cursor-pointer"
                  onClick={() => toggleTimeframe(tf.value)}
                >
                  {tf.label}
                </Badge>
              ))}
            </div>
          </div>

          {/* Date Range & R:R */}
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div className="space-y-2">
              <label htmlFor="start-date" className="text-sm font-medium">Start Date</label>
              <input
                id="start-date"
                type="date"
                value={only3mSelected ? (() => {
                  const d = new Date();
                  d.setDate(d.getDate() - 7);
                  return d.toISOString().split('T')[0];
                })() : startDate}
                onChange={(e) => setStartDate(e.target.value)}
                disabled={only3mSelected}
                className={cn(
                  "flex h-9 w-full rounded-md border border-white/20 bg-zinc-900 px-3 py-1 text-sm text-white shadow-sm focus:outline-none focus:ring-1 focus:ring-blue-500",
                  only3mSelected && "opacity-50 cursor-not-allowed"
                )}
              />
            </div>
            <div className="space-y-2">
              <label htmlFor="end-date" className="text-sm font-medium">End Date</label>
              <input
                id="end-date"
                type="date"
                value={only3mSelected ? new Date().toISOString().split('T')[0] : endDate}
                onChange={(e) => setEndDate(e.target.value)}
                disabled={only3mSelected}
                className={cn(
                  "flex h-9 w-full rounded-md border border-white/20 bg-zinc-900 px-3 py-1 text-sm text-white shadow-sm focus:outline-none focus:ring-1 focus:ring-blue-500",
                  only3mSelected && "opacity-50 cursor-not-allowed"
                )}
              />
            </div>
            <div className="space-y-2">
              <label htmlFor="rr-ratio" className="text-sm font-medium">Risk:Reward Ratio</label>
              <Input
                id="rr-ratio"
                type="text"
                value={riskReward}
                onChange={(e) => setRiskReward(e.target.value)}
              />
            </div>
          </div>
          {only3mSelected && (
            <p className="text-xs text-blue-400">
              Date range locked to last 7 days for 3m timeframe (Yahoo API limitation).
            </p>
          )}
          <div className="text-xs text-muted-foreground space-y-1">
            <p>Yahoo Finance data limits: <strong>3m</strong> = 7 days | <strong>5m, 15m, 1h</strong> = 60 days</p>
            {has3mSelected && !only3mSelected && (
              <p className="text-orange-400 font-medium">
                Note: 3m data will only include last 7 days. Other timeframes use selected date range.
              </p>
            )}
          </div>

          <Button onClick={runBacktest} disabled={loading} className="w-full sm:w-auto">
            <PlayCircle className={cn('h-4 w-4 mr-2', loading && 'animate-spin')} />
            {loading ? 'Running...' : 'Run Backtest'}
          </Button>
        </CardContent>
      </Card>

      {/* Quick Backtest */}
      <Card>
        <CardHeader>
          <CardTitle>Quick Backtest (30 Days)</CardTitle>
          <CardDescription>Run a quick backtest for a single symbol</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => runQuickBacktest('^NSEI', '5m')}
              disabled={loading}
            >
              NIFTY 5m
            </Button>
            <Button
              variant="outline"
              size="sm"
              onClick={() => runQuickBacktest('^NSEI', '15m')}
              disabled={loading}
            >
              NIFTY 15m
            </Button>
            <Button
              variant="outline"
              size="sm"
              onClick={() => runQuickBacktest('^NSEBANK', '5m')}
              disabled={loading}
            >
              BANK NIFTY 5m
            </Button>
            <Button
              variant="outline"
              size="sm"
              onClick={() => runQuickBacktest('^NSEBANK', '15m')}
              disabled={loading}
            >
              BANK NIFTY 15m
            </Button>
          </div>
        </CardContent>
      </Card>

      {/* Results */}
      {result && (
        <div className="space-y-6">
          {/* Summary Stats */}
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <Card>
              <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                <CardTitle className="text-sm font-medium">Total Trades</CardTitle>
                <BarChart3 className="h-4 w-4 text-muted-foreground" />
              </CardHeader>
              <CardContent>
                <div className="text-2xl font-bold">{result.total_trades}</div>
                <p className="text-xs text-muted-foreground">
                  {result.wins}W / {result.losses}L / {result.expired}E
                </p>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                <CardTitle className="text-sm font-medium">Win Rate</CardTitle>
                <Percent className="h-4 w-4 text-muted-foreground" />
              </CardHeader>
              <CardContent>
                <div className={cn(
                  'text-2xl font-bold',
                  (result.win_rate ?? 0) >= 0.5 ? 'text-green-500' : 'text-red-500'
                )}>
                  {((result.win_rate ?? 0) * 100).toFixed(1)}%
                </div>
                <p className="text-xs text-muted-foreground">
                  Target: 50%+
                </p>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                <CardTitle className="text-sm font-medium">Profit Factor</CardTitle>
                <Target className="h-4 w-4 text-muted-foreground" />
              </CardHeader>
              <CardContent>
                <div className={cn(
                  'text-2xl font-bold',
                  (result.profit_factor ?? 0) >= 1.5 ? 'text-green-500' :
                  (result.profit_factor ?? 0) >= 1 ? 'text-yellow-500' : 'text-red-500'
                )}>
                  {(result.profit_factor ?? 0).toFixed(2)}
                </div>
                <p className="text-xs text-muted-foreground">
                  Target: 1.5+
                </p>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                <CardTitle className="text-sm font-medium">Avg R-Multiple</CardTitle>
                <TrendingUp className="h-4 w-4 text-muted-foreground" />
              </CardHeader>
              <CardContent>
                <div className={cn(
                  'text-2xl font-bold',
                  (result.average_r_multiple ?? 0) > 0 ? 'text-green-500' : 'text-red-500'
                )}>
                  {(result.average_r_multiple ?? 0).toFixed(2)}R
                </div>
                <p className="text-xs text-muted-foreground">
                  Expectancy: {(result.expectancy_per_trade ?? 0).toFixed(2)}R/trade
                </p>
              </CardContent>
            </Card>
          </div>

          {/* Breakdown Tables */}
          <div className="grid gap-6 lg:grid-cols-2">
            {/* By Symbol */}
            {result.by_symbol && Object.keys(result.by_symbol).length > 0 && (
              <Card>
                <CardHeader>
                  <CardTitle>By Symbol</CardTitle>
                </CardHeader>
                <CardContent>
                  <table className="w-full text-sm">
                    <thead>
                      <tr className="text-left text-muted-foreground">
                        <th className="pb-2">Symbol</th>
                        <th className="pb-2">Trades</th>
                        <th className="pb-2">Win Rate</th>
                        <th className="pb-2">Avg R</th>
                      </tr>
                    </thead>
                    <tbody>
                      {Object.entries(result.by_symbol).map(([symbol, stats]) => (
                        <tr key={symbol} className="border-t">
                          <td className="py-2 font-medium">{symbol}</td>
                          <td className="py-2">{stats.total_trades}</td>
                          <td className={cn(
                            'py-2',
                            stats.win_rate >= 0.5 ? 'text-green-500' : 'text-red-500'
                          )}>
                            {(stats.win_rate * 100).toFixed(1)}%
                          </td>
                          <td className={cn(
                            'py-2',
                            (stats.avg_r_multiple || 0) > 0 ? 'text-green-500' : 'text-red-500'
                          )}>
                            {(stats.avg_r_multiple || 0).toFixed(2)}R
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </CardContent>
              </Card>
            )}

            {/* By Timeframe */}
            {result.by_timeframe && Object.keys(result.by_timeframe).length > 0 && (
              <Card>
                <CardHeader>
                  <CardTitle>By Timeframe</CardTitle>
                </CardHeader>
                <CardContent>
                  <table className="w-full text-sm">
                    <thead>
                      <tr className="text-left text-muted-foreground">
                        <th className="pb-2">Timeframe</th>
                        <th className="pb-2">Trades</th>
                        <th className="pb-2">Win Rate</th>
                        <th className="pb-2">Avg R</th>
                      </tr>
                    </thead>
                    <tbody>
                      {Object.entries(result.by_timeframe).map(([tf, stats]) => (
                        <tr key={tf} className="border-t">
                          <td className="py-2 font-medium">{tf}</td>
                          <td className="py-2">{stats.total_trades}</td>
                          <td className={cn(
                            'py-2',
                            stats.win_rate >= 0.5 ? 'text-green-500' : 'text-red-500'
                          )}>
                            {(stats.win_rate * 100).toFixed(1)}%
                          </td>
                          <td className={cn(
                            'py-2',
                            (stats.avg_r_multiple || 0) > 0 ? 'text-green-500' : 'text-red-500'
                          )}>
                            {(stats.avg_r_multiple || 0).toFixed(2)}R
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </CardContent>
              </Card>
            )}

            {/* By Quality Bucket */}
            {result.by_quality_bucket && Object.keys(result.by_quality_bucket).length > 0 && (
              <Card>
                <CardHeader>
                  <CardTitle>By Quality Score</CardTitle>
                  <CardDescription>Performance by pattern quality</CardDescription>
                </CardHeader>
                <CardContent>
                  <table className="w-full text-sm">
                    <thead>
                      <tr className="text-left text-muted-foreground">
                        <th className="pb-2">Quality</th>
                        <th className="pb-2">Trades</th>
                        <th className="pb-2">Wins</th>
                        <th className="pb-2">Win Rate</th>
                      </tr>
                    </thead>
                    <tbody>
                      {Object.entries(result.by_quality_bucket)
                        .sort((a, b) => b[0].localeCompare(a[0]))
                        .map(([bucket, stats]) => (
                          <tr key={bucket} className="border-t">
                            <td className="py-2 font-medium">{bucket}%</td>
                            <td className="py-2">{stats.total_trades}</td>
                            <td className="py-2">{stats.wins}</td>
                            <td className={cn(
                              'py-2',
                              stats.win_rate >= 0.5 ? 'text-green-500' : 'text-red-500'
                            )}>
                              {(stats.win_rate * 100).toFixed(1)}%
                            </td>
                          </tr>
                        ))}
                    </tbody>
                  </table>
                </CardContent>
              </Card>
            )}

            {/* By Pattern Type */}
            {result.by_pattern_type && Object.keys(result.by_pattern_type).length > 0 && (
              <Card>
                <CardHeader>
                  <CardTitle>By Pattern Type</CardTitle>
                </CardHeader>
                <CardContent>
                  <table className="w-full text-sm">
                    <thead>
                      <tr className="text-left text-muted-foreground">
                        <th className="pb-2">Type</th>
                        <th className="pb-2">Trades</th>
                        <th className="pb-2">Win Rate</th>
                        <th className="pb-2">Avg R</th>
                      </tr>
                    </thead>
                    <tbody>
                      {Object.entries(result.by_pattern_type).map(([type, stats]) => (
                        <tr key={type} className="border-t">
                          <td className="py-2">
                            <div className="flex items-center gap-2">
                              {type.includes('BULLISH') ? (
                                <TrendingUp className="h-4 w-4 text-green-500" />
                              ) : (
                                <TrendingDown className="h-4 w-4 text-red-500" />
                              )}
                              <span className="font-medium">{type}</span>
                            </div>
                          </td>
                          <td className="py-2">{stats.total_trades}</td>
                          <td className={cn(
                            'py-2',
                            stats.win_rate >= 0.5 ? 'text-green-500' : 'text-red-500'
                          )}>
                            {(stats.win_rate * 100).toFixed(1)}%
                          </td>
                          <td className={cn(
                            'py-2',
                            (stats.avg_r_multiple || 0) > 0 ? 'text-green-500' : 'text-red-500'
                          )}>
                            {(stats.avg_r_multiple || 0).toFixed(2)}R
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </CardContent>
              </Card>
            )}
          </div>

          {/* Meta Info */}
          <Card>
            <CardContent className="pt-4">
              <div className="flex items-center justify-between text-sm text-muted-foreground">
                <span>
                  <Clock className="h-4 w-4 inline mr-1" />
                  Run at: {formatDate(result.run_at)}
                </span>
                <span>Duration: {result.duration_ms}ms</span>
                <span>
                  Avg Entry: {result.avg_candles_to_entry?.toFixed(1) || 'N/A'} candles
                </span>
              </div>
            </CardContent>
          </Card>
        </div>
      )}
    </div>
  );
}
