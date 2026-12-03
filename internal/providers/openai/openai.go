package openai

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/model"
	"github.com/ClayMichael2004/apipulse/internal/providers"
)

func init() {
	providers.Register(&OpenAIProvider{})
}

type OpenAIProvider struct{}

func (p *OpenAIProvider) ID() string             { return "openai" }
func (p *OpenAIProvider) Name() string           { return "OpenAI" }
func (p *OpenAIProvider) Category() string       { return "AI Probe" }
func (p *OpenAIProvider) Mode() model.ProviderMode { return model.ModeProbe }

func (p *OpenAIProvider) Detect(r *config.SecretResolver) bool {
	key, _ := r.ResolveFirst("OPENAI_API_KEY", "OPENAI_KEY")
	return key != ""
}

type openAIModelsResponse struct {
	Object string `json:"object"`
	Data   []struct {
		ID string `json:"id"`
	} `json:"data"`
}

func (p *OpenAIProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *OpenAIProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	key, _ := cc.Resolver.ResolveWithOverride(cc.Config.APIKeyEnv, "OPENAI_API_KEY", "OPENAI_KEY")
	if key == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing OpenAI API key"
		return res, nil
	}

	reqURL := "https://api.openai.com/v1/models"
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

	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("User-Agent", "APIPulse-CLI/0.1.0")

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

	if resp.StatusCode == http.StatusUnauthorized {
		res.Status = model.StatusCritical
		res.Value = "Invalid Key"
		res.Error = "401 Unauthorized: Invalid or revoked OpenAI API key"
		return res, nil
	} else if resp.StatusCode == http.StatusTooManyRequests {
		res.Status = model.StatusCritical
		res.Value = "429 Rate Limited"
		res.Details = "Rate limit reached or credits expired"
		return res, nil
	} else if resp.StatusCode != http.StatusOK {
		res.Status = model.StatusCritical
		res.Value = fmt.Sprintf("HTTP %d", resp.StatusCode)
		res.Error = strings.TrimSpace(string(body))
		return res, nil
	}

	var data openAIModelsResponse
	if err := json.Unmarshal(body, &data); err != nil || len(data.Data) == 0 {
		res.Status = model.StatusOK
		res.Value = "Key Active"
	} else {
		res.Status = model.StatusOK
		res.Value = fmt.Sprintf("Key Active (%d models)", len(data.Data))
	}

	remReq := strings.TrimSpace(resp.Header.Get("x-ratelimit-remaining-requests"))
	limReq := strings.TrimSpace(resp.Header.Get("x-ratelimit-limit-requests"))
	if remReq != "" && limReq != "" {
		res.Details = fmt.Sprintf("Models accessible (RPM %s/%s remaining; credit balance not exposed via API)", remReq, limReq)
	} else {
		res.Details = "Models accessible (credit balance not exposed via API)"
	}

	return res, nil
}
