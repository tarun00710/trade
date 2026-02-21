# Trading Alert System - Backend

Backend service for detecting FVG (Fair Value Gap) and IFVG patterns in Indian stock markets (NSE/BSE) and sending real-time Telegram alerts.

## Prerequisites

### 1. Install Go

Since you're on macOS, you have a few options:

**Option A: Using Official Installer (Recommended)**
1. Visit https://go.dev/dl/
2. Download the `.pkg` file for macOS
3. Run the installer
4. Verify installation: `go version`

**Option B: Using Homebrew (if you have it)**
```bash
brew install go
```

**Option C: Manual Installation**
```bash
# Download Go (replace with latest version)
curl -LO https://go.dev/dl/go1.22.0.darwin-amd64.tar.gz

# Extract to /usr/local
sudo tar -C /usr/local -xzf go1.22.0.darwin-amd64.tar.gz

# Add to PATH (add this to ~/.zshrc or ~/.bash_profile)
export PATH=$PATH:/usr/local/go/bin

# Reload shell
source ~/.zshrc  # or source ~/.bash_profile
```

### 2. Verify Go Installation

```bash
go version
# Should output: go version go1.22.x darwin/amd64
```

### 3. Setup Telegram Bot

1. Open Telegram and search for `@BotFather`
2. Send `/newbot` command
3. Follow prompts to create your bot
4. Copy the bot token (looks like: `123456789:ABCdefGHIjklMNOpqrsTUVwxyz`)
5. Search for `@userinfobot` and send `/start`
6. Copy your chat ID (a number like: `123456789`)

## Project Setup

### 1. Initialize Go Module

```bash
cd /Users/tarun/Desktop/trading-alert-system/backend
go mod init github.com/tarun/trading-alert-backend
```

### 2. Install Dependencies

```bash
# Web framework
go get -u github.com/gin-gonic/gin

# Telegram bot
go get -u github.com/go-telegram/bot

# SQLite driver
go get -u github.com/mattn/go-sqlite3

# HTTP client
go get -u github.com/go-resty/resty/v2

# Scheduler
go get -u github.com/go-co-op/gocron/v2

# Configuration management
go get -u github.com/spf13/viper

# Logging
go get -u github.com/sirupsen/logrus

# UUID generation
go get -u github.com/google/uuid

# Environment variables
go get -u github.com/joho/godotenv
```

### 3. Configure Application

Edit `configs/config.yaml`:

1. Add your Telegram bot token:
   ```yaml
   telegram:
     bot_token: "YOUR_BOT_TOKEN_HERE"
     chat_id: YOUR_CHAT_ID_HERE
   ```

2. Customize watchlist symbols (optional):
   ```yaml
   watchlist:
     symbols:
       - "RELIANCE.NS"
       - "TCS.NS"
       # Add more symbols...
   ```

3. Adjust timeframes (optional):
   ```yaml
   watchlist:
     timeframes:
       - "5m"
       - "15m"
       - "1h"
   ```

### 4. Initialize Database

The database will be automatically created on first run. Tables are defined in `migrations/001_init.sql`.

## Project Structure

```
backend/
├── cmd/
│   └── server/
│       └── main.go              # Application entry point
├── internal/
│   ├── api/
│   │   ├── handlers/            # HTTP request handlers
│   │   └── router.go            # Route definitions
│   ├── market/
│   │   ├── provider.go          # Provider interface (abstraction)
│   │   └── yahoo/               # Yahoo Finance implementation
│   ├── patterns/
│   │   ├── detector.go          # Pattern detection engine
│   │   └── fvg.go              # FVG algorithm
│   ├── scheduler/
│   │   └── scheduler.go         # Background job scheduler
│   ├── alerts/
│   │   └── telegram/            # Telegram notifications
│   ├── storage/
│   │   └── sqlite/              # SQLite repository
│   └── config/
│       └── config.go            # Configuration loader
├── configs/
│   └── config.yaml              # Configuration file
├── migrations/
│   └── 001_init.sql             # Database schema
├── data/                        # SQLite database files
├── logs/                        # Application logs
└── go.mod                       # Go dependencies
```

