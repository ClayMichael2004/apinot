package twilio_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
	"github.com/ClayMichael2004/apinot/internal/providers/twilio"
)

func TestTwilioHTTPFixtures(t *testing.T) {
	tests := []struct {
		name           string
		status         int
		body           string
		expectedStatus model.StatusLevel
	}{
		{"Healthy USD", http.StatusOK, `{"account_sid":"AC123","balance":"24.50","currency":"USD"}`, model.StatusOK},
		{"Low USD warn", http.StatusOK, `{"account_sid":"AC123","balance":"3.25","currency":"USD"}`, model.StatusWarn},
		{"Zero USD critical", http.StatusOK, `{"account_sid":"AC123","balance":"0.00","currency":"USD"}`, model.StatusCritical},
		{"401 Unauthorized critical", http.StatusUnauthorized, `{"message":"Authenticate"}`, model.StatusCritical},
		{"Malformed JSON critical", http.StatusOK, `{bad`, model.StatusCritical},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			dir := t.TempDir()
			_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("TWILIO_ACCOUNT_SID=AC123456\nTWILIO_AUTH_TOKEN=tok_secret_123\n"), 0644)

			p := &twilio.TwilioProvider{}
			res, err := p.CheckWithBaseURL(&providers.CheckContext{
				Ctx:      context.Background(),
				Client:   server.Client(),
				Resolver: config.NewSecretResolver(dir),
				Config:   config.ProviderConfig{MinBalanceUSD: 5.0},
			}, server.URL)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if res.Status != tc.expectedStatus {
				t.Fatalf("expected %s, got %s (details=%q err=%q)", tc.expectedStatus, res.Status, res.Details, res.Error)
			}
		})
	}
}

func TestTwilioNonUSDAndNaNGuards(t *testing.T) {
	srvEUR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"account_sid":"AC123","balance":"4.00","currency":"EUR"}`))
	}))
	defer srvEUR.Close()

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("TWILIO_ACCOUNT_SID=AC123456\nTWILIO_AUTH_TOKEN=tok_secret_123\n"), 0644)

	p := &twilio.TwilioProvider{}
	resEUR, _ := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   srvEUR.Client(),
		Resolver: config.NewSecretResolver(dir),
		Config:   config.ProviderConfig{MinBalanceUSD: 10.0},
	}, srvEUR.URL)
	if resEUR.Status != model.StatusWarn || resEUR.Value != "EUR 4.00" {
		t.Fatalf("expected StatusWarn EUR 4.00 (< 10.0), got status=%s val=%q", resEUR.Status, resEUR.Value)
	}

	srvNaN := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"account_sid":"AC123","balance":"NaN","currency":"USD"}`))
	}))
	defer srvNaN.Close()
	resNaN, _ := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   srvNaN.Client(),
		Resolver: config.NewSecretResolver(dir),
	}, srvNaN.URL)
	if resNaN.Status != model.StatusUnknown {
		t.Fatalf("expected StatusUnknown for NaN balance, got %s", resNaN.Status)
	}
}
