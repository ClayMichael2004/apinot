package paystack_test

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
	"github.com/ClayMichael2004/apipulse/internal/providers/paystack"
)

func TestPaystackMultiCurrencyAndHTTPFixtures(t *testing.T) {
	tests := []struct {
		name           string
		status         int
		body           string
		expectedStatus model.StatusLevel
	}{
		{"Healthy KES and NGN", http.StatusOK, `{"status":true,"data":[{"currency":"KES","balance":850000},{"currency":"NGN","balance":900000}]}`, model.StatusOK},
		{"Drained KES not masked by NGN", http.StatusOK, `{"status":true,"data":[{"currency":"KES","balance":0},{"currency":"NGN","balance":900000}]}`, model.StatusCritical},
		{"Low USD balance warns", http.StatusOK, `{"status":true,"data":[{"currency":"KES","balance":850000},{"currency":"USD","balance":250}]}`, model.StatusWarn},
		{"401 Unauthorized critical", http.StatusUnauthorized, `{"status":false,"message":"Invalid key"}`, model.StatusCritical},
		{"Malformed JSON critical", http.StatusOK, `{invalid`, model.StatusCritical},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			dir := t.TempDir()
			_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("PAYSTACK_SECRET_KEY=sk_test_123456\n"), 0644)

			p := &paystack.PaystackProvider{}
			res, err := p.CheckWithBaseURL(&providers.CheckContext{
				Ctx:      context.Background(),
				Client:   server.Client(),
				Resolver: config.NewSecretResolver(dir),
				Config:   config.ProviderConfig{MinBalanceKES: 5000, MinBalanceUSD: 5},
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
