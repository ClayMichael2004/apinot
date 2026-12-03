package termii_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/model"
	"github.com/ClayMichael2004/apipulse/internal/providers"
	"github.com/ClayMichael2004/apipulse/internal/providers/termii"
)

func TestTermiiCheckAndErrorRedaction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api_key") != "SECRET_TERMII_123" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message": "Unauthorized"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"user": "Michael", "balance": 4500.50, "currency": "NGN"}`))
	}))

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("TERMII_API_KEY=SECRET_TERMII_123\n"), 0644); err != nil {
		t.Fatal(err)
	}

	p := &termii.TermiiProvider{}
	resolver := config.NewSecretResolver(dir)
	cc := &providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: resolver,
		Config:   config.ProviderConfig{MinBalanceKES: 1000},
	}

	res, err := p.CheckWithBaseURL(cc, server.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != model.StatusOK || res.Value != "NGN 4500.50" {
		t.Fatalf("expected OK NGN 4500.50, got %s %q", res.Status, res.Value)
	}

	// Close server and force network error; confirm secret api_key does not leak in res.Error
	closedURL := server.URL
	server.Close()
	errRes, err := p.CheckWithBaseURL(cc, closedURL)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if errRes.Status != model.StatusCritical {
		t.Fatalf("expected StatusCritical on closed server, got %s", errRes.Status)
	}
	if strings.Contains(errRes.Error, "SECRET_TERMII_123") {
		t.Fatalf("Termii error leaked secret api_key: %s", errRes.Error)
	}
}
