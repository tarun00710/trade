import { create } from 'zustand';
import { DetectedPattern, PatternFilter, PatternStats } from '@/types/pattern.types';

interface PatternState {
  patterns: DetectedPattern[];
  activePatterns: DetectedPattern[];
  selectedPattern: DetectedPattern | null;
  stats: PatternStats | null;
  loading: boolean;
  error: string | null;
  filter: PatternFilter;

  // Actions
  setPatterns: (patterns: DetectedPattern[]) => void;
  setActivePatterns: (patterns: DetectedPattern[]) => void;
  addPattern: (pattern: DetectedPattern) => void;
  updatePattern: (id: string, updates: Partial<DetectedPattern>) => void;
  removePattern: (id: string) => void;
  setSelectedPattern: (pattern: DetectedPattern | null) => void;
  setStats: (stats: PatternStats) => void;
  setLoading: (loading: boolean) => void;
  setError: (error: string | null) => void;
  setFilter: (filter: Partial<PatternFilter>) => void;
  clearFilter: () => void;

  // Selectors
  getPatternsBySymbol: (symbol: string) => DetectedPattern[];
  getPatternsByTimeframe: (timeframe: string) => DetectedPattern[];
}

export const usePatternStore = create<PatternState>((set, get) => ({
  patterns: [],
  activePatterns: [],
  selectedPattern: null,
  stats: null,
  loading: false,
  error: null,
  filter: { limit: 50, offset: 0 },

  setPatterns: (patterns) => set({ patterns }),

  setActivePatterns: (patterns) => set({ activePatterns: patterns }),

  addPattern: (pattern) => set((state) => {
    // Check if pattern already exists
    const exists = state.patterns.some(p => p.id === pattern.id);
    if (exists) {
      return state;
    }

    return {
      patterns: [pattern, ...state.patterns],
      activePatterns: pattern.is_filled
        ? state.activePatterns
        : [pattern, ...state.activePatterns],
    };
  }),

  updatePattern: (id, updates) => set((state) => ({
    patterns: state.patterns.map(p =>
      p.id === id ? { ...p, ...updates } : p
    ),
    activePatterns: state.activePatterns.map(p =>
      p.id === id ? { ...p, ...updates } : p
    ).filter(p => !p.is_filled),
    selectedPattern: state.selectedPattern?.id === id
      ? { ...state.selectedPattern, ...updates }
      : state.selectedPattern,
  })),

  removePattern: (id) => set((state) => ({
    patterns: state.patterns.filter(p => p.id !== id),
    activePatterns: state.activePatterns.filter(p => p.id !== id),
    selectedPattern: state.selectedPattern?.id === id ? null : state.selectedPattern,
  })),

  setSelectedPattern: (pattern) => set({ selectedPattern: pattern }),

  setStats: (stats) => set({ stats }),

  setLoading: (loading) => set({ loading }),

  setError: (error) => set({ error }),

  setFilter: (filter) => set((state) => ({
    filter: { ...state.filter, ...filter },
  })),

  clearFilter: () => set({ filter: { limit: 50, offset: 0 } }),

  getPatternsBySymbol: (symbol) => {
    return get().patterns.filter(p => p.symbol === symbol);
  },

  getPatternsByTimeframe: (timeframe) => {
    return get().patterns.filter(p => p.timeframe === timeframe);
  },
}));
