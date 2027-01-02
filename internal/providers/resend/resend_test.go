package resend_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ClayMichael2004/apinot/internal/buildinfo"
	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
	"github.com/ClayMichael2004/apinot/internal/providers/resend"
)

func newResolverWithKey(t *testing.T, key string) *config.SecretResolver {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("RESEND_API_KEY="+key+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return config.NewSecretResolver(dir)
}

func TestResendReadOnlySuccess(t *testing.T) {
	const key = "re_test_secret_key_123456"
	var gotMethod, gotPath, gotAuth, gotAccept, gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotAccept = r.Header.Get("Accept")
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"d1","name":"acme.io","status":"verified"},{"id":"d2","name":"mail.acme.io","status":"pending"}]}`))
	}))
	defer server.Close()

	p := &resend.ResendProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: newResolverWithKey(t, key),
		Config:   config.ProviderConfig{},
	}, server.URL)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if gotMethod != http.MethodGet {
		t.Fatalf("expected read-only GET, got %s", gotMethod)
	}
	if gotAuth != "Bearer "+key {
		t.Fatalf("Authorization = %q, want Bearer key", gotAuth)
	}
	if gotAccept != "application/json" {
		t.Fatalf("Accept = %q, want application/json", gotAccept)
	}
	if gotUA != buildinfo.CLIUserAgent() {
		t.Fatalf("User-Agent = %q, want %q", gotUA, buildinfo.CLIUserAgent())
	}
	if gotPath != "/domains" {
		t.Fatalf("request path = %q, want /domains", gotPath)
	}
	if res.Mode != model.ModeProbe {
		t.Fatalf("Mode = %s, want PROBE", res.Mode)
	}
	if res.Status != model.StatusOK {
		t.Fatalf("Status = %s, want OK (err=%q)", res.Status, res.Error)
	}
	if !strings.Contains(res.Value, "2 domains") {
		t.Fatalf("Value = %q, want domain count", res.Value)
	}
	if len(res.Balances) != 0 {
		t.Fatalf("probe must not fabricate Balances[], got %+v", res.Balances)
	}
	if !strings.Contains(res.Details, "does not expose") {
		t.Fatalf("Details should state credit balances are not exposed, got %q", res.Details)
	}
}

func TestResendEmptyDomainsStillOK(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
	}))
	defer server.Close()

	p := &resend.ResendProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: newResolverWithKey(t, "re_test_secret_key_123456"),
	}, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != model.StatusOK || !strings.Contains(res.Value, "0 domains") {
		t.Fatalf("expected OK with 0 domains, got %s %q", res.Status, res.Value)
	}
	if len(res.Balances) != 0 {
		t.Fatalf("probe must not fabricate Balances[], got %+v", res.Balances)
	}
}

func TestResendErrorStatuses(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		body        string
		wantValue   string
		wantErrSub  string
		wantDetails string
	}{
		{
			name:       "401 invalid_api_key",
			status:     http.StatusUnauthorized,
			body:       `{"statusCode":401,"name":"validation_error","message":"API key is invalid"}`,
			wantValue:  "Invalid Key",
			wantErrSub: "HTTP 401",
		},
		{
			name:        "403 restricted_api_key",
			status:      http.StatusForbidden,
			body:        `{"statusCode":403,"name":"restricted_api_key","message":"This API key is restricted to only send emails"}`,
			wantValue:   "Restricted Key",
			wantErrSub:  "HTTP 403",
			wantDetails: "Sending-access-only",
		},
		{
			name:        "429 rate limit",
			status:      http.StatusTooManyRequests,
			body:        `{"statusCode":429,"name":"rate_limit_exceeded","message":"Too many requests"}`,
			wantValue:   "429 Rate Limited",
			wantErrSub:  "HTTP 429",
			wantDetails: "rate limit",
		},
		{
			name:       "500 application_error",
			status:     http.StatusInternalServerError,
			body:       `{"statusCode":500,"name":"application_error","message":"Internal server error"}`,
			wantValue:  "HTTP 500",
			wantErrSub: "application_error",
		},
		{
			name:       "503 empty body",
			status:     http.StatusServiceUnavailable,
			body:       ``,
			wantValue:  "HTTP 503",
			wantErrSub: "HTTP 503",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			p := &resend.ResendProvider{}
			res, err := p.CheckWithBaseURL(&providers.CheckContext{
				Ctx:      context.Background(),
				Client:   server.Client(),
				Resolver: newResolverWithKey(t, "re_test_secret_key_123456"),
			}, server.URL)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if res.Status != model.StatusCritical {
				t.Fatalf("expected CRITICAL, got %s", res.Status)
			}
			if res.Value != tc.wantValue {
				t.Fatalf("Value = %q, want %q", res.Value, tc.wantValue)
			}
			if !strings.Contains(res.Error, tc.wantErrSub) {
				t.Fatalf("Error = %q, want substring %q", res.Error, tc.wantErrSub)
			}
			if tc.wantDetails != "" && !strings.Contains(res.Details, tc.wantDetails) {
				t.Fatalf("Details = %q, want substring %q", res.Details, tc.wantDetails)
			}
			if len(res.Balances) != 0 {
				t.Fatalf("probe must not fabricate Balances[], got %+v", res.Balances)
			}
		})
	}
}

func TestResendMalformedJSONOn200Critical(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html>captive portal</html>`))
	}))
	defer server.Close()

	p := &resend.ResendProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: newResolverWithKey(t, "re_test_secret_key_123456"),
	}, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != model.StatusCritical {
		t.Fatalf("expected CRITICAL for non-JSON 200, got %s", res.Status)
	}
	if len(res.Balances) != 0 {
		t.Fatalf("probe must not fabricate Balances[], got %+v", res.Balances)
	}
}

