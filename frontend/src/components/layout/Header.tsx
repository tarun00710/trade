import { useState } from 'react';
import { Bell, Menu, TrendingUp, CheckCircle2 } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { useAlertStore } from '@/store/alertStore';
import { useConfigStore } from '@/store/configStore';
import { formatSymbol, getPatternEmoji, PATTERN_NAMES } from '@/types/pattern.types';
import { timeAgo } from '@/lib/utils';

interface HeaderProps {
  onMenuClick: () => void;
}

export function Header({ onMenuClick }: HeaderProps) {
  const [showAlerts, setShowAlerts] = useState(false);
  const { alerts, unreadCount, markAsRead, markAllAsRead } = useAlertStore();
  const { isConnected } = useConfigStore();

  return (
    <header className="sticky top-0 z-50 w-full border-b bg-background/95 backdrop-blur supports-[backdrop-filter]:bg-background/60">
      <div className="flex h-14 items-center px-4 gap-4">
        {/* Mobile menu button */}
        <Button
          variant="ghost"
          size="icon"
          className="md:hidden"
          onClick={onMenuClick}
        >
          <Menu className="h-5 w-5" />
        </Button>

        {/* Logo */}
        <div className="flex items-center gap-2">
          <TrendingUp className="h-6 w-6 text-primary" />
          <span className="font-bold text-lg hidden sm:inline">Trading Alerts</span>
        </div>

        {/* Connection status */}
        <div className="flex items-center gap-2 ml-4">
          <div
            className={`h-2 w-2 rounded-full ${
              isConnected ? 'bg-green-500' : 'bg-red-500'
            }`}
          />
          <span className="text-xs text-muted-foreground hidden sm:inline">
            {isConnected ? 'Connected' : 'Disconnected'}
          </span>
        </div>

        {/* Spacer */}
        <div className="flex-1" />

        {/* Alerts dropdown */}
        <div className="relative">
          <Button
            variant="ghost"
            size="icon"
            onClick={() => setShowAlerts(!showAlerts)}
            className="relative"
          >
            <Bell className="h-5 w-5" />
            {unreadCount > 0 && (
              <Badge className="absolute -top-1 -right-1 h-5 w-5 p-0 flex items-center justify-center text-xs">
                {unreadCount > 9 ? '9+' : unreadCount}
              </Badge>
            )}
          </Button>

          {/* Alerts dropdown panel */}
          {showAlerts && (
            <>
              <div
                className="fixed inset-0 z-40"
                onClick={() => setShowAlerts(false)}
              />
              <div className="absolute right-0 mt-2 w-80 rounded-lg border bg-card shadow-lg z-50">
                <div className="flex items-center justify-between p-3 border-b">
                  <span className="font-semibold">Alerts</span>
                  {alerts.length > 0 && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={markAllAsRead}
                      className="text-xs"
                    >
                      <CheckCircle2 className="h-3 w-3 mr-1" />
                      Mark all read
                    </Button>
                  )}
                </div>

                <div className="max-h-96 overflow-y-auto">
                  {alerts.length === 0 ? (
                    <div className="p-4 text-center text-muted-foreground">
                      No alerts yet
                    </div>
                  ) : (
                    alerts.slice(0, 10).map((alert) => (
                      <div
                        key={alert.id}
                        className={`p-3 border-b last:border-0 cursor-pointer hover:bg-muted/50 ${
                          !alert.read ? 'bg-primary/5' : ''
                        }`}
                        onClick={() => markAsRead(alert.id)}
                      >
                        <div className="flex items-start gap-2">
                          <span className="text-lg">
                            {getPatternEmoji(alert.pattern.pattern_type)}
                          </span>
                          <div className="flex-1 min-w-0">
                            <div className="flex items-center gap-2">
                              <span className="font-medium text-sm">
                                {formatSymbol(alert.pattern.symbol)}
                              </span>
                              <Badge variant="secondary" className="text-xs">
                                {alert.pattern.timeframe}
                              </Badge>
                            </div>
                            <p className="text-xs text-muted-foreground mt-0.5">
                              {PATTERN_NAMES[alert.pattern.pattern_type]}
                            </p>
                            <p className="text-xs text-muted-foreground">
                              {timeAgo(alert.timestamp)}
                            </p>
                          </div>
                          {!alert.read && (
                            <div className="h-2 w-2 rounded-full bg-primary" />
                          )}
                        </div>
                      </div>
                    ))
                  )}
                </div>
              </div>
            </>
          )}
        </div>
      </div>
    </header>
  );
}
