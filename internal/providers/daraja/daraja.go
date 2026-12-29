package daraja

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
	providers.Register(&DarajaProvider{})
}

type DarajaProvider struct{}

func (p *DarajaProvider) ID() string               { return "daraja" }
func (p *DarajaProvider) Name() string             { return "M-Pesa Daraja" }
func (p *DarajaProvider) Category() string         { return "Auth & Env" }
func (p *DarajaProvider) Mode() model.ProviderMode { return model.ModeProbe }

func (p *DarajaProvider) Detect(r *config.SecretResolver) bool {
	key, _ := r.ResolveFirst("MPESA_CONSUMER_KEY", "DARAJA_CONSUMER_KEY", "MPESA_KEY")
	sec, _ := r.ResolveFirst("MPESA_CONSUMER_SECRET", "DARAJA_CONSUMER_SECRET", "MPESA_SECRET")
	return key != "" && sec != ""
}

type darajaTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   string `json:"expires_in"`
}

func (p *DarajaProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *DarajaProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	key, _ := cc.Resolver.ResolveWithOverride(cc.Config.ConsumerKeyEnv, "MPESA_CONSUMER_KEY", "DARAJA_CONSUMER_KEY", "MPESA_KEY")
	sec, _ := cc.Resolver.ResolveWithOverride(cc.Config.ConsumerSecretEnv, "MPESA_CONSUMER_SECRET", "DARAJA_CONSUMER_SECRET", "MPESA_SECRET")
	if key == "" || sec == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Daraja Consumer Key or Secret"
		return res, nil
	}

	// Explicit YAML environment takes precedence over .env so multi-env named checks stay isolated.
	envStr := strings.TrimSpace(cc.Config.Environment)
	if envStr == "" {
		envStr, _ = cc.Resolver.ResolveFirstNonSecret("MPESA_ENV", "DARAJA_ENV")
	}
	envDefaulted := false
	cleanEnv := strings.ToLower(strings.TrimSpace(envStr))
	if cleanEnv == "" {
		cleanEnv = "sandbox"
		envDefaulted = true
	}

	var reqURL, envLabel string
	switch cleanEnv {
	case "production", "prod":
		reqURL = "https://api.safaricom.co.ke/oauth/v1/generate?grant_type=client_credentials"
		envLabel = "Production"
	case "sandbox":
		reqURL = "https://sandbox.safaricom.co.ke/oauth/v1/generate?grant_type=client_credentials"
		envLabel = "Sandbox"
	default:
		res.Status = model.StatusCritical
		res.Value = "Invalid Environment"
		res.Error = fmt.Sprintf("Unsupported MPESA_ENV %q (expected 'sandbox' or 'production')", envStr)
		return res, nil
	}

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

	req.SetBasicAuth(key, sec)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", buildinfo.CLIUserAgent())

	resp, err := cc.Client.Do(req)
	res.Latency = time.Since(start)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = fmt.Sprintf("Network error connecting to Daraja %s: %s", envLabel, config.SanitizeError(err))
		return res, nil
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = "Failed to read response body"
		return res, nil
	}

	if resp.StatusCode != http.StatusOK {
		res.Status = model.StatusCritical
		res.Error = fmt.Sprintf("HTTP %d (%s): %s", resp.StatusCode, envLabel, providers.TruncateErrorSnippet(body, 280))
		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
			otherEnv := "production"
			if envLabel == "Production" {
				otherEnv = "sandbox"
			}
			res.Details = fmt.Sprintf("OAuth rejected on %s — verify credentials or set MPESA_ENV=%s if these keys belong to %s", envLabel, otherEnv, otherEnv)
		}
		return res, nil
	}

	var data darajaTokenResponse
	if err := json.Unmarshal(body, &data); err != nil || data.AccessToken == "" {
		res.Status = model.StatusCritical
		res.Error = fmt.Sprintf("Failed to parse token response from %s", envLabel)
		return res, nil
	}

	res.Value = fmt.Sprintf("Token Active (%s)", envLabel)
	res.Status = model.StatusOK
	exp := strings.TrimSpace(data.ExpiresIn)
	if exp != "" {
		exp = fmt.Sprintf(", expires in %ss", exp)
	}
	if envDefaulted {
		res.Details = fmt.Sprintf("OAuth handshake succeeded on default sandbox endpoint (set MPESA_ENV=production for live)%s", exp)
	} else {
		res.Details = fmt.Sprintf("OAuth handshake successful (%s)%s", envLabel, exp)
	}

	return res, nil
}
