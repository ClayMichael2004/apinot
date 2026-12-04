package daraja_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
	"github.com/ClayMichael2004/apinot/internal/providers/daraja"
)

func TestDarajaOAuthAndEnvironmentValidation(t *testing.T) {
	tests := []struct {
		name           string
		envContent     string
		status         int
		body           string
		expectedStatus model.StatusLevel
		detailContains string
	}{
		{"Valid Sandbox token", "MPESA_CONSUMER_KEY=key123\nMPESA_CONSUMER_SECRET=sec123\n", http.StatusOK, `{"access_token":"tok_abc","expires_in":"3599"}`, model.StatusOK, "default sandbox"},
		{"Valid Production token", "MPESA_CONSUMER_KEY=key123\nMPESA_CONSUMER_SECRET=sec123\nMPESA_ENV=production\n", http.StatusOK, `{"access_token":"tok_live","expires_in":"3599"}`, model.StatusOK, "Production"},
		{"Env mismatch diagnostic on 401", "MPESA_CONSUMER_KEY=key123\nMPESA_CONSUMER_SECRET=sec123\nMPESA_ENV=sandbox\n", http.StatusUnauthorized, `{"error":"invalid_client"}`, model.StatusCritical, "MPESA_ENV=production"},
		{"Invalid env value rejected", "MPESA_CONSUMER_KEY=key123\nMPESA_CONSUMER_SECRET=sec123\nMPESA_ENV=staging\n", http.StatusOK, ``, model.StatusCritical, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			dir := t.TempDir()
			_ = os.WriteFile(filepath.Join(dir, ".env"), []byte(tc.envContent), 0644)

			p := &daraja.DarajaProvider{}
			res, err := p.CheckWithBaseURL(&providers.CheckContext{
				Ctx:      context.Background(),
				Client:   server.Client(),
				Resolver: config.NewSecretResolver(dir),
				Config:   config.ProviderConfig{},
			}, server.URL)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if res.Status != tc.expectedStatus {
				t.Fatalf("expected %s, got %s (details=%q err=%q)", tc.expectedStatus, res.Status, res.Details, res.Error)
			}
			if tc.detailContains != "" && !strings.Contains(res.Details, tc.detailContains) {
				t.Fatalf("expected Details to contain %q, got %q", tc.detailContains, res.Details)
			}
		})
	}
}

func TestDarajaExplicitConfigEnvironmentBeatsDotenv(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"access_token":"tok_prod","expires_in":"3599"}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("MPESA_CONSUMER_KEY=k123\nMPESA_CONSUMER_SECRET=s123\nMPESA_ENV=sandbox\n"), 0644)

	p := &daraja.DarajaProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   srv.Client(),
		Resolver: config.NewSecretResolver(dir),
		Config:   config.ProviderConfig{Environment: "production"},
	}, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Value, "Production") {
		t.Fatalf("expected explicit YAML environment=production to beat MPESA_ENV=sandbox, got %q", res.Value)
	}
}
