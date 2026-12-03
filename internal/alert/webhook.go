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

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
)

// WebhookPayload represents the standard JSON payload sent to generic webhooks.
type WebhookPayload struct {
	Event     string               `json:"event"`
	Timestamp string               `json:"timestamp"`
	Result    model.ProviderResult `json:"result"`
	Action    string               `json:"action,omitempty"`
}

var webhookBackoff = []time.Duration{
	250 * time.Millisecond,
	750 * time.Millisecond,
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

	maxAttempts := 1 + len(webhookBackoff)
	var lastErr error

	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			delay := webhookBackoff[attempt-1]
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return fmt.Errorf("webhook retry aborted: %w", ctx.Err())
			case <-timer.C:
			}
		}

		req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, cleanURL, bytes.NewReader(payload))
		if reqErr != nil {
			return fmt.Errorf("failed to create webhook request: %s", config.SanitizeWebhookError(reqErr))
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "APINot-AlertEngine/0.1.0")

		resp, doErr := client.Do(req)
		if doErr != nil {
			lastErr = fmt.Errorf("webhook request failed: %s", config.SanitizeWebhookError(doErr))
			if ctx.Err() != nil {
				return lastErr
			}
			continue // Transient network error: retry
		}

		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8*1024))
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}

		lastErr = fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
		// Retry only on rate limit (429) or upstream 5xx errors.
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			continue
		}
		return lastErr
	}

	return lastErr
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

	title := fmt.Sprintf("%s [APINot] %s - %s", statusIcon, res.Name, res.Status)
	text := fmt.Sprintf("*Provider:* %s (%s)\n*Balance / Status:* `%s`", res.Name, res.Category, res.Value)
	if res.Details != "" {
		text += fmt.Sprintf("\n*Details:* %s", res.Details)
	}
	if res.Error != "" {
		text += fmt.Sprintf("\n*Error:* `%s`", res.Error)
	}
	if res.Suggestion != "" {
		text += fmt.Sprintf("\n*Fix:* %s", res.Suggestion)
	}

	slackBody := map[string]interface{}{
		"text": title,
		"attachments": []map[string]interface{}{
			{
				"color":  color,
				"title":  title,
				"text":   text,
				"footer": "APINot API Watchdog",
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
	if res.Suggestion != "" {
		desc += fmt.Sprintf("\n**Fix:** %s", res.Suggestion)
	}

	discordBody := map[string]interface{}{
		"embeds": []map[string]interface{}{
			{
				"title":       title,
				"description": desc,
				"color":       color,
				"footer": map[string]string{
					"text": "APINot Watchdog",
				},
				"timestamp": time.Now().UTC().Format(time.RFC3339),
			},
		},
	}

	return json.Marshal(discordBody)
}

func formatGenericPayload(res model.ProviderResult) ([]byte, error) {
	p := WebhookPayload{
		Event:     "apinot.alert",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Result:    res,
		Action:    res.Suggestion,
	}
	return json.Marshal(p)
}
