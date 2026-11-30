package alert

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/ClayMichael2004/apipulse/internal/model"
)

// WebhookDestination represents a named target URL.
type WebhookDestination struct {
	Name string
	URL  string
}

// Options configures the AlertManager.
type Options struct {
	EnableDesktop bool
	WebhookURL    string               // Single webhook support
	Webhooks      []WebhookDestination // Multiple webhooks support
	Cooldown      time.Duration
}

// Manager coordinates alert deduplication and dispatch across desktop and webhooks.
type Manager struct {
	mu            sync.Mutex
	opts          Options
	client        *http.Client
	lastStatus    map[string]model.StatusLevel
	lastAlertTime map[string]time.Time
}

// NewManager creates a configured alert manager.
func NewManager(opts Options) *Manager {
	if opts.Cooldown <= 0 {
		opts.Cooldown = 4 * time.Hour
	}

	return &Manager{
		opts:          opts,
		client:        &http.Client{Timeout: 5 * time.Second},
		lastStatus:    make(map[string]model.StatusLevel),
		lastAlertTime: make(map[string]time.Time),
	}
}

// Process evaluates a slice of results and dispatches necessary alerts.
func (m *Manager) Process(ctx context.Context, results []model.ProviderResult) []error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var errors []error

	for _, r := range results {
		prevStatus := m.lastStatus[r.ID]
		lastSent := m.lastAlertTime[r.ID]
		now := time.Now()

		shouldAlert := false
		isRecovery := false

		// State transition logic
		if r.Status == model.StatusWarn || r.Status == model.StatusCritical {
			if prevStatus != r.Status {
				// State worsened or changed: alert immediately!
				shouldAlert = true
			} else if now.Sub(lastSent) >= m.opts.Cooldown {
				// Status still failing and cooldown has expired: remind user
				shouldAlert = true
			}
		} else if r.Status == model.StatusOK && (prevStatus == model.StatusWarn || prevStatus == model.StatusCritical) {
			// Recovered from a bad state back to OK: send recovery alert!
			shouldAlert = true
			isRecovery = true
		}

		// Update state tracking
		m.lastStatus[r.ID] = r.Status

		if !shouldAlert {
			continue
		}

		m.lastAlertTime[r.ID] = now

		// 1. Dispatch Desktop Notification
		if m.opts.EnableDesktop {
			title := fmt.Sprintf("APIPulse: %s Alert", r.Name)
			msg := fmt.Sprintf("[%s] %s: %s", r.Status, r.Category, r.Value)
			if isRecovery {
				title = fmt.Sprintf("APIPulse: %s Recovered", r.Name)
				msg = fmt.Sprintf("✅ Balance restored to %s", r.Value)
			} else if r.Details != "" {
				msg += fmt.Sprintf(" (%s)", r.Details)
			}

			if err := SendDesktopNotification(title, msg); err != nil {
				// Non-fatal, just collect for logging
				errors = append(errors, fmt.Errorf("desktop alert failed for %s: %w", r.ID, err))
			}
		}

		// 2. Dispatch Webhooks
		var targets []string
		if len(m.opts.Webhooks) > 0 {
			for _, w := range m.opts.Webhooks {
				if w.URL != "" {
					targets = append(targets, w.URL)
				}
			}
		} else if m.opts.WebhookURL != "" {
			targets = append(targets, m.opts.WebhookURL)
		}

		for _, targetURL := range targets {
			if err := SendWebhook(ctx, m.client, targetURL, r); err != nil {
				errors = append(errors, fmt.Errorf("webhook failed for %s (%s): %w", r.ID, targetURL, err))
			}
		}
	}

	return errors
}
