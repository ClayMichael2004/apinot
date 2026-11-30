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

	secKey, _ := cc.Resolver.ResolveFirst("PAYSTACK_SECRET_KEY", "PAYSTACK_SECRET", "PAYSTACK_KEY")
	if secKey == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Paystack secret key"
		return res, nil
	}

	reqURL := "https://api.paystack.co/balance"
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = err.Error()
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
		res.Error = fmt.Sprintf("Network error: %v", err)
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

	if len(data.Data) == 0 {
		res.Value = "No active balances"
		res.Status = model.StatusOK
		return res, nil
	}

	var summaryParts []string
	var primaryBalance float64
	minThreshold := cc.Config.MinBalanceKES
	if minThreshold <= 0 {
		minThreshold = 5000.0
	}

	for _, item := range data.Data {
		realVal := item.Balance / 100.0
		summaryParts = append(summaryParts, fmt.Sprintf("%s %.2f", item.Currency, realVal))
		if item.Currency == "KES" || primaryBalance == 0 {
			primaryBalance = realVal
		}
	}

	res.Value = strings.Join(summaryParts, " | ")
	if primaryBalance < minThreshold && primaryBalance > 0 {
		res.Status = model.StatusWarn
		res.Details = fmt.Sprintf("Balance below threshold of %.2f", minThreshold)
	} else if primaryBalance <= 0 {
		res.Status = model.StatusWarn
		res.Details = "Zero balance"
	} else {
		res.Status = model.StatusOK
	}

	return res, nil
}
