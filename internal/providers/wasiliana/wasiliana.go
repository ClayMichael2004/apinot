package wasiliana

import (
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

	key, _ := cc.Resolver.ResolveFirst("WASILIANA_API_KEY", "WASILIANA_KEY", "WASILIANA_TOKEN")
	if key == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Wasiliana API Key"
		return res, nil
	}

	res.Latency = time.Since(start)

	// Validate API key structure and prefix
	if !strings.HasPrefix(key, "wk_") && len(key) < 16 {
		res.Status = model.StatusWarn
		res.Value = "Unusual Key Format"
		res.Details = "Expected Wasiliana key with wk_ prefix"
		return res, nil
	}

	res.Value = "Key Configured"
	res.Status = model.StatusOK
	res.Details = "Credential loaded (public balance endpoint not exposed by provider)"

	return res, nil
}
