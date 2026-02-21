import { useState, useEffect } from 'react';
import { Search, Filter, X, ChevronLeft, ChevronRight } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Input } from '@/components/ui/input';
import { PatternCard } from '@/components/patterns/PatternCard';
import { patternApi } from '@/api/patterns';
import {
  DetectedPattern,
  PatternFilter,
  TIMEFRAMES,
  PATTERN_NAMES,
  Timeframe,
  PatternType,
} from '@/types/pattern.types';
import { toast } from 'sonner';

const PAGE_SIZE = 20;

export function History() {
  const [patterns, setPatterns] = useState<DetectedPattern[]>([]);
  const [loading, setLoading] = useState(true);
  const [totalCount, setTotalCount] = useState(0);
  const [page, setPage] = useState(0);

  // Filters
  const [searchSymbol, setSearchSymbol] = useState('');
  const [selectedTimeframe, setSelectedTimeframe] = useState<Timeframe | ''>('');
  const [selectedType, setSelectedType] = useState<PatternType | ''>('');
  const [showFilled, setShowFilled] = useState<boolean | null>(null);
  const [showFilters, setShowFilters] = useState(false);

  // Fetch patterns
  const fetchPatterns = async () => {
    setLoading(true);
    try {
      const filter: PatternFilter = {
        limit: PAGE_SIZE,
        offset: page * PAGE_SIZE,
      };

      if (searchSymbol) {
        filter.symbol = searchSymbol.toUpperCase();
        if (!filter.symbol.includes('.')) {
          filter.symbol += '.NS';
        }
      }
      if (selectedTimeframe) filter.timeframe = selectedTimeframe;
      if (selectedType) filter.pattern_type = selectedType;
      if (showFilled !== null) filter.is_filled = showFilled;

      const response = await patternApi.getPatterns(filter);
      setPatterns(response.patterns);
      setTotalCount(response.count);
    } catch {
      toast.error('Failed to fetch patterns');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchPatterns();
  }, [page, searchSymbol, selectedTimeframe, selectedType, showFilled]);

  // Reset to first page when filters change
  useEffect(() => {
    setPage(0);
  }, [searchSymbol, selectedTimeframe, selectedType, showFilled]);

  const clearFilters = () => {
    setSearchSymbol('');
    setSelectedTimeframe('');
    setSelectedType('');
    setShowFilled(null);
    setPage(0);
  };

  const hasFilters = searchSymbol || selectedTimeframe || selectedType || showFilled !== null;
  const totalPages = Math.ceil(totalCount / PAGE_SIZE);

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold">Pattern History</h1>
          <p className="text-muted-foreground">
            Browse all detected FVG and IFVG patterns
          </p>
        </div>
        <Button
          variant="outline"
          onClick={() => setShowFilters(!showFilters)}
          className="gap-2"
        >
          <Filter className="h-4 w-4" />
          Filters
          {hasFilters && (
            <Badge variant="secondary" className="ml-1">
              Active
            </Badge>
          )}
        </Button>
      </div>

      {/* Filters */}
      {showFilters && (
        <Card>
          <CardHeader className="pb-3">
            <div className="flex items-center justify-between">
              <CardTitle className="text-lg">Filters</CardTitle>
              {hasFilters && (
                <Button variant="ghost" size="sm" onClick={clearFilters}>
                  <X className="h-4 w-4 mr-1" />
                  Clear all
                </Button>
              )}
            </div>
          </CardHeader>
          <CardContent>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              {/* Symbol search */}
              <div className="space-y-2">
                <label className="text-sm font-medium">Symbol</label>
                <div className="relative">
                  <Search className="absolute left-2 top-2.5 h-4 w-4 text-muted-foreground" />
                  <Input
                    placeholder="e.g., RELIANCE"
                    value={searchSymbol}
                    onChange={(e) => setSearchSymbol(e.target.value)}
                    className="pl-8"
                  />
                </div>
              </div>

              {/* Timeframe */}
              <div className="space-y-2">
                <label className="text-sm font-medium">Timeframe</label>
                <select
                  value={selectedTimeframe}
                  onChange={(e) => setSelectedTimeframe(e.target.value as Timeframe | '')}
                  className="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-sm"
                >
                  <option value="">All timeframes</option>
                  {TIMEFRAMES.map((tf) => (
                    <option key={tf} value={tf}>{tf}</option>
                  ))}
                </select>
              </div>

              {/* Pattern type */}
              <div className="space-y-2">
                <label className="text-sm font-medium">Pattern Type</label>
                <select
                  value={selectedType}
                  onChange={(e) => setSelectedType(e.target.value as PatternType | '')}
                  className="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-sm"
                >
                  <option value="">All types</option>
                  {Object.entries(PATTERN_NAMES).map(([key, name]) => (
                    <option key={key} value={key}>{name}</option>
                  ))}
                </select>
              </div>

              {/* Status */}
              <div className="space-y-2">
                <label className="text-sm font-medium">Status</label>
                <select
                  value={showFilled === null ? '' : showFilled.toString()}
                  onChange={(e) => {
                    const val = e.target.value;
                    setShowFilled(val === '' ? null : val === 'true');
                  }}
                  className="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-sm"
                >
                  <option value="">All</option>
                  <option value="false">Active (unfilled)</option>
                  <option value="true">Filled (IFVG)</option>
                </select>
              </div>
            </div>
          </CardContent>
        </Card>
      )}

      {/* Results count */}
      <div className="flex items-center justify-between text-sm text-muted-foreground">
        <span>
          Showing {patterns.length} of {totalCount} patterns
        </span>
        {totalPages > 1 && (
          <span>
            Page {page + 1} of {totalPages}
          </span>
        )}
      </div>

      {/* Patterns list */}
      {loading ? (
        <div className="flex items-center justify-center py-12">
          <div className="spinner h-8 w-8" />
        </div>
      ) : patterns.length === 0 ? (
        <Card>
          <CardContent className="py-12 text-center text-muted-foreground">
            <p className="text-lg font-medium">No patterns found</p>
            <p className="text-sm mt-1">
              {hasFilters ? 'Try adjusting your filters' : 'Patterns will appear here when detected'}
            </p>
          </CardContent>
        </Card>
      ) : (
        <div className="space-y-3">
          {patterns.map((pattern) => (
            <PatternCard key={pattern.id} pattern={pattern} />
          ))}
        </div>
      )}

      {/* Pagination */}
      {totalPages > 1 && (
        <div className="flex items-center justify-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => setPage(p => Math.max(0, p - 1))}
            disabled={page === 0}
          >
            <ChevronLeft className="h-4 w-4" />
            Previous
          </Button>
          <div className="flex items-center gap-1">
            {Array.from({ length: Math.min(5, totalPages) }, (_, i) => {
              const pageNum = page < 2 ? i : page > totalPages - 3 ? totalPages - 5 + i : page - 2 + i;
              if (pageNum < 0 || pageNum >= totalPages) return null;
              return (
                <Button
                  key={pageNum}
                  variant={pageNum === page ? 'default' : 'outline'}
                  size="sm"
                  className="w-9"
                  onClick={() => setPage(pageNum)}
                >
                  {pageNum + 1}
                </Button>
              );
            })}
          </div>
          <Button
            variant="outline"
            size="sm"
            onClick={() => setPage(p => Math.min(totalPages - 1, p + 1))}
            disabled={page >= totalPages - 1}
          >
            Next
            <ChevronRight className="h-4 w-4" />
          </Button>
        </div>
      )}
    </div>
  );
}
