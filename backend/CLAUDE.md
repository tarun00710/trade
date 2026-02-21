# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build & Run Commands

```bash
# Development with hot reload
air

# Direct run
go run cmd/server/main.go

# Build binary
go build -o bin/server cmd/server/main.go

# Run tests
go test ./...

# Run single test
go test -v -run TestFunctionName ./internal/patterns/

# Code quality
go vet ./...
go fmt ./...
```

## Architecture Overview

**Entry Point:** `cmd/server/main.go`

**Request Flow:**
```
HTTP Request → Gin Router → Handler → Service Layer → Repository (SQLite)
                                    ↓
                              Pattern Detector → Indicators (ATR, Swing, OB)
                                    ↓
                              Quality Scorer → Telegram Notifier
```

**Key Packages:**
- `internal/patterns/` - FVG detection engine with v1/v2/v3 scoring systems
- `internal/backtesting/` - Trade simulation and quality scoring
- `internal/indicators/` - Technical analysis (ATR, swing detection, order blocks, market tide)
- `internal/market/yahoo/` - Yahoo Finance data provider
- `internal/scheduler/` - Background job execution (gocron)
- `internal/alerts/telegram/` - Real-time notifications

## Domain Concepts

**FVG (Fair Value Gap):** 3-candle pattern creating an unfilled price zone
- Bullish: `candle[0].High < candle[2].Low`
- Bearish: `candle[0].Low > candle[2].High`

**Structural Breaks:**
- **MSS (Market Structure Shift):** Counter-trend break, highest priority
- **BOS (Break of Structure):** With-trend continuation

**v3 4-Factor Scoring (current default):**
| Factor | Weight | Description |
|--------|--------|-------------|
| Structure | 30% | MSS/BOS break |
| Displacement | 30% | Body/Range > 0.8 (Marubozu) |
| Confluence | 20% | FVG + Order Block overlap |
| Market Tide | 20% | Nifty 50 alignment |

**Hard Gates (pass/fail, not scored):**
- Kill Zone: 9:15-11:30 or 14:00-15:30 IST
- Freshness: <50% mitigated
- Structure: Must have MSS or BOS

**Time Multipliers (within Kill Zone):**
- Opening Range (9:15-10:30): 1.2x score boost
- European Open (14:00-14:30): 1.2x score boost

## Configuration

- Main config: `configs/config.yaml`
- Local overrides: `configs/config.local.yaml` (git-ignored, for secrets)
- Environment prefix: `TRADING_` (e.g., `TRADING_SERVER_PORT`)

**Symbol Format:**
- NSE stocks: `RELIANCE.NS`, `TCS.NS`
- BSE stocks: `RELIANCE.BO`
- Indices: `^NSEI` (Nifty 50), `^NSEBANK` (Bank Nifty)

## API Endpoints

All endpoints prefixed with `/api/v1/`:
- `GET /patterns/active` - Unfilled patterns
- `POST /backtest/run` - Run backtest with JSON body
- `GET /symbols` - Watchlist
- `POST /config/run-now` - Trigger immediate scan
- `GET /health` - Health check (no prefix)

## Pattern Detection Versions

```go
patterns.NewFVGDetectorV3()    // v3 4-Factor (strictest, used by default)
patterns.NewFVGDetector()       // v2 A+ (volatility + structure gates)
patterns.NewFVGDetectorLegacy() // v1 (basic detection, no filters)
```

## Backtesting

Entry strategy uses **Consequent Encroachment (CE)** - midpoint of FVG gap, not edge.

Stop Loss: Wider of swing pivot or 1.5×ATR (prevents stop hunts).

Default R:R ratio: 2.5
