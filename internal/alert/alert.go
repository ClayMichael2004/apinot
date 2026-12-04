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

// UpdateDestinations refreshes live webhook destinations and severity filters across watch cycles.
func (m *Manager) UpdateDestinations(webhooks []WebhookDestination, onWarning, onCritical *bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.opts.Webhooks = webhooks
	m.opts.OnWarning = onWarning
	m.opts.OnCritical = onCritical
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
	hadInitialLoadErr := false
	if m.loadErr != nil {
		errs = append(errs, m.loadErr)
		m.loadErr = nil
		hadInitialLoadErr = true
	}

	var diskState *PersistedState
	if m.opts.StateFile != "" {
		unlock, lockErr := acquireStateLock(m.opts.StateFile)
		if lockErr != nil {
			errs = append(errs, lockErr)
		} else {
			defer unlock()
		}

		loaded, loadErr := LoadState(m.opts.StateFile)
		if loadErr != nil {
			if !hadInitialLoadErr {
				errs = append(errs, loadErr)
			}
		} else {
			diskState = loaded
			for id, ps := range diskState.Providers {
				m.lastStatus[id] = ps.LastStatus
				m.lastAlertTime[id] = ps.LastAlertTime
			}
		}
	}

	touchedIDs := make(map[string]bool, len(results))
	for _, r := range results {
		// Transient UNKNOWN / UNVERIFIED probe states must not overwrite incident history or suppress recovery.
		if r.Status == model.StatusUnknown || r.Status == model.StatusUnverified {
			continue
		}
		touchedIDs[r.ID] = true

		prevStatus := m.lastStatus[r.ID]
		lastSent := m.lastAlertTime[r.ID]
		now := time.Now()

		shouldAlert := false
		isRecovery := false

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
			// Only update lastStatus to OK (or non-alerting healthy state); never record suppressed
			// WARN/CRITICAL transitions as active incidents so they don't emit spurious recovery alerts later.
			if r.Status == model.StatusOK {
				m.lastStatus[r.ID] = r.Status
			}
			continue
		}

		desktopAttempted, desktopOK := false, false

		// 1. Dispatch Desktop Notification
		if m.opts.EnableDesktop {
			desktopAttempted = true
			title := fmt.Sprintf("apinot: %s Alert", r.Name)
			msg := fmt.Sprintf("[%s] %s: %s", r.Status, r.Category, r.Value)
			urgency := "normal"
			if r.Status == model.StatusCritical {
				urgency = "critical"
			}
			if isRecovery {
				title = fmt.Sprintf("apinot: %s Recovered", r.Name)
				urgency = "normal"
				if r.Mode == model.ModeProbe {
					msg = fmt.Sprintf("✅ Health restored: %s", r.Value)
				} else {
					msg = fmt.Sprintf("✅ Balance restored to %s", r.Value)
				}
			} else if r.Details != "" {
				msg += fmt.Sprintf(" (%s)", r.Details)
			} else if r.Error != "" {
				msg = fmt.Sprintf("[%s] %s: %s", r.Status, r.Category, r.Error)
			}

			if err := SendDesktopNotificationContext(ctx, title, msg, urgency); err != nil {
				errs = append(errs, fmt.Errorf("desktop alert failed for %s: %w", r.ID, err))
			} else {
				desktopOK = true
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

		webhooksAttempted := len(targets)
		webhooksOK := 0
		for _, target := range targets {
			if err := SendWebhookEvent(ctx, m.client, target.URL, r, isRecovery); err != nil {
				errs = append(errs, fmt.Errorf("webhook %q (%s) failed for %s: %w", target.Name, config.Redact(target.URL), r.ID, err))
			} else {
				webhooksOK++
			}
		}

		// Advance cooldown when all configured webhooks succeeded (or if no remote webhooks were configured
		// and desktop notification succeeded or no alert channels exist). Prevents silent 4h drops on partial webhook failures.
		deliveryConfirmed := false
		if webhooksAttempted > 0 {
			deliveryConfirmed = webhooksOK == webhooksAttempted
		} else if !desktopAttempted || desktopOK {
			deliveryConfirmed = true
		}

		if deliveryConfirmed {
			m.lastStatus[r.ID] = r.Status
			m.lastAlertTime[r.ID] = now
		}
	}

	if m.opts.StateFile != "" {
		if diskState == nil {
			diskState = &PersistedState{
				Version:   1,
				Providers: make(map[string]ProviderAlertState, len(m.lastStatus)),
			}
		}
		if diskState.Providers == nil {
			diskState.Providers = make(map[string]ProviderAlertState, len(m.lastStatus))
		}
		now := time.Now().UTC()
		for id := range touchedIDs {
			if status, ok := m.lastStatus[id]; ok {
				diskState.Providers[id] = ProviderAlertState{
					LastStatus:    status,
					LastAlertTime: m.lastAlertTime[id],
					UpdatedAt:     now,
				}
			}
		}
		if err := SaveState(m.opts.StateFile, diskState); err != nil {
			errs = append(errs, err)
		}
	}

	return errs
}
