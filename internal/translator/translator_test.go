package translator_test

import (
	"testing"

	"github.com/ClayMichael2004/apipulse/internal/translator"
)

func TestExplain(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		expectMatch   bool
		expectRuleID  string
		expectProvider string
	}{
		{
			name:           "Daraja 1037 DS Timeout",
			input:          `{"ResultCode": 1037, "ResultDesc": "DS timeout"}`,
			expectMatch:    true,
			expectRuleID:   "daraja_1037",
			expectProvider: "M-Pesa Daraja (STK Push)",
		},
		{
			name:           "Daraja 2001 Wrong PIN",
			input:          `ResultCode: 2001`,
			expectMatch:    true,
			expectRuleID:   "daraja_2001",
			expectProvider: "M-Pesa Daraja (STK Push)",
		},
		{
			name:           "Africa's Talking UserInBlacklist",
			input:          `{"SMSMessageData":{"Message":"UserInBlacklist"}}`,
			expectMatch:    true,
			expectRuleID:   "at_user_in_blacklist",
			expectProvider: "Africa's Talking (SMS)",
		},
		{
			name:           "Africa's Talking InsufficientBalance",
			input:          `SMS failed: InsufficientBalance`,
			expectMatch:    true,
			expectRuleID:   "at_insufficient_balance",
			expectProvider: "Africa's Talking (SMS)",
		},
		{
			name:           "Wasiliana Sender ID Mismatch",
			input:          `HTTP 400: sender_id not found`,
			expectMatch:    true,
			expectRuleID:   "wasiliana_sender_id",
			expectProvider: "Wasiliana",
		},
		{
			name:           "Paystack Card Declined",
			input:          `Transaction failed: bank_declined`,
			expectMatch:    true,
			expectRuleID:   "paystack_declined",
			expectProvider: "Paystack",
		},
		{
			name:           "OpenAI Insufficient Quota",
			input:          `HTTP 429: You exceeded your current quota, please check your plan (insufficient_quota)`,
			expectMatch:    true,
			expectRuleID:   "openai_insufficient_quota",
			expectProvider: "OpenAI",
		},
		{
			name:           "Gmail SMTP 535 Password Blocked",
			input:          `535-5.7.8 Username and Password not accepted`,
			expectMatch:    true,
			expectRuleID:   "gmail_smtp_535",
			expectProvider: "Gmail SMTP",
		},
		{
			name:        "Unknown error",
			input:       `Some random unexpected error string 99999`,
			expectMatch: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule, found := translator.Explain(tc.input)
			if found != tc.expectMatch {
				t.Fatalf("expected match=%v, got %v for input %q", tc.expectMatch, found, tc.input)
			}
			if found {
				if rule.ID != tc.expectRuleID {
					t.Errorf("expected rule ID %q, got %q", tc.expectRuleID, rule.ID)
				}
				if rule.Provider != tc.expectProvider {
					t.Errorf("expected provider %q, got %q", tc.expectProvider, rule.Provider)
				}
			}
		})
	}
}
