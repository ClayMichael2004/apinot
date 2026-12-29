package alert

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ClayMichael2004/apinot/internal/buildinfo"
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

func detectWebhookPlatform(cleanURL string) string {
	u, err := url.Parse(cleanURL)
	if err != nil {
		return "generic"
	}
	host := strings.ToLower(u.Hostname())
	path := strings.ToLower(u.Path)
	if host == "hooks.slack.com" || strings.HasSuffix(host, ".slack.com") {
		return "slack"
	}
	if (host == "discord.com" || strings.HasSuffix(host, ".discord.com") || host == "discordapp.com" || strings.HasSuffix(host, ".discordapp.com")) &&
		strings.Contains(path, "/api/webhooks") {
		return "discord"
	}
	return "generic"
}

func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-3]) + "..."
}

func webhookRetryDelay(resp *http.Response, fallback time.Duration) time.Duration {
	if resp == nil {
		return fallback
	}
	if ra := strings.TrimSpace(resp.Header.Get("Retry-After")); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
			if secs > 5 {
				return 5 * time.Second
			}
			return time.Duration(secs) * time.Second
		}
		// RFC 9110 also allows an HTTP-date; honour it (capped) instead of
		// retrying after only the short fallback backoff.
		if when, err := http.ParseTime(ra); err == nil {
			if d := time.Until(when); d > 0 {
				if d > 5*time.Second {
					return 5 * time.Second
				}
				return d
			}
		}
	}
	return fallback
}

// SendWebhook dispatches an alert to a Slack, Discord, or generic webhook endpoint.
func SendWebhook(ctx context.Context, client *http.Client, webhookURL string, res model.ProviderResult) error {
	return SendWebhookEvent(ctx, client, webhookURL, res, false)
}

// SendWebhookEvent dispatches an alert or recovery event to a validated webhook endpoint.
func SendWebhookEvent(ctx context.Context, client *http.Client, webhookURL string, res model.ProviderResult, isRecovery bool) error {
	cleanURL := strings.TrimSpace(webhookURL)
	if cleanURL == "" {
		return nil
	}
	if err := config.ValidateWebhookURL(cleanURL); err != nil {
		return err
	}

	if ctx == nil {
		ctx = context.Background()
	}
	if client == nil {
		client = defaultWebhookClient
	}

	var payload []byte
	var err error

	switch detectWebhookPlatform(cleanURL) {
	case "slack":
		payload, err = formatSlackPayloadEvent(res, isRecovery)
	case "discord":
		payload, err = formatDiscordPayloadEvent(res, isRecovery)
	default:
		payload, err = formatGenericPayloadEvent(res, isRecovery)
	}

	if err != nil {
		return fmt.Errorf("failed to encode webhook payload: %w", err)
	}

	maxAttempts := 1 + len(webhookBackoff)
	var lastErr error
	var nextDelay time.Duration

	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(nextDelay)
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
		req.Header.Set("User-Agent", buildinfo.AlertUserAgent())

		resp, doErr := client.Do(req)
		if doErr != nil {
			lastErr = fmt.Errorf("webhook request failed: %s", config.SanitizeWebhookError(doErr))
			if ctx.Err() != nil {
				return lastErr
			}
			if attempt < len(webhookBackoff) {
				nextDelay = webhookBackoff[attempt]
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
			if attempt < len(webhookBackoff) {
				nextDelay = webhookRetryDelay(resp, webhookBackoff[attempt])
			}
			continue
		}
		return lastErr
	}

	return lastErr
}

func formatSlackPayload(res model.ProviderResult) ([]byte, error) {
	return formatSlackPayloadEvent(res, false)
}

func formatSlackPayloadEvent(res model.ProviderResult, isRecovery bool) ([]byte, error) {
	color := "#EF4444" // red
	statusIcon := "🚨"
	if res.Status == model.StatusWarn {
		color = "#F59E0B" // yellow
		statusIcon = "⚠️"
	} else if res.Status == model.StatusOK {
		color = "#10B981" // green
		statusIcon = "✅"
	}

	label := string(res.Status)
	if isRecovery {
		label = "RECOVERED"
	}
	title := fmt.Sprintf("%s [apinot] %s - %s", statusIcon, res.Name, label)
	text := fmt.Sprintf("*Provider:* %s (%s)\n*Balance / Status:* `%s`", res.Name, res.Category, res.Value)
	if res.Details != "" {
		text += fmt.Sprintf("\n*Details:* %s", truncateRunes(res.Details, 1200))
	}
	if res.Error != "" {
		text += fmt.Sprintf("\n*Error:* `%s`", truncateRunes(res.Error, 1200))
	}
	if res.Suggestion != "" {
		text += fmt.Sprintf("\n*Fix:* %s", truncateRunes(res.Suggestion, 1200))
	}

	slackBody := map[string]interface{}{
		"text": title,
		"attachments": []map[string]interface{}{
			{
				"color":  color,
				"title":  title,
				"text":   text,
				"footer": "apinot API Watchdog",
				"ts":     time.Now().Unix(),
			},
		},
	}

	return json.Marshal(slackBody)
}

func formatDiscordPayload(res model.ProviderResult) ([]byte, error) {
	return formatDiscordPayloadEvent(res, false)
}

func formatDiscordPayloadEvent(res model.ProviderResult, isRecovery bool) ([]byte, error) {
	color := 15673960 // red
	if res.Status == model.StatusWarn {
		color = 16096779 // yellow
	} else if res.Status == model.StatusOK {
		color = 1096065 // green
	}

	title := fmt.Sprintf("[%s] %s Alert", res.Status, res.Name)
	if isRecovery {
		title = fmt.Sprintf("[RECOVERED] %s", res.Name)
	}
	title = truncateRunes(title, 250)

	desc := fmt.Sprintf("**Category:** %s\n**Balance/Status:** `%s`", res.Category, res.Value)
	if res.Details != "" {
		desc += fmt.Sprintf("\n**Details:** %s", truncateRunes(res.Details, 800))
	}
	if res.Error != "" {
		desc += fmt.Sprintf("\n**Error:** `%s`", truncateRunes(res.Error, 1200))
	}
	if res.Suggestion != "" {
		desc += fmt.Sprintf("\n**Fix:** %s", truncateRunes(res.Suggestion, 800))
	}
	// Discord hard limit on embed description is 4096 characters.
	desc = truncateRunes(desc, 3800)

	discordBody := map[string]interface{}{
		"embeds": []map[string]interface{}{
			{
				"title":       title,
				"description": desc,
				"color":       color,
				"footer": map[string]string{
					"text": "apinot Watchdog",
				},
				"timestamp": time.Now().UTC().Format(time.RFC3339),
			},
		},
	}

	return json.Marshal(discordBody)
}

func formatGenericPayload(res model.ProviderResult) ([]byte, error) {
	return formatGenericPayloadEvent(res, false)
}

func formatGenericPayloadEvent(res model.ProviderResult, isRecovery bool) ([]byte, error) {
	evt := "apinot.alert"
	if isRecovery {
		evt = "apinot.recovery"
	}
	p := WebhookPayload{
		Event:     evt,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Result:    res,
		Action:    res.Suggestion,
	}
	return json.Marshal(p)
}
