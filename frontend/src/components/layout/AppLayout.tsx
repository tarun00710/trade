import { useState, useEffect } from 'react';
import { Outlet } from 'react-router-dom';
import { Toaster } from 'sonner';
import { Header } from './Header';
import { Sidebar } from './Sidebar';
import { useConfigStore } from '@/store/configStore';
import { usePatternStore } from '@/store/patternStore';
import { patternApi, symbolApi, configApi } from '@/api/patterns';

export function AppLayout() {
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const { setSymbols, setSystemStatus, setConnected } = useConfigStore();
  const { setActivePatterns, setStats, setLoading } = usePatternStore();

  // Initial data fetch
  useEffect(() => {
    const fetchInitialData = async () => {
      setLoading(true);
      try {
        // Fetch watchlist
        const watchlistResponse = await symbolApi.getWatchlist();
        setSymbols(watchlistResponse.symbols);

        // Fetch active patterns
        const patternsResponse = await patternApi.getActivePatterns();
        setActivePatterns(patternsResponse.patterns);

        // Fetch stats
        const statsResponse = await patternApi.getStats();
        setStats(statsResponse);

        // Fetch system status
        const statusResponse = await configApi.getSystemStatus();
        setSystemStatus(statusResponse);

        setConnected(true);
      } catch (error) {
        console.error('Failed to fetch initial data:', error);
        setConnected(false);
      } finally {
        setLoading(false);
      }
    };

    fetchInitialData();

    // Poll for updates every 30 seconds
    const interval = setInterval(async () => {
      try {
        const patternsResponse = await patternApi.getActivePatterns();
        setActivePatterns(patternsResponse.patterns);

        const statusResponse = await configApi.getSystemStatus();
        setSystemStatus(statusResponse);

        setConnected(true);
      } catch {
        setConnected(false);
      }
    }, 30000);

    return () => clearInterval(interval);
  }, [setSymbols, setActivePatterns, setStats, setSystemStatus, setConnected, setLoading]);

  return (
    <div className="min-h-screen bg-background">
      <Header onMenuClick={() => setSidebarOpen(true)} />
      <Sidebar isOpen={sidebarOpen} onClose={() => setSidebarOpen(false)} />

      <main className="md:pl-64">
        <div className="container mx-auto p-4 md:p-6">
          <Outlet />
        </div>
      </main>

      <Toaster
        position="bottom-right"
        toastOptions={{
          style: {
            background: 'hsl(var(--card))',
            color: 'hsl(var(--card-foreground))',
            border: '1px solid hsl(var(--border))',
          },
        }}
      />
    </div>
  );
}
