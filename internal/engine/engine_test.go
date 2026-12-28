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
	_ "github.com/ClayMichael2004/apinot/internal/providers/africastalking"
	_ "github.com/ClayMichael2004/apinot/internal/providers/daraja"
	_ "github.com/ClayMichael2004/apinot/internal/providers/paystack"
	_ "github.com/ClayMichael2004/apinot/internal/providers/twilio"
)

type panicProvider struct{}

func (p *panicProvider) ID() string                           { return "test_panic_provider" }
func (p *panicProvider) Name() string                         { return "Panic Test" }
func (p *panicProvider) Category() string                     { return "Test" }
func (p *panicProvider) Mode() model.ProviderMode             { return model.ModeProbe }
func (p *panicProvider) Detect(r *config.SecretResolver) bool { return false }
func (p *panicProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	panic("simulated unexpected provider crash")
}

type slowContextCheckProvider struct {
	deadlineDiff time.Duration
}

func (p *slowContextCheckProvider) ID() string                           { return "test_deadline_provider" }
func (p *slowContextCheckProvider) Name() string                         { return "Deadline Test" }
func (p *slowContextCheckProvider) Category() string                     { return "Test" }
func (p *slowContextCheckProvider) Mode() model.ProviderMode             { return model.ModeProbe }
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
			"test_panic_provider":    {Enabled: config.BoolPtr(true)},
			"test_deadline_provider": {Enabled: config.BoolPtr(true)},
			// Disable real network providers for isolated unit test
			"africas_talking": {Enabled: config.BoolPtr(false)},
			"mobilesasa":      {Enabled: config.BoolPtr(false)},
			"paystack":        {Enabled: config.BoolPtr(false)},
			"twilio":          {Enabled: config.BoolPtr(false)},
			"brevo":           {Enabled: config.BoolPtr(false)},
			"flutterwave":     {Enabled: config.BoolPtr(false)},
			"termii":          {Enabled: config.BoolPtr(false)},
			"wasiliana":       {Enabled: config.BoolPtr(false)},
			"daraja":          {Enabled: config.BoolPtr(false)},
			"openai":          {Enabled: config.BoolPtr(false)},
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

func (p *redirectAndSecretTestProvider) ID() string                           { return "test_redirect_secret" }
func (p *redirectAndSecretTestProvider) Name() string                         { return "Redirect & Secret Test" }
func (p *redirectAndSecretTestProvider) Category() string                     { return "Test" }
func (p *redirectAndSecretTestProvider) Mode() model.ProviderMode             { return model.ModeProbe }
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
			"test_redirect_secret":   {Enabled: config.BoolPtr(true)},
			"test_panic_provider":    {Enabled: config.BoolPtr(false)},
			"test_deadline_provider": {Enabled: config.BoolPtr(false)},
			"africas_talking":        {Enabled: config.BoolPtr(false)},
			"mobilesasa":             {Enabled: config.BoolPtr(false)},
			"paystack":               {Enabled: config.BoolPtr(false)},
			"twilio":                 {Enabled: config.BoolPtr(false)},
			"brevo":                  {Enabled: config.BoolPtr(false)},
			"flutterwave":            {Enabled: config.BoolPtr(false)},
			"termii":                 {Enabled: config.BoolPtr(false)},
			"wasiliana":              {Enabled: config.BoolPtr(false)},
			"daraja":                 {Enabled: config.BoolPtr(false)},
			"openai":                 {Enabled: config.BoolPtr(false)},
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

func (p *missingKeyTestProvider) ID() string                           { return "test_explicit_missing" }
func (p *missingKeyTestProvider) Name() string                         { return "Explicit Missing Test" }
func (p *missingKeyTestProvider) Category() string                     { return "Test" }
func (p *missingKeyTestProvider) Mode() model.ProviderMode             { return model.ModeProbe }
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

func (p *retryAndExplainTestProvider) ID() string                           { return p.id }
func (p *retryAndExplainTestProvider) Name() string                         { return p.id }
func (p *retryAndExplainTestProvider) Category() string                     { return "Test" }
func (p *retryAndExplainTestProvider) Mode() model.ProviderMode             { return model.ModeProbe }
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

