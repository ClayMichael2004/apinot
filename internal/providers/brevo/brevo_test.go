package brevo_test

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
	"github.com/ClayMichael2004/apinot/internal/providers/brevo"
)

func TestBrevoHTTPFixtures(t *testing.T) {
	tests := []struct {
		name           string
		status         int
		body           string
		expectedStatus model.StatusLevel
		expectedAmount float64
	}{
		{"Healthy credits", http.StatusOK, `{"email":"ops@acme.io","plan":[{"type":"payAsYouGo","credits":1200}]}`, model.StatusOK, 1200},
		{"Low credits warn", http.StatusOK, `{"email":"ops@acme.io","plan":[{"type":"payAsYouGo","credits":250}]}`, model.StatusWarn, 250},
		{"Zero credits critical", http.StatusOK, `{"email":"ops@acme.io","plan":[{"type":"payAsYouGo","credits":0}]}`, model.StatusCritical, 0},
		{"Unauthorized critical", http.StatusUnauthorized, `{"message":"Key not found"}`, model.StatusCritical, 0},
		{"Malformed JSON critical", http.StatusOK, `{bad-json`, model.StatusCritical, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			dir := t.TempDir()
			_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("BREVO_API_KEY=xkeysib-test-123\n"), 0644)

			p := &brevo.BrevoProvider{}
			res, err := p.CheckWithBaseURL(&providers.CheckContext{
				Ctx:      context.Background(),
				Client:   server.Client(),
				Resolver: config.NewSecretResolver(dir),
				Config:   config.ProviderConfig{MinCredits: 500},
			}, server.URL)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if res.Status != tc.expectedStatus {
				t.Fatalf("expected %s, got %s (%q)", tc.expectedStatus, res.Status, res.Error)
			}
			if tc.status == http.StatusOK && tc.body != `{bad-json` {
				if len(res.Balances) != 1 || res.Balances[0].Amount != tc.expectedAmount {
					t.Fatalf("expected Balances[0].Amount=%.0f, got %+v", tc.expectedAmount, res.Balances)
				}
			}
		})
	}
}

func TestBrevoMixedEmailAndSMSPlans(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"email":"ops@acme.io","plan":[{"type":"free","credits":100},{"type":"sms","credits":5000}]}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("BREVO_API_KEY=xkeysib-test-123\n"), 0644)

	p := &brevo.BrevoProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   srv.Client(),
		Resolver: config.NewSecretResolver(dir),
		Config:   config.ProviderConfig{MinCredits: 500},
	}, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != model.StatusWarn {
		t.Fatalf("expected StatusWarn (100 email credits < 500; SMS 5000 must not mask email), got %s (val=%q)", res.Status, res.Value)
	}
	if res.Balances[0].Amount != 100 {
		t.Fatalf("expected email Balances[0].Amount=100, got %+v", res.Balances)
	}
}
