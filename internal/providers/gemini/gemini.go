package gemini

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ClayMichael2004/apinot/internal/buildinfo"
	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
)

func init() {
	providers.Register(&GeminiProvider{})
}

type GeminiProvider struct{}

func (p *GeminiProvider) ID() string               { return "gemini" }
func (p *GeminiProvider) Name() string             { return "Google Gemini" }
func (p *GeminiProvider) Category() string         { return "AI Probe" }
func (p *GeminiProvider) Mode() model.ProviderMode { return model.ModeProbe }

func (p *GeminiProvider) Detect(r *config.SecretResolver) bool {
	key, _ := r.ResolveFirst("GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GEMINI_API_KEY")
	return key != ""
}

type geminiModelsResponse struct {
	Models []struct {
		Name string `json:"name"`
	} `json:"models"`
}

func (p *GeminiProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *GeminiProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	var key string
	defer func() {
		secrets := []string{key}
		if cc != nil && cc.Resolver != nil {
			secrets = append(secrets, cc.Resolver.ResolvedSecrets()...)
		}
		res.Value = config.ScrubSecrets(res.Value, secrets)
		res.Error = config.ScrubSecrets(res.Error, secrets)
		res.Details = config.ScrubSecrets(res.Details, secrets)
	}()

	key, _ = cc.Resolver.ResolveWithOverride(cc.Config.APIKeyEnv, "GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GEMINI_API_KEY")
	if key == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Gemini API key"
		return res, nil
	}

	reqURL := "https://generativelanguage.googleapis.com/v1beta/models"
	if overrideBaseURL != "" {
		reqURL = strings.TrimRight(overrideBaseURL, "/")
	}
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = config.SanitizeError(err)
		res.Latency = time.Since(start)
		return res, nil
	}

	// Header-based auth keeps the API key out of URLs, proxies, and server logs.
	req.Header.Set("x-goog-api-key", key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", buildinfo.CLIUserAgent())

	resp, err := cc.Client.Do(req)
	res.Latency = time.Since(start)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = fmt.Sprintf("Network error: %s", config.SanitizeError(err))
		return res, nil
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = "Failed to read response body"
		return res, nil
	}

	snippet := providers.TruncateErrorSnippet(body, 280)
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		res.Status = model.StatusCritical
		res.Value = "Invalid Key"
		if snippet != "" {
			res.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, snippet)
		} else {
			res.Error = fmt.Sprintf("HTTP %d: Invalid or denied Gemini API key", resp.StatusCode)
		}
		res.Details = "Gemini rejected the API key or read-only models request"
		return res, nil
	case http.StatusTooManyRequests:
		res.Status = model.StatusCritical
		res.Value = "429 Rate Limited"
		if snippet != "" {
			res.Error = fmt.Sprintf("HTTP 429: %s", snippet)
		} else {
			res.Error = "HTTP 429: RESOURCE_EXHAUSTED"
		}
		res.Details = "Rate limit or quota reached for Gemini API key"
		return res, nil
	default:
		res.Status = model.StatusCritical
		res.Value = fmt.Sprintf("HTTP %d", resp.StatusCode)
		if snippet != "" {
			res.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, snippet)
		} else {
			res.Error = fmt.Sprintf("HTTP %d from Gemini models endpoint", resp.StatusCode)
		}
		return res, nil
	}

	var data geminiModelsResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Gemini models endpoint"
		return res, nil
	}
	res.Status = model.StatusOK
	if len(data.Models) == 0 {
		res.Value = "Key Active (0 models)"
	} else {
		res.Value = fmt.Sprintf("Key Active (%d models)", len(data.Models))
	}
	res.Details = "Models accessible (Gemini quota balance not exposed via API; read-only probe)"

	return res, nil
}
