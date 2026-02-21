import { useState } from 'react';
import { Plus, Trash2, Search, Check, RefreshCw } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Input } from '@/components/ui/input';
import { useConfigStore } from '@/store/configStore';
import { symbolApi } from '@/api/patterns';
import { TIMEFRAMES, formatSymbol, getExchange } from '@/types/pattern.types';
import { toast } from 'sonner';

export function Configuration() {
  const { symbols, timeframes, setSymbols, addSymbol, removeSymbol, toggleTimeframe } = useConfigStore();

  const [newSymbol, setNewSymbol] = useState('');
  const [validating, setValidating] = useState(false);
  const [adding, setAdding] = useState(false);
  const [removingSymbol, setRemovingSymbol] = useState<string | null>(null);

  // Add new symbol
  const handleAddSymbol = async () => {
    if (!newSymbol.trim()) return;

    setValidating(true);
    try {
      // First validate the symbol
      const result = await symbolApi.validateSymbol(newSymbol.trim());

      if (!result.valid) {
        toast.error('Invalid symbol');
        return;
      }

      setAdding(true);
      const addedSymbol = await symbolApi.addSymbol(newSymbol.trim());
      addSymbol(addedSymbol);
      setNewSymbol('');
      toast.success(`Added ${formatSymbol(addedSymbol.symbol)} to watchlist`);
    } catch (error: unknown) {
      const message = error instanceof Error ? error.message : 'Failed to add symbol';
      toast.error(message);
    } finally {
      setValidating(false);
      setAdding(false);
    }
  };

  // Remove symbol
  const handleRemoveSymbol = async (symbol: string) => {
    setRemovingSymbol(symbol);
    try {
      await symbolApi.removeSymbol(symbol);
      removeSymbol(symbol);
      toast.success(`Removed ${formatSymbol(symbol)} from watchlist`);
    } catch {
      toast.error('Failed to remove symbol');
    } finally {
      setRemovingSymbol(null);
    }
  };

  // Refresh watchlist from server
  const refreshWatchlist = async () => {
    try {
      const response = await symbolApi.getWatchlist();
      setSymbols(response.symbols);
      toast.success('Watchlist refreshed');
    } catch {
      toast.error('Failed to refresh watchlist');
    }
  };

  return (
    <div className="space-y-6">
      {/* Header */}
      <div>
        <h1 className="text-2xl font-bold">Configuration</h1>
        <p className="text-muted-foreground">
          Manage your watchlist and timeframes
        </p>
      </div>

      {/* Symbols */}
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle>Watchlist</CardTitle>
              <CardDescription>
                Add or remove symbols to monitor for FVG patterns
              </CardDescription>
            </div>
            <Button variant="outline" size="sm" onClick={refreshWatchlist}>
              <RefreshCw className="h-4 w-4 mr-2" />
              Refresh
            </Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          {/* Add symbol form */}
          <div className="flex gap-2">
            <div className="relative flex-1">
              <Search className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder="Enter symbol (e.g., RELIANCE, TCS)"
                value={newSymbol}
                onChange={(e) => setNewSymbol(e.target.value.toUpperCase())}
                onKeyDown={(e) => e.key === 'Enter' && handleAddSymbol()}
                className="pl-9"
              />
            </div>
            <Button
              onClick={handleAddSymbol}
              disabled={!newSymbol.trim() || validating || adding}
            >
              {validating ? (
                <RefreshCw className="h-4 w-4 animate-spin" />
              ) : (
                <>
                  <Plus className="h-4 w-4 mr-2" />
                  Add
                </>
              )}
            </Button>
          </div>

          <p className="text-xs text-muted-foreground">
            Enter NSE/BSE symbol without exchange suffix. Symbols will be validated before adding.
          </p>

          {/* Symbols list */}
          <div className="border rounded-lg divide-y">
            {symbols.length === 0 ? (
              <div className="p-4 text-center text-muted-foreground">
                No symbols in watchlist. Add some above.
              </div>
            ) : (
              symbols.map((item) => (
                <div
                  key={item.symbol}
                  className="flex items-center justify-between p-3 hover:bg-muted/50"
                >
                  <div className="flex items-center gap-3">
                    <div>
                      <span className="font-medium">
                        {formatSymbol(item.symbol)}
                      </span>
                      <div className="flex items-center gap-2 mt-0.5">
                        <Badge variant="secondary" className="text-xs">
                          {getExchange(item.symbol)}
                        </Badge>
                        {item.company_name && (
                          <span className="text-xs text-muted-foreground">
                            {item.company_name}
                          </span>
                        )}
                      </div>
                    </div>
                  </div>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => handleRemoveSymbol(item.symbol)}
                    disabled={removingSymbol === item.symbol}
                    className="text-destructive hover:text-destructive"
                  >
                    {removingSymbol === item.symbol ? (
                      <RefreshCw className="h-4 w-4 animate-spin" />
                    ) : (
                      <Trash2 className="h-4 w-4" />
                    )}
                  </Button>
                </div>
              ))
            )}
          </div>
        </CardContent>
      </Card>

      {/* Timeframes */}
      <Card>
        <CardHeader>
          <CardTitle>Timeframes</CardTitle>
          <CardDescription>
            Select which timeframes to monitor for patterns
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="flex flex-wrap gap-2">
            {TIMEFRAMES.map((tf) => {
              const isActive = timeframes.includes(tf);
              return (
                <Button
                  key={tf}
                  variant={isActive ? 'default' : 'outline'}
                  size="sm"
                  onClick={() => toggleTimeframe(tf)}
                  className="gap-2"
                >
                  {isActive && <Check className="h-3 w-3" />}
                  {tf}
                </Button>
              );
            })}
          </div>
          <p className="text-xs text-muted-foreground mt-3">
            Note: Timeframe changes require restarting the backend to take effect.
          </p>
        </CardContent>
      </Card>

      {/* Pattern Settings */}
      <Card>
        <CardHeader>
          <CardTitle>Pattern Settings</CardTitle>
          <CardDescription>
            Configure pattern detection parameters
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center justify-between">
            <div>
              <p className="font-medium">FVG Detection</p>
              <p className="text-sm text-muted-foreground">
                Detect Fair Value Gap patterns
              </p>
            </div>
            <Badge variant="bullish">Enabled</Badge>
          </div>

          <div className="flex items-center justify-between">
            <div>
              <p className="font-medium">IFVG Detection</p>
              <p className="text-sm text-muted-foreground">
                Track when FVG gaps get filled
              </p>
            </div>
            <Badge variant="bullish">Enabled</Badge>
          </div>

          <div className="flex items-center justify-between">
            <div>
              <p className="font-medium">Minimum Gap Size</p>
              <p className="text-sm text-muted-foreground">
                Minimum gap size as percentage of price
              </p>
            </div>
            <span className="font-mono text-sm">0.1%</span>
          </div>

          <p className="text-xs text-muted-foreground">
            Pattern settings are configured in the backend config.yaml file.
          </p>
        </CardContent>
      </Card>
    </div>
  );
}
