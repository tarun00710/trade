package alerts

import (
	"context"

	"github.com/tarun/trading-alert-backend/internal/patterns"
)

// Notifier defines the interface for sending alerts.
// This abstraction allows easy addition of new notification channels
// (email, Discord, webhooks, etc.) without changing the core logic.
type Notifier interface {
	// SendPatternAlert sends an alert when a pattern is detected
	SendPatternAlert(ctx context.Context, pattern patterns.DetectedPattern) error

	// SendPatternFilledAlert sends an alert when a pattern is filled (IFVG)
	SendPatternFilledAlert(ctx context.Context, pattern patterns.DetectedPattern) error

	// SendTestMessage sends a test message to verify configuration
	SendTestMessage(ctx context.Context) error

	// GetChannelName returns the name of this notification channel
	GetChannelName() string

	// IsEnabled returns true if this notifier is enabled
	IsEnabled() bool
}

// MultiNotifier sends alerts to multiple channels
type MultiNotifier struct {
	notifiers []Notifier
}

// NewMultiNotifier creates a notifier that sends to multiple channels
func NewMultiNotifier(notifiers ...Notifier) *MultiNotifier {
	return &MultiNotifier{
		notifiers: notifiers,
	}
}

// AddNotifier adds a new notifier to the list
func (m *MultiNotifier) AddNotifier(n Notifier) {
	m.notifiers = append(m.notifiers, n)
}

// SendPatternAlert sends to all enabled notifiers
func (m *MultiNotifier) SendPatternAlert(ctx context.Context, pattern patterns.DetectedPattern) error {
	var lastErr error
	for _, n := range m.notifiers {
		if n.IsEnabled() {
			if err := n.SendPatternAlert(ctx, pattern); err != nil {
				lastErr = err
			}
		}
	}
	return lastErr
}

// SendPatternFilledAlert sends to all enabled notifiers
func (m *MultiNotifier) SendPatternFilledAlert(ctx context.Context, pattern patterns.DetectedPattern) error {
	var lastErr error
	for _, n := range m.notifiers {
		if n.IsEnabled() {
			if err := n.SendPatternFilledAlert(ctx, pattern); err != nil {
				lastErr = err
			}
		}
	}
	return lastErr
}

// SendTestMessage sends test to all enabled notifiers
func (m *MultiNotifier) SendTestMessage(ctx context.Context) error {
	var lastErr error
	for _, n := range m.notifiers {
		if n.IsEnabled() {
			if err := n.SendTestMessage(ctx); err != nil {
				lastErr = err
			}
		}
	}
	return lastErr
}

// GetChannelName returns "multi"
func (m *MultiNotifier) GetChannelName() string {
	return "multi"
}

// IsEnabled returns true if at least one notifier is enabled
func (m *MultiNotifier) IsEnabled() bool {
	for _, n := range m.notifiers {
		if n.IsEnabled() {
			return true
		}
	}
	return false
}
