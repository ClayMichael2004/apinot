package alert_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ClayMichael2004/apinot/internal/alert"
	"github.com/ClayMichael2004/apinot/internal/model"
)

func TestAlertCooldownAndRecovery(t *testing.T) {
	webhookReceived := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookReceived++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	mgr := alert.NewManager(alert.Options{
		EnableDesktop: false,
		WebhookURL:    server.URL,
		Cooldown:      1 * time.Hour,
	})

	ctx := context.Background()

	// 1. Initial run: OK status (should not alert)
	resOK := []model.ProviderResult{
		{ID: "africas_talking", Name: "Africa's Talking", Status: model.StatusOK, Value: "KES 2,000.00"},
	}
	mgr.Process(ctx, resOK)
	if webhookReceived != 0 {
		t.Fatalf("expected 0 webhooks for OK status, got %d", webhookReceived)
	}

	// 2. Balance drops to WARN: should alert immediately!
	resWarn := []model.ProviderResult{
		{ID: "africas_talking", Name: "Africa's Talking", Status: model.StatusWarn, Value: "KES 400.00"},
	}
	mgr.Process(ctx, resWarn)
	if webhookReceived != 1 {
		t.Fatalf("expected 1 webhook on state change to WARN, got %d", webhookReceived)
	}

	// 3. Second run with same WARN status within cooldown: should NOT alert
	mgr.Process(ctx, resWarn)
	if webhookReceived != 1 {
		t.Fatalf("expected still 1 webhook due to cooldown, got %d", webhookReceived)
	}

	// 4. Status worsens to CRITICAL: should alert immediately!
	resCrit := []model.ProviderResult{
		{ID: "africas_talking", Name: "Africa's Talking", Status: model.StatusCritical, Value: "KES 0.00"},
	}
	mgr.Process(ctx, resCrit)
	if webhookReceived != 2 {
		t.Fatalf("expected 2 webhooks on transition to CRITICAL, got %d", webhookReceived)
	}

	// 5. User tops up wallet (status recovers to OK): should send recovery alert!
	mgr.Process(ctx, resOK)
	if webhookReceived != 3 {
		t.Fatalf("expected 3 webhooks after recovery to OK, got %d", webhookReceived)
	}
}

func TestWebhookFormatsAndNilContext(t *testing.T) {
	tests := []struct {
		name string
	}{
		{"Slack"},
		{"Discord"},
		{"Generic"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Content-Type") != "application/json" {
					t.Errorf("expected application/json Content-Type, got %s", r.Header.Get("Content-Type"))
				}
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			res := model.ProviderResult{
				ID:       "paystack",
				Name:     "Paystack",
				Category: "Payouts",
				Status:   model.StatusWarn,
				Value:    "KES 1,200.00",
			}

			// Passing nil context must not panic
			if err := alert.SendWebhook(nil, nil, server.URL, res); err != nil {
				t.Fatalf("SendWebhook failed: %v", err)
			}
		})
	}
}

func TestWebhookErrorDoesNotLeakSecretAndOnWarningFilter(t *testing.T) {
	secretToken := "SUPER_SECRET_DISCORD_TOKEN_99999"
	// Use unreachable localhost closed port
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := server.URL + "/api/webhooks/123/" + secretToken
	server.Close()

	disableWarn := false
	enableCrit := true

	mgr := alert.NewManager(alert.Options{
		EnableDesktop: false,
		Webhooks: []alert.WebhookDestination{
			{Name: "discord", URL: closedURL},
		},
		OnWarning:  &disableWarn,
		OnCritical: &enableCrit,
	})

	// Warning should be filtered out (0 errors returned)
	errs := mgr.Process(context.Background(), []model.ProviderResult{
		{ID: "at", Name: "Africa's Talking", Status: model.StatusWarn, Value: "KES 200"},
	})
	if len(errs) != 0 {
		t.Fatalf("expected warning to be suppressed when OnWarning=false, got errs: %v", errs)
	}

	// Critical should trigger and error must NOT leak secretToken
	errs = mgr.Process(context.Background(), []model.ProviderResult{
		{ID: "at", Name: "Africa's Talking", Status: model.StatusCritical, Value: "KES 0"},
	})
	if len(errs) != 1 {
		t.Fatalf("expected 1 webhook failure error, got %d", len(errs))
	}
	if strings.Contains(errs[0].Error(), secretToken) {
		t.Fatalf("alert manager error leaked webhook token: %v", errs[0])
	}
}

