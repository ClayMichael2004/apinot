package resend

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
	providers.Register(&ResendProvider{})
}

type ResendProvider struct{}

func (p *ResendProvider) ID() string               { return "resend" }
func (p *ResendProvider) Name() string             { return "Resend" }
func (p *ResendProvider) Category() string         { return "Email API" }
func (p *ResendProvider) Mode() model.ProviderMode { return model.ModeProbe }

func (p *ResendProvider) Detect(r *config.SecretResolver) bool {
	key, _ := r.ResolveFirst("RESEND_API_KEY")
	return key != ""
}

type resendDomainsResponse struct {
	Object string `json:"object"`
	Data   []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"data"`
}

func (p *ResendProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *ResendProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	key, _ := cc.Resolver.ResolveWithOverride(cc.Config.APIKeyEnv, "RESEND_API_KEY")
	if key == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Resend API key"
		return res, nil
	}

	reqURL := "https://api.resend.com/domains"
	if overrideBaseURL != "" {
		reqURL = strings.TrimRight(overrideBaseURL, "/")
		if !strings.HasSuffix(reqURL, "/domains") {
			reqURL += "/domains"
		}
	}
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = config.SanitizeError(err)
		res.Latency = time.Since(start)
		return res, nil
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("User-Agent", buildinfo.CLIUserAgent())

	resp, err := cc.Client.Do(req)
	res.Latency = time.Since(start)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = config.ScrubSecrets(fmt.Sprintf("Network error: %s", config.SanitizeError(err)), []string{key})
		return res, nil
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = "Failed to read response body"
		return res, nil
	}

	snippet := config.ScrubSecrets(providers.TruncateErrorSnippet(body, 280), []string{key})

	if resp.StatusCode == http.StatusUnauthorized {
		res.Status = model.StatusCritical
		res.Value = "Invalid Key"
		if snippet != "" {
			res.Error = fmt.Sprintf("HTTP 401: %s", snippet)
		} else {
			res.Error = "HTTP 401: invalid_api_key"
		}
		return res, nil
	}
	if resp.StatusCode == http.StatusForbidden {
		res.Status = model.StatusCritical
		res.Value = "Restricted Key"
		if snippet != "" {
			res.Error = fmt.Sprintf("HTTP 403: %s", snippet)
		} else {
			res.Error = "HTTP 403: restricted_api_key"
		}
		res.Details = "Resend key cannot read domains (Sending-access-only key or domain restriction)"
		return res, nil
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		res.Status = model.StatusCritical
		res.Value = "429 Rate Limited"
		res.Error = fmt.Sprintf("HTTP 429: %s", snippet)
		if snippet == "" {
			res.Error = "HTTP 429: rate_limit_exceeded"
		}
		res.Details = "Resend API rate limit reached"
		return res, nil
	}
	if resp.StatusCode != http.StatusOK {
		res.Status = model.StatusCritical
		res.Value = fmt.Sprintf("HTTP %d", resp.StatusCode)
		if snippet != "" {
			res.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, snippet)
		} else {
			res.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return res, nil
	}

	var data resendDomainsResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Resend domains endpoint"
		return res, nil
	}

	res.Status = model.StatusOK
	if len(data.Data) == 0 {
		res.Value = "Key Active (0 domains)"
	} else {
		res.Value = fmt.Sprintf("Key Active (%d domains)", len(data.Data))
	}
	res.Details = "Domains readable (Resend API does not expose prepaid credit balances)"

	return res, nil
}