type multiAccountTestProvider struct{}

func (p *multiAccountTestProvider) ID() string                           { return "test_multi_acct" }
func (p *multiAccountTestProvider) Name() string                         { return "MultiAcct" }
func (p *multiAccountTestProvider) Category() string                     { return "Test" }
func (p *multiAccountTestProvider) Mode() model.ProviderMode             { return model.ModeBalance }
func (p *multiAccountTestProvider) Detect(r *config.SecretResolver) bool { return false }
func (p *multiAccountTestProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	key := cc.Resolver.Get(cc.Config.APIKeyEnv)
	return &model.ProviderResult{
		ID:       p.ID(),
		Name:     p.Name(),
		Category: p.Category(),
		Mode:     p.Mode(),
		Status:   model.StatusOK,
		Value:    cc.Config.APIKeyEnv + ":" + config.Redact(key),
	}, nil
}

func TestEngineNamedMultiAccountChecksAndTagFiltering(t *testing.T) {
	providers.Register(&multiAccountTestProvider{})

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("ACCT_KE_KEY=ke_123456\nACCT_NG_KEY=ng_654321\n"), 0644)

	cfg := &config.Config{
		Version: 1,
		Checks: []config.CheckConfig{
			{
				Name:      "acct-kenya",
				Provider:  "test_multi_acct",
				Tags:      []string{"prod", "kenya"},
				APIKeyEnv: "ACCT_KE_KEY",
			},
			{
				Name:      "acct-nigeria",
				Provider:  "test_multi_acct",
				Tags:      []string{"staging", "nigeria"},
				APIKeyEnv: "ACCT_NG_KEY",
			},
		},
	}

	eng := engine.NewEngine(cfg, config.NewSecretResolver(dir))

	// Run without tag filter -> both named checks execute concurrently with distinct IDs/names
	allRes, err := eng.Run(context.Background(), engine.CheckOptions{Timeout: 5 * time.Second, Directory: dir})
	if err != nil {
		t.Fatalf("engine.Run failed: %v", err)
	}
	if allRes.Total != 2 {
		t.Fatalf("expected 2 named check results, got %d (%+v)", allRes.Total, allRes.Results)
	}
	if allRes.Results[0].ID != "acct-kenya" || allRes.Results[0].Value != "ACCT_KE_KEY:ke_...456" {
		t.Fatalf("unexpected first multi-account result: %+v", allRes.Results[0])
	}
	if allRes.Results[1].ID != "acct-nigeria" || allRes.Results[1].Value != "ACCT_NG_KEY:ng_...321" {
		t.Fatalf("unexpected second multi-account result: %+v", allRes.Results[1])
	}

	// Filter with --tag kenya -> only acct-kenya runs
	tagRes, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   5 * time.Second,
		Directory: dir,
		Tags:      []string{"kenya"},
	})
	if err != nil {
		t.Fatalf("engine.Run tagged failed: %v", err)
	}
	if tagRes.Total != 1 || tagRes.Results[0].ID != "acct-kenya" {
		t.Fatalf("expected only acct-kenya for tag 'kenya', got %+v", tagRes.Results)
	}

	// DryRun with tag filter detects custom APIKeyEnv cleanly
	dryRes, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   5 * time.Second,
		Directory: dir,
		Tags:      []string{"kenya"},
		DryRun:    true,
	})
	if err != nil || dryRes.Total != 1 || !strings.Contains(dryRes.Results[0].Details, "ready") {
		t.Fatalf("expected DryRun to detect custom APIKeyEnv as ready, got %+v err=%v", dryRes, err)
	}
}

