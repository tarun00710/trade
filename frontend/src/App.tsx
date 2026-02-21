import { Routes, Route } from 'react-router-dom';
import { AppLayout } from '@/components/layout/AppLayout';
import { Dashboard } from '@/features/dashboard/Dashboard';
import { Backtest } from '@/features/backtest/Backtest';
import { History } from '@/features/history/History';
import { Configuration } from '@/features/configuration/Configuration';
import { Settings } from '@/features/settings/Settings';

function App() {
  return (
    <Routes>
      <Route element={<AppLayout />}>
        <Route path="/" element={<Dashboard />} />
        <Route path="/backtest" element={<Backtest />} />
        <Route path="/history" element={<History />} />
        <Route path="/configuration" element={<Configuration />} />
        <Route path="/settings" element={<Settings />} />
      </Route>
    </Routes>
  );
}

export default App;
