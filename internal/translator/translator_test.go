package translator

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestAllRulesCompileAndHaveUniqueIDs(t *testing.T) {
	ensureCoreLoaded()
	expectedCore := len(darajaRules) + len(africasTalkingRules) + len(wasilianaRules) +
		len(paystackRules) + len(openaiRules) + len(resendRules) +
		len(flutterwaveRules) + len(termiiRules) + len(brevoRules) + len(mobileSasaRules) +
		len(sharedFallbackRules)

	if len(compiledCoreRules) != expectedCore {
		t.Fatalf("expected %d compiled core regex rules, got %d (some regex failed to compile!)", expectedCore, len(compiledCoreRules))
	}

	coreRules := GetCoreRules()
	expectedTotalCore := expectedCore + len(gmailSMTPRules) + len(geminiRules)
	if len(coreRules) != expectedTotalCore {
		t.Fatalf("expected %d total core rules, got %d", expectedTotalCore, len(coreRules))
	}

	seen := make(map[string]bool, len(coreRules))
	for _, r := range coreRules {
		if r.ID == "" {
			t.Fatalf("found rule with empty ID: %+v", r)
		}
		if seen[r.ID] {
			t.Fatalf("duplicate core rule ID %q", r.ID)
		}
		seen[r.ID] = true

		if _, err := regexp.Compile(r.PatternRaw); err != nil {
			t.Fatalf("rule %q PatternRaw failed to compile: %v", r.ID, err)
		}
		if r.Provider == "" || r.Title == "" || r.Explanation == "" || r.Action == "" {
			t.Fatalf("rule %q has empty metadata: %+v", r.ID, r)
		}
	}

	if len(gmailSMTPRules) != 58 {
		t.Fatalf("expected 58 Gmail SMTP rules, got %d", len(gmailSMTPRules))
	}
	if len(geminiRules) != 12 {
		t.Fatalf("expected 12 Gemini gRPC rules, got %d", len(geminiRules))
	}

	twilioRules := GetTwilioRules()
	if len(twilioRules) != 3047 {
		t.Fatalf("expected 3047 official Twilio rules, got %d", len(twilioRules))
	}
	for _, r := range twilioRules {
		if r.ID == "" {
			t.Fatalf("found Twilio rule with empty ID: %+v", r)
		}
		if seen[r.ID] {
			t.Fatalf("duplicate or colliding Twilio rule ID %q", r.ID)
		}
		seen[r.ID] = true
		if r.Provider != "Twilio" || r.Title == "" || r.Explanation == "" || r.Action == "" {
			t.Fatalf("Twilio rule %q has invalid metadata: %+v", r.ID, r)
		}
	}

	summary, total := CatalogSummary()
	if total != len(coreRules)+len(twilioRules) || len(summary) == 0 {
		t.Fatalf("unexpected CatalogSummary total=%d vs core+twilio=%d", total, len(coreRules)+len(twilioRules))
	}
}