func TestPersistentStateAcrossManagers(t *testing.T) {
	received := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	statePath := filepath.Join(t.TempDir(), "state", "state.json")
	opts := alert.Options{
		EnableDesktop: false,
		WebhookURL:    server.URL,
		Cooldown:      2 * time.Hour,
		StateFile:     statePath,
	}

	warnRes := []model.ProviderResult{
		{ID: "africas_talking", Name: "Africa's Talking", Status: model.StatusWarn, Value: "KES 300.00"},
	}
	okRes := []model.ProviderResult{
		{ID: "africas_talking", Name: "Africa's Talking", Status: model.StatusOK, Value: "KES 3000.00"},
	}

	// Run 1: simulated cron `--once` triggers WARN alert and writes state.json
	mgr1 := alert.NewManager(opts)
	if errs := mgr1.Process(context.Background(), warnRes); len(errs) != 0 {
		t.Fatalf("mgr1 process errors: %v", errs)
	}
	if received != 1 {
		t.Fatalf("expected 1 webhook on initial warn, got %d", received)
	}

	// Verify 0600 permissions on state.json
	info, err := os.Stat(statePath)
	if err != nil {
		t.Fatalf("expected state file %s to exist: %v", statePath, err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Fatalf("expected state file permissions 0600, got %o", perm)
		}
	}

	// Run 2: fresh Manager instance (simulates next cron invocation 15m later) must suppress duplicate WARN
	mgr2 := alert.NewManager(opts)
	if errs := mgr2.Process(context.Background(), warnRes); len(errs) != 0 {
		t.Fatalf("mgr2 process errors: %v", errs)
	}
	if received != 1 {
		t.Fatalf("expected persistent cooldown to suppress second warn, got %d webhooks", received)
	}

	// Run 3: fresh Manager sees recovery to OK and dispatches recovery alert
	mgr3 := alert.NewManager(opts)
	if errs := mgr3.Process(context.Background(), okRes); len(errs) != 0 {
		t.Fatalf("mgr3 process errors: %v", errs)
	}
	if received != 2 {
		t.Fatalf("expected recovery webhook across restarts, got %d webhooks", received)
	}
}

func TestFailedWebhookDoesNotAdvanceCooldown(t *testing.T) {
	failAll := true
	delivered := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failAll {
			w.WriteHeader(http.StatusBadRequest) // Non-retryable 400 keeps test instantaneous
			return
		}
		delivered++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	statePath := filepath.Join(t.TempDir(), "state.json")
	opts := alert.Options{
		EnableDesktop: false,
		WebhookURL:    server.URL,
		Cooldown:      4 * time.Hour,
		StateFile:     statePath,
	}

	critRes := []model.ProviderResult{
		{ID: "paystack", Name: "Paystack", Status: model.StatusCritical, Value: "KES 0.00"},
	}

	// Tick 1: webhook fails -> Process returns error AND must NOT record cooldown/status
	mgr1 := alert.NewManager(opts)
	if errs := mgr1.Process(context.Background(), critRes); len(errs) != 1 {
		t.Fatalf("expected 1 webhook failure error, got %d (%v)", len(errs), errs)
	}

	// Tick 2: webhook recovers -> fresh Manager must retry immediately instead of sleeping 4h!
	failAll = false
	mgr2 := alert.NewManager(opts)
	if errs := mgr2.Process(context.Background(), critRes); len(errs) != 0 {
		t.Fatalf("expected successful retry on tick 2, got %v", errs)
	}
	if delivered != 1 {
		t.Fatalf("expected immediate retry delivery on tick 2, got %d", delivered)
	}
}

