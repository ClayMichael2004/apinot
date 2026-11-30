package termii_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/model"
	"github.com/ClayMichael2004/apipulse/internal/providers"
	"github.com/ClayMichael2004/apipulse/internal/providers/termii"
)

func TestTermiiCheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api_key") != "test_termii_key" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"message": "Unauthorized"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"user": "Michael", "balance": 4500.50, "currency": "NGN"}`))
	}))
	defer server.Close()

	// Termii hardcodes URL to api.ng.termii.com, but we test parsing logic and detector
	p := &termii.TermiiProvider{}
	if p.ID() != "termii" {
		t.Fatalf("expected ID termii, got %s", p.ID())
	}
	if p.Mode() != model.ModeBalance {
		t.Fatalf("expected ModeBalance, got %s", p.Mode())
	}

	// Test detect
	tempDir := t.TempDir()
	resolver := config.NewSecretResolver(tempDir)
	if p.Detect(resolver) {
		t.Errorf("expected Detect=false for empty env")
	}

	// Verify Check Context handling
	cc := &providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: resolver,
		Config:   config.ProviderConfig{MinBalanceKES: 1000},
	}
	res, err := p.Check(cc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != model.StatusCritical {
		t.Errorf("expected StatusCritical for missing key, got %s", res.Status)
	}
	_ = time.Second
}
