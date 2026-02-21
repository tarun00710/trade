import { TrendingUp, TrendingDown, Target, ShieldAlert, DollarSign } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { TradeRecommendation } from '@/api/patterns';
import { formatPrice } from '@/lib/utils';

interface TradeCardProps {
  trade: TradeRecommendation;
  compact?: boolean;
}

export function TradeCard({ trade, compact = false }: TradeCardProps) {
  const isLong = trade.direction === 'LONG';

  if (compact) {
    return (
      <div className="p-3 bg-muted/50 rounded-lg space-y-2">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            {isLong ? (
              <TrendingUp className="h-4 w-4 text-green-500" />
            ) : (
              <TrendingDown className="h-4 w-4 text-red-500" />
            )}
            <Badge variant={isLong ? 'bullish' : 'bearish'}>{trade.direction}</Badge>
          </div>
          <span className="text-xs text-muted-foreground">
            R:R {trade.risk_reward_ratio.toFixed(1)}:1
          </span>
        </div>
        <div className="grid grid-cols-3 gap-2 text-sm">
          <div>
            <span className="text-muted-foreground">Entry</span>
            <p className="font-mono font-medium">{formatPrice(trade.entry)}</p>
          </div>
          <div>
            <span className="text-muted-foreground">SL</span>
            <p className="font-mono font-medium text-red-500">{formatPrice(trade.stop_loss)}</p>
          </div>
          <div>
            <span className="text-muted-foreground">Target</span>
            <p className="font-mono font-medium text-green-500">{formatPrice(trade.target)}</p>
          </div>
        </div>
      </div>
    );
  }

  return (
    <Card>
      <CardHeader className="pb-3">
        <div className="flex items-center justify-between">
          <CardTitle className="text-base flex items-center gap-2">
            {isLong ? (
              <TrendingUp className="h-5 w-5 text-green-500" />
            ) : (
              <TrendingDown className="h-5 w-5 text-red-500" />
            )}
            Trade Recommendation
          </CardTitle>
          <Badge variant={isLong ? 'bullish' : 'bearish'} className="text-sm">
            {trade.direction}
          </Badge>
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="grid grid-cols-3 gap-4">
          <div className="space-y-1">
            <div className="flex items-center gap-1 text-xs text-muted-foreground">
              <DollarSign className="h-3 w-3" />
              Entry Price
            </div>
            <p className="text-lg font-mono font-semibold">{formatPrice(trade.entry)}</p>
          </div>
          <div className="space-y-1">
            <div className="flex items-center gap-1 text-xs text-muted-foreground">
              <ShieldAlert className="h-3 w-3 text-red-500" />
              Stop Loss
            </div>
            <p className="text-lg font-mono font-semibold text-red-500">
              {formatPrice(trade.stop_loss)}
            </p>
          </div>
          <div className="space-y-1">
            <div className="flex items-center gap-1 text-xs text-muted-foreground">
              <Target className="h-3 w-3 text-green-500" />
              Target
            </div>
            <p className="text-lg font-mono font-semibold text-green-500">
              {formatPrice(trade.target)}
            </p>
          </div>
        </div>

        <div className="pt-2 border-t">
          <div className="grid grid-cols-3 gap-4 text-sm">
            <div>
              <span className="text-muted-foreground">Risk</span>
              <p className="font-medium text-red-500">
                {formatPrice(trade.risk_amount)}
              </p>
            </div>
            <div>
              <span className="text-muted-foreground">Reward</span>
              <p className="font-medium text-green-500">
                {formatPrice(trade.reward_amount)}
              </p>
            </div>
            <div>
              <span className="text-muted-foreground">R:R Ratio</span>
              <p className="font-medium">
                1:{trade.risk_reward_ratio.toFixed(1)}
              </p>
            </div>
          </div>
        </div>

        <div className="pt-2 border-t text-xs text-muted-foreground">
          <p>Gap Range: {formatPrice(trade.gap_low)} - {formatPrice(trade.gap_high)}</p>
        </div>
      </CardContent>
    </Card>
  );
}
