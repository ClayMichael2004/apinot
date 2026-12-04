package translator

import (
	"testing"
)

func TestAllRulesCompileAndHaveUniqueIDs(t *testing.T) {
	expectedTotal := len(darajaRules) + len(builtInRules)
	rules := GetAllRules()
	if len(rules) != expectedTotal {
		t.Fatalf("expected %d compiled rules, got %d (some regex failed to compile!)", expectedTotal, len(rules))
	}

	seen := make(map[string]bool, len(rules))
	for _, r := range rules {
		if r.ID == "" {
			t.Fatalf("found rule with empty ID: %+v", r)
		}
		if seen[r.ID] {
			t.Fatalf("duplicate rule ID %q", r.ID)
		}
		seen[r.ID] = true

		if r.Pattern == nil {
			t.Fatalf("rule %q failed regex compilation", r.ID)
		}
		if r.Provider == "" || r.Title == "" || r.Explanation == "" || r.Action == "" {
			t.Fatalf("rule %q has empty metadata: %+v", r.ID, r)
		}
	}
}

func TestExplain(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		expectMatch    bool
		expectRuleID   string
		expectProvider string
	}{
		// Section 1: Core / B2C / B2B / Pochi / STK shared codes (both int & string forms)
		{"Daraja 0 int success", `{"ResultCode": 0, "ResultDesc": "The service request is processed successfully."}`, true, "daraja_0", "M-Pesa Daraja (Core / STK / C2B)"},
		{"Daraja 1 string insufficient", `{"ResultCode": "1"}`, true, "daraja_1", "M-Pesa Daraja (Core / STK Push)"},
		{"Daraja 17 internal failure", `ResultCode: 17`, true, "daraja_17", "M-Pesa Daraja (Core / STK Push)"},
		{"Daraja 21 permission denied", `"ResultCode": "21"`, true, "daraja_21", "M-Pesa Daraja (Core / Reversals)"},
		{"Daraja 26 system busy", `ResultCode=26`, true, "daraja_26", "M-Pesa Daraja (Core / STK Push)"},
		{"Daraja 2001 wrong PIN or cred", `ResultCode: 2001`, true, "daraja_2001", "M-Pesa Daraja (STK Push / Core Auth)"},
		{"Daraja 2029 cmd not permitted", `{"ResultCode": "2029"}`, true, "daraja_2029", "M-Pesa Daraja (Core / B2C / B2B)"},
		{"Daraja 2040 unregistered", `ResultCode: 2040`, true, "daraja_2040", "M-Pesa Daraja (Core / B2C)"},
		{"Daraja 8006 locked operator", `{"ResultCode": "8006"}`, true, "daraja_8006", "M-Pesa Daraja (Core / Reversals)"},
		{"Daraja SFC_IC0003 invalid op", `ResultCode: SFC_IC0003`, true, "daraja_sfc_ic0003", "M-Pesa Daraja (Core / B2C)"},

		// Section 2: STK Push & STK Query
		{"Daraja 1001 subscriber lock", `ResultCode: 1001`, true, "daraja_1001", "M-Pesa Daraja (STK Push / Ratiba)"},
		{"Daraja 1032 customer cancelled", `{"ResultCode": 1032}`, true, "daraja_1032", "M-Pesa Daraja (STK Push / Ratiba)"},
		{"Daraja 1037 DS Timeout", `{"ResultCode": 1037, "ResultDesc": "DS timeout"}`, true, "daraja_1037", "M-Pesa Daraja (STK Push)"},
		{"Daraja 4999 bare STK query", `4999`, true, "daraja_4999", "M-Pesa Daraja (STK Query)"},

		// Section 3: Reversals
		{"Daraja R000001 already reversed", `{"ResultCode": "R000001"}`, true, "daraja_r000001", "M-Pesa Daraja (Reversals)"},
		{"Daraja R000002 invalid tx", `R000002`, true, "daraja_r000002", "M-Pesa Daraja (Reversals)"},

		// Section 4: Ratiba, Bonga, Pull Transactions, Bill Manager, C2B Validation
		{"Daraja Ratiba 1050 duplicate", `ResultCode: 1050`, true, "daraja_1050", "M-Pesa Daraja (Ratiba Standing Orders)"},
		{"Daraja Bonga 6007", `ResultCode: 6007`, true, "daraja_bonga_6004_6011", "M-Pesa Daraja (Lipa na Bonga)"},
		{"Daraja Pull ResponseCode 1000", `{"ResponseCode": "1000"}`, true, "daraja_pull_1000", "M-Pesa Daraja (Pull Transactions)"},
		{"Daraja Pull ResponseCode 1001", `ResponseCode: 1001`, true, "daraja_pull_1001", "M-Pesa Daraja (Pull Transactions)"},
		{"Daraja Bill Manager rescode 409", `{"rescode": "409"}`, true, "daraja_bill_409", "M-Pesa Daraja (Bill Manager)"},
		{"Daraja C2B Validation invalid acct", `C2B00012`, true, "daraja_c2b00012", "M-Pesa Daraja (C2B Validation)"},

		// Section 5: Synchronous Apigee Gateway errorCodes
		{"Daraja GW 400.001", `{"errorCode":"400.001","errorMessage":"Invalid ShortCode"}`, true, "daraja_gw_400_001", "M-Pesa Daraja (Gateway HTTP)"},
		{"Daraja GW 400.002.02", `{"errorCode":"400.002.02","errorMessage":"Bad Request - Invalid PhoneNumber"}`, true, "daraja_gw_400_002_02", "M-Pesa Daraja (Gateway HTTP)"},
		{"Daraja GW 401.002.01", `errorCode: 401.002.01`, true, "daraja_gw_401_002_01", "M-Pesa Daraja (Gateway HTTP)"},
		{"Daraja GW 500.003.02 spike", `500.003.02`, true, "daraja_gw_500_003_02", "M-Pesa Daraja (Gateway HTTP)"},
		{"Daraja GW 500.003.1001", `{"errorCode":"500.003.1001"}`, true, "daraja_gw_500_003_1001", "M-Pesa Daraja (Gateway HTTP)"},

		// Other providers preserved
		{"Africa's Talking UserInBlacklist", `{"SMSMessageData":{"Message":"UserInBlacklist"}}`, true, "at_user_in_blacklist", "Africa's Talking (SMS)"},
		{"Africa's Talking InsufficientBalance", `SMS failed: InsufficientBalance`, true, "at_insufficient_balance", "Africa's Talking (SMS)"},
		{"Wasiliana Sender ID Mismatch", `HTTP 400: sender_id not found`, true, "wasiliana_sender_id", "Wasiliana"},
		{"Paystack Card Declined", `Transaction failed: bank_declined`, true, "paystack_declined", "Paystack"},
		{"OpenAI Insufficient Quota", `HTTP 429: You exceeded your current quota, please check your plan (insufficient_quota)`, true, "openai_insufficient_quota", "OpenAI"},
		{"Gmail SMTP 535 Password Blocked", `535-5.7.8 Username and Password not accepted`, true, "gmail_smtp_535", "Gmail SMTP"},

		// Anti-false-positive checks
		{"Normal HTTP log line with timestamps", `2026-12-04 17:00:01 GET /health HTTP 200 OK latency=21ms`, false, "", ""},
		{"Dotted version must not partial match 400.001", `errorCode: 400.001.99`, false, "", ""},
		{"Unknown error", `Some random unexpected error string 99999`, false, "", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule, found := Explain(tc.input)
			if found != tc.expectMatch {
				if found {
					t.Fatalf("expected no match for %q, but falsely matched rule %q", tc.input, rule.ID)
				}
				t.Fatalf("expected match for %q, got none", tc.input)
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

func TestPullVsSTKDisambiguation(t *testing.T) {
	// Ensure Pull Transactions ResponseCode: 1001 matches ONLY Pull rule, not STK 1001
	matches := ExplainAll(`{"ResponseCode": "1001"}`)
	if len(matches) != 1 || matches[0].ID != "daraja_pull_1001" {
		t.Fatalf("expected single match daraja_pull_1001, got %+v", matches)
	}
}
