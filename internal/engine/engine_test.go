package engine_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/engine"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
)

type panicProvider struct{}

func (p *panicProvider) ID() string                          { return "test_panic_provider" }
func (p *panicProvider) Name() string                        { return "Panic Test" }
func (p *panicProvider) Category() string                    { return "Test" }
func (p *panicProvider) Mode() model.ProviderMode            { return model.ModeProbe }
func (p *panicProvider) Detect(r *config.SecretResolver) bool { return false }
func (p *panicProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	panic("simulated unexpected provider crash")
}

type slowContextCheckProvider struct {
	deadlineDiff time.Duration
}

func (p *slowContextCheckProvider) ID() string                          { return "test_deadline_provider" }
func (p *slowContextCheckProvider) Name() string                        { return "Deadline Test" }
func (p *slowContextCheckProvider) Category() string                    { return "Test" }
func (p *slowContextCheckProvider) Mode() model.ProviderMode            { return model.ModeProbe }
func (p *slowContextCheckProvider) Detect(r *config.SecretResolver) bool { return false }
func (p *slowContextCheckProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	if deadline, ok := cc.Ctx.Deadline(); ok {
		p.deadlineDiff = time.Until(deadline)
	}
	return &model.ProviderResult{
		ID:     p.ID(),
		Name:   p.Name(),
		Status: model.StatusOK,
		Value:  "OK",
	}, nil
}

func TestEnginePanicIsolationAndCustomTimeout(t *testing.T) {
	deadlineProv := &slowContextCheckProvider{}
	providers.Register(&panicProvider{})
	providers.Register(deadlineProv)

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte(""), 0644)

	cfg := &config.Config{
		Version: 1,
		Providers: map[string]config.ProviderConfig{
			"test_panic_provider":    {Enabled: true},
			"test_deadline_provider": {Enabled: true},
			// Disable real network providers for isolated unit test
			"africas_talking": {Enabled: false},
			"mobilesasa":      {Enabled: false},
			"paystack":        {Enabled: false},
			"twilio":          {Enabled: false},
			"brevo":           {Enabled: false},
			"flutterwave":     {Enabled: false},
			"termii":          {Enabled: false},
			"wasiliana":       {Enabled: false},
			"daraja":          {Enabled: false},
			"openai":          {Enabled: false},
		},
	}

	eng := engine.NewEngine(cfg, config.NewSecretResolver(dir))
	res, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   10 * time.Second,
		Directory: dir,
		All:       true,
	})
	if err != nil {
		t.Fatalf("engine.Run failed: %v", err)
	}

	if res.Total != 2 {
		t.Fatalf("expected 2 results, got %d", res.Total)
	}
	if deadlineProv.deadlineDiff < 8*time.Second {
		t.Fatalf("expected engine context deadline >= 8s when Timeout=10s, got %v", deadlineProv.deadlineDiff)
	}

	var sawPanicRecovered bool
	for _, r := range res.Results {
		if r.ID == "test_panic_provider" {
			if r.Status != model.StatusCritical || !strings.Contains(r.Error, "panic") {
				t.Fatalf("expected recovered panic as StatusCritical, got %+v", r)
			}
			sawPanicRecovered = true
		}
	}
	if !sawPanicRecovered {
		t.Fatalf("did not find recovered panic provider result")
	}
}

type redirectAndSecretTestProvider struct {
	redirectURL string
}

func (p *redirectAndSecretTestProvider) ID() string                          { return "test_redirect_secret" }
func (p *redirectAndSecretTestProvider) Name() string                        { return "Redirect & Secret Test" }
func (p *redirectAndSecretTestProvider) Category() string                    { return "Test" }
func (p *redirectAndSecretTestProvider) Mode() model.ProviderMode            { return model.ModeProbe }
func (p *redirectAndSecretTestProvider) Detect(r *config.SecretResolver) bool { return false }
func (p *redirectAndSecretTestProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	sec := cc.Resolver.Get("TEST_SECRET_TOKEN")
	req, _ := http.NewRequestWithContext(cc.Ctx, http.MethodGet, p.redirectURL, nil)
	req.Header.Set("Authorization", "Bearer "+sec)
	resp, err := cc.Client.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusFound || resp.StatusCode == http.StatusMovedPermanently {
		return &model.ProviderResult{
			ID:      p.ID(),
			Name:    p.Name(),
			Status:  model.StatusCritical,
			Error:   "refused redirect while sending " + sec,
			Details: "token leak test " + sec,
		}, nil
	}
	return &model.ProviderResult{ID: p.ID(), Name: p.Name(), Status: model.StatusOK}, nil
}

func TestEngineBlocksRedirectsAndScrubsSecrets(t *testing.T) {
	evilReached := false
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evilReached = true
		w.WriteHeader(http.StatusOK)
	}))
	defer evil.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL, http.StatusFound)
	}))
	defer redirector.Close()

	providers.Register(&redirectAndSecretTestProvider{redirectURL: redirector.URL})

	dir := t.TempDir()
	secretVal := "LIVE_SECRET_NEVER_LEAK_XYZ123"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("TEST_SECRET_TOKEN="+secretVal+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Version: 1,
		Providers: map[string]config.ProviderConfig{
			"test_redirect_secret": {Enabled: true},
			"test_panic_provider":  {Enabled: false},
			"test_deadline_provider": {Enabled: false},
			"africas_talking":      {Enabled: false},
			"mobilesasa":           {Enabled: false},
			"paystack":             {Enabled: false},
			"twilio":               {Enabled: false},
			"brevo":                {Enabled: false},
			"flutterwave":          {Enabled: false},
			"termii":               {Enabled: false},
			"wasiliana":            {Enabled: false},
			"daraja":               {Enabled: false},
			"openai":               {Enabled: false},
		},
	}

	eng := engine.NewEngine(cfg, config.NewSecretResolver(dir))
	res, err := eng.Run(context.Background(), engine.CheckOptions{Timeout: 5 * time.Second, Directory: dir, All: true})
	if err != nil {
		t.Fatalf("engine.Run failed: %v", err)
	}
	if evilReached {
		t.Fatalf("HTTP client followed 302 redirect to external target")
	}
	if len(res.Results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(res.Results))
	}
	r := res.Results[0]
	if strings.Contains(r.Error, secretVal) || strings.Contains(r.Details, secretVal) {
		t.Fatalf("engine failed to scrub secret from error/details: %+v", r)
	}
	if !strings.Contains(r.Error, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] in scrubbed error, got %q", r.Error)
	}
}

