package alert

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/model"
)

// WebhookPayload represents the standard JSON payload sent to generic webhooks.
type WebhookPayload struct {
	Event     string               `json:"event"`
	Timestamp string               `json:"timestamp"`
	Result    model.ProviderResult `json:"result"`
	Action    string               `json:"action,omitempty"`
}

var defaultWebhookClient = &http.Client{
	Timeout: 5 * time.Second,
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// SendWebhook dispatches an alert to a Slack, Discord, or generic webhook endpoint.
func SendWebhook(ctx context.Context, client *http.Client, webhookURL string, res model.ProviderResult) error {
	cleanURL := strings.TrimSpace(webhookURL)
	if cleanURL == "" {
		return nil
	}

	if ctx == nil {
		ctx = context.Background()
	}
	if client == nil {
		client = defaultWebhookClient
	}

	var payload []byte
	var err error

	lowerURL := strings.ToLower(cleanURL)
	if strings.Contains(lowerURL, "hooks.slack.com") {
		payload, err = formatSlackPayload(res)
	} else if strings.Contains(lowerURL, "discord.com/api/webhooks") {
		payload, err = formatDiscordPayload(res)
	} else {
		payload, err = formatGenericPayload(res)
	}

	if err != nil {
		return fmt.Errorf("failed to encode webhook payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cleanURL, bytes.NewBuffer(payload))
	if err != nil {
		return fmt.Errorf("failed to create webhook request: %s", config.SanitizeWebhookError(err))
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "APIPulse-AlertEngine/0.1.0")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook request failed: %s", config.SanitizeWebhookError(err))
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8*1024))
		resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}

	return nil
}

func formatSlackPayload(res model.ProviderResult) ([]byte, error) {
	color := "#EF4444" // red
	statusIcon := "🚨"
	if res.Status == model.StatusWarn {
		color = "#F59E0B" // yellow
		statusIcon = "⚠️"
	} else if res.Status == model.StatusOK {
		color = "#10B981" // green
		statusIcon = "✅"
	}

	title := fmt.Sprintf("%s [APIPulse] %s - %s", statusIcon, res.Name, res.Status)
	text := fmt.Sprintf("*Provider:* %s (%s)\n*Balance / Status:* `%s`", res.Name, res.Category, res.Value)
	if res.Details != "" {
		text += fmt.Sprintf("\n*Details:* %s", res.Details)
	}
	if res.Error != "" {
		text += fmt.Sprintf("\n*Error:* `%s`", res.Error)
	}

	slackBody := map[string]interface{}{
		"text": title,
		"attachments": []map[string]interface{}{
			{
				"color":  color,
				"title":  title,
				"text":   text,
				"footer": "APIPulse API Watchdog",
				"ts":     time.Now().Unix(),
			},
		},
	}

	return json.Marshal(slackBody)
}

func formatDiscordPayload(res model.ProviderResult) ([]byte, error) {
	color := 15673960 // red
	if res.Status == model.StatusWarn {
		color = 16096779 // yellow
	} else if res.Status == model.StatusOK {
		color = 1096065 // green
	}

	title := fmt.Sprintf("[%s] %s Alert", res.Status, res.Name)
	desc := fmt.Sprintf("**Category:** %s\n**Balance/Status:** `%s`", res.Category, res.Value)
	if res.Details != "" {
		desc += fmt.Sprintf("\n**Details:** %s", res.Details)
	}
	if res.Error != "" {
		desc += fmt.Sprintf("\n**Error:** `%s`", res.Error)
	}

	discordBody := map[string]interface{}{
		"embeds": []map[string]interface{}{
			{
				"title":       title,
				"description": desc,
				"color":       color,
				"footer": map[string]string{
					"text": "APIPulse Watchdog",
				},
				"timestamp": time.Now().UTC().Format(time.RFC3339),
			},
		},
	}

	return json.Marshal(discordBody)
}

func formatGenericPayload(res model.ProviderResult) ([]byte, error) {
	p := WebhookPayload{
		Event:     "apipulse.alert",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Result:    res,
	}
	return json.Marshal(p)
}