func TestResendMissingKeyCriticalWithoutNetwork(t *testing.T) {
	hit := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
	}))
	defer server.Close()

	dir := t.TempDir()
	p := &resend.ResendProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: config.NewSecretResolver(dir),
	}, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if hit {
		t.Fatalf("expected no network call when API key is missing")
	}
	if res.Status != model.StatusCritical {
		t.Fatalf("expected CRITICAL, got %s", res.Status)
	}
	if !strings.Contains(res.Error, "Missing Resend API key") {
		t.Fatalf("unexpected error: %q", res.Error)
	}
}

func TestResendScrubsKeyFromNetworkErrorAndBody(t *testing.T) {
	const key = "re_secret_scrub_me_1234567890"

	// 1. Network error (closed server) must not echo the key.
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closed.URL
	closed.Close()

	p := &resend.ResendProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   closed.Client(),
		Resolver: newResolverWithKey(t, key),
	}, closedURL)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != model.StatusCritical {
		t.Fatalf("expected CRITICAL on network error, got %s", res.Status)
	}
	if strings.Contains(res.Error, key) {
		t.Fatalf("network error leaked API key: %q", res.Error)
	}
	if !strings.Contains(res.Error, "Network error") {
		t.Fatalf("expected Network error prefix, got %q", res.Error)
	}

	// 2. Error body echoing the key must be scrubbed.
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"name":"invalid_api_key","message":"bad key ` + key + `"}`))
	}))
	defer echo.Close()

	resBody, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   echo.Client(),
		Resolver: newResolverWithKey(t, key),
	}, echo.URL)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(resBody.Error, key) {
		t.Fatalf("error body leaked API key: %q", resBody.Error)
	}
	if !strings.Contains(resBody.Error, "[REDACTED]") {
		t.Fatalf("expected scrubbed marker in error body, got %q", resBody.Error)
	}
}

func TestResendRespectsContextTimeout(t *testing.T) {
	block := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-block
	}))
	defer func() {
		close(block)
		server.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()

	p := &resend.ResendProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      ctx,
		Client:   server.Client(),
		Resolver: newResolverWithKey(t, "re_test_secret_key_123456"),
	}, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != model.StatusCritical {
		t.Fatalf("expected CRITICAL on context timeout, got %s", res.Status)
	}
	if !strings.Contains(res.Error, "Network error") {
		t.Fatalf("expected Network error for timeout, got %q", res.Error)
	}
	if len(res.Balances) != 0 {
		t.Fatalf("probe must not fabricate Balances[], got %+v", res.Balances)
	}
}

func TestResendOverrideEnvDoesNotFallBack(t *testing.T) {
	hit := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
	}))
	defer server.Close()

	p := &resend.ResendProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: newResolverWithKey(t, "re_default_key_123456"),
		Config:   config.ProviderConfig{APIKeyEnv: "RESEND_PROD_KEY"},
	}, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if hit {
		t.Fatalf("explicit override env must not silently fall back to RESEND_API_KEY")
	}
	if res.Status != model.StatusCritical || !strings.Contains(res.Error, "Missing Resend API key") {
		t.Fatalf("expected CRITICAL missing key for unset override, got %s %q", res.Status, res.Error)
	}
}

func TestResendDetectAndRegistration(t *testing.T) {
	p, ok := providers.Get("resend")
	if !ok {
		t.Fatal("resend provider is not registered")
	}
	if p.ID() != "resend" || p.Mode() != model.ModeProbe {
		t.Fatalf("unexpected provider metadata: id=%s mode=%s", p.ID(), p.Mode())
	}
	if p.Detect(newResolverWithKey(t, "re_test_secret_key_123456")) != true {
		t.Fatal("Detect should return true when RESEND_API_KEY is set")
	}
	if p.Detect(config.NewSecretResolver(t.TempDir())) != false {
		t.Fatal("Detect should return false when RESEND_API_KEY is unset")
	}
}
