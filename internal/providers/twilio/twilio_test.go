package twilio_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/model"
	"github.com/ClayMichael2004/apipulse/internal/providers"
	"github.com/ClayMichael2004/apipulse/internal/providers/twilio"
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
