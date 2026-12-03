package daraja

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
	providers.Register(&DarajaProvider{})
}

type DarajaProvider struct{}

func (p *DarajaProvider) ID() string             { return "daraja" }
func (p *DarajaProvider) Name() string           { return "M-Pesa Daraja" }
func (p *DarajaProvider) Category() string       { return "Auth & Env" }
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

	envStr, _ := cc.Resolver.ResolveFirst("MPESA_ENV", "DARAJA_ENV")
	if envStr == "" {
		envStr = cc.Config.Environment
	}
	isProd := strings.EqualFold(envStr, "production") || strings.EqualFold(envStr, "prod")

	reqURL := "https://sandbox.safaricom.co.ke/oauth/v1/generate?grant_type=client_credentials"
	envLabel := "Sandbox"
	if isProd {
		reqURL = "https://api.safaricom.co.ke/oauth/v1/generate?grant_type=client_credentials"
		envLabel = "Production"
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
	req.Header.Set("User-Agent", "APIPulse-CLI/0.1.0")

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
		res.Error = fmt.Sprintf("HTTP %d (%s): %s", resp.StatusCode, envLabel, strings.TrimSpace(string(body)))
		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
			res.Details = "Verify Consumer Key/Secret and ensure MPESA_ENV matches Sandbox vs Production credentials"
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
	res.Details = fmt.Sprintf("OAuth handshake successful, expires in %ss", data.ExpiresIn)

	return res, nil
}