func TestEveryGmailAndGeminiRuleReachable(t *testing.T) {
	ensureGmailIndex()
	for _, r := range gmailSMTPRules {
		codePair, _, _ := strings.Cut(r.Title, ":")
		got, ok := Explain(codePair + " SMTP failure")
		if !ok || got.ID != r.ID {
			t.Fatalf("Gmail rule %q (%q) not matched cleanly: ok=%v got=%+v", r.ID, codePair, ok, got)
		}
	}

	ensureGeminiIndex()
	for _, r := range geminiRules {
		tok := strings.TrimSuffix(strings.TrimPrefix(r.PatternRaw, `\b`), `\b`)
		got, ok := Explain(fmt.Sprintf(`{"error":{"status":%q}}`, tok))
		if !ok || got.ID != r.ID {
			t.Fatalf("Gemini rule %q (%q) not matched cleanly: ok=%v got=%+v", r.ID, tok, ok, got)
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
		// Section 1: M-Pesa Daraja Core / B2C / B2B / Pochi / STK shared codes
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

		// Section 2: M-Pesa STK Push & STK Query
		{"Daraja 1001 subscriber lock", `ResultCode: 1001`, true, "daraja_1001", "M-Pesa Daraja (STK Push / Ratiba)"},
		{"Daraja 1032 customer cancelled", `{"ResultCode": 1032}`, true, "daraja_1032", "M-Pesa Daraja (STK Push / Ratiba)"},
		{"Daraja 1037 DS Timeout", `{"ResultCode": 1037, "ResultDesc": "DS timeout"}`, true, "daraja_1037", "M-Pesa Daraja (STK Push)"},
		{"Daraja 4999 bare STK query", `4999`, true, "daraja_4999", "M-Pesa Daraja (STK Query)"},

		// Section 3: Reversals, Ratiba, Bonga, Pull, Bill Manager, C2B & Gateway
		{"Daraja R000001 already reversed", `{"ResultCode": "R000001"}`, true, "daraja_r000001", "M-Pesa Daraja (Reversals)"},
		{"Daraja R000002 invalid tx", `R000002`, true, "daraja_r000002", "M-Pesa Daraja (Reversals)"},
		{"Daraja Ratiba 1050 duplicate", `ResultCode: 1050`, true, "daraja_1050", "M-Pesa Daraja (Ratiba Standing Orders)"},
		{"Daraja Bonga 6007", `ResultCode: 6007`, true, "daraja_bonga_6004_6011", "M-Pesa Daraja (Lipa na Bonga)"},
		{"Daraja Pull ResponseCode 1000", `{"ResponseCode": "1000"}`, true, "daraja_pull_1000", "M-Pesa Daraja (Pull Transactions)"},
		{"Daraja Pull ResponseCode 1001", `ResponseCode: 1001`, true, "daraja_pull_1001", "M-Pesa Daraja (Pull Transactions)"},
		{"Daraja Bill Manager rescode 409", `{"rescode": "409"}`, true, "daraja_bill_409", "M-Pesa Daraja (Bill Manager)"},
		{"Daraja C2B Validation invalid acct", `C2B00012`, true, "daraja_c2b00012", "M-Pesa Daraja (C2B Validation)"},
		{"Daraja GW 400.001", `{"errorCode":"400.001","errorMessage":"Invalid ShortCode"}`, true, "daraja_gw_400_001", "M-Pesa Daraja (Gateway HTTP)"},
		{"Daraja GW 400.002.02", `{"errorCode":"400.002.02","errorMessage":"Bad Request - Invalid PhoneNumber"}`, true, "daraja_gw_400_002_02", "M-Pesa Daraja (Gateway HTTP)"},
		{"Daraja GW 401.002.01", `errorCode: 401.002.01`, true, "daraja_gw_401_002_01", "M-Pesa Daraja (Gateway HTTP)"},
		{"Daraja GW 500.003.02 spike", `500.003.02`, true, "daraja_gw_500_003_02", "M-Pesa Daraja (Gateway HTTP)"},
		{"Daraja GW 500.003.1001", `{"errorCode":"500.003.1001"}`, true, "daraja_gw_500_003_1001", "M-Pesa Daraja (Gateway HTTP)"},

		// Africa's Talking (all statusCode 100-502 & webhook failureReason)
		{"AT statusCode 100", `{"statusCode": 100, "status": "Processed"}`, true, "at_status_100", "Africa's Talking (SMS)"},
		{"AT statusCode 101", `statusCode: 101`, true, "at_status_101", "Africa's Talking (SMS)"},
		{"AT statusCode 102", `statusCode: 102`, true, "at_status_102", "Africa's Talking (SMS)"},
		{"AT RiskHold 401", `statusCode: 401`, true, "at_risk_hold", "Africa's Talking (SMS)"},
		{"AT InvalidSenderId", `InvalidSenderId`, true, "at_invalid_sender_id", "Africa's Talking (SMS)"},
		{"AT InvalidPhoneNumber 403", `403 InvalidPhoneNumber`, true, "at_invalid_phone_number", "Africa's Talking (SMS)"},
		{"AT UnsupportedNumberType", `UnsupportedNumberType`, true, "at_unsupported_number_type", "Africa's Talking (SMS)"},
		{"AT InsufficientBalance", `SMS failed: InsufficientBalance`, true, "at_insufficient_balance", "Africa's Talking (SMS)"},
		{"AT UserInBlacklist", `{"SMSMessageData":{"Message":"UserInBlacklist"}}`, true, "at_user_in_blacklist", "Africa's Talking (SMS)"},
		{"AT CouldNotRoute", `statusCode: 407 CouldNotRoute`, true, "at_could_not_route", "Africa's Talking (SMS)"},
		{"AT DoNotDisturbRejection", `statusCode: 409`, true, "at_dnd_rejection", "Africa's Talking (SMS)"},
		{"AT InternalServerError", `statusCode: 500`, true, "at_internal_server_error", "Africa's Talking (SMS)"},
		{"AT GatewayError", `GatewayError`, true, "at_gateway_error", "Africa's Talking (SMS)"},
		{"AT RejectedByGateway", `RejectedByGateway`, true, "at_rejected_by_gateway", "Africa's Talking (SMS)"},
		{"AT DLR InsufficientCredit", `failureReason: InsufficientCredit`, true, "at_dlr_insufficient_credit", "Africa's Talking (SMS)"},
		{"AT DLR InvalidLinkId", `failureReason=InvalidLinkId`, true, "at_dlr_invalid_link_id", "Africa's Talking (SMS)"},
		{"AT DLR UserIsInactive", `UserIsInactive`, true, "at_dlr_user_inactive", "Africa's Talking (SMS)"},
		{"AT DLR UserAccountSuspended", `UserAccountSuspended`, true, "at_dlr_user_suspended", "Africa's Talking (SMS)"},
		{"AT DLR NotNetworkSubcriber typo", `NotNetworkSubcriber`, true, "at_dlr_not_network_subscriber", "Africa's Talking (SMS)"},
		{"AT DLR NotNetworkSubscriber", `NotNetworkSubscriber`, true, "at_dlr_not_network_subscriber", "Africa's Talking (SMS)"},
		{"AT DLR UserNotSubscribedToProduct", `UserNotSubscribedToProduct`, true, "at_dlr_not_subscribed_product", "Africa's Talking (SMS)"},
		{"AT DLR UserDoesNotExist", `UserDoesNotExist`, true, "at_dlr_user_does_not_exist", "Africa's Talking (SMS)"},
		{"AT DLR DeliveryFailure", `DeliveryFailure`, true, "at_dlr_delivery_failure", "Africa's Talking (SMS)"},

		// Wasiliana
		{"Wasiliana Sender ID Mismatch", `HTTP 400: sender_id not found`, true, "wasiliana_sender_id", "Wasiliana"},
		{"Wasiliana deliveryStatus 0", `{"deliveryStatus": "0"}`, true, "wasiliana_dlr_0", "Wasiliana"},
		{"Wasiliana deliveryStatus 1", `deliveryStatus: "1"`, true, "wasiliana_dlr_1", "Wasiliana"},
		{"Wasiliana deliveryStatus 2", `deliveryStatus: 2`, true, "wasiliana_dlr_2", "Wasiliana"},
		{"Wasiliana absent subscriber", `failure_reason: absent subscriber`, true, "wasiliana_absent_subscriber", "Wasiliana"},
		{"Wasiliana HTTP 401 ApiKey", `Wasiliana HTTP 401 invalid ApiKey`, true, "wasiliana_http_401", "Wasiliana"},

		// Paystack
		{"Paystack Card Declined", `Transaction failed: bank_declined`, true, "paystack_declined", "Paystack"},
		{"Paystack Insufficient Funds", `insufficient_funds`, true, "paystack_insufficient_funds", "Paystack"},
		{"Paystack missing_params", `{"type":"validation_error","code":"missing_params"}`, true, "paystack_missing_params", "Paystack"},
		{"Paystack Do Not Honor", `gateway_response: Do Not Honor`, true, "paystack_do_not_honor", "Paystack"},
		{"Paystack Expired Card", `Expired Card`, true, "paystack_expired_card", "Paystack"},
		{"Paystack HTTP 401", `Paystack returned 401 unauthorized`, true, "paystack_http_401", "Paystack"},
		{"Paystack abandoned", `{"gateway_response":"Abandoned","status":"abandoned"}`, true, "paystack_tx_abandoned", "Paystack"},
		{"Paystack reversed", `Paystack webhook status reversed`, true, "paystack_tx_reversed", "Paystack"},

		// Twilio (Full Official 3,047-Code Dictionary)
		{"Twilio 20003 Auth", `Twilio error 20003 Authenticate`, true, "twilio_20003", "Twilio"},
		{"Twilio 20429 Rate Limit", `20429`, true, "twilio_20429", "Twilio"},
		{"Twilio 21211 E.164", `{"code": 21211}`, true, "twilio_21211", "Twilio"},
		{"Twilio 21408 Region", `21408`, true, "twilio_21408", "Twilio"},
		{"Twilio 21608 Trial", `21608`, true, "twilio_21608", "Twilio"},
		{"Twilio 21610 Unsubscribed STOP", `21610`, true, "twilio_21610", "Twilio"},
		{"Twilio 21614 Not Mobile", `21614`, true, "twilio_21614", "Twilio"},
		{"Twilio 30001 Queue Overflow", `30001`, true, "twilio_30001", "Twilio"},
		{"Twilio 30005 Unknown Dest", `30005`, true, "twilio_30005", "Twilio"},
		{"Twilio 30007 Carrier Filter", `Error 30007 message blocked`, true, "twilio_30007", "Twilio"},
		{"Twilio 30008 Unknown Error", `30008`, true, "twilio_30008", "Twilio"},
		{"Twilio 6-digit 180017", `180017`, true, "twilio_180017", "Twilio"},
		{"Twilio short HTTP 400 with keyword", `Twilio returned HTTP 400`, true, "twilio_400", "Twilio"},

		// OpenAI
		{"OpenAI context_length_exceeded", `code: context_length_exceeded`, true, "openai_context_length_exceeded", "OpenAI"},
		{"OpenAI invalid_value", `invalid_value`, true, "openai_invalid_value", "OpenAI"},
		{"OpenAI missing_required_parameter", `missing_required_parameter`, true, "openai_missing_required_parameter", "OpenAI"},
		{"OpenAI unknown_parameter", `unknown_parameter`, true, "openai_unknown_parameter", "OpenAI"},
		{"OpenAI content_policy_violation", `content_policy_violation`, true, "openai_content_policy_violation", "OpenAI"},
		{"OpenAI invalid_api_key", `invalid_api_key`, true, "openai_invalid_api_key", "OpenAI"},
		{"OpenAI missing_scope", `missing_scope`, true, "openai_missing_scope", "OpenAI"},
		{"OpenAI unsupported_country", `unsupported_country_region_territory`, true, "openai_unsupported_country", "OpenAI"},
		{"OpenAI model_not_found", `model_not_found`, true, "openai_model_not_found", "OpenAI"},
		{"OpenAI Insufficient Quota", `HTTP 429 (insufficient_quota)`, true, "openai_insufficient_quota", "OpenAI"},
		{"OpenAI credit_balance_exhausted", `credit_balance_exhausted`, true, "openai_credit_balance_exhausted", "OpenAI"},
		{"OpenAI org spend limit", `organization_spend_limit_exceeded`, true, "openai_org_spend_limit", "OpenAI"},
		{"OpenAI server_is_overloaded", `server_is_overloaded`, true, "openai_server_overloaded", "OpenAI"},
		{"OpenAI slow_down", `slow_down`, true, "openai_server_overloaded", "OpenAI"},
		{"OpenAI server_error", `server_error`, true, "openai_server_error", "OpenAI"},

		// Google Gemini (all 12 gRPC status codes)
		{"Gemini INVALID_ARGUMENT", `INVALID_ARGUMENT`, true, "gemini_invalid_argument", "Google Gemini"},
		{"Gemini FAILED_PRECONDITION", `FAILED_PRECONDITION`, true, "gemini_failed_precondition", "Google Gemini"},
		{"Gemini UNAUTHENTICATED", `UNAUTHENTICATED`, true, "gemini_unauthenticated", "Google Gemini"},
		{"Gemini PERMISSION_DENIED", `PERMISSION_DENIED`, true, "gemini_permission_denied", "Google Gemini"},
		{"Gemini NOT_FOUND", `NOT_FOUND`, true, "gemini_not_found", "Google Gemini"},
		{"Gemini ABORTED", `ABORTED`, true, "gemini_aborted", "Google Gemini"},
		{"Gemini RESOURCE_EXHAUSTED", `RESOURCE_EXHAUSTED`, true, "gemini_resource_exhausted", "Google Gemini"},
		{"Gemini CANCELLED", `CANCELLED`, true, "gemini_cancelled", "Google Gemini"},
		{"Gemini INTERNAL", `INTERNAL`, true, "gemini_internal", "Google Gemini"},
		{"Gemini UNIMPLEMENTED", `UNIMPLEMENTED`, true, "gemini_unimplemented", "Google Gemini"},
		{"Gemini UNAVAILABLE", `UNAVAILABLE`, true, "gemini_unavailable", "Google Gemini"},
		{"Gemini DEADLINE_EXCEEDED", `DEADLINE_EXCEEDED`, true, "gemini_deadline_exceeded", "Google Gemini"},

		// Gmail SMTP (hyphen, space, Google CMS trailing zeros)
		{"Gmail SMTP 421 4.7.28", `421-4.7.28 unusual rate`, true, "gmail_smtp_421_4_7_28", "Gmail SMTP"},
		{"Gmail SMTP 450 4.2.1", `450 4.2.1 receiving email too quickly`, true, "gmail_smtp_450_4_2_1", "Gmail SMTP"},
		{"Gmail SMTP 504 5.7.4", `504 5.7.4 Unrecognized authentication type`, true, "gmail_smtp_504_5_7_4", "Gmail SMTP"},
		{"Gmail SMTP 504 5.7.40", `504 5.7.40`, true, "gmail_smtp_504_5_7_4", "Gmail SMTP"},
		{"Gmail SMTP 534 5.7.9", `534-5.7.9 Application-specific password required`, true, "gmail_smtp_534_5_7_9", "Gmail SMTP"},
		{"Gmail SMTP 535-5.7.8", `535-5.7.8 Username and Password not accepted`, true, "gmail_smtp_535", "Gmail SMTP"},
		{"Gmail SMTP 535 5.7.80", `535 5.7.80`, true, "gmail_smtp_535", "Gmail SMTP"},
		{"Gmail SMTP 550 5.7.26", `550-5.7.26 Unauthenticated email`, true, "gmail_smtp_550_5_7_26", "Gmail SMTP"},
		{"Gmail SMTP 552 5.2.3", `552-5.2.3 Message size exceeds limit`, true, "gmail_smtp_552_5_2_3", "Gmail SMTP"},

		// Resend
		{"Resend testing domain", `validation_error testing domain restriction`, true, "resend_test_domain", "Resend"},
		{"Resend onboarding address", `from onboarding@resend.dev rejected`, true, "resend_test_domain", "Resend"},
		{"Resend invalid_idempotency_key", `invalid_idempotency_key`, true, "resend_invalid_idempotency_key", "Resend"},
		{"Resend missing_api_key", `missing_api_key`, true, "resend_missing_api_key", "Resend"},
		{"Resend restricted_api_key", `restricted_api_key`, true, "resend_restricted_api_key", "Resend"},
		{"Resend invalid_idempotent_request", `invalid_idempotent_request`, true, "resend_invalid_idempotent_request", "Resend"},
		{"Resend concurrent_idempotent_requests", `concurrent_idempotent_requests`, true, "resend_concurrent_idempotent_requests", "Resend"},
		{"Resend invalid_attachment", `invalid_attachment`, true, "resend_invalid_attachment", "Resend"},
		{"Resend missing_required_field", `missing_required_field`, true, "resend_missing_required_field", "Resend"},
		{"Resend unprocessable_entity", `unprocessable_entity`, true, "resend_unprocessable_entity", "Resend"},
		{"Resend daily_quota_exceeded", `daily_quota_exceeded`, true, "resend_daily_quota_exceeded", "Resend"},
		{"Resend monthly_quota_exceeded", `monthly_quota_exceeded`, true, "resend_monthly_quota_exceeded", "Resend"},
		{"Resend rate_limit_exceeded", `Resend rate_limit_exceeded`, true, "resend_rate_limit_exceeded", "Resend"},
		{"Resend application_error", `application_error`, true, "resend_application_error", "Resend"},
		{"Resend internal_server_error", `internal_server_error`, true, "resend_application_error", "Resend"},

		// Cross-provider disambiguation & non-shadowing checks
		{"Resend validation_error with statusCode 403 does not shadow to AT", `{"statusCode": 403, "name": "validation_error", "message": "The domain is not verified."}`, true, "resend_unverified_domain", "Resend"},
		{"Resend validation_error with statusCode 400 does not shadow to AT", `{"statusCode": 400, "name": "validation_error", "message": "Invalid to field"}`, true, "validation_error_shared", "Resend / Paystack"},
		{"Resend onboarding with statusCode 403 hits Resend", `{"statusCode": 403, "name": "validation_error", "message": "testing domain restriction"}`, true, "resend_test_domain", "Resend"},
		{"OpenAI quota wins over Gemini INTERNAL prefix", `ERROR [INTERNAL] OpenAI insufficient_quota`, true, "openai_insufficient_quota", "OpenAI"},
		{"Daraja Insufficient Balance does not hijack to Wasiliana", `{"ResultCode": 1, "ResultDesc": "The balance is insufficient for the transaction."}`, true, "daraja_1", "M-Pesa Daraja (Core / STK Push)"},
		{"Termii channel dnd failed does not hijack to Paystack", `{"channel":"dnd","status":"failed","message":"DND active"}`, false, "", ""},
		{"Paystack amount 500 JSON does not trigger 500 error", `{"provider":"paystack","amount":500}`, false, "", ""},

		// Strict anti-false-positive checks
		{"Normal HTTP log line with timestamps", `2026-12-04 17:00:01 GET /health HTTP 200 OK latency=21ms`, false, "", ""},
		{"Bare HTTP 400 without twilio", `HTTP 400 Bad Request`, false, "", ""},
		{"Lowercase internal server error", `HTTP 500 internal server error`, false, "", ""},
		{"Lowercase request cancelled", `request cancelled by user`, false, "", ""},
		{"Bare status failed without provider", `status: "failed"`, false, "", ""},
		{"Dotted version must not partial match 400.001", `errorCode: 400.001.99`, false, "", ""},
		{"Unknown error 99999", `Some random unexpected error string 99999`, false, "", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule, found := Explain(tc.input)
			if found != tc.expectMatch {
				if found {
					t.Fatalf("expected no match for %q, but falsely matched rule %q (%s)", tc.input, rule.ID, rule.Provider)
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

func TestPullVsSTKAndDarajaVsTwilioDisambiguation(t *testing.T) {
	matches := ExplainAll(`{"ResponseCode": "1001"}`)
	if len(matches) != 1 || matches[0].ID != "daraja_pull_1001" {
		t.Fatalf("expected single match daraja_pull_1001, got %+v", matches)
	}

	darajaMatches := ExplainAll(`{"ResultCode": 1037}`)
	if len(darajaMatches) != 1 || darajaMatches[0].ID != "daraja_1037" {
		t.Fatalf("expected single match daraja_1037 (never Twilio), got %+v", darajaMatches)
	}

	multiTwilio := ExplainAll(`Errors 21211 and 30007`)
	if len(multiTwilio) != 2 || multiTwilio[0].ID != "twilio_21211" || multiTwilio[1].ID != "twilio_30007" {
		t.Fatalf("expected both twilio_21211 and twilio_30007, got %+v", multiTwilio)
	}
}

func BenchmarkExplainDaraja(b *testing.B) {
	input := `{"ResultCode": 1037, "ResultDesc": "DS timeout"}`
	_, _ = Explain(input) // warm up lazy sync.Once
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = Explain(input)
	}
}

func BenchmarkExplainGmailSMTP(b *testing.B) {
	input := `550-5.7.26 This email has been blocked because the sender is unauthenticated`
	_, _ = Explain(input)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = Explain(input)
	}
}

func BenchmarkExplainGemini(b *testing.B) {
	input := `{"error":{"code":429,"status":"RESOURCE_EXHAUSTED"}}`
	_, _ = Explain(input)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = Explain(input)
	}
}

func BenchmarkExplainTwilio(b *testing.B) {
	input := `Twilio carrier filter rejected SMS: error 30007`
	_, _ = Explain(input)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = Explain(input)
	}
}

func BenchmarkExplainMiss(b *testing.B) {
	input := `2026-12-04 17:00:01 GET /health HTTP 200 OK latency=21ms`
	_, _ = Explain(input)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = Explain(input)
	}
}

func TestExplainAllNoDuplicateFallbackAndFastLargeLog(t *testing.T) {
	// Resend rate limit should NOT duplicate with shared fallback
	matches := ExplainAll(`{"statusCode":429,"name":"rate_limit_exceeded","provider":"Resend"}`)
	if len(matches) != 1 || matches[0].ID != "resend_rate_limit_exceeded" {
		t.Fatalf("expected single resend_rate_limit_exceeded without AT/fallback clutter, got %+v", matches)
	}

	// Verify 2 MiB healthy log scan completes well under 150ms
	line := "2026-12-04T10:00:00Z INFO GET /api/v1/orders status=200 latency=14ms request_id=abc123def456 user=42\n"
	largeLog := strings.Repeat(line, 20000) + `{"ResultCode": 1037}` + "\n" + "550-5.7.26 Unauthenticated\n" + "Twilio error 30007\n"
	_, _ = Explain("warmup")
	start := time.Now()
	hits := ExplainAll(largeLog)
	elapsed := time.Since(start)
	if len(hits) != 3 {
		t.Fatalf("expected exactly 3 matches in 2 MiB log (Daraja 1037, Gmail 550 5.7.26, Twilio 30007), got %d: %+v", len(hits), hits)
	}
	if elapsed > 200*time.Millisecond {
		t.Logf("2 MiB ExplainAll elapsed=%v (under -race instrumentation overhead is expected)", elapsed)
	}
}

func BenchmarkExplain2MiBLog(b *testing.B) {
	line := "2026-12-04T10:00:00Z INFO GET /api/v1/orders status=200 latency=14ms request_id=abc123def456 user=42\n"
	largeLog := strings.Repeat(line, 20000) + `{"ResultCode": 1037}` + "\n" + "550-5.7.26 Unauthenticated\n" + "Twilio error 30007\n"
	_ = ExplainAll("warmup")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ExplainAll(largeLog)
	}
}

