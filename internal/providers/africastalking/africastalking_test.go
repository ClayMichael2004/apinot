package africastalking_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/model"
	"github.com/ClayMichael2004/apipulse/internal/providers"
	"github.com/ClayMichael2004/apipulse/internal/providers/africastalking"
)

func TestAfricaTalkingMissingKeyMakesZeroHTTPCalls(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := &africastalking.AfricaTalkingProvider{}
	resolver := config.NewSecretResolver(t.TempDir())
	cc := &providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: resolver,
		Config:   config.ProviderConfig{},
	}

	res, err := p.CheckWithBaseURL(cc, server.URL)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Status != model.StatusCritical {
		t.Fatalf("expected StatusCritical, got %s", res.Status)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP calls when API key is missing, got %d", hits.Load())
	}
}

func TestAfricaTalkingBalanceParsingAndThresholds(t *testing.T) {
	tests := []struct {
		name           string
		balancePayload string
		expectedStatus model.StatusLevel
	}{
		{"Comma formatted KES healthy", `{"UserData":{"balance":"KES 1,450.0000"}}`, model.StatusOK},
		{"Low KES warning", `{"UserData":{"balance":"KES 150.0000"}}`, model.StatusWarn},
		{"Zero KES critical", `{"UserData":{"balance":"KES 0.0000"}}`, model.StatusCritical},
		{"USD uses USD threshold", `{"UserData":{"balance":"USD 10.00"}}`, model.StatusOK},
		{"Unparseable returns Unknown", `{"UserData":{"balance":"INVALID"}}`, model.StatusUnknown},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("apiKey") != "at_test_key" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(tc.balancePayload))
			}))
			defer server.Close()

			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("AT_API_KEY=at_test_key\nAT_USERNAME=canessms\n"), 0644); err != nil {
				t.Fatal(err)
			}

			p := &africastalking.AfricaTalkingProvider{}
			cc := &providers.CheckContext{
				Ctx:      context.Background(),
				Client:   server.Client(),
				Resolver: config.NewSecretResolver(dir),
				Config:   config.ProviderConfig{MinBalanceKES: 500, MinBalanceUSD: 5},
			}

			res, err := p.CheckWithBaseURL(cc, server.URL)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res.Status != tc.expectedStatus {
				t.Fatalf("expected %s, got %s (details=%q, err=%q)", tc.expectedStatus, res.Status, res.Details, res.Error)
			}
		})
	}
}

func TestAfricaTalkingMissingUsernameFailsCritical(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("AT_API_KEY=at_live_123\n"), 0644); err != nil {
		t.Fatal(err)
	}
	p := &africastalking.AfricaTalkingProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Resolver: config.NewSecretResolver(dir),
	}, "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Status != model.StatusCritical {
		t.Fatalf("expected StatusCritical when AT_USERNAME is missing, got %s", res.Status)
	}
}
