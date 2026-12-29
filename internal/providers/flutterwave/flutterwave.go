package flutterwave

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
	providers.Register(&FlutterwaveProvider{})
}

type FlutterwaveProvider struct{}

func (p *FlutterwaveProvider) ID() string               { return "flutterwave" }
func (p *FlutterwaveProvider) Name() string             { return "Flutterwave" }
func (p *FlutterwaveProvider) Category() string         { return "Payouts / Merchant" }
func (p *FlutterwaveProvider) Mode() model.ProviderMode { return model.ModeBalance }

func (p *FlutterwaveProvider) Detect(r *config.SecretResolver) bool {
	key, _ := r.ResolveFirst("FLW_SECRET_KEY", "FLUTTERWAVE_SECRET_KEY", "FLWSECK", "FLW_SEC_KEY")
	return key != ""
}

type flwBalanceItem struct {
	Currency         string  `json:"currency"`
	AvailableBalance float64 `json:"available_balance"`
	LedgerBalance    float64 `json:"ledger_balance"`
}

type flwResponse struct {
	Status  string           `json:"status"`
	Message string           `json:"message"`
	Data    []flwBalanceItem `json:"data"`
}

func (p *FlutterwaveProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *FlutterwaveProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	key, _ := cc.Resolver.ResolveWithOverride(cc.Config.SecretKeyEnv, "FLW_SECRET_KEY", "FLUTTERWAVE_SECRET_KEY", "FLWSECK", "FLW_SEC_KEY")
	if key == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Flutterwave Secret Key"
		return res, nil
	}

	reqURL := "https://api.flutterwave.com/v3/balances"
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
	req.Header.Set("Authorization", "Bearer "+key)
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

	var data flwResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Flutterwave"
		return res, nil
	}

	if !strings.EqualFold(strings.TrimSpace(data.Status), "success") {
		res.Status = model.StatusCritical
		msg := strings.TrimSpace(data.Message)
		if msg == "" {
			msg = fmt.Sprintf("Flutterwave API returned status=%q", data.Status)
		}
		res.Error = msg
		return res, nil
	}

	if len(data.Data) == 0 {
		res.Value = "No active balances"
		res.Status = model.StatusOK
		return res, nil
	}

	var summaryParts []string
	var detailParts []string
	overall := model.StatusOK

	for _, item := range data.Data {
		curr := strings.ToUpper(strings.TrimSpace(item.Currency))
		if curr == "" {
			curr = "KES"
		}
		summaryParts = append(summaryParts, fmt.Sprintf("%s %.2f", curr, item.AvailableBalance))

		defaultWarn := 5000.0
		switch curr {
		case "USD", "GBP", "EUR", "CAD", "AUD":
			defaultWarn = 5.0
		}
		warn, crit, hasCrit := cc.Config.ResolveCurrencyThresholds(curr, defaultWarn)
		st, msg, warnPtr, critPtr := providers.EvaluateNumericThreshold(curr, item.AvailableBalance, warn, crit, hasCrit)
		res.Balances = append(res.Balances, model.BalanceMetric{
			Amount:        item.AvailableBalance,
			Currency:      curr,
			WarnBelow:     warnPtr,
			CriticalBelow: critPtr,
		})
		if providers.StatusSeverity(st) > providers.StatusSeverity(overall) {
			overall = st
		}
		if msg != "" {
			detailParts = append(detailParts, msg)
		}
	}

	res.Value = strings.Join(summaryParts, " | ")
	res.Status = overall
	res.Details = strings.Join(detailParts, "; ")

	return res, nil
}
