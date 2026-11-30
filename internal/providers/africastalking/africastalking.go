package africastalking

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/model"
	"github.com/ClayMichael2004/apipulse/internal/providers"
)

func init() {
	providers.Register(&AfricaTalkingProvider{})
}

type AfricaTalkingProvider struct{}

func (p *AfricaTalkingProvider) ID() string             { return "africas_talking" }
func (p *AfricaTalkingProvider) Name() string           { return "Africa's Talking" }
func (p *AfricaTalkingProvider) Category() string       { return "SMS / Airtime" }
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
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	apiKey, _ := cc.Resolver.ResolveFirst("AT_API_KEY", "AFRICASTALKING_API_KEY", "AFRICA_TALKING_KEY", "AFRICAS_TALKING_API_KEY")
	username, _ := cc.Resolver.ResolveFirst("AT_USERNAME", "AFRICASTALKING_USERNAME", "AFRICA_TALKING_USERNAME")
	if username == "" {
		username = "sandbox"
	}

	baseURL := "https://api.africastalking.com/version1/user"
	if strings.EqualFold(username, "sandbox") {
		baseURL = "https://api.sandbox.africastalking.com/version1/user"
	}

	reqURL := fmt.Sprintf("%s?username=%s", baseURL, username)
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = err.Error()
		res.Latency = time.Since(start)
		return res, nil
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("apiKey", apiKey)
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

	var data atResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Africa's Talking"
		return res, nil
	}

	balanceStr := strings.TrimSpace(data.UserData.Balance)
	res.Value = balanceStr

	// Parse monetary amount: e.g. "KES 1450.0000"
	parts := strings.Fields(balanceStr)
	if len(parts) >= 2 {
		if val, err := strconv.ParseFloat(parts[1], 64); err == nil {
			threshold := cc.Config.MinBalanceKES
			if threshold <= 0 {
				threshold = 500.0
			}
			if val <= 0 {
				res.Status = model.StatusCritical
				res.Details = "Balance is empty or negative!"
			} else if val < threshold {
				res.Status = model.StatusWarn
				res.Details = fmt.Sprintf("Below warning threshold of KES %.0f", threshold)
			} else {
				res.Status = model.StatusOK
			}
			return res, nil
		}
	}

	res.Status = model.StatusOK
	return res, nil
}
