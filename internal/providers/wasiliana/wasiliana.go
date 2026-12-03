package wasiliana

import (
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
	providers.Register(&WasilianaProvider{})
}

type WasilianaProvider struct{}

func (p *WasilianaProvider) ID() string             { return "wasiliana" }
func (p *WasilianaProvider) Name() string           { return "Wasiliana" }
func (p *WasilianaProvider) Category() string       { return "SMS Gateway" }
func (p *WasilianaProvider) Mode() model.ProviderMode { return model.ModeProbe }

func (p *WasilianaProvider) Detect(r *config.SecretResolver) bool {
	key, _ := r.ResolveFirst("WASILIANA_API_KEY", "WASILIANA_KEY", "WASILIANA_TOKEN")
	return key != ""
}

func (p *WasilianaProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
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
	if !strings.HasPrefix(key, "wk_") && len(key) < 16 {
		res.Latency = time.Since(start)
		res.Status = model.StatusWarn
		res.Value = "Unusual Key Format"
		res.Details = "Expected Wasiliana key with wk_ prefix"
		return res, nil
	}

	// Perform an honest TLS/HTTP reachability probe to Wasiliana gateway (no public balance endpoint exists)
	if cc.Client != nil && cc.Ctx != nil {
		req, err := http.NewRequestWithContext(cc.Ctx, http.MethodHead, "https://api.wasiliana.com", nil)
		if err == nil {
			req.Header.Set("User-Agent", "APIPulse-CLI/0.1.0")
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

			res.Value = "Gateway Reachable (Key Loaded)"
			res.Status = model.StatusOK
			res.Details = "Gateway TLS reachable; balance endpoint not exposed publicly by Wasiliana"
			return res, nil
		}
	}

	res.Latency = time.Since(start)
	res.Value = "Key Configured"
	res.Status = model.StatusOK
	res.Details = "Credential loaded (public balance endpoint not exposed by provider)"
	return res, nil
}
