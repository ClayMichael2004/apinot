package gemini_test

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/ClayMichael2004/apinot/internal/providers/gemini"
)

const testGeminiKey = "AIzaSyTestGeminiSecretKey_1234567890"

func newTestContext(t *testing.T, ctx context.Context, client *http.Client) *providers.CheckContext {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("GEMINI_API_KEY="+testGeminiKey+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return &providers.CheckContext{
		Ctx:      ctx,
		Client:   client,
		Resolver: config.NewSecretResolver(dir),
		Config:   config.ProviderConfig{},
	}
}

func TestGeminiReadOnlyProbeSuccessAndHeaderAuth(t *testing.T) {
	var gotMethod, gotPath, gotQuery, gotKey, gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotKey = r.Header.Get("x-goog-api-key")
		gotUA = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"models":[{"name":"models/gemini-2.5-flash"},{"name":"models/gemini-2.5-pro"}]}`))
	}))
	defer server.Close()

	p := &gemini.GeminiProvider{}
	res, err := p.CheckWithBaseURL(newTestContext(t, nil, server.Client()), server.URL)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Mode != model.ModeProbe {
		t.Fatalf("expected ModeProbe, got %s", res.Mode)
	}
	if res.Status != model.StatusOK || !strings.Contains(res.Value, "2 models") {
		t.Fatalf("expected OK with 2 models, got %s %q (err=%q)", res.Status, res.Value, res.Error)
	}
	if gotMethod != http.MethodGet || gotPath != "/" {
		t.Fatalf("expected read-only GET models request, got %s %s", gotMethod, gotPath)
	}
	if gotQuery != "" {
		t.Fatalf("API key must not be placed in URL query string, got query %q", gotQuery)
	}
	if gotKey != testGeminiKey {
		t.Fatalf("expected x-goog-api-key header auth, got %q", gotKey)
	}
	if gotUA != buildinfo.CLIUserAgent() {
		t.Fatalf("User-Agent = %q, want %q", gotUA, buildinfo.CLIUserAgent())
	}
}

func TestGeminiBuildVersionUserAgent(t *testing.T) {
	t.Cleanup(func() { buildinfo.SetVersion(buildinfo.DefaultVersion) })
	buildinfo.SetVersion("v0.1.4")

	var gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer server.Close()

	p := &gemini.GeminiProvider{}
	if _, err := p.CheckWithBaseURL(newTestContext(t, nil, server.Client()), server.URL); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if gotUA != "apinot-CLI/0.1.4" {
		t.Fatalf("User-Agent = %q, want %q", gotUA, "apinot-CLI/0.1.4")
	}
}

func TestGeminiErrorsAndSecretScrubbing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"400 invalid key", http.StatusBadRequest, `{"error":{"status":"INVALID_ARGUMENT","message":"API key not valid: ` + testGeminiKey + `"}}`},
		{"403 permission denied", http.StatusForbidden, `{"error":{"status":"PERMISSION_DENIED","message":"denied for ` + testGeminiKey + `"}}`},
		{"429 quota", http.StatusTooManyRequests, `{"error":{"status":"RESOURCE_EXHAUSTED","message":"quota exceeded for ` + testGeminiKey + `"}}`},
		{"500 transient", http.StatusInternalServerError, `{"error":{"status":"INTERNAL","message":"oops ` + testGeminiKey + `"}}`},
		{"503 transient", http.StatusServiceUnavailable, `{"error":{"status":"UNAVAILABLE","message":"down ` + testGeminiKey + `"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			p := &gemini.GeminiProvider{}
			res, err := p.CheckWithBaseURL(newTestContext(t, nil, server.Client()), server.URL)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if res.Status != model.StatusCritical {
				t.Fatalf("expected CRITICAL on HTTP %d, got %s", tc.status, res.Status)
			}
			assertNoKeyLeak(t, res)
			if !strings.Contains(res.Error, "[REDACTED]") {
				t.Fatalf("expected [REDACTED] marker in error, got %q", res.Error)
			}
		})
	}
}

