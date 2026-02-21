import { DetectedPattern, formatSymbol, getPatternEmoji, PATTERN_NAMES, isPatternBullish } from '@/types/pattern.types';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { formatPrice, formatTime, timeAgo } from '@/lib/utils';
import { cn } from '@/lib/utils';

interface PatternCardProps {
  pattern: DetectedPattern;
  onClick?: () => void;
  compact?: boolean;
}

export function PatternCard({ pattern, onClick, compact = false }: PatternCardProps) {
  const isBullish = isPatternBullish(pattern.pattern_type);

  return (
    <Card
      className={cn(
        'pattern-card cursor-pointer hover:border-primary/50',
        compact ? 'p-2' : ''
      )}
      onClick={onClick}
    >
      <CardContent className={compact ? 'p-2' : 'p-4'}>
        <div className="flex items-start gap-3">
          {/* Pattern emoji */}
          <span className="text-2xl">{getPatternEmoji(pattern.pattern_type)}</span>

          {/* Pattern info */}
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <span className="font-semibold">{formatSymbol(pattern.symbol)}</span>
              <Badge variant="secondary">{pattern.timeframe}</Badge>
              <Badge variant={isBullish ? 'bullish' : 'bearish'}>
                {PATTERN_NAMES[pattern.pattern_type]}
              </Badge>
              {pattern.is_filled && (
                <Badge variant="filled">Filled</Badge>
              )}
            </div>

            {!compact && (
              <>
                {/* Gap info */}
                <div className="mt-2 grid grid-cols-2 gap-2 text-sm">
                  <div>
                    <span className="text-muted-foreground">Gap High: </span>
                    <span className="font-mono">{formatPrice(pattern.gap_high)}</span>
                  </div>
                  <div>
                    <span className="text-muted-foreground">Gap Low: </span>
                    <span className="font-mono">{formatPrice(pattern.gap_low)}</span>
                  </div>
                  <div>
                    <span className="text-muted-foreground">Gap Size: </span>
                    <span className="font-mono">{formatPrice(pattern.gap_size)}</span>
                  </div>
                  <div>
                    <span className="text-muted-foreground">Gap %: </span>
                    <span className="font-mono">{pattern.gap_percentage.toFixed(2)}%</span>
                  </div>
                </div>
              </>
            )}

            {/* Time info */}
            <div className="mt-2 flex items-center gap-2 text-xs text-muted-foreground">
              <span>{formatTime(pattern.detected_at)}</span>
              <span>•</span>
              <span>{timeAgo(pattern.detected_at)}</span>
            </div>
          </div>
        </div>
      </CardContent>
    </Card>
  );
}
