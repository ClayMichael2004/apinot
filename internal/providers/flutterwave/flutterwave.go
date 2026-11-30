package flutterwave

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
	providers.Register(&FlutterwaveProvider{})
}

type FlutterwaveProvider struct{}

func (p *FlutterwaveProvider) ID() string             { return "flutterwave" }
func (p *FlutterwaveProvider) Name() string           { return "Flutterwave" }
func (p *FlutterwaveProvider) Category() string       { return "Payouts / Merchant" }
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
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	key, _ := cc.Resolver.ResolveFirst("FLW_SECRET_KEY", "FLUTTERWAVE_SECRET_KEY", "FLWSECK", "FLW_SEC_KEY")
	if key == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Flutterwave Secret Key"
		return res, nil
	}

	reqURL := "https://api.flutterwave.com/v3/balances"
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = err.Error()
		res.Latency = time.Since(start)
		return res, nil
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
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

	var data flwResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Flutterwave"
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
		summaryParts = append(summaryParts, fmt.Sprintf("%s %.2f", item.Currency, item.AvailableBalance))
		if item.Currency == "KES" || item.Currency == "NGN" || primaryBalance == 0 {
			primaryBalance = item.AvailableBalance
		}
	}

	res.Value = strings.Join(summaryParts, " | ")
	if primaryBalance < minThreshold && primaryBalance > 0 {
		res.Status = model.StatusWarn
		res.Details = fmt.Sprintf("Primary balance below threshold of %.2f", minThreshold)
	} else if primaryBalance <= 0 {
		res.Status = model.StatusWarn
		res.Details = "Zero available balance"
	} else {
		res.Status = model.StatusOK
	}

	return res, nil
}
