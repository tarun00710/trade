import { useState } from 'react';
import { Bell, Send, Volume2, VolumeX, ExternalLink } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { useAlertStore } from '@/store/alertStore';
import { useConfigStore } from '@/store/configStore';
import { configApi } from '@/api/patterns';
import { toast } from 'sonner';

export function Settings() {
  const {
    soundEnabled,
    browserNotificationsEnabled,
    setSoundEnabled,
    setBrowserNotificationsEnabled,
    clearAlerts,
    alerts,
  } = useAlertStore();

  const { systemStatus } = useConfigStore();
  const [testingTelegram, setTestingTelegram] = useState(false);

  // Test Telegram connection
  const testTelegram = async () => {
    setTestingTelegram(true);
    try {
      await configApi.testTelegram();
      toast.success('Test message sent! Check your Telegram.');
    } catch {
      toast.error('Failed to send test message. Check your Telegram configuration.');
    } finally {
      setTestingTelegram(false);
    }
  };

  // Request browser notification permission
  const requestNotificationPermission = async () => {
    if (!('Notification' in window)) {
      toast.error('Browser notifications not supported');
      return;
    }

    const permission = await Notification.requestPermission();
    if (permission === 'granted') {
      setBrowserNotificationsEnabled(true);
      toast.success('Browser notifications enabled');
    } else {
      toast.error('Notification permission denied');
    }
  };

  return (
    <div className="space-y-6">
      {/* Header */}
      <div>
        <h1 className="text-2xl font-bold">Settings</h1>
        <p className="text-muted-foreground">
          Configure notifications and preferences
        </p>
      </div>

      {/* Telegram Settings */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Send className="h-5 w-5" />
            <CardTitle>Telegram Alerts</CardTitle>
          </div>
          <CardDescription>
            Receive pattern alerts via Telegram
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center justify-between">
            <div>
              <p className="font-medium">Status</p>
              <p className="text-sm text-muted-foreground">
                Telegram bot connection status
              </p>
            </div>
            <Badge variant={systemStatus?.telegram_enabled ? 'bullish' : 'destructive'}>
              {systemStatus?.telegram_enabled ? 'Connected' : 'Not Configured'}
            </Badge>
          </div>

          <div className="flex gap-2">
            <Button
              variant="outline"
              onClick={testTelegram}
              disabled={testingTelegram || !systemStatus?.telegram_enabled}
            >
              <Send className="h-4 w-4 mr-2" />
              {testingTelegram ? 'Sending...' : 'Send Test Message'}
            </Button>
          </div>

          {!systemStatus?.telegram_enabled && (
            <div className="p-3 rounded-lg bg-muted/50 text-sm">
              <p className="font-medium mb-1">To enable Telegram alerts:</p>
              <ol className="list-decimal list-inside space-y-1 text-muted-foreground">
                <li>Open Telegram and search for @BotFather</li>
                <li>Create a new bot with /newbot command</li>
                <li>Copy the bot token</li>
                <li>Get your chat ID from @userinfobot</li>
                <li>Edit <code className="bg-muted px-1 rounded">config.yaml</code> and add your token and chat ID</li>
                <li>Restart the backend server</li>
              </ol>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Browser Notifications */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Bell className="h-5 w-5" />
            <CardTitle>Browser Notifications</CardTitle>
          </div>
          <CardDescription>
            Show desktop notifications when patterns are detected
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center justify-between">
            <div>
              <p className="font-medium">Desktop Notifications</p>
              <p className="text-sm text-muted-foreground">
                Show system notifications for new patterns
              </p>
            </div>
            <Button
              variant={browserNotificationsEnabled ? 'default' : 'outline'}
              size="sm"
              onClick={() => {
                if (browserNotificationsEnabled) {
                  setBrowserNotificationsEnabled(false);
                } else {
                  requestNotificationPermission();
                }
              }}
            >
              {browserNotificationsEnabled ? 'Enabled' : 'Enable'}
            </Button>
          </div>

          <div className="flex items-center justify-between">
            <div>
              <p className="font-medium">Sound Alerts</p>
              <p className="text-sm text-muted-foreground">
                Play a sound when new patterns are detected
              </p>
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={() => setSoundEnabled(!soundEnabled)}
            >
              {soundEnabled ? (
                <>
                  <Volume2 className="h-4 w-4 mr-2" />
                  On
                </>
              ) : (
                <>
                  <VolumeX className="h-4 w-4 mr-2" />
                  Off
                </>
              )}
            </Button>
          </div>
        </CardContent>
      </Card>

      {/* Alert History */}
      <Card>
        <CardHeader>
          <CardTitle>Alert History</CardTitle>
          <CardDescription>
            Manage stored alerts
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center justify-between">
            <div>
              <p className="font-medium">Stored Alerts</p>
              <p className="text-sm text-muted-foreground">
                {alerts.length} alert{alerts.length !== 1 ? 's' : ''} in history
              </p>
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                clearAlerts();
                toast.success('Alert history cleared');
              }}
              disabled={alerts.length === 0}
            >
              Clear All
            </Button>
          </div>
        </CardContent>
      </Card>

      {/* About */}
      <Card>
        <CardHeader>
          <CardTitle>About</CardTitle>
          <CardDescription>
            Trading Alert System v1.0.0
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4 text-sm">
          <p>
            This system detects FVG (Fair Value Gap) and IFVG patterns in Indian stock markets
            and sends real-time alerts via Telegram.
          </p>

          <div className="space-y-2">
            <p className="font-medium">Features:</p>
            <ul className="list-disc list-inside space-y-1 text-muted-foreground">
              <li>FVG pattern detection (Bullish & Bearish)</li>
              <li>IFVG tracking (filled gaps)</li>
              <li>Multi-timeframe support</li>
              <li>Real-time Telegram alerts</li>
              <li>Pattern history and statistics</li>
            </ul>
          </div>

          <div className="flex gap-2 pt-2">
            <Button variant="outline" size="sm" asChild>
              <a href="https://go.dev/dl/" target="_blank" rel="noopener noreferrer">
                <ExternalLink className="h-4 w-4 mr-2" />
                Go Documentation
              </a>
            </Button>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
