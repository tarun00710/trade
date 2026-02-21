// React hooks (useEffect removed - was unused)
import { RefreshCw, TrendingUp, TrendingDown, Activity, Clock } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { PatternCard } from '@/components/patterns/PatternCard';
import { usePatternStore } from '@/store/patternStore';
import { useConfigStore } from '@/store/configStore';
import { useAlertStore } from '@/store/alertStore';
import { patternApi, configApi } from '@/api/patterns';
import { formatSymbol, PATTERN_NAMES } from '@/types/pattern.types';
import { formatDateTime } from '@/lib/utils';
import { toast } from 'sonner';

export function Dashboard() {
  const { activePatterns, stats, loading, setActivePatterns, setStats, setLoading } = usePatternStore();
  const { systemStatus, isConnected } = useConfigStore();
  const { alerts } = useAlertStore();

  const refreshData = async () => {
    setLoading(true);
    try {
      const [patternsRes, statsRes] = await Promise.all([
        patternApi.getActivePatterns(),
        patternApi.getStats(),
      ]);
      setActivePatterns(patternsRes.patterns);
      setStats(statsRes);
      toast.success('Data refreshed');
    } catch {
      toast.error('Failed to refresh data');
    } finally {
      setLoading(false);
    }
  };

  const triggerAnalysis = async () => {
    try {
      await configApi.runNow();
      toast.success('Analysis triggered - checking for patterns...');
      // Refresh data after a short delay
      setTimeout(refreshData, 3000);
    } catch {
      toast.error('Failed to trigger analysis');
    }
  };

  // Group active patterns by symbol
  const patternsBySymbol = activePatterns.reduce((acc, pattern) => {
    const symbol = pattern.symbol;
    if (!acc[symbol]) {
      acc[symbol] = [];
    }
    acc[symbol].push(pattern);
    return acc;
  }, {} as Record<string, typeof activePatterns>);

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold">Dashboard</h1>
          <p className="text-muted-foreground">
            Monitor FVG patterns across your watchlist
          </p>
        </div>
        <div className="flex gap-2">
          <Button variant="outline" size="sm" onClick={refreshData} disabled={loading}>
            <RefreshCw className={`h-4 w-4 mr-2 ${loading ? 'animate-spin' : ''}`} />
            Refresh
          </Button>
          <Button size="sm" onClick={triggerAnalysis}>
            <Activity className="h-4 w-4 mr-2" />
            Run Now
          </Button>
        </div>
      </div>

      {/* Stats Grid */}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">Active Patterns</CardTitle>
            <Activity className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{stats?.active_patterns || 0}</div>
            <p className="text-xs text-muted-foreground">
              Unfilled FVG gaps
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">Bullish FVGs</CardTitle>
            <TrendingUp className="h-4 w-4 text-green-500" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-green-500">
              {stats?.by_type?.['BULLISH_FVG'] || 0}
            </div>
            <p className="text-xs text-muted-foreground">
              Total bullish patterns
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">Bearish FVGs</CardTitle>
            <TrendingDown className="h-4 w-4 text-red-500" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-red-500">
              {stats?.by_type?.['BEARISH_FVG'] || 0}
            </div>
            <p className="text-xs text-muted-foreground">
              Total bearish patterns
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">Fill Rate</CardTitle>
            <Clock className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">
              {stats?.fill_rate?.toFixed(1) || 0}%
            </div>
            <p className="text-xs text-muted-foreground">
              Patterns that got filled
            </p>
          </CardContent>
        </Card>
      </div>

      {/* System Status */}
      <Card>
        <CardHeader className="pb-3">
          <div className="flex items-center justify-between">
            <CardTitle className="text-lg">System Status</CardTitle>
            <Badge variant={isConnected ? 'default' : 'destructive'}>
              {isConnected ? 'Online' : 'Offline'}
            </Badge>
          </div>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4 text-sm">
            <div>
              <span className="text-muted-foreground">Market: </span>
              <Badge variant={systemStatus?.market_open ? 'bullish' : 'secondary'}>
                {systemStatus?.market_open ? 'Open' : 'Closed'}
              </Badge>
            </div>
            <div>
              <span className="text-muted-foreground">Provider: </span>
              <span className="font-medium capitalize">{systemStatus?.provider || 'yahoo'}</span>
            </div>
            <div>
              <span className="text-muted-foreground">Telegram: </span>
              <Badge variant={systemStatus?.telegram_enabled ? 'bullish' : 'secondary'}>
                {systemStatus?.telegram_enabled ? 'Enabled' : 'Disabled'}
              </Badge>
            </div>
            <div>
              <span className="text-muted-foreground">Scheduler: </span>
              <Badge variant={systemStatus?.scheduler?.running ? 'bullish' : 'secondary'}>
                {systemStatus?.scheduler?.running ? 'Running' : 'Stopped'}
              </Badge>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Active Patterns */}
      <div className="grid gap-6 lg:grid-cols-2">
        {/* Patterns by Symbol */}
        <Card>
          <CardHeader>
            <CardTitle>Active Patterns by Symbol</CardTitle>
            <CardDescription>
              {activePatterns.length} active pattern{activePatterns.length !== 1 ? 's' : ''} detected
            </CardDescription>
          </CardHeader>
          <CardContent>
            {activePatterns.length === 0 ? (
              <div className="text-center py-8 text-muted-foreground">
                <Activity className="h-12 w-12 mx-auto mb-4 opacity-50" />
                <p>No active patterns detected</p>
                <p className="text-sm">Patterns will appear here when detected</p>
              </div>
            ) : (
              <div className="space-y-4">
                {Object.entries(patternsBySymbol).map(([symbol, patterns]) => (
                  <div key={symbol} className="space-y-2">
                    <div className="flex items-center gap-2">
                      <span className="font-semibold">{formatSymbol(symbol)}</span>
                      <Badge variant="secondary">{patterns.length}</Badge>
                    </div>
                    <div className="space-y-2 pl-4">
                      {patterns.map((pattern) => (
                        <PatternCard key={pattern.id} pattern={pattern} compact />
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </CardContent>
        </Card>

        {/* Recent Alerts */}
        <Card>
          <CardHeader>
            <CardTitle>Recent Alerts</CardTitle>
            <CardDescription>
              Latest pattern detections
            </CardDescription>
          </CardHeader>
          <CardContent>
            {alerts.length === 0 ? (
              <div className="text-center py-8 text-muted-foreground">
                <Clock className="h-12 w-12 mx-auto mb-4 opacity-50" />
                <p>No alerts yet</p>
                <p className="text-sm">You'll see pattern alerts here</p>
              </div>
            ) : (
              <div className="space-y-3">
                {alerts.slice(0, 5).map((alert) => (
                  <div
                    key={alert.id}
                    className="flex items-center gap-3 p-2 rounded-lg bg-muted/50"
                  >
                    <span className="text-xl">
                      {alert.pattern.pattern_type.includes('BULLISH') ? '🟢' : '🔴'}
                    </span>
                    <div className="flex-1">
                      <div className="flex items-center gap-2">
                        <span className="font-medium">
                          {formatSymbol(alert.pattern.symbol)}
                        </span>
                        <Badge variant="secondary">{alert.pattern.timeframe}</Badge>
                      </div>
                      <p className="text-xs text-muted-foreground">
                        {PATTERN_NAMES[alert.pattern.pattern_type]} • {formatDateTime(alert.timestamp)}
                      </p>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