func TestEngineNamedCheckCollisionUnknownCountAndProviderExplain(t *testing.T) {
	providers.Register(&missingKeyTestProvider{})

	dir := t.TempDir()
	// Both a named check whose name equals a flat provider ID AND the flat provider itself run without overwriting.
	cfg := &config.Config{
		Version: 1,
		Providers: map[string]config.ProviderConfig{
			"test_explicit_missing": {Enabled: config.BoolPtr(true)},
		},
		Checks: []config.CheckConfig{
			{
				Name:     "test_explicit_missing",
				Provider: "test_explicit_missing",
			},
		},
		ExplicitProviders: map[string]bool{
			"test_explicit_missing": true,
		},
	}

	eng := engine.NewEngine(cfg, config.NewSecretResolver(dir))
	defer eng.CloseIdleConnections()

	res, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   5 * time.Second,
		Directory: dir,
		Providers: []string{"test_explicit_missing"},
	})
	if err != nil {
		t.Fatalf("engine.Run failed: %v", err)
	}
	if res.Total != 2 || len(res.Results) != 2 {
		t.Fatalf("expected 2 distinct results without map collision, got total=%d results=%+v", res.Total, res.Results)
	}
}

func TestEngineProviderValidationAndSharedTransport(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Checks = []config.CheckConfig{
		{
			Name:     "my-kenya-sms",
			Provider: "africas_talking",
		},
	}

	shared := engine.NewHTTPTransport()
	defer shared.CloseIdleConnections()

	eng := engine.NewEngineWithTransport(cfg, config.NewSecretResolver(dir), shared)
	defer eng.CloseIdleConnections()

	// (a) Unknown typo returns an explicit error
	if _, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   2 * time.Second,
		Directory: dir,
		Providers: []string{"paystak"},
		DryRun:    true,
	}); err == nil || !strings.Contains(err.Error(), "unknown provider") {
		t.Fatalf("expected unknown provider error for typo, got %v", err)
	}

	// (b) Valid provider aliases succeed
	aliasRes, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   2 * time.Second,
		Directory: dir,
		Providers: []string{"at", "mpesa"},
		DryRun:    true,
	})
	if err != nil {
		t.Fatalf("expected valid aliases to succeed, got %v", err)
	}
	if aliasRes.Total == 0 {
		t.Fatalf("expected DryRun results for valid aliases, got 0")
	}

	// (c) Valid named check ID succeeds
	namedRes, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   2 * time.Second,
		Directory: dir,
		Providers: []string{"my-kenya-sms"},
		DryRun:    true,
	})
	if err != nil {
		t.Fatalf("expected named check filter to succeed, got %v", err)
	}
	if namedRes.Total != 1 || namedRes.Results[0].ID != "my-kenya-sms" {
		t.Fatalf("expected 1 named check result for my-kenya-sms, got %+v", namedRes.Results)
	}
}

