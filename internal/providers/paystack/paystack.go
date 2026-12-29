package paystack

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
	providers.Register(&PaystackProvider{})
}

type PaystackProvider struct{}

func (p *PaystackProvider) ID() string               { return "paystack" }
func (p *PaystackProvider) Name() string             { return "Paystack" }
func (p *PaystackProvider) Category() string         { return "Payouts / Merchant" }
func (p *PaystackProvider) Mode() model.ProviderMode { return model.ModeBalance }

func (p *PaystackProvider) Detect(r *config.SecretResolver) bool {
	secKey, _ := r.ResolveFirst("PAYSTACK_SECRET_KEY", "PAYSTACK_SECRET", "PAYSTACK_KEY")
	return secKey != ""
}

type paystackBalanceItem struct {
	Currency string  `json:"currency"`
	Balance  float64 `json:"balance"` // In subunit (e.g. cents/kobo)
}

type paystackResponse struct {
	Status  bool                  `json:"status"`
	Message string                `json:"message"`
	Data    []paystackBalanceItem `json:"data"`
}

func (p *PaystackProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	return p.CheckWithBaseURL(cc, "")
}

// CheckWithBaseURL allows deterministic testing against a local httptest server.
func (p *PaystackProvider) CheckWithBaseURL(cc *providers.CheckContext, overrideBaseURL string) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	secKey, _ := cc.Resolver.ResolveWithOverride(cc.Config.SecretKeyEnv, "PAYSTACK_SECRET_KEY", "PAYSTACK_SECRET", "PAYSTACK_KEY")
	if secKey == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Paystack secret key"
		return res, nil
	}

	reqURL := "https://api.paystack.co/balance"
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
	req.Header.Set("Authorization", "Bearer "+secKey)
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

	var data paystackResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Paystack"
		return res, nil
	}

	if !data.Status {
		res.Status = model.StatusCritical
		msg := strings.TrimSpace(data.Message)
		if msg == "" {
			msg = "Paystack API returned status=false"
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
		realVal := item.Balance / 100.0
		curr := strings.ToUpper(strings.TrimSpace(item.Currency))
		if curr == "" {
			curr = "KES"
		}
		summaryParts = append(summaryParts, fmt.Sprintf("%s %.2f", curr, realVal))

		defaultWarn := 5000.0
		switch curr {
		case "USD", "GBP", "EUR", "CAD", "AUD":
			defaultWarn = 5.0
		}
		warn, crit, hasCrit := cc.Config.ResolveCurrencyThresholds(curr, defaultWarn)
		st, msg, warnPtr, critPtr := providers.EvaluateNumericThreshold(curr, realVal, warn, crit, hasCrit)
		res.Balances = append(res.Balances, model.BalanceMetric{
			Amount:        realVal,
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
