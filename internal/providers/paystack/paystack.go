package paystack

import (
	"encoding/json"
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
	providers.Register(&PaystackProvider{})
}

type PaystackProvider struct{}

func (p *PaystackProvider) ID() string             { return "paystack" }
func (p *PaystackProvider) Name() string           { return "Paystack" }
func (p *PaystackProvider) Category() string       { return "Payouts / Merchant" }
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
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = config.SanitizeError(err)
		res.Latency = time.Since(start)
		return res, nil
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+secKey)
	req.Header.Set("User-Agent", "APIPulse-CLI/0.1.0")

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
		res.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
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
	var primaryBalance float64
	var primaryCurrency string
	foundPrimary := false

	for _, item := range data.Data {
		realVal := item.Balance / 100.0
		curr := strings.ToUpper(strings.TrimSpace(item.Currency))
		summaryParts = append(summaryParts, fmt.Sprintf("%s %.2f", curr, realVal))
		if curr == "KES" || !foundPrimary {
			primaryBalance = realVal
			primaryCurrency = curr
			foundPrimary = true
		}
	}

	minThreshold := cc.Config.MinBalanceKES
	if primaryCurrency == "USD" {
		minThreshold = cc.Config.MinBalanceUSD
		if minThreshold <= 0 {
			minThreshold = 5.0
		}
	} else if minThreshold <= 0 {
		minThreshold = 5000.0
	}

	res.Value = strings.Join(summaryParts, " | ")
	if primaryBalance < minThreshold && primaryBalance > 0 {
		res.Status = model.StatusWarn
		res.Details = fmt.Sprintf("%s balance below threshold of %.2f", primaryCurrency, minThreshold)
	} else if primaryBalance <= 0 {
		res.Status = model.StatusWarn
		res.Details = fmt.Sprintf("Zero %s balance", primaryCurrency)
	} else {
		res.Status = model.StatusOK
	}

	return res, nil
}
