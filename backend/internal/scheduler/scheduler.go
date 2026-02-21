package scheduler

import (
	"context"
	"sync"
	"time"

	"github.com/go-co-op/gocron/v2"
	"github.com/sirupsen/logrus"
	"github.com/tarun/trading-alert-backend/internal/alerts"
	"github.com/tarun/trading-alert-backend/internal/market"
	"github.com/tarun/trading-alert-backend/internal/patterns"
	"github.com/tarun/trading-alert-backend/internal/storage"
)

// Scheduler manages background jobs for pattern detection
type Scheduler struct {
	scheduler   gocron.Scheduler
	provider    market.Provider
	detector    *patterns.FVGDetector
	repo        storage.Repository
	notifier    alerts.Notifier
	symbols     []string
	timeframes  []market.Timeframe
	marketHours market.MarketHours
	log         *logrus.Logger
	mu          sync.RWMutex
	running     bool
}

// Config holds scheduler configuration
type Config struct {
	Provider    market.Provider
	Detector    *patterns.FVGDetector
	Repository  storage.Repository
	Notifier    alerts.Notifier
	Symbols     []string
	Timeframes  []market.Timeframe
	MarketHours market.MarketHours
	Logger      *logrus.Logger
}

// NewScheduler creates a new scheduler
func NewScheduler(cfg Config) (*Scheduler, error) {
	s, err := gocron.NewScheduler()
	if err != nil {
		return nil, err
	}

	log := cfg.Logger
	if log == nil {
		log = logrus.New()
		log.SetLevel(logrus.InfoLevel)
	}

	return &Scheduler{
		scheduler:   s,
		provider:    cfg.Provider,
		detector:    cfg.Detector,
		repo:        cfg.Repository,
		notifier:    cfg.Notifier,
		symbols:     cfg.Symbols,
		timeframes:  cfg.Timeframes,
		marketHours: cfg.MarketHours,
		log:         log,
		running:     false,
	}, nil
}

// Start starts the scheduler with jobs for each timeframe
func (s *Scheduler) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return nil
	}

	// Create jobs for each timeframe
	for _, tf := range s.timeframes {
		interval := market.TimeframeToDuration(tf)
		timeframe := tf // capture for closure

		// Create job for this timeframe
		_, err := s.scheduler.NewJob(
			gocron.DurationJob(interval),
			gocron.NewTask(func() {
				s.processTimeframe(ctx, timeframe)
			}),
			gocron.WithStartAt(gocron.WithStartImmediately()),
		)

		if err != nil {
			s.log.Errorf("Failed to create job for timeframe %s: %v", tf, err)
			continue
		}

		s.log.Infof("Scheduled job for timeframe: %s (interval: %v)", tf, interval)
	}

	// Start the scheduler
	s.scheduler.Start()
	s.running = true
	s.log.Info("Scheduler started")

	return nil
}

// Stop stops the scheduler
func (s *Scheduler) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return nil
	}

	err := s.scheduler.Shutdown()
	s.running = false
	s.log.Info("Scheduler stopped")

	return err
}

// IsRunning returns true if the scheduler is running
func (s *Scheduler) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// processTimeframe processes all symbols for a specific timeframe
func (s *Scheduler) processTimeframe(ctx context.Context, tf market.Timeframe) {
	// Check if market is open (disabled for testing - can still fetch historical data)
	isOpen, err := market.IsWithinMarketHours(s.marketHours)
	if err != nil {
		s.log.Errorf("Failed to check market hours: %v", err)
	}
	if !isOpen {
		s.log.Debugf("Market is closed, but still processing historical data for %s", tf)
	}

	s.log.Infof("Processing timeframe: %s for %d symbols", tf, len(s.symbols))

	// Process symbols in parallel
	var wg sync.WaitGroup
	for _, symbol := range s.symbols {
		wg.Add(1)
		go func(sym string) {
			defer wg.Done()
			s.processSymbol(ctx, sym, tf)
		}(symbol)
	}
	wg.Wait()

	s.log.Infof("Completed processing timeframe: %s", tf)
}

