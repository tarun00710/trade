import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { Timeframe, WatchlistItem, SystemStatus } from '@/types/pattern.types';

interface ConfigState {
  // Watchlist
  symbols: WatchlistItem[];

  // Active timeframes
  timeframes: Timeframe[];

  // System status
  systemStatus: SystemStatus | null;

  // Connection status
  isConnected: boolean;
  lastConnectedAt: string | null;

  // Actions
  setSymbols: (symbols: WatchlistItem[]) => void;
  addSymbol: (symbol: WatchlistItem) => void;
  removeSymbol: (symbol: string) => void;
  setTimeframes: (timeframes: Timeframe[]) => void;
  toggleTimeframe: (timeframe: Timeframe) => void;
  setSystemStatus: (status: SystemStatus) => void;
  setConnected: (connected: boolean) => void;
}

export const useConfigStore = create<ConfigState>()(
  persist(
    (set, get) => ({
      symbols: [],
      timeframes: ['5m', '15m', '1h', '1D'],
      systemStatus: null,
      isConnected: false,
      lastConnectedAt: null,

      setSymbols: (symbols) => set({ symbols }),

      addSymbol: (symbol) => set((state) => {
        // Check if already exists
        if (state.symbols.some(s => s.symbol === symbol.symbol)) {
          return state;
        }
        return { symbols: [...state.symbols, symbol] };
      }),

      removeSymbol: (symbol) => set((state) => ({
        symbols: state.symbols.filter(s => s.symbol !== symbol),
      })),

      setTimeframes: (timeframes) => set({ timeframes }),

      toggleTimeframe: (timeframe) => set((state) => {
        const exists = state.timeframes.includes(timeframe);
        if (exists) {
          // Don't allow removing last timeframe
          if (state.timeframes.length === 1) return state;
          return { timeframes: state.timeframes.filter(t => t !== timeframe) };
        }
        return { timeframes: [...state.timeframes, timeframe] };
      }),

      setSystemStatus: (status) => set({ systemStatus: status }),

      setConnected: (connected) => set({
        isConnected: connected,
        lastConnectedAt: connected ? new Date().toISOString() : get().lastConnectedAt,
      }),
    }),
    {
      name: 'trading-config-storage',
      partialize: (state) => ({
        timeframes: state.timeframes,
      }),
    }
  )
);
