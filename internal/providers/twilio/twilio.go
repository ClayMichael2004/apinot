package twilio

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
	providers.Register(&TwilioProvider{})
}

type TwilioProvider struct{}

func (p *TwilioProvider) ID() string               { return "twilio" }
func (p *TwilioProvider) Name() string             { return "Twilio" }
func (p *TwilioProvider) Category() string         { return "Voice / SMS" }
func (p *TwilioProvider) Mode() model.ProviderMode { return model.ModeBalance }

func (p *TwilioProvider) Detect(r *config.SecretResolver) bool {
	sid, _ := r.ResolveFirst("TWILIO_ACCOUNT_SID", "TWILIO_SID")
	token, _ := r.ResolveFirst("TWILIO_AUTH_TOKEN", "TWILIO_TOKEN")
	return sid != "" && token != ""
}

type twilioBalanceResponse struct {
	AccountSid string `json:"account_sid"`
	Balance    string `json:"balance"`
	Currency   string `json:"currency"`
}

func (p *TwilioProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *TwilioProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	sid, _ := cc.Resolver.ResolveWithOverride(cc.Config.AccountSIDEnv, "TWILIO_ACCOUNT_SID", "TWILIO_SID")
	token, _ := cc.Resolver.ResolveWithOverride(cc.Config.AuthTokenEnv, "TWILIO_AUTH_TOKEN", "TWILIO_TOKEN")
	if sid == "" || token == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Twilio Account SID or Auth Token"
		return res, nil
	}

	reqURL := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Balance.json", url.PathEscape(sid))
	if overrideBaseURL != "" {
		reqURL = fmt.Sprintf("%s/2010-04-01/Accounts/%s/Balance.json", strings.TrimRight(overrideBaseURL, "/"), url.PathEscape(sid))
	}
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = config.SanitizeError(err)
		res.Latency = time.Since(start)
		return res, nil
	}

	req.SetBasicAuth(sid, token)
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

	var data twilioBalanceResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Twilio"
		return res, nil
	}

	curr := strings.ToUpper(strings.TrimSpace(data.Currency))
	if curr == "" {
		curr = "USD"
	}

	val, err := strconv.ParseFloat(strings.TrimSpace(data.Balance), 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		res.Value = strings.TrimSpace(fmt.Sprintf("%s %s", curr, strings.TrimSpace(data.Balance)))
		res.Status = model.StatusUnknown
		res.Details = "Unexpected balance format returned by Twilio"
		return res, nil
	}

	res.Value = fmt.Sprintf("%s %.2f", curr, val)

	defaultWarn := 5.0
	if cc.Config.MinBalanceUSD > 0 {
		defaultWarn = cc.Config.MinBalanceUSD
	}
	warn, crit, hasCrit := cc.Config.ResolveCurrencyThresholds(curr, defaultWarn)
	st, msg, warnPtr, critPtr := providers.EvaluateNumericThreshold(curr, val, warn, crit, hasCrit)
	res.Balances = []model.BalanceMetric{
		{
			Amount:        val,
			Currency:      curr,
			WarnBelow:     warnPtr,
			CriticalBelow: critPtr,
		},
	}
	res.Status = st
	res.Details = msg

	return res, nil
}
