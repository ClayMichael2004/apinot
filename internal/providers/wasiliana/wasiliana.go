package wasiliana

import (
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
	providers.Register(&WasilianaProvider{})
}

type WasilianaProvider struct{}

func (p *WasilianaProvider) ID() string               { return "wasiliana" }
func (p *WasilianaProvider) Name() string             { return "Wasiliana" }
func (p *WasilianaProvider) Category() string         { return "SMS Gateway" }
func (p *WasilianaProvider) Mode() model.ProviderMode { return model.ModeProbe }

func (p *WasilianaProvider) Detect(r *config.SecretResolver) bool {
	key, _ := r.ResolveFirst("WASILIANA_API_KEY", "WASILIANA_KEY", "WASILIANA_TOKEN")
	return key != ""
}

func (p *WasilianaProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *WasilianaProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	key, _ := cc.Resolver.ResolveWithOverride(cc.Config.APIKeyEnv, "WASILIANA_API_KEY", "WASILIANA_KEY", "WASILIANA_TOKEN")
	if key == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Wasiliana API Key"
		return res, nil
	}

	// Validate API key structure
	if !(strings.HasPrefix(key, "wk_") && len(key) >= 12) && len(key) < 16 {
		res.Latency = time.Since(start)
		res.Status = model.StatusWarn
		res.Value = "Unusual Key Format"
		res.Details = "Expected Wasiliana key with wk_ prefix (or >= 16 characters)"
		return res, nil
	}

	// Perform an honest TLS/HTTP reachability probe to Wasiliana gateway (no public balance or token-check endpoint exists).
	if cc.Client != nil && cc.Ctx != nil {
		probeURL := "https://api.wasiliana.com"
		if overrideBaseURL != "" {
			probeURL = strings.TrimRight(overrideBaseURL, "/")
		}
		req, err := http.NewRequestWithContext(cc.Ctx, http.MethodHead, probeURL, nil)
		if err != nil {
			res.Latency = time.Since(start)
			res.Status = model.StatusCritical
			res.Error = config.SanitizeError(err)
			return res, nil
		}
		req.Header.Set("User-Agent", buildinfo.CLIUserAgent())
		resp, reqErr := cc.Client.Do(req)
		res.Latency = time.Since(start)
		if reqErr != nil {
			res.Status = model.StatusCritical
			res.Value = "Gateway Unreachable"
			res.Error = fmt.Sprintf("Network error: %s", config.SanitizeError(reqErr))
			return res, nil
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4*1024))
		resp.Body.Close()

		if resp.StatusCode >= http.StatusInternalServerError {
			res.Status = model.StatusCritical
			res.Value = fmt.Sprintf("HTTP %d Gateway Error", resp.StatusCode)
			res.Error = fmt.Sprintf("Wasiliana gateway returned HTTP %d", resp.StatusCode)
			return res, nil
		}

		res.Value = "Gateway Reachable (Key Unverified)"
		res.Status = model.StatusUnverified
		res.Details = "Gateway TLS reachable and key format valid; Wasiliana does not expose a balance or token-check endpoint"
		return res, nil
	}

	res.Latency = time.Since(start)
	res.Value = "Key Format Loaded (Unverified)"
	res.Status = model.StatusUnverified
	res.Details = "Credential format valid (public balance/auth endpoint not exposed by Wasiliana)"
	return res, nil
}