func TestEngineDryRunMultiCredentialReadiness(t *testing.T) {
	// Clear relevant host env vars so tests rely solely on each subtest's temp .env file.
	for _, k := range []string{
		"MPESA_CONSUMER_KEY", "DARAJA_CONSUMER_KEY", "MPESA_KEY",
		"MPESA_CONSUMER_SECRET", "DARAJA_CONSUMER_SECRET", "MPESA_SECRET",
		"TWILIO_ACCOUNT_SID", "TWILIO_SID",
		"TWILIO_AUTH_TOKEN", "TWILIO_TOKEN",
		"AT_API_KEY", "AFRICASTALKING_API_KEY", "AFRICA_TALKING_KEY", "AFRICAS_TALKING_API_KEY",
		"AT_USERNAME", "AFRICASTALKING_USERNAME", "AFRICA_TALKING_USERNAME", "AFRICAS_TALKING_USERNAME",
		"PAYSTACK_SECRET_KEY", "PAYSTACK_SECRET", "PAYSTACK_KEY",
		"CUSTOM_DARAJA_KEY", "CUSTOM_DARAJA_SECRET",
		"CUSTOM_TWILIO_SID", "CUSTOM_TWILIO_TOKEN",
		"CUSTOM_AT_KEY", "CUSTOM_AT_USER",
		"CUSTOM_PAYSTACK_KEY",
	} {
		t.Setenv(k, "")
	}

	const (
		secretKeyVal    = "super_secret_key_val_998877"
		secretTokenVal  = "super_secret_token_val_665544"
		secretUserVal   = "live_org_username_332211"
		secretPaystackV = "sk_live_paystack_secret_112233"
	)

	tests := []struct {
		name             string
		envContent       string
		cfg              *config.Config
		providerFilter   []string
		wantStatus       model.StatusLevel
		wantDetailSubstr []string
		forbidSubstr     []string
	}{
		{
			name:       "daraja default env missing secret warns",
			envContent: "MPESA_CONSUMER_KEY=" + secretKeyVal + "\n",
			cfg:        config.DefaultConfig(),
			providerFilter: []string{
				"daraja",
			},
			wantStatus:       model.StatusWarn,
			wantDetailSubstr: []string{"consumer secret", "MPESA_CONSUMER_SECRET"},
			forbidSubstr:     []string{secretKeyVal},
		},
		{
			name:       "daraja default env both set is ready",
			envContent: "MPESA_CONSUMER_KEY=" + secretKeyVal + "\nMPESA_CONSUMER_SECRET=" + secretTokenVal + "\n",
			cfg:        config.DefaultConfig(),
			providerFilter: []string{
				"daraja",
			},
			wantStatus:       model.StatusOK,
			wantDetailSubstr: []string{"ready"},
			forbidSubstr:     []string{secretKeyVal, secretTokenVal},
		},
		{
			name:       "daraja named overrides with only consumer_key_env set warns",
			envContent: "CUSTOM_DARAJA_KEY=" + secretKeyVal + "\n",
			cfg: &config.Config{
				Version: 1,
				Checks: []config.CheckConfig{
					{
						Name:              "daraja-prod",
						Provider:          "daraja",
						ConsumerKeyEnv:    "CUSTOM_DARAJA_KEY",
						ConsumerSecretEnv: "CUSTOM_DARAJA_SECRET",
					},
				},
			},
			providerFilter:   []string{"daraja-prod"},
			wantStatus:       model.StatusWarn,
			wantDetailSubstr: []string{"consumer secret", "CUSTOM_DARAJA_SECRET"},
			forbidSubstr:     []string{secretKeyVal},
		},
		{
			name:       "daraja single-slot override missing default companion secret warns",
			envContent: "CUSTOM_DARAJA_KEY=" + secretKeyVal + "\n",
			cfg: &config.Config{
				Version: 1,
				Checks: []config.CheckConfig{
					{
						Name:           "daraja-partial",
						Provider:       "daraja",
						ConsumerKeyEnv: "CUSTOM_DARAJA_KEY",
					},
				},
			},
			providerFilter:   []string{"daraja-partial"},
			wantStatus:       model.StatusWarn,
			wantDetailSubstr: []string{"consumer secret", "MPESA_CONSUMER_SECRET"},
			forbidSubstr:     []string{secretKeyVal},
		},
		{
			name:       "daraja single-slot override with default companion secret present is ready",
			envContent: "CUSTOM_DARAJA_KEY=" + secretKeyVal + "\nMPESA_CONSUMER_SECRET=" + secretTokenVal + "\n",
			cfg: &config.Config{
				Version: 1,
				Checks: []config.CheckConfig{
					{
						Name:           "daraja-mixed",
						Provider:       "daraja",
						ConsumerKeyEnv: "CUSTOM_DARAJA_KEY",
					},
				},
			},
			providerFilter:   []string{"daraja-mixed"},
			wantStatus:       model.StatusOK,
			wantDetailSubstr: []string{"ready"},
			forbidSubstr:     []string{secretKeyVal, secretTokenVal},
		},
		{
			name:       "daraja named override unset does not fall back to default key",
			envContent: "MPESA_CONSUMER_KEY=" + secretKeyVal + "\nMPESA_CONSUMER_SECRET=" + secretTokenVal + "\n",
			cfg: &config.Config{
				Version: 1,
				Checks: []config.CheckConfig{
					{
						Name:           "daraja-strict-override",
						Provider:       "daraja",
						ConsumerKeyEnv: "CUSTOM_DARAJA_KEY",
					},
				},
			},
			providerFilter:   []string{"daraja-strict-override"},
			wantStatus:       model.StatusWarn,
			wantDetailSubstr: []string{"consumer key", "CUSTOM_DARAJA_KEY"},
			forbidSubstr:     []string{secretKeyVal, secretTokenVal},
		},
		{
			name:       "daraja named overrides both present is ready",
			envContent: "CUSTOM_DARAJA_KEY=" + secretKeyVal + "\nCUSTOM_DARAJA_SECRET=" + secretTokenVal + "\n",
			cfg: &config.Config{
				Version: 1,
				Checks: []config.CheckConfig{
					{
						Name:              "daraja-both-overrides",
						Provider:          "daraja",
						ConsumerKeyEnv:    "CUSTOM_DARAJA_KEY",
						ConsumerSecretEnv: "CUSTOM_DARAJA_SECRET",
					},
				},
			},
			providerFilter:   []string{"daraja-both-overrides"},
			wantStatus:       model.StatusOK,
			wantDetailSubstr: []string{"ready"},
			forbidSubstr:     []string{secretKeyVal, secretTokenVal},
		},
		{
			name:             "twilio default env missing auth token warns",
			envContent:       "TWILIO_ACCOUNT_SID=" + secretKeyVal + "\n",
			cfg:              config.DefaultConfig(),
			providerFilter:   []string{"twilio"},
			wantStatus:       model.StatusWarn,
			wantDetailSubstr: []string{"auth token", "TWILIO_AUTH_TOKEN"},
			forbidSubstr:     []string{secretKeyVal},
		},
		{
			name:             "twilio default env both set is ready",
			envContent:       "TWILIO_ACCOUNT_SID=" + secretKeyVal + "\nTWILIO_AUTH_TOKEN=" + secretTokenVal + "\n",
			cfg:              config.DefaultConfig(),
			providerFilter:   []string{"twilio"},
			wantStatus:       model.StatusOK,
			wantDetailSubstr: []string{"ready"},
			forbidSubstr:     []string{secretKeyVal, secretTokenVal},
		},
		{
			name:       "twilio named overrides missing auth_token_env warns",
			envContent: "CUSTOM_TWILIO_SID=" + secretKeyVal + "\n",
			cfg: &config.Config{
				Version: 1,
				Checks: []config.CheckConfig{
					{
						Name:          "twilio-prod",
						Provider:      "twilio",
						AccountSIDEnv: "CUSTOM_TWILIO_SID",
						AuthTokenEnv:  "CUSTOM_TWILIO_TOKEN",
					},
				},
			},
			providerFilter:   []string{"twilio-prod"},
			wantStatus:       model.StatusWarn,
			wantDetailSubstr: []string{"auth token", "CUSTOM_TWILIO_TOKEN"},
			forbidSubstr:     []string{secretKeyVal},
		},
		{
			name:       "twilio single-slot override with default auth token is ready",
			envContent: "CUSTOM_TWILIO_SID=" + secretKeyVal + "\nTWILIO_AUTH_TOKEN=" + secretTokenVal + "\n",
			cfg: &config.Config{
				Version: 1,
				Checks: []config.CheckConfig{
					{
						Name:          "twilio-mixed",
						Provider:      "twilio",
						AccountSIDEnv: "CUSTOM_TWILIO_SID",
					},
				},
			},
			providerFilter:   []string{"twilio-mixed"},
			wantStatus:       model.StatusOK,
			wantDetailSubstr: []string{"ready"},
			forbidSubstr:     []string{secretKeyVal, secretTokenVal},
		},
		{
			name:             "africas_talking default env missing username warns",
			envContent:       "AT_API_KEY=" + secretKeyVal + "\n",
			cfg:              config.DefaultConfig(),
			providerFilter:   []string{"africas_talking"},
			wantStatus:       model.StatusWarn,
			wantDetailSubstr: []string{"username", "AT_USERNAME"},
			forbidSubstr:     []string{secretKeyVal},
		},
		{
			name:             "africas_talking default env both set is ready",
			envContent:       "AT_API_KEY=" + secretKeyVal + "\nAT_USERNAME=" + secretUserVal + "\n",
			cfg:              config.DefaultConfig(),
			providerFilter:   []string{"africas_talking"},
			wantStatus:       model.StatusOK,
			wantDetailSubstr: []string{"ready"},
			forbidSubstr:     []string{secretKeyVal, secretUserVal},
		},
		{
			name:       "africas_talking named overrides missing username_env warns",
			envContent: "CUSTOM_AT_KEY=" + secretKeyVal + "\n",
			cfg: &config.Config{
				Version: 1,
				Checks: []config.CheckConfig{
					{
						Name:        "at-prod",
						Provider:    "africas_talking",
						APIKeyEnv:   "CUSTOM_AT_KEY",
						UsernameEnv: "CUSTOM_AT_USER",
					},
				},
			},
			providerFilter:   []string{"at-prod"},
			wantStatus:       model.StatusWarn,
			wantDetailSubstr: []string{"username", "CUSTOM_AT_USER"},
			forbidSubstr:     []string{secretKeyVal},
		},
		{
			name:       "africas_talking single-slot override with default username is ready",
			envContent: "CUSTOM_AT_KEY=" + secretKeyVal + "\nAT_USERNAME=" + secretUserVal + "\n",
			cfg: &config.Config{
				Version: 1,
				Checks: []config.CheckConfig{
					{
						Name:      "at-mixed",
						Provider:  "africas_talking",
						APIKeyEnv: "CUSTOM_AT_KEY",
					},
				},
			},
			providerFilter:   []string{"at-mixed"},
			wantStatus:       model.StatusOK,
			wantDetailSubstr: []string{"ready"},
			forbidSubstr:     []string{secretKeyVal, secretUserVal},
		},
		{
			name:       "paystack single-credential override present is ready",
			envContent: "CUSTOM_PAYSTACK_KEY=" + secretPaystackV + "\n",
			cfg: &config.Config{
				Version: 1,
				Checks: []config.CheckConfig{
					{
						Name:         "paystack-prod",
						Provider:     "paystack",
						SecretKeyEnv: "CUSTOM_PAYSTACK_KEY",
					},
				},
			},
			providerFilter:   []string{"paystack-prod"},
			wantStatus:       model.StatusOK,
			wantDetailSubstr: []string{"ready"},
			forbidSubstr:     []string{secretPaystackV},
		},
		{
			name:             "paystack default env missing warns",
			envContent:       "",
			cfg:              config.DefaultConfig(),
			providerFilter:   []string{"paystack"},
			wantStatus:       model.StatusWarn,
			wantDetailSubstr: []string{"secret key", "PAYSTACK_SECRET_KEY"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(tc.envContent), 0644); err != nil {
				t.Fatal(err)
			}

			eng := engine.NewEngine(tc.cfg, config.NewSecretResolver(dir))
			defer eng.CloseIdleConnections()

			res, err := eng.Run(context.Background(), engine.CheckOptions{
				Timeout:   2 * time.Second,
				Directory: dir,
				Providers: tc.providerFilter,
				DryRun:    true,
			})
			if err != nil {
				t.Fatalf("engine.Run DryRun failed: %v", err)
			}
			if res.Total != 1 || len(res.Results) != 1 {
				t.Fatalf("expected 1 dry-run result, got total=%d results=%+v", res.Total, res.Results)
			}
			got := res.Results[0]
			if got.Value != "DRY-RUN (no network call)" {
				t.Fatalf("expected dry-run value marker, got %q", got.Value)
			}
			if got.Status != tc.wantStatus {
				t.Fatalf("expected status %s, got %s (details=%q)", tc.wantStatus, got.Status, got.Details)
			}
			if tc.wantStatus == model.StatusOK && (res.OKCount != 1 || res.WarnCount != 0) {
				t.Fatalf("expected OKCount=1 WarnCount=0, got OK=%d Warn=%d", res.OKCount, res.WarnCount)
			}
			if tc.wantStatus == model.StatusWarn && (res.OKCount != 0 || res.WarnCount != 1) {
				t.Fatalf("expected OKCount=0 WarnCount=1, got OK=%d Warn=%d", res.OKCount, res.WarnCount)
			}
			for _, sub := range tc.wantDetailSubstr {
				if !strings.Contains(got.Details, sub) {
					t.Fatalf("expected details %q to contain %q", got.Details, sub)
				}
			}
			for _, forbidden := range tc.forbidSubstr {
				if strings.Contains(got.Details, forbidden) || strings.Contains(got.Error, forbidden) {
					t.Fatalf("secret value %q leaked into dry-run output: %+v", forbidden, got)
				}
			}
		})
	}
}
