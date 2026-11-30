package twilio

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
	providers.Register(&TwilioProvider{})
}

type TwilioProvider struct{}

func (p *TwilioProvider) ID() string             { return "twilio" }
func (p *TwilioProvider) Name() string           { return "Twilio" }
func (p *TwilioProvider) Category() string       { return "Voice / SMS" }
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
	start := time.Now()
	res := &model.ProviderResult{
		ID:        p.ID(),
		Name:      p.Name(),
		Category:  p.Category(),
		Mode:      p.Mode(),
		Timestamp: start,
	}

	sid, _ := cc.Resolver.ResolveFirst("TWILIO_ACCOUNT_SID", "TWILIO_SID")
	token, _ := cc.Resolver.ResolveFirst("TWILIO_AUTH_TOKEN", "TWILIO_TOKEN")
	if sid == "" || token == "" {
		res.Status = model.StatusCritical
		res.Error = "Missing Twilio Account SID or Auth Token"
		return res, nil
	}

	reqURL := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Balance.json", sid)
	req, err := http.NewRequestWithContext(cc.Ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		res.Status = model.StatusCritical
		res.Error = err.Error()
		res.Latency = time.Since(start)
		return res, nil
	}

	req.SetBasicAuth(sid, token)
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

	var data twilioBalanceResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Status = model.StatusCritical
		res.Error = "Invalid JSON response from Twilio"
		return res, nil
	}

	res.Value = fmt.Sprintf("%s %s", data.Balance, data.Currency)

	val, err := strconv.ParseFloat(data.Balance, 64)
	if err == nil {
		minThreshold := cc.Config.MinBalanceUSD
		if minThreshold <= 0 {
			minThreshold = 5.0
		}
		if val <= 0 {
			res.Status = model.StatusCritical
			res.Details = "Twilio account balance is depleted"
		} else if val < minThreshold {
			res.Status = model.StatusWarn
			res.Details = fmt.Sprintf("Balance below warning threshold of %.2f %s", minThreshold, data.Currency)
		} else {
			res.Status = model.StatusOK
		}
	} else {
		res.Status = model.StatusOK
	}

	return res, nil
}