type missingKeyTestProvider struct{}

func (p *missingKeyTestProvider) ID() string                          { return "test_explicit_missing" }
func (p *missingKeyTestProvider) Name() string                        { return "Explicit Missing Test" }
func (p *missingKeyTestProvider) Category() string                    { return "Test" }
func (p *missingKeyTestProvider) Mode() model.ProviderMode            { return model.ModeProbe }
func (p *missingKeyTestProvider) Detect(r *config.SecretResolver) bool { return false }
func (p *missingKeyTestProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return &model.ProviderResult{
		ID:     p.ID(),
		Name:   p.Name(),
		Status: model.StatusCritical,
		Error:  "Missing required env var",
	}, nil
}

func TestEngineRunsExplicitEnabledProvidersWhenMissingAndDryRun(t *testing.T) {
	providers.Register(&missingKeyTestProvider{})

	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.ExplicitProviders = map[string]bool{
		"test_explicit_missing": true,
	}

	eng := engine.NewEngine(cfg, config.NewSecretResolver(dir))
	res, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   5 * time.Second,
		Directory: dir,
		Providers: []string{"test_explicit_missing"},
	})
	if err != nil {
		t.Fatalf("engine.Run failed: %v", err)
	}
	if res.Total != 1 || res.CritCount != 1 {
		t.Fatalf("expected explicitly enabled missing provider to run and fail CRITICAL, got %+v", res)
	}

	// Dry-run mode checks config & detection without calling Check()
	dryRes, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   5 * time.Second,
		Directory: dir,
		Providers: []string{"test_explicit_missing"},
		DryRun:    true,
	})
	if err != nil {
		t.Fatalf("engine.Run DryRun failed: %v", err)
	}
	if dryRes.Total != 1 || dryRes.Results[0].Value != "DRY-RUN (no network call)" {
		t.Fatalf("unexpected dry-run result: %+v", dryRes.Results)
	}
}

type retryAndExplainTestProvider struct {
	id  string
	url string
}

func (p *retryAndExplainTestProvider) ID() string                          { return p.id }
func (p *retryAndExplainTestProvider) Name() string                        { return p.id }
func (p *retryAndExplainTestProvider) Category() string                    { return "Test" }
func (p *retryAndExplainTestProvider) Mode() model.ProviderMode            { return model.ModeProbe }
func (p *retryAndExplainTestProvider) Detect(r *config.SecretResolver) bool { return false }
func (p *retryAndExplainTestProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	req, _ := http.NewRequestWithContext(cc.Ctx, http.MethodGet, p.url, nil)
	resp, err := cc.Client.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &model.ProviderResult{
			ID:     p.ID(),
			Name:   p.Name(),
			Status: model.StatusCritical,
			Error:  fmt.Sprintf("HTTP %d ResultCode: 1037", resp.StatusCode),
		}, nil
	}
	return &model.ProviderResult{ID: p.ID(), Name: p.Name(), Status: model.StatusOK, Value: "OK"}, nil
}

func TestEngineTransientRetryAndAutoExplainSuggestion(t *testing.T) {
	// 1. 503 followed by 200 succeeds cleanly via engine retryingTransport
	var hits503 atomic.Int32
	srv503 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits503.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv503.Close()

	// 2. 401 does NOT retry (1 hit) and auto-attaches translator.Explain suggestion for ResultCode: 1037
	var hits401 atomic.Int32
	srv401 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits401.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv401.Close()

	providers.Register(&retryAndExplainTestProvider{id: "test_retry_503", url: srv503.URL})
	providers.Register(&retryAndExplainTestProvider{id: "test_noret_401", url: srv401.URL})

	dir := t.TempDir()
	eng := engine.NewEngine(config.DefaultConfig(), config.NewSecretResolver(dir))
	res, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   5 * time.Second,
		Directory: dir,
		Providers: []string{"test_retry_503", "test_noret_401"},
	})
	if err != nil {
		t.Fatalf("engine.Run failed: %v", err)
	}
	if hits503.Load() != 2 {
		t.Fatalf("expected 503 endpoint to be retried once (2 hits), got %d", hits503.Load())
	}
	if hits401.Load() != 1 {
		t.Fatalf("expected 401 endpoint not to retry (1 hit), got %d", hits401.Load())
	}

	for _, r := range res.Results {
		if r.ID == "test_retry_503" && r.Status != model.StatusOK {
			t.Fatalf("expected retry 503 to recover to OK, got %+v", r)
		}
		if r.ID == "test_noret_401" {
			if !strings.Contains(r.Suggestion, "DS Timeout") {
				t.Fatalf("expected auto-attached DS Timeout suggestion, got %q", r.Suggestion)
			}
		}
	}
}
