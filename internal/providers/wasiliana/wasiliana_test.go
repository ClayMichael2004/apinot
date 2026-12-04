package wasiliana_test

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
	"github.com/ClayMichael2004/apinot/internal/providers/wasiliana"
)

func TestWasilianaHonestUnverifiedAndFailures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	// 1. Reachable gateway + valid key prefix -> StatusUnverified (honest probe, never false OK)
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("WASILIANA_API_KEY=wk_live_abcdef123456\n"), 0644)
	p := &wasiliana.WasilianaProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: config.NewSecretResolver(dir),
	}, server.URL)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Status != model.StatusUnverified {
		t.Fatalf("expected StatusUnverified for reachable gateway without balance/auth endpoint, got %s", res.Status)
	}

	// 2. Unusual short key format -> StatusWarn
	badDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(badDir, ".env"), []byte("WASILIANA_API_KEY=short\n"), 0644)
	resWarn, _ := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: config.NewSecretResolver(badDir),
	}, server.URL)
	if resWarn.Status != model.StatusWarn {
		t.Fatalf("expected StatusWarn for unusual short key, got %s", resWarn.Status)
	}

	// 3. Unreachable gateway -> StatusCritical
	closedURL := server.URL
	server.Close()
	resCrit, _ := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: config.NewSecretResolver(dir),
	}, closedURL)
	if resCrit.Status != model.StatusCritical {
		t.Fatalf("expected StatusCritical when gateway unreachable, got %s", resCrit.Status)
	}
}

func TestWasilianaGateway5xxIsCriticalAndTinyPrefixWarns(t *testing.T) {
	srv503 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv503.Close()

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("WASILIANA_API_KEY=wk_live_abcdef123456\n"), 0644)

	p := &wasiliana.WasilianaProvider{}
	res5xx, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   srv503.Client(),
		Resolver: config.NewSecretResolver(dir),
	}, srv503.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res5xx.Status != model.StatusCritical {
		t.Fatalf("expected StatusCritical on HTTP 503, got %s", res5xx.Status)
	}

	tinyDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tinyDir, ".env"), []byte("WASILIANA_API_KEY=wk_\n"), 0644)
	resTiny, _ := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   srv503.Client(),
		Resolver: config.NewSecretResolver(tinyDir),
	}, srv503.URL)
	if resTiny.Status != model.StatusWarn {
		t.Fatalf("expected StatusWarn for tiny 'wk_' key, got %s", resTiny.Status)
	}
}
