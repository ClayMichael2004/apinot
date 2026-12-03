package alert

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apipulse/internal/model"
)

func TestWebhookPayloadFormatters(t *testing.T) {
	res := model.ProviderResult{
		ID:       "paystack",
		Name:     "Paystack",
		Category: "Payouts / Merchant",
		Status:   model.StatusCritical,
		Value:    "KES 0.00",
		Details:  "Zero balance",
	}

	slackRaw, err := formatSlackPayload(res)
	if err != nil {
		t.Fatalf("formatSlackPayload error: %v", err)
	}
	var slackObj map[string]interface{}
	if err := json.Unmarshal(slackRaw, &slackObj); err != nil {
		t.Fatalf("invalid slack JSON: %v", err)
	}
	if _, ok := slackObj["attachments"]; !ok {
		t.Fatalf("expected Slack payload to include attachments, got: %s", string(slackRaw))
	}

	discordRaw, err := formatDiscordPayload(res)
	if err != nil {
		t.Fatalf("formatDiscordPayload error: %v", err)
	}
	var discordObj map[string]interface{}
	if err := json.Unmarshal(discordRaw, &discordObj); err != nil {
		t.Fatalf("invalid discord JSON: %v", err)
	}
	if _, ok := discordObj["embeds"]; !ok {
		t.Fatalf("expected Discord payload to include embeds, got: %s", string(discordRaw))
	}

	genericRaw, err := formatGenericPayload(res)
	if err != nil {
		t.Fatalf("formatGenericPayload error: %v", err)
	}
	if !strings.Contains(string(genericRaw), `"event":"apipulse.alert"`) {
		t.Fatalf("expected generic payload event field, got: %s", string(genericRaw))
	}
}

func TestIsHeadlessDetection(t *testing.T) {
	t.Setenv("APIPULSE_HEADLESS", "1")
	if !IsHeadless() {
		t.Fatalf("expected IsHeadless=true when APIPULSE_HEADLESS=1")
	}
}
