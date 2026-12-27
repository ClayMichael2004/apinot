package mobilesasa

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/ClayMichael2004/apinot/internal/buildinfo"
	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
)

func init() {
	providers.Register(&MobileSasaProvider{})
}

type MobileSasaProvider struct{}

func (p *MobileSasaProvider) ID() string               { return "mobilesasa" }
func (p *MobileSasaProvider) Name() string             { return "Mobile Sasa" }
func (p *MobileSasaProvider) Category() string         { return "SMS & Wallet" }
func (p *MobileSasaProvider) Mode() model.ProviderMode { return model.ModeBalance }

func (p *MobileSasaProvider) Detect(r *config.SecretResolver) bool {
	token, _ := r.ResolveFirst("MOBILESASA_TOKEN", "MOBILESASA_API_KEY", "MBS_TOKEN", "MBS_API_KEY")
	return token != ""
}

type mbsResponse struct {
	Success bool `json:"success"`
	Data    struct {
		SMSBalance    int     `json:"sms_balance"`
		WalletBalance float64 `json:"wallet_balance"`
	} `json:"data"`
	Message string `json:"message,omitempty"`
}

func (p *MobileSasaProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *MobileSasaProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	token, _ := cc.Resolver.ResolveWithOverride(cc.Config.TokenEnv, "MOBILESASA_TOKEN", "MOBILESASA_API_KEY", "MBS_TOKEN", "MBS_API_KEY")
	if token == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Mobile Sasa token"
		return res, nil
	}

	reqURL := "https://api.mobilesasa.com/api/v1/units/balance"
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
	req.Header.Set("Authorization", "Bearer "+token)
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

	var data mbsResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Mobile Sasa"
		return res, nil
	}

	if !data.Success {
		res.Status = model.StatusCritical
		msg := strings.TrimSpace(data.Message)
		if msg == "" {
			msg = "Mobile Sasa API returned success=false"
		}
		res.Error = msg
		return res, nil
	}

	if math.IsNaN(data.Data.WalletBalance) || math.IsInf(data.Data.WalletBalance, 0) {
		res.Status = model.StatusUnknown
		res.Details = "Unexpected non-finite wallet balance returned by Mobile Sasa"
		return res, nil
	}

	res.Value = fmt.Sprintf("%d units / KES %.2f", data.Data.SMSBalance, data.Data.WalletBalance)

	minUnits := float64(cc.Config.MinUnits)
	if minUnits <= 0 {
		minUnits = 300
	}
	unitsWarn, unitsCrit, hasUnitsCrit := cc.Config.ResolveCurrencyThresholds("UNITS", minUnits)
	var unitsWarnPtr, unitsCritPtr *float64
	if unitsWarn > 0 {
		uw := unitsWarn
		unitsWarnPtr = &uw
	}
	if hasUnitsCrit {
		uc := unitsCrit
		unitsCritPtr = &uc
	}

	kesWarn, kesCrit, kesHasCrit := cc.Config.ResolveCurrencyThresholds("KES", 0)
	var kesWarnPtr, kesCritPtr *float64
	if kesWarn > 0 {
		w := kesWarn
		kesWarnPtr = &w
	}
	if kesHasCrit {
		c := kesCrit
		kesCritPtr = &c
	}

	res.Balances = []model.BalanceMetric{
		{
			Amount:        float64(data.Data.SMSBalance),
			Unit:          "units",
			WarnBelow:     unitsWarnPtr,
			CriticalBelow: unitsCritPtr,
		},
		{
			Amount:        data.Data.WalletBalance,
			Currency:      "KES",
			WarnBelow:     kesWarnPtr,
			CriticalBelow: kesCritPtr,
		},
	}

	overall := model.StatusOK
	var detailParts []string

	// Evaluate SMS units
	if data.Data.SMSBalance <= 0 && data.Data.WalletBalance <= 0 {
		overall = model.StatusCritical
		detailParts = append(detailParts, "Both SMS units and wallet balance are empty")
	} else if hasUnitsCrit && float64(data.Data.SMSBalance) <= unitsCrit {
		overall = model.StatusCritical
		detailParts = append(detailParts, fmt.Sprintf("SMS units at or below critical threshold (%.0f)", unitsCrit))
	} else if float64(data.Data.SMSBalance) < unitsWarn {
		overall = model.StatusWarn
		detailParts = append(detailParts, fmt.Sprintf("SMS units below warning threshold of %.0f", unitsWarn))
	}

	// Evaluate KES wallet whenever explicit KES thresholds are configured or wallet is negative
	if kesWarn > 0 || kesHasCrit {
		kst, kmsg, _, _ := providers.EvaluateNumericThreshold("KES wallet", data.Data.WalletBalance, kesWarn, kesCrit, kesHasCrit)
		if providers.StatusSeverity(kst) > providers.StatusSeverity(overall) {
			overall = kst
		}
		if kmsg != "" {
			detailParts = append(detailParts, kmsg)
		}
	} else if data.Data.WalletBalance < 0 {
		overall = model.StatusCritical
		detailParts = append(detailParts, "KES wallet balance is negative")
	}

	res.Status = overall
	res.Details = strings.Join(detailParts, "; ")

	return res, nil
}