## Running the Application

### Development Mode

```bash
cd /Users/tarun/Desktop/trading-alert-system/backend
go run cmd/server/main.go
```

### Build and Run

```bash
# Build
go build -o bin/trading-alert cmd/server/main.go

# Run
./bin/trading-alert
```

### Run with Custom Config

```bash
go run cmd/server/main.go -config=/path/to/custom/config.yaml
```

## Testing

### Test Telegram Connection

Once the bot is configured, you can test it by sending a test message:

```bash
# You'll implement a test endpoint later
curl http://localhost:8080/api/v1/test/telegram
```

### Test Pattern Detection

```bash
# Fetch patterns
curl http://localhost:8080/api/v1/patterns

# Fetch active patterns only
curl http://localhost:8080/api/v1/patterns/active
```

## API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/v1/patterns` | Get all patterns with pagination |
| GET | `/api/v1/patterns/active` | Get active (unfilled) patterns |
| GET | `/api/v1/patterns/:id` | Get specific pattern by ID |
| GET | `/api/v1/patterns/symbol/:symbol` | Get patterns for a symbol |
| GET | `/api/v1/symbols` | Get watchlist |
| POST | `/api/v1/symbols` | Add symbol to watchlist |
| DELETE | `/api/v1/symbols/:symbol` | Remove symbol |
| GET | `/api/v1/config` | Get current configuration |
| PUT | `/api/v1/config` | Update configuration |
| GET | `/api/v1/health` | Health check endpoint |

## Market Data Providers

### Yahoo Finance (Default)

- **Pros**: Free, no API key required, supports Indian stocks
- **Cons**: Delayed data (15-20 minutes), rate limits
- **Symbols**: Append `.NS` for NSE, `.BO` for BSE

### Zerodha Kite Connect (Future)

To switch to Kite Connect:

1. Sign up at https://kite.trade/
2. Get API key and secret
3. Update `configs/config.yaml`:
   ```yaml
   market:
     provider: "kite"
     kite:
       api_key: "your_key"
       api_secret: "your_secret"
       access_token: "generate_daily"
   ```
4. No code changes needed! The provider abstraction handles it.

## Market Hours

NSE Trading Hours (IST):
- Pre-open: 9:00 AM - 9:15 AM
- Normal Trading: 9:15 AM - 3:30 PM
- Post-close: 3:40 PM - 4:00 PM

The system automatically pauses pattern detection outside market hours.

## Troubleshooting

### Database Locked Error

If you see "database is locked", ensure only one instance is running:
```bash
pkill -f trading-alert
```

### Pattern Not Detected

1. Check logs: `tail -f logs/app.log`
2. Verify symbol format (e.g., `RELIANCE.NS` not `RELIANCE`)
3. Check if market is open
4. Verify Yahoo Finance API is accessible

### Telegram Alerts Not Received

1. Verify bot token is correct
2. Ensure you've started a chat with your bot
3. Check chat ID is correct
4. Look for errors in logs

### API Rate Limits

Yahoo Finance has rate limits (~2000 requests/hour). The system respects these automatically.

## Logs

Logs are stored in `logs/` directory and also printed to console.

Log levels: `debug`, `info`, `warn`, `error`

## Development Tips

### Live Reload

Install Air for live reloading during development:
```bash
go install github.com/cosmtrek/air@latest
air  # Runs with auto-reload
```

### Format Code

```bash
go fmt ./...
```

### Run Tests

```bash
go test ./...
```

### Check for Issues

```bash
go vet ./...
```

## Next Steps

1. ✅ Install Go
2. ✅ Setup Telegram bot
3. ✅ Update configuration
4. ⏳ Implement Go code (we're starting this now!)
5. ⏳ Test pattern detection
6. ⏳ Connect React frontend

## Resources

- Go Documentation: https://go.dev/doc/
- Gin Framework: https://gin-gonic.com/docs/
- Go by Example: https://gobyexample.com/
- Telegram Bot API: https://core.telegram.org/bots/api