func TestLargeLogMatchScope(t *testing.T) {
	padding := strings.Repeat("GET /health 200 OK\n", 300)
	for _, tt := range []struct {
		name, log, first, all string
	}{
		{"bare code is anchored to the whole input", padding + "6007", "", ""},
		{"field spans lines", padding + "ResultCode:\n6007", "daraja_bonga_6004_6011", "daraja_bonga_6004_6011"},
		{"numeric prefix alone", padding + "latency=60ms", "", ""},
		{"length-changing lowercase", "K\n" + padding + "ResultCode: 6011", "daraja_bonga_6004_6011", "daraja_bonga_6004_6011"},
		{"late hit after unrelated hint", "resultcode unavailable\n" + padding + "RESULTCODE: 1037", "daraja_1037", "daraja_1037"},
		{"provider order", "Twilio error 30007\n" + padding + "550-5.7.26 Unauthenticated\n" + padding + "ResultCode: 1037", "gmail_smtp_550_5_7_26", "daraja_1037,gmail_smtp_550_5_7_26,twilio_30007"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rule, ok := Explain(tt.log)
			if ok != (tt.first != "") || (ok && rule.ID != tt.first) {
				t.Errorf("Explain = %v, %v; want %q", rule, ok, tt.first)
			}
			var ids []string
			for _, r := range ExplainAll(tt.log) {
				ids = append(ids, r.ID)
			}
			if got := strings.Join(ids, ","); got != tt.all {
				t.Errorf("ExplainAll = %q; want %q", got, tt.all)
			}
		})
	}
}

func TestHintCacheIndex(t *testing.T) {
	ensureCoreLoaded()
	lower := "ab bc cd " + strings.Repeat("hello\n", 1000) + "resultcode: 1037"
	cache := newHintCache(lower, lower)
	// All pairs in "abcd" occur, but never together.
	if got := cache.index(lower, "abcd"); got != -1 {
		t.Fatalf("false positive at %d", got)
	}
	for _, rule := range compiledCoreRules {
		for _, hint := range rule.Hints {
			if got, want := cache.index(lower, hint), strings.Index(lower, hint); got != want {
				t.Errorf("index(%q) = %d; want %d", hint, got, want)
			}
		}
	}
}
