package yahoo

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/sirupsen/logrus"
	"github.com/tarun/trading-alert-backend/internal/market"
)

// YahooProvider implements the market.Provider interface using Yahoo Finance API
type YahooProvider struct {
	client  *resty.Client
	baseURL string
	log     *logrus.Logger
}

// yahooChartResponse represents the Yahoo Finance chart API response
type yahooChartResponse struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Symbol             string  `json:"symbol"`
				Currency           string  `json:"currency"`
				ExchangeName       string  `json:"exchangeName"`
				InstrumentType     string  `json:"instrumentType"`
				RegularMarketPrice float64 `json:"regularMarketPrice"`
				PreviousClose      float64 `json:"previousClose"`
			} `json:"meta"`
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Open   []float64 `json:"open"`
					High   []float64 `json:"high"`
					Low    []float64 `json:"low"`
					Close  []float64 `json:"close"`
					Volume []int64   `json:"volume"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

// yahooQuoteResponse represents the Yahoo Finance quote API response
type yahooQuoteResponse struct {
	QuoteResponse struct {
		Result []struct {
			Symbol             string  `json:"symbol"`
			ShortName          string  `json:"shortName"`
			LongName           string  `json:"longName"`
			RegularMarketPrice float64 `json:"regularMarketPrice"`
			RegularMarketChange float64 `json:"regularMarketChange"`
			RegularMarketChangePercent float64 `json:"regularMarketChangePercent"`
			RegularMarketDayHigh float64 `json:"regularMarketDayHigh"`
			RegularMarketDayLow  float64 `json:"regularMarketDayLow"`
			RegularMarketOpen    float64 `json:"regularMarketOpen"`
			RegularMarketPreviousClose float64 `json:"regularMarketPreviousClose"`
			RegularMarketVolume  int64   `json:"regularMarketVolume"`
			RegularMarketTime    int64   `json:"regularMarketTime"`
			Exchange             string  `json:"exchange"`
			QuoteType            string  `json:"quoteType"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"quoteResponse"`
}

// init registers the Yahoo provider factory
func init() {
	market.NewYahooProvider = NewYahooProvider
}

// NewYahooProvider creates a new Yahoo Finance provider
func NewYahooProvider(config market.ProviderConfig) (market.Provider, error) {
	baseURL := config.YahooBaseURL
	if baseURL == "" {
		baseURL = "https://query1.finance.yahoo.com"
	}

	timeout := config.YahooTimeout
	if timeout <= 0 {
		timeout = 10
	}

	client := resty.New().
		SetTimeout(time.Duration(timeout) * time.Second).
		SetRetryCount(3).
		SetRetryWaitTime(1 * time.Second).
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	log := logrus.New()
	log.SetLevel(logrus.InfoLevel)

	return &YahooProvider{
		client:  client,
		baseURL: baseURL,
		log:     log,
	}, nil
}

// GetProviderName returns the provider name
func (y *YahooProvider) GetProviderName() string {
	return "yahoo"
}

// GetHistoricalCandles fetches historical candlestick data
func (y *YahooProvider) GetHistoricalCandles(ctx context.Context, symbol string, timeframe market.Timeframe, from, to time.Time) ([]market.Candle, error) {
	// Check if this timeframe requires aggregation
	requiresAggregation := market.RequiresAggregation(timeframe)

	// Determine the actual interval to fetch from Yahoo
	interval := market.TimeframeToYahooInterval(timeframe)

	// If aggregating, we need more data to account for the aggregation
	fetchFrom := from
	if requiresAggregation {
		factor := market.GetAggregationFactor(timeframe)
		sourceTimeframe := market.GetSourceTimeframe(timeframe)
		// Fetch extra data to ensure we have enough after aggregation
		extraDuration := time.Duration(factor*20) * market.TimeframeToDuration(sourceTimeframe)
		fetchFrom = from.Add(-extraDuration)
	}

	url := fmt.Sprintf("%s/v8/finance/chart/%s", y.baseURL, symbol)

	resp, err := y.client.R().
		SetContext(ctx).
		SetQueryParams(map[string]string{
			"period1":  fmt.Sprintf("%d", fetchFrom.Unix()),
			"period2":  fmt.Sprintf("%d", to.Unix()),
			"interval": interval,
		}).
		Get(url)

	if err != nil {
		y.log.Errorf("Yahoo API request failed: %v", err)
		return nil, fmt.Errorf("%w: %v", market.ErrProviderError, err)
	}

	if resp.StatusCode() == 429 {
		return nil, market.ErrRateLimited
	}

	if resp.StatusCode() != 200 {
		y.log.Errorf("Yahoo API returned status %d: %s", resp.StatusCode(), string(resp.Body()))
		return nil, fmt.Errorf("%w: status %d", market.ErrProviderError, resp.StatusCode())
	}

	var chartResp yahooChartResponse
	if err := json.Unmarshal(resp.Body(), &chartResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if chartResp.Chart.Error != nil {
		if chartResp.Chart.Error.Code == "Not Found" {
			return nil, market.ErrSymbolNotFound
		}
		return nil, fmt.Errorf("%w: %s", market.ErrProviderError, chartResp.Chart.Error.Description)
	}

	if len(chartResp.Chart.Result) == 0 {
		return nil, market.ErrSymbolNotFound
	}

	result := chartResp.Chart.Result[0]
	candles := make([]market.Candle, 0, len(result.Timestamp))

	if len(result.Indicators.Quote) == 0 {
		return candles, nil
	}

	quote := result.Indicators.Quote[0]

	for i, ts := range result.Timestamp {
		// Skip if any OHLC value is nil/zero (invalid candle)
		if i >= len(quote.Open) || i >= len(quote.High) || i >= len(quote.Low) || i >= len(quote.Close) {
			continue
		}

		// Skip candles with zero values (data gaps)
		if quote.Open[i] == 0 || quote.High[i] == 0 || quote.Low[i] == 0 || quote.Close[i] == 0 {
			continue
		}

		var volume int64
		if i < len(quote.Volume) {
			volume = quote.Volume[i]
		}

		candle := market.Candle{
			Timestamp: time.Unix(ts, 0),
			Open:      quote.Open[i],
			High:      quote.High[i],
			Low:       quote.Low[i],
			Close:     quote.Close[i],
			Volume:    volume,
			Symbol:    symbol,
			Timeframe: timeframe,
		}
		candles = append(candles, candle)
	}

	// Apply aggregation if needed (e.g., 3m from 1m candles)
	if requiresAggregation && len(candles) > 0 {
		factor := market.GetAggregationFactor(timeframe)
		candles = market.AggregateCandles(candles, factor, timeframe)

		// Filter to requested time range (since we fetched extra)
		filtered := make([]market.Candle, 0, len(candles))
		for _, c := range candles {
			if !c.Timestamp.Before(from) && !c.Timestamp.After(to) {
				filtered = append(filtered, c)
			}
		}
		candles = filtered
	}

	y.log.Debugf("Fetched %d candles for %s (%s)", len(candles), symbol, timeframe)
	return candles, nil
}

// GetLatestCandles fetches the most recent N candles
func (y *YahooProvider) GetLatestCandles(ctx context.Context, symbol string, timeframe market.Timeframe, count int) ([]market.Candle, error) {
	// Calculate time range based on timeframe and desired count
	// Add extra buffer for aggregated timeframes
	bufferMultiplier := 10
	if market.RequiresAggregation(timeframe) {
		bufferMultiplier = 20 // More buffer for aggregation
	}
	duration := market.TimeframeToDuration(timeframe) * time.Duration(count+bufferMultiplier)
	to := time.Now()
	from := to.Add(-duration)

	candles, err := y.GetHistoricalCandles(ctx, symbol, timeframe, from, to)
	if err != nil {
		return nil, err
	}

	// Return only the last 'count' candles
	if len(candles) > count {
		return candles[len(candles)-count:], nil
	}

	return candles, nil
}

// GetQuote fetches the current price quote
func (y *YahooProvider) GetQuote(ctx context.Context, symbol string) (*market.Quote, error) {
	url := fmt.Sprintf("%s/v7/finance/quote", y.baseURL)

	resp, err := y.client.R().
		SetContext(ctx).
		SetQueryParams(map[string]string{
			"symbols": symbol,
		}).
		Get(url)

	if err != nil {
		return nil, fmt.Errorf("%w: %v", market.ErrProviderError, err)
	}

	if resp.StatusCode() == 429 {
		return nil, market.ErrRateLimited
	}

	var quoteResp yahooQuoteResponse
	if err := json.Unmarshal(resp.Body(), &quoteResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if quoteResp.QuoteResponse.Error != nil {
		return nil, fmt.Errorf("%w: %s", market.ErrProviderError, quoteResp.QuoteResponse.Error.Description)
	}

	if len(quoteResp.QuoteResponse.Result) == 0 {
		return nil, market.ErrSymbolNotFound
	}

	r := quoteResp.QuoteResponse.Result[0]

	return &market.Quote{
		Symbol:        r.Symbol,
		LastPrice:     r.RegularMarketPrice,
		Change:        r.RegularMarketChange,
		ChangePercent: r.RegularMarketChangePercent,
		High:          r.RegularMarketDayHigh,
		Low:           r.RegularMarketDayLow,
		Open:          r.RegularMarketOpen,
		PrevClose:     r.RegularMarketPreviousClose,
		Volume:        r.RegularMarketVolume,
		Timestamp:     time.Unix(r.RegularMarketTime, 0),
	}, nil
}

// ValidateSymbol checks if a symbol exists
func (y *YahooProvider) ValidateSymbol(ctx context.Context, symbol string) (*market.SymbolInfo, error) {
	quote, err := y.GetQuote(ctx, symbol)
	if err != nil {
		return nil, err
	}

	// Determine exchange and type from symbol
	exchange := market.GetExchangeForSymbol(symbol)
	symbolType := "EQ" // Default equity

	if market.IsIndexSymbol(symbol) {
		symbolType = "INDEX"
	}

	return &market.SymbolInfo{
		Symbol:   quote.Symbol,
		Name:     quote.Symbol, // Yahoo doesn't always return name in quote
		Exchange: exchange,
		Type:     symbolType,
		IsActive: true,
	}, nil
}

// IsMarketOpen checks if the Indian market is currently open
func (y *YahooProvider) IsMarketOpen(ctx context.Context) (bool, error) {
	return market.IsWithinMarketHours(market.DefaultIndianMarketHours())
}
