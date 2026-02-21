import { Badge } from '@/components/ui/badge';
import { cn } from '@/lib/utils';

interface QualityBadgeProps {
  score: number;
  showScore?: boolean;
  size?: 'sm' | 'md';
}

export function QualityBadge({ score, showScore = true, size = 'sm' }: QualityBadgeProps) {
  const getQualityInfo = (s: number) => {
    if (s >= 75) {
      return { label: 'High', color: 'bg-green-500/20 text-green-500 border-green-500/30' };
    }
    if (s >= 50) {
      return { label: 'Medium', color: 'bg-yellow-500/20 text-yellow-500 border-yellow-500/30' };
    }
    if (s >= 25) {
      return { label: 'Low', color: 'bg-orange-500/20 text-orange-500 border-orange-500/30' };
    }
    return { label: 'Very Low', color: 'bg-red-500/20 text-red-500 border-red-500/30' };
  };

  const { label, color } = getQualityInfo(score);

  return (
    <Badge
      variant="outline"
      className={cn(
        color,
        size === 'sm' ? 'text-xs px-1.5 py-0' : 'text-sm px-2 py-0.5'
      )}
    >
      {showScore ? `${score.toFixed(0)}% ${label}` : label}
    </Badge>
  );
}

interface QualityProgressProps {
  score: number;
  showLabel?: boolean;
}

export function QualityProgress({ score, showLabel = true }: QualityProgressProps) {
  const getColor = (s: number) => {
    if (s >= 75) return 'bg-green-500';
    if (s >= 50) return 'bg-yellow-500';
    if (s >= 25) return 'bg-orange-500';
    return 'bg-red-500';
  };

  return (
    <div className="space-y-1">
      {showLabel && (
        <div className="flex justify-between text-xs">
          <span className="text-muted-foreground">Quality Score</span>
          <span className="font-medium">{score.toFixed(0)}%</span>
        </div>
      )}
      <div className="h-2 w-full bg-muted rounded-full overflow-hidden">
        <div
          className={cn('h-full rounded-full transition-all', getColor(score))}
          style={{ width: `${Math.min(100, Math.max(0, score))}%` }}
        />
      </div>
    </div>
  );
}
