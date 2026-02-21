# Quick Setup Guide

## Step 1: Install Go

Visit https://go.dev/dl/ and download the macOS installer, then run:

```bash
go version
```

## Step 2: Initialize Project

```bash
cd /Users/tarun/Desktop/trading-alert-system/backend

# Initialize Go module
go mod init github.com/tarun/trading-alert-backend

# Install all dependencies at once
go get github.com/gin-gonic/gin \
       github.com/go-telegram/bot \
       github.com/mattn/go-sqlite3 \
       github.com/go-resty/resty/v2 \
       github.com/go-co-op/gocron/v2 \
       github.com/spf13/viper \
       github.com/sirupsen/logrus \
       github.com/google/uuid \
       github.com/joho/godotenv
```

## Step 3: Setup Telegram Bot

1. Open Telegram, search for `@BotFather`
2. Send: `/newbot`
3. Follow the prompts
4. Save your bot token
5. Search for `@userinfobot`, send `/start`, save your chat ID

## Step 4: Configure

Edit `configs/config.yaml`:
- Add your Telegram bot token
- Add your Telegram chat ID

## Step 5: Run

```bash
go run cmd/server/main.go
```

That's it! 🚀
