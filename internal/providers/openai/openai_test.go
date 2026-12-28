package openai_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/buildinfo"
	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
	"github.com/ClayMichael2004/apinot/internal/providers/openai"
)

func TestOpenAILargePayloadAndHeaders(t *testing.T) {
	// Generate a >90KB /v1/models JSON payload to ensure raising the read cap above 64KB works cleanly
	type item struct {
		ID string `json:"id"`
	}
	var models []item
	for i := 0; i < 2500; i++ {
		models = append(models, item{ID: fmt.Sprintf("gpt-model-version-long-identifier-%04d", i)})
	}
	largeBody, _ := json.Marshal(map[string]interface{}{"object": "list", "data": models})
	if len(largeBody) <= 64*1024 {
		t.Fatalf("expected test fixture > 64KB, got %d bytes", len(largeBody))
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-ratelimit-remaining-requests", "4999")
		w.Header().Set("x-ratelimit-limit-requests", "5000")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(largeBody)
	}))
	defer server.Close()

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("OPENAI_API_KEY=sk-proj-test123\n"), 0644)

	p := &openai.OpenAIProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: config.NewSecretResolver(dir),
		Config:   config.ProviderConfig{},
	}, server.URL)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Status != model.StatusOK || !strings.Contains(res.Value, "2500 models") {
		t.Fatalf("expected OK with 2500 models, got %s %q (err=%q)", res.Status, res.Value, res.Error)
	}
	if !strings.Contains(res.Details, "4999/5000") {
		t.Fatalf("expected rate-limit header info in Details, got %q", res.Details)
	}
}

func TestOpenAIErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
	}{
		{"401 Unauthorized", http.StatusUnauthorized},
		{"429 Rate Limit", http.StatusTooManyRequests},
		{"500 Server Error", http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{"error":{"message":"err"}}`))
			}))
			defer server.Close()

			dir := t.TempDir()
			_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("OPENAI_API_KEY=sk-proj-test123\n"), 0644)

			p := &openai.OpenAIProvider{}
			res, err := p.CheckWithBaseURL(&providers.CheckContext{
				Ctx:      context.Background(),
				Client:   server.Client(),
				Resolver: config.NewSecretResolver(dir),
			}, server.URL)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if res.Status != model.StatusCritical {
				t.Fatalf("expected CRITICAL on HTTP %d, got %s", tc.status, res.Status)
			}
		})
	}
}

func TestOpenAIInvalidJSONOn200CriticalAnd429ErrorBody(t *testing.T) {
	// Invalid JSON on 200 -> CRITICAL (captive portal defense)
	srvHTML := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html>login portal</html>`))
	}))
	defer srvHTML.Close()

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("OPENAI_API_KEY=sk-proj-test123\n"), 0644)
	p := &openai.OpenAIProvider{}
	resHTML, _ := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   srvHTML.Client(),
		Resolver: config.NewSecretResolver(dir),
	}, srvHTML.URL)
	if resHTML.Status != model.StatusCritical {
		t.Fatalf("expected StatusCritical for HTML on 200 OK, got %s", resHTML.Status)
	}

	// 429 retains insufficient_quota for translator.Explain
	srv429 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"code":"insufficient_quota","message":"You exceeded your current quota"}}`))
	}))
	defer srv429.Close()
	res429, _ := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   srv429.Client(),
		Resolver: config.NewSecretResolver(dir),
	}, srv429.URL)
	if !strings.Contains(res429.Error, "insufficient_quota") {
		t.Fatalf("expected 429 Error to preserve insufficient_quota snippet, got %q", res429.Error)
	}
}

func TestOpenAIUsesBuildVersionUserAgent(t *testing.T) {
	t.Cleanup(func() { buildinfo.SetVersion(buildinfo.DefaultVersion) })
	buildinfo.SetVersion("v0.1.4")

	var gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("OPENAI_API_KEY=sk-proj-test123\n"), 0644)

	p := &openai.OpenAIProvider{}
	if _, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   server.Client(),
		Resolver: config.NewSecretResolver(dir),
		Config:   config.ProviderConfig{},
	}, server.URL); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if gotUA != "apinot-CLI/0.1.4" {
		t.Fatalf("User-Agent = %q, want %q", gotUA, "apinot-CLI/0.1.4")
	}
}