// processSymbol fetches data and detects patterns for a single symbol
func (s *Scheduler) processSymbol(ctx context.Context, symbol string, tf market.Timeframe) {
	s.log.Debugf("Processing symbol: %s (%s)", symbol, tf)

	// Fetch recent candles (enough for pattern detection)
	candles, err := s.provider.GetLatestCandles(ctx, symbol, tf, 100)
	if err != nil {
		s.log.Errorf("Failed to fetch candles for %s (%s): %v", symbol, tf, err)
		return
	}

	if len(candles) < 3 {
		s.log.Warnf("Not enough candles for %s (%s): got %d, need at least 3", symbol, tf, len(candles))
		return
	}

	// Get active FVGs from database
	activeFVGs, err := s.repo.GetActivePatterns(ctx, symbol, tf)
	if err != nil {
		s.log.Errorf("Failed to get active patterns for %s (%s): %v", symbol, tf, err)
		activeFVGs = []patterns.DetectedPattern{}
	}

	// Detect new patterns and check for IFVG
	newFVGs, newIFVGs := s.detector.AnalyzeCandles(candles, activeFVGs)

	// Process new FVGs
	for _, pattern := range newFVGs {
		s.log.Infof("New FVG detected: %s %s on %s (%s)", pattern.PatternType, symbol, tf, pattern.ID[:8])

		// Save to database
		if err := s.repo.SavePattern(ctx, &pattern); err != nil {
			s.log.Errorf("Failed to save pattern: %v", err)
			continue
		}

		// Send alert
		if s.notifier != nil && s.notifier.IsEnabled() {
			if err := s.notifier.SendPatternAlert(ctx, pattern); err != nil {
				s.log.Errorf("Failed to send alert: %v", err)
				// Save alert failure to history
				s.repo.SaveAlertHistory(ctx, &storage.AlertHistory{
					PatternID:    pattern.ID,
					AlertType:    "pattern_detected",
					Channel:      s.notifier.GetChannelName(),
					Status:       "failed",
					ErrorMessage: err.Error(),
				})
			} else {
				// Save successful alert to history
				s.repo.SaveAlertHistory(ctx, &storage.AlertHistory{
					PatternID: pattern.ID,
					AlertType: "pattern_detected",
					Channel:   s.notifier.GetChannelName(),
					Status:    "sent",
				})
			}
		}
	}

	// Process IFVGs (filled patterns)
	for _, pattern := range newIFVGs {
		s.log.Infof("FVG filled (IFVG): %s on %s (%s)", symbol, tf, pattern.ID[:8])

		// Find the original FVG and mark it as filled
		for _, fvg := range activeFVGs {
			// Match by gap boundaries and symbol
			if fvg.Symbol == pattern.Symbol &&
				fvg.Timeframe == pattern.Timeframe &&
				fvg.GapLow == pattern.GapLow &&
				fvg.GapHigh == pattern.GapHigh {

				if err := s.repo.MarkPatternFilled(ctx, fvg.ID); err != nil {
					s.log.Errorf("Failed to mark pattern as filled: %v", err)
				}
				break
			}
		}

		// Save the IFVG pattern
		if err := s.repo.SavePattern(ctx, &pattern); err != nil {
			s.log.Errorf("Failed to save IFVG pattern: %v", err)
			continue
		}

		// Send IFVG alert
		if s.notifier != nil && s.notifier.IsEnabled() {
			if err := s.notifier.SendPatternFilledAlert(ctx, pattern); err != nil {
				s.log.Errorf("Failed to send IFVG alert: %v", err)
			}
		}
	}

	s.log.Debugf("Processed %s (%s): %d new FVGs, %d new IFVGs", symbol, tf, len(newFVGs), len(newIFVGs))
}

// UpdateSymbols updates the list of symbols to monitor
func (s *Scheduler) UpdateSymbols(symbols []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.symbols = symbols
	s.log.Infof("Updated symbols: %v", symbols)
}

// UpdateTimeframes updates the timeframes to monitor
// Note: This requires restarting the scheduler to take effect
func (s *Scheduler) UpdateTimeframes(timeframes []market.Timeframe) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timeframes = timeframes
	s.log.Infof("Updated timeframes: %v", timeframes)
}

// RunNow triggers an immediate analysis for all symbols and timeframes
func (s *Scheduler) RunNow(ctx context.Context) {
	s.log.Info("Running immediate analysis...")

	for _, tf := range s.timeframes {
		s.processTimeframe(ctx, tf)
	}

	s.log.Info("Immediate analysis completed")
}

// GetStatus returns the current scheduler status
type SchedulerStatus struct {
	Running        bool              `json:"running"`
	Symbols        []string          `json:"symbols"`
	Timeframes     []market.Timeframe `json:"timeframes"`
	JobCount       int               `json:"job_count"`
	LastRunTime    *time.Time        `json:"last_run_time,omitempty"`
}

func (s *Scheduler) GetStatus() SchedulerStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return SchedulerStatus{
		Running:    s.running,
		Symbols:    s.symbols,
		Timeframes: s.timeframes,
		JobCount:   len(s.scheduler.Jobs()),
	}
}