func TestSuppressedWarningDoesNotEmitSpuriousRecoveryAndUnknownKeepsState(t *testing.T) {
	received := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	disableWarn := false
	enableCrit := true
	mgr := alert.NewManager(alert.Options{
		EnableDesktop: false,
		WebhookURL:    server.URL,
		Cooldown:      time.Hour,
		OnWarning:     &disableWarn,
		OnCritical:    &enableCrit,
	})

	// 1. WARN when OnWarning=false -> suppressed, then OK -> NO spurious recovery webhook!
	mgr.Process(context.Background(), []model.ProviderResult{{ID: "p1", Name: "P1", Status: model.StatusWarn}})
	mgr.Process(context.Background(), []model.ProviderResult{{ID: "p1", Name: "P1", Status: model.StatusOK}})
	if received != 0 {
		t.Fatalf("expected 0 webhooks (no spurious recovery for suppressed WARN), got %d", received)
	}

	// 2. CRITICAL -> UNKNOWN -> CRITICAL within cooldown must NOT double-alert
	mgr.Process(context.Background(), []model.ProviderResult{{ID: "p2", Name: "P2", Status: model.StatusCritical}})
	mgr.Process(context.Background(), []model.ProviderResult{{ID: "p2", Name: "P2", Status: model.StatusUnknown}})
	mgr.Process(context.Background(), []model.ProviderResult{{ID: "p2", Name: "P2", Status: model.StatusCritical}})
	if received != 1 {
		t.Fatalf("expected UNKNOWN glitch not to re-trigger CRITICAL alert, got %d", received)
	}

	// 3. Recovery from CRITICAL after UNKNOWN still fires
	mgr.Process(context.Background(), []model.ProviderResult{{ID: "p2", Name: "P2", Status: model.StatusOK}})
	if received != 2 {
		t.Fatalf("expected recovery after CRITICAL -> UNKNOWN -> OK, got %d", received)
	}
}

func TestSharedStatePreservesOtherProvidersAndPreventsDoubleAlertRace(t *testing.T) {
	// Test A: Two separate Managers sharing state.json for different providers preserve BOTH entries.
	statePathA := filepath.Join(t.TempDir(), "state.json")
	mgrAT := alert.NewManager(alert.Options{
		EnableDesktop: false,
		Cooldown:      time.Hour,
		StateFile:     statePathA,
	})
	mgrPaystack := alert.NewManager(alert.Options{
		EnableDesktop: false,
		Cooldown:      time.Hour,
		StateFile:     statePathA,
	})

	if errs := mgrAT.Process(context.Background(), []model.ProviderResult{
		{ID: "africas_talking", Name: "Africa's Talking", Status: model.StatusWarn, Value: "KES 200.00"},
	}); len(errs) != 0 {
		t.Fatalf("mgrAT errors: %v", errs)
	}
	if errs := mgrPaystack.Process(context.Background(), []model.ProviderResult{
		{ID: "paystack", Name: "Paystack", Status: model.StatusCritical, Value: "AUTH ERROR"},
	}); len(errs) != 0 {
		t.Fatalf("mgrPaystack errors: %v", errs)
	}

	st, err := alert.LoadState(statePathA)
	if err != nil {
		t.Fatalf("LoadState error: %v", err)
	}
	if st.Providers["africas_talking"].LastStatus != model.StatusWarn {
		t.Fatalf("expected africas_talking preserved with WARN, got %q", st.Providers["africas_talking"].LastStatus)
	}
	if st.Providers["paystack"].LastStatus != model.StatusCritical {
		t.Fatalf("expected paystack preserved with CRITICAL, got %q", st.Providers["paystack"].LastStatus)
	}

	// Test B: Two goroutines with separate Managers sharing state.json concurrently check the SAME failing provider.
	var delivered atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		delivered.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	statePathB := filepath.Join(t.TempDir(), "race-state.json")
	optsB := alert.Options{
		EnableDesktop: false,
		WebhookURL:    server.URL,
		Cooldown:      time.Hour,
		StateFile:     statePathB,
	}
	mgr1 := alert.NewManager(optsB)
	mgr2 := alert.NewManager(optsB)

	twilioCrit := []model.ProviderResult{
		{ID: "twilio", Name: "Twilio", Status: model.StatusCritical, Value: "USD 0.00"},
	}

	startGate := make(chan struct{})
	var wg sync.WaitGroup
	for _, mgr := range []*alert.Manager{mgr1, mgr2} {
		wg.Add(1)
		go func(m *alert.Manager) {
			defer wg.Done()
			<-startGate
			if errs := m.Process(context.Background(), twilioCrit); len(errs) != 0 {
				t.Errorf("concurrent Process error: %v", errs)
			}
		}(mgr)
	}
	close(startGate)
	wg.Wait()

	if got := delivered.Load(); got != 1 {
		t.Fatalf("expected exactly 1 webhook across locked concurrent Managers, got %d", got)
	}
}
