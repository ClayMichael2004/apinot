package alert_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ClayMichael2004/apipulse/internal/alert"
	"github.com/ClayMichael2004/apipulse/internal/model"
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

func TestWebhookFormats(t *testing.T) {
	tests := []struct {
		name       string
		urlPath    string
		expectPath string
	}{
		{"Slack", "https://hooks.slack.com/services/T00/B00/X00", "hooks.slack.com"},
		{"Discord", "https://discord.com/api/webhooks/123/abc", "discord.com/api/webhooks"},
		{"Generic", "https://api.mycompany.com/webhook", "generic"},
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

			err := alert.SendWebhook(context.Background(), nil, server.URL, res)
			if err != nil {
				t.Fatalf("SendWebhook failed: %v", err)
			}
		})
	}
}
