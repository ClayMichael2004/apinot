package flutterwave_test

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
	"github.com/ClayMichael2004/apipulse/internal/providers/flutterwave"
)

func TestFlutterwaveMultiCurrencyAndFixtures(t *testing.T) {
	tests := []struct {
		name           string
		status         int
		body           string
		expectedStatus model.StatusLevel
	}{
		{"Healthy multi-currency", http.StatusOK, `{"status":"success","data":[{"currency":"KES","available_balance":12000},{"currency":"USD","available_balance":50}]}`, model.StatusOK},
		{"Drained first currency not overwritten by second", http.StatusOK, `{"status":"success","data":[{"currency":"KES","available_balance":0},{"currency":"NGN","available_balance":90000}]}`, model.StatusCritical},
		{"Low USD warn", http.StatusOK, `{"status":"success","data":[{"currency":"KES","available_balance":15000},{"currency":"USD","available_balance":2}]}`, model.StatusWarn},
		{"401 Unauthorized critical", http.StatusUnauthorized, `{"status":"error","message":"Invalid key"}`, model.StatusCritical},
		{"Malformed JSON critical", http.StatusOK, `not json`, model.StatusCritical},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			dir := t.TempDir()
			_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("FLW_SECRET_KEY=FLWSECK_TEST-123\n"), 0644)

			p := &flutterwave.FlutterwaveProvider{}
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