func TestGeminiEchoedKeyOn200Scrubbed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"models":[{"name":"models/` + testGeminiKey + `"}]}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("GEMINI_API_KEY="+testGeminiKey+"\n"), 0644)
	p := &gemini.GeminiProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: config.NewSecretResolver(dir),
	}, server.URL)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Status != model.StatusOK {
		t.Fatalf("expected OK, got %s", res.Status)
	}
	assertNoKeyLeak(t, res)
}

func TestGeminiInvalidJSONOn200Critical(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html>login portal ` + testGeminiKey + `</html>`))
	}))
	defer server.Close()

	p := &gemini.GeminiProvider{}
	res, err := p.CheckWithBaseURL(newTestContext(t, nil, server.Client()), server.URL)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Status != model.StatusCritical {
		t.Fatalf("expected CRITICAL for invalid JSON on 200, got %s", res.Status)
	}
	assertNoKeyLeak(t, res)
}

func TestGeminiTimeoutAndNetworkErrorScrubbed(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		p := &gemini.GeminiProvider{}
		res, err := p.CheckWithBaseURL(newTestContext(t, ctx, server.Client()), server.URL)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.Status != model.StatusCritical {
			t.Fatalf("expected CRITICAL on timeout, got %s", res.Status)
		}
		assertNoKeyLeak(t, res)
	})

	t.Run("network error", func(t *testing.T) {
		p := &gemini.GeminiProvider{}
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, errors.New("dial failed with key " + testGeminiKey)
		})}
		res, err := p.CheckWithBaseURL(newTestContext(t, nil, client), "http://127.0.0.1:1")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.Status != model.StatusCritical {
			t.Fatalf("expected CRITICAL on network error, got %s", res.Status)
		}
		assertNoKeyLeak(t, res)
		if !strings.Contains(res.Error, "[REDACTED]") {
			t.Fatalf("expected [REDACTED] marker in network error, got %q", res.Error)
		}
	})
}

func TestGeminiMissingKeyAndDetect(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte(""), 0644)
	p := &gemini.GeminiProvider{}
	cc := &providers.CheckContext{
		Ctx:      context.Background(),
		Client:   http.DefaultClient,
		Resolver: config.NewSecretResolver(dir),
	}
	res, err := p.Check(cc)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Status != model.StatusCritical || !strings.Contains(res.Error, "Missing Gemini API key") {
		t.Fatalf("unexpected missing-key result: %+v", res)
	}
	if p.Detect(cc.Resolver) {
		t.Fatalf("expected Detect=false with no key")
	}

	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("GEMINI_API_KEY="+testGeminiKey+"\n"), 0644)
	if !p.Detect(config.NewSecretResolver(dir)) {
		t.Fatalf("expected Detect=true with GEMINI_API_KEY")
	}
}

func TestGeminiUsesOverrideEnv(t *testing.T) {
	t.Setenv("CUSTOM_GEMINI_KEY", testGeminiKey)
	t.Setenv("GEMINI_API_KEY", "")
	p := &gemini.GeminiProvider{}
	dir := t.TempDir()
	cc := &providers.CheckContext{
		Ctx:      context.Background(),
		Client:   http.DefaultClient,
		Resolver: config.NewSecretResolver(dir),
		Config:   config.ProviderConfig{APIKeyEnv: "CUSTOM_GEMINI_KEY"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-goog-api-key"); got != testGeminiKey {
			t.Errorf("expected override key in header, got %q", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer server.Close()
	cc.Client = server.Client()
	res, err := p.CheckWithBaseURL(cc, server.URL)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Status != model.StatusOK {
		t.Fatalf("expected OK, got %s (%s)", res.Status, res.Error)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func assertNoKeyLeak(t *testing.T, res *model.ProviderResult) {
	t.Helper()
	encoded, _ := json.Marshal(res)
	combined := string(encoded) + " " + res.Value + " " + res.Error + " " + res.Details + " " + res.Suggestion
	if strings.Contains(combined, testGeminiKey) {
		t.Fatalf("API key leaked into provider result: %s", combined)
	}
}
