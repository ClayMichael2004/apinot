package termii

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ClayMichael2004/apinot/internal/buildinfo"
	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
)

func init() {
	providers.Register(&TermiiProvider{})
}

type TermiiProvider struct{}

func (p *TermiiProvider) ID() string               { return "termii" }
func (p *TermiiProvider) Name() string             { return "Termii" }
func (p *TermiiProvider) Category() string         { return "SMS / OTP" }
func (p *TermiiProvider) Mode() model.ProviderMode { return model.ModeBalance }

func (p *TermiiProvider) Detect(r *config.SecretResolver) bool {
	key, _ := r.ResolveFirst("TERMII_API_KEY", "TERMII_KEY")
	return key != ""
}

type termiiResponse struct {
	User     string   `json:"user"`
	Balance  *float64 `json:"balance"`
	Currency string   `json:"currency"`
	Message  string   `json:"message,omitempty"`
}

func (p *TermiiProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *TermiiProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	key, _ := cc.Resolver.ResolveWithOverride(cc.Config.APIKeyEnv, "TERMII_API_KEY", "TERMII_KEY")
	if key == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Termii API Key"
		return res, nil
	}

	baseURL := "https://api.ng.termii.com/api/get-balance"
	if customBase, _ := cc.Resolver.ResolveFirstNonSecret("TERMII_BASE_URL"); strings.HasPrefix(strings.ToLower(customBase), "https://") {
		cleanBase := strings.TrimRight(customBase, "/")
		if strings.HasSuffix(cleanBase, "/api/get-balance") {
			baseURL = cleanBase
		} else {
			baseURL = cleanBase + "/api/get-balance"
		}
	}
	if overrideBaseURL != "" {
		baseURL = strings.TrimRight(overrideBaseURL, "/")
	}

	reqURL := fmt.Sprintf("%s?api_key=%s", baseURL, url.QueryEscape(key))
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = config.SanitizeError(err)
		res.Latency = time.Since(start)
		return res, nil
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", buildinfo.CLIUserAgent())

	resp, err := cc.Client.Do(req)
	res.Latency = time.Since(start)
	if err != nil {
		res.Status = model.StatusCritical
		// SanitizeError strips ?api_key=... so secret query strings never leak into terminal/JSON/webhooks.
		res.Error = fmt.Sprintf("Network error: %s", config.SanitizeError(err))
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
		res.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, providers.TruncateErrorSnippet(body, 280))
		return res, nil
	}

	var data termiiResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Termii"
		return res, nil
	}
	if data.Balance == nil {
		res.Status = model.StatusCritical
		if msg := strings.TrimSpace(data.Message); msg != "" {
			res.Error = fmt.Sprintf("Termii API error: %s", msg)
		} else {
			res.Error = "Termii response missing balance field"
		}
		return res, nil
	}

	balance := *data.Balance
	curr := strings.ToUpper(strings.TrimSpace(data.Currency))
	if curr == "" {
		curr = "NGN"
	}

	res.Value = fmt.Sprintf("%s %.2f", curr, balance)

	defaultWarn := 1000.0
	switch curr {
	case "USD", "GBP", "EUR", "CAD", "AUD":
		defaultWarn = 5.0
	case "NGN":
		if cc.Config.MinBalanceKES > 0 {
			defaultWarn = cc.Config.MinBalanceKES
		}
	}
	warn, crit, hasCrit := cc.Config.ResolveCurrencyThresholds(curr, defaultWarn)
	st, msg, warnPtr, critPtr := providers.EvaluateNumericThreshold(curr, balance, warn, crit, hasCrit)
	res.Balances = []model.BalanceMetric{
		{
			Amount:        balance,
			Currency:      curr,
			WarnBelow:     warnPtr,
			CriticalBelow: critPtr,
		},
	}
	res.Status = st
	res.Details = msg

	return res, nil
}
