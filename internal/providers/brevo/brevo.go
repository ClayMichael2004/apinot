package brevo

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
	providers.Register(&BrevoProvider{})
}

type BrevoProvider struct{}

func (p *BrevoProvider) ID() string               { return "brevo" }
func (p *BrevoProvider) Name() string             { return "Brevo (Sendinblue)" }
func (p *BrevoProvider) Category() string         { return "Email Credits" }
func (p *BrevoProvider) Mode() model.ProviderMode { return model.ModeBalance }

func (p *BrevoProvider) Detect(r *config.SecretResolver) bool {
	key, _ := r.ResolveFirst("BREVO_API_KEY", "SENDINBLUE_API_KEY", "SIB_API_KEY")
	return key != ""
}

type brevoPlanItem struct {
	Type    string  `json:"type"`
	Credits float64 `json:"credits"`
}

type brevoResponse struct {
	Email string          `json:"email"`
	Plan  []brevoPlanItem `json:"plan"`
}

func (p *BrevoProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *BrevoProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	key, _ := cc.Resolver.ResolveWithOverride(cc.Config.APIKeyEnv, "BREVO_API_KEY", "SENDINBLUE_API_KEY", "SIB_API_KEY")
	if key == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Brevo API Key"
		return res, nil
	}

	reqURL := "https://api.brevo.com/v3/account"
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

	req.Header.Set("Accept", "application/json")
	req.Header.Set("api-key", key)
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

	var data brevoResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Brevo"
		return res, nil
	}

	var emailCredits, smsCredits float64
	var hasSMS bool
	for _, plan := range data.Plan {
		if strings.EqualFold(strings.TrimSpace(plan.Type), "sms") {
			smsCredits += plan.Credits
			hasSMS = true
			continue
		}
		emailCredits += plan.Credits
	}

	if hasSMS {
		res.Value = fmt.Sprintf("%.0f email credits | %.0f sms credits", emailCredits, smsCredits)
	} else {
		res.Value = fmt.Sprintf("%.0f email credits", emailCredits)
	}

	minCredits := float64(cc.Config.MinCredits)
	if minCredits <= 0 {
		minCredits = 500
	}
	warnFloat, critFloat, hasCrit := cc.Config.ResolveCurrencyThresholds("CREDITS", minCredits)
	st, msg, warnPtr, critPtr := providers.EvaluateNumericThreshold("Email credits", emailCredits, warnFloat, critFloat, hasCrit)
	res.Balances = []model.BalanceMetric{
		{
			Amount:        emailCredits,
			Unit:          "credits",
			WarnBelow:     warnPtr,
			CriticalBelow: critPtr,
		},
	}
	if hasSMS {
		res.Balances = append(res.Balances, model.BalanceMetric{
			Amount: smsCredits,
			Unit:   "sms_credits",
		})
	}
	res.Status = st
	res.Details = msg

	return res, nil
}
