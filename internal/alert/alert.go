package alert

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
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
	OnWarning     *bool
	OnCritical    *bool
	StateFile     string // Optional persistent state path for `--once` cron deduplication & recovery
}

// Manager coordinates alert deduplication and dispatch across desktop and webhooks.
type Manager struct {
	mu            sync.Mutex
	opts          Options
	client        *http.Client
	lastStatus    map[string]model.StatusLevel
	lastAlertTime map[string]time.Time
	loadErr       error
}

// NewManager creates a configured alert manager.
func NewManager(opts Options) *Manager {
	if opts.Cooldown <= 0 {
		opts.Cooldown = 4 * time.Hour
	}

	lastStatus := make(map[string]model.StatusLevel)
	lastAlertTime := make(map[string]time.Time)

	var loadErr error
	if opts.StateFile != "" {
		st, err := LoadState(opts.StateFile)
		if err != nil {
			loadErr = err
		} else {
			for id, ps := range st.Providers {
				lastStatus[id] = ps.LastStatus
				lastAlertTime[id] = ps.LastAlertTime
			}
		}
	}

	return &Manager{
		opts: opts,
		client: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
				TLSClientConfig: &tls.Config{
					MinVersion: tls.VersionTLS12,
				},
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		lastStatus:    lastStatus,
		lastAlertTime: lastAlertTime,
		loadErr:       loadErr,
	}
}

func (m *Manager) shouldTriggerForStatus(status model.StatusLevel) bool {
	if status == model.StatusWarn {
		return m.opts.OnWarning == nil || *m.opts.OnWarning
	}
	if status == model.StatusCritical {
		return m.opts.OnCritical == nil || *m.opts.OnCritical
	}
	return false
}

// Process evaluates a slice of results and dispatches necessary alerts.
func (m *Manager) Process(ctx context.Context, results []model.ProviderResult) []error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}

	var errs []error
	if m.loadErr != nil {
		errs = append(errs, m.loadErr)
		m.loadErr = nil
	}

	for _, r := range results {
		prevStatus := m.lastStatus[r.ID]
		lastSent := m.lastAlertTime[r.ID]
		now := time.Now()

		shouldAlert := false
		isRecovery := false

		// State transition logic
		if (r.Status == model.StatusWarn || r.Status == model.StatusCritical) && m.shouldTriggerForStatus(r.Status) {
			if prevStatus != r.Status {
				shouldAlert = true
			} else if now.Sub(lastSent) >= m.opts.Cooldown {
				shouldAlert = true
			}
		} else if r.Status == model.StatusOK && (prevStatus == model.StatusWarn || prevStatus == model.StatusCritical) {
			shouldAlert = true
			isRecovery = true
		}

		if !shouldAlert {
			m.lastStatus[r.ID] = r.Status
			continue
		}

		attempted := 0
		succeeded := 0

		// 1. Dispatch Desktop Notification
		if m.opts.EnableDesktop {
			attempted++
			title := fmt.Sprintf("APINot: %s Alert", r.Name)
			msg := fmt.Sprintf("[%s] %s: %s", r.Status, r.Category, r.Value)
			if isRecovery {
				title = fmt.Sprintf("APINot: %s Recovered", r.Name)
				msg = fmt.Sprintf("✅ Balance restored to %s", r.Value)
			} else if r.Details != "" {
				msg += fmt.Sprintf(" (%s)", r.Details)
			} else if r.Error != "" {
				msg = fmt.Sprintf("[%s] %s: %s", r.Status, r.Category, r.Error)
			}

			if err := SendDesktopNotification(title, msg); err != nil {
				errs = append(errs, fmt.Errorf("desktop alert failed for %s: %w", r.ID, err))
			} else {
				succeeded++
			}
		}

		// 2. Dispatch Webhooks
		var targets []WebhookDestination
		if len(m.opts.Webhooks) > 0 {
			for _, w := range m.opts.Webhooks {
				if w.URL != "" {
					targets = append(targets, w)
				}
			}
		} else if m.opts.WebhookURL != "" {
			targets = append(targets, WebhookDestination{Name: "default", URL: m.opts.WebhookURL})
		}

		for _, target := range targets {
			attempted++
			if err := SendWebhook(ctx, m.client, target.URL, r); err != nil {
				errs = append(errs, fmt.Errorf("webhook %q (%s) failed for %s: %w", target.Name, config.Redact(target.URL), r.ID, err))
			} else {
				succeeded++
			}
		}

		// Only advance status & cooldown when at least one alert channel succeeded (or none were configured).
		// If every delivery target failed, preserve previous state so the next cycle retries immediately.
		if attempted == 0 || succeeded > 0 {
			m.lastStatus[r.ID] = r.Status
			m.lastAlertTime[r.ID] = now
		}
	}

	if m.opts.StateFile != "" {
		st := &PersistedState{
			Version:   1,
			Providers: make(map[string]ProviderAlertState, len(m.lastStatus)),
		}
		now := time.Now().UTC()
		for id, status := range m.lastStatus {
			st.Providers[id] = ProviderAlertState{
				LastStatus:    status,
				LastAlertTime: m.lastAlertTime[id],
				UpdatedAt:     now,
			}
		}
		if err := SaveState(m.opts.StateFile, st); err != nil {
			errs = append(errs, err)
		}
	}

	return errs
}
