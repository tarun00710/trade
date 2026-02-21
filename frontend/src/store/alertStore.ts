import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { DetectedPattern, PatternAlert } from '@/types/pattern.types';

interface AlertState {
  alerts: PatternAlert[];
  unreadCount: number;
  soundEnabled: boolean;
  browserNotificationsEnabled: boolean;

  // Actions
  addAlert: (pattern: DetectedPattern) => void;
  markAsRead: (id: string) => void;
  markAllAsRead: () => void;
  clearAlerts: () => void;
  removeAlert: (id: string) => void;
  setSoundEnabled: (enabled: boolean) => void;
  setBrowserNotificationsEnabled: (enabled: boolean) => void;
}

export const useAlertStore = create<AlertState>()(
  persist(
    (set, get) => ({
      alerts: [],
      unreadCount: 0,
      soundEnabled: true,
      browserNotificationsEnabled: false,

      addAlert: (pattern) => {
        const newAlert: PatternAlert = {
          id: `alert-${pattern.id}-${Date.now()}`,
          pattern,
          timestamp: new Date().toISOString(),
          read: false,
        };

        set((state) => ({
          alerts: [newAlert, ...state.alerts].slice(0, 100), // Keep last 100 alerts
          unreadCount: state.unreadCount + 1,
        }));

        // Play sound if enabled
        if (get().soundEnabled) {
          playAlertSound();
        }

        // Show browser notification if enabled
        if (get().browserNotificationsEnabled) {
          showBrowserNotification(pattern);
        }
      },

      markAsRead: (id) => set((state) => {
        const alert = state.alerts.find(a => a.id === id);
        if (!alert || alert.read) return state;

        return {
          alerts: state.alerts.map(a =>
            a.id === id ? { ...a, read: true } : a
          ),
          unreadCount: Math.max(0, state.unreadCount - 1),
        };
      }),

      markAllAsRead: () => set((state) => ({
        alerts: state.alerts.map(a => ({ ...a, read: true })),
        unreadCount: 0,
      })),

      clearAlerts: () => set({ alerts: [], unreadCount: 0 }),

      removeAlert: (id) => set((state) => {
        const alert = state.alerts.find(a => a.id === id);
        return {
          alerts: state.alerts.filter(a => a.id !== id),
          unreadCount: alert && !alert.read
            ? Math.max(0, state.unreadCount - 1)
            : state.unreadCount,
        };
      }),

      setSoundEnabled: (enabled) => set({ soundEnabled: enabled }),

      setBrowserNotificationsEnabled: (enabled) => {
        if (enabled && 'Notification' in window) {
          Notification.requestPermission();
        }
        set({ browserNotificationsEnabled: enabled });
      },
    }),
    {
      name: 'trading-alerts-storage',
      partialize: (state) => ({
        soundEnabled: state.soundEnabled,
        browserNotificationsEnabled: state.browserNotificationsEnabled,
      }),
    }
  )
);

// Helper function to play alert sound
function playAlertSound() {
  try {
    const audioContext = new (window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext)();
    const oscillator = audioContext.createOscillator();
    const gainNode = audioContext.createGain();

    oscillator.connect(gainNode);
    gainNode.connect(audioContext.destination);

    oscillator.frequency.value = 800;
    oscillator.type = 'sine';
    gainNode.gain.value = 0.1;

    oscillator.start();
    oscillator.stop(audioContext.currentTime + 0.15);
  } catch {
    // Audio not supported
  }
}

// Helper function to show browser notification
function showBrowserNotification(pattern: DetectedPattern) {
  if (!('Notification' in window) || Notification.permission !== 'granted') {
    return;
  }

  const emoji = pattern.pattern_type.includes('BULLISH') ? '🟢' : '🔴';
  const direction = pattern.pattern_type.includes('BULLISH') ? 'Bullish' : 'Bearish';
  const type = pattern.pattern_type.includes('IFVG') ? 'IFVG' : 'FVG';

  new Notification(`${emoji} ${direction} ${type} Detected`, {
    body: `${pattern.symbol} on ${pattern.timeframe}\nGap: ${pattern.gap_low.toFixed(2)} - ${pattern.gap_high.toFixed(2)}`,
    icon: '/chart-candlestick.svg',
    tag: pattern.id,
  });
}
