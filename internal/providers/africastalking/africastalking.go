package africastalking

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ClayMichael2004/apinot/internal/buildinfo"
	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
)

func init() {
	providers.Register(&AfricaTalkingProvider{})
}

type AfricaTalkingProvider struct{}

func (p *AfricaTalkingProvider) ID() string               { return "africas_talking" }
func (p *AfricaTalkingProvider) Name() string             { return "Africa's Talking" }
func (p *AfricaTalkingProvider) Category() string         { return "SMS / Airtime" }
func (p *AfricaTalkingProvider) Mode() model.ProviderMode { return model.ModeBalance }

func (p *AfricaTalkingProvider) Detect(r *config.SecretResolver) bool {
	apiKey, _ := r.ResolveFirst("AT_API_KEY", "AFRICASTALKING_API_KEY", "AFRICA_TALKING_KEY", "AFRICAS_TALKING_API_KEY")
	return apiKey != ""
}

type atResponse struct {
	UserData struct {
		Balance string `json:"balance"`
	} `json:"UserData"`
}

func (p *AfricaTalkingProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *AfricaTalkingProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	apiKey, _ := cc.Resolver.ResolveWithOverride(cc.Config.APIKeyEnv, "AT_API_KEY", "AFRICASTALKING_API_KEY", "AFRICA_TALKING_KEY", "AFRICAS_TALKING_API_KEY")
	if apiKey == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Africa's Talking API Key"
		return res, nil
	}

	username, _ := cc.Resolver.ResolveWithOverride(cc.Config.UsernameEnv, "AT_USERNAME", "AFRICASTALKING_USERNAME", "AFRICA_TALKING_USERNAME", "AFRICAS_TALKING_USERNAME")
	if username == "" {
		res.Latency = time.Since(start)
		res.Status = model.StatusCritical
		res.Error = "Missing Africa's Talking username (set AT_USERNAME, e.g. 'sandbox' or your live app username)"
		return res, nil
	}

	baseURL := "https://api.africastalking.com/version1/user"
	if strings.EqualFold(username, "sandbox") {
		baseURL = "https://api.sandbox.africastalking.com/version1/user"
	}
	if overrideBaseURL != "" {
		baseURL = strings.TrimRight(overrideBaseURL, "/")
	}

	reqURL := fmt.Sprintf("%s?username=%s", baseURL, url.QueryEscape(username))
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = config.SanitizeError(err)
		res.Latency = time.Since(start)
		return res, nil
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("apiKey", apiKey)
	req.Header.Set("User-Agent", buildinfo.CLIUserAgent())

	resp, err := cc.Client.Do(req)
	res.Latency = time.Since(start)
	if err != nil {
		res.Status = model.StatusCritical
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

	var data atResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Africa's Talking"
		return res, nil
	}

	balanceStr := strings.TrimSpace(data.UserData.Balance)
	if balanceStr == "" {
		res.Status = model.StatusUnknown
		res.Error = "Empty balance field returned by Africa's Talking"
		return res, nil
	}
	res.Value = balanceStr

	// Parse monetary amount: e.g. "KES 1,450.0000" or "USD 12.50"
	parts := strings.Fields(balanceStr)
	if len(parts) >= 2 {
		currency := strings.ToUpper(parts[0])
		cleanNum := strings.ReplaceAll(parts[1], ",", "")
		if val, err := strconv.ParseFloat(cleanNum, 64); err == nil && !math.IsNaN(val) && !math.IsInf(val, 0) {
			defaultWarn := 500.0
			switch currency {
			case "USD", "GBP", "EUR", "CAD", "AUD":
				defaultWarn = 5.0
			}
			warn, crit, hasCrit := cc.Config.ResolveCurrencyThresholds(currency, defaultWarn)
			st, msg, warnPtr, critPtr := providers.EvaluateNumericThreshold(currency, val, warn, crit, hasCrit)
			res.Balances = []model.BalanceMetric{
				{
					Amount:        val,
					Currency:      currency,
					WarnBelow:     warnPtr,
					CriticalBelow: critPtr,
				},
			}
			res.Status = st
			res.Details = msg
			return res, nil
		}
	}

	res.Status = model.StatusUnknown
	res.Details = "Unexpected balance format returned by provider"
	return res, nil
}
