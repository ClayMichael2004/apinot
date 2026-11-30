package termii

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
	providers.Register(&TermiiProvider{})
}

type TermiiProvider struct{}

func (p *TermiiProvider) ID() string             { return "termii" }
func (p *TermiiProvider) Name() string           { return "Termii" }
func (p *TermiiProvider) Category() string       { return "SMS / OTP" }
func (p *TermiiProvider) Mode() model.ProviderMode { return model.ModeBalance }

func (p *TermiiProvider) Detect(r *config.SecretResolver) bool {
	key, _ := r.ResolveFirst("TERMII_API_KEY", "TERMII_KEY")
	return key != ""
}

type termiiResponse struct {
	User     string  `json:"user"`
	Balance  float64 `json:"balance"`
	Currency string  `json:"currency"`
	Message  string  `json:"message,omitempty"`
}

func (p *TermiiProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	key, _ := cc.Resolver.ResolveFirst("TERMII_API_KEY", "TERMII_KEY")
	if key == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Termii API Key"
		return res, nil
	}

	reqURL := fmt.Sprintf("https://api.ng.termii.com/api/get-balance?api_key=%s", key)
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = err.Error()
		res.Latency = time.Since(start)
		return res, nil
	}

	req.Header.Set("Accept", "application/json")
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

	var data termiiResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Termii"
		return res, nil
	}

	curr := data.Currency
	if curr == "" {
		curr = "NGN"
	}

	res.Value = fmt.Sprintf("%s %.2f", curr, data.Balance)

	minThreshold := cc.Config.MinBalanceKES // or reuse configured threshold
	if minThreshold <= 0 {
		minThreshold = 1000.0
	}

	if data.Balance <= 0 {
		res.Status = model.StatusCritical
		res.Details = "Termii balance is empty (0.00)"
	} else if data.Balance < minThreshold {
		res.Status = model.StatusWarn
		res.Details = fmt.Sprintf("Balance below warning threshold of %.2f %s", minThreshold, curr)
	} else {
		res.Status = model.StatusOK
	}

	return res, nil
}
