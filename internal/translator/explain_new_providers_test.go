package translator

import (
	"strings"
	"testing"
)

func TestVerifiedFlutterwaveTermiiBrevoMobileSasaRules(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		expectRuleID   string
		expectProvider string
	}{
		// Flutterwave (https://developer.flutterwave.com/docs/errors, /docs/error-timeouts)
		{"Flutterwave 400 Cardno required", `{"status":"error","message":"Cardno is required","data":null}`, "flutterwave_http_400_validation", "Flutterwave"},
		{"Flutterwave 400 context", `Flutterwave HTTP 400 validation failed`, "flutterwave_http_400_validation", "Flutterwave"},
		{"Flutterwave 401 Authorization required", `{"status":"error","message":"Authorization required"}`, "flutterwave_http_401_auth", "Flutterwave"},
		{"Flutterwave 401 merchant secret key", `{"status":"error","message":"merchant secret key required"}`, "flutterwave_http_401_auth", "Flutterwave"},
		{"Flutterwave 500 app_error", `{"error_id":"abc","message":"Application error. Please contact support","code":"app_error"}`, "flutterwave_http_500_app_error", "Flutterwave"},
		{"Flutterwave 503 timeout", `Flutterwave HTTP 503 timeout after 28s; query status before retry`, "flutterwave_http_503_timeout", "Flutterwave"},

		// Termii (https://developer.termii.com/error)
		{"Termii Unauthorized", `{"message":"Unauthorized"}`, "termii_unauthorized", "Termii"},
		{"Termii account not active", `{"message":"Your account is not active"}`, "termii_account_not_active", "Termii"},
		{"Termii route not setup", `{"message":"You are not set up on this route"}`, "termii_route_not_setup", "Termii"},
		{"Termii daily limit", `{"message":"Your device has reached the daily limit"}`, "termii_daily_limit", "Termii"},
		{"Termii Invalid Sender Id", `{"message":"Invalid Sender Id"}`, "termii_invalid_sender_id", "Termii"},
		{"Termii Device not found", `{"message":"Device not found"}`, "termii_device_not_found", "Termii"},
		{"Termii Insufficient balance", `{"message":"Insufficient balance"}`, "termii_insufficient_balance", "Termii"},
		{"Termii no active subscription", `{"message":"No active subscription on your device"}`, "termii_no_active_subscription", "Termii"},
		{"Termii service temporarily unavailable", `{"message":"Service temporarily unavailable"}`, "termii_service_unavailable", "Termii"},
		{"Termii service not active", `{"message":"This service is currently not active on your account"}`, "termii_service_not_active", "Termii"},
		{"Termii Device not active", `{"message":"Device not active"}`, "termii_device_not_active", "Termii"},
		{"Termii WhatsApp free-form window", `{"message":"WhatsApp free-form window closed; template message required"}`, "termii_whatsapp_window", "Termii"},
		{"Termii fraud_guard_blocked", `{"message":"Blocked","details":{"code":"fraud_guard_blocked"}}`, "termii_fraud_guard_blocked", "Termii"},
		{"Termii order_in_progress", `{"details":{"code":"order_in_progress"}}`, "termii_order_in_progress", "Termii"},
		{"Termii country_conflict", `{"details":{"code":"country_conflict"}}`, "termii_country_conflict", "Termii"},
		{"Termii no_route_available", `{"details":{"code":"no_route_available"}}`, "termii_no_route_available", "Termii"},
		{"Termii rejected", `{"details":{"code":"termii_rejected"}}`, "termii_rejected_or_template_invalid", "Termii"},
		{"Termii template_invalid", `{"details":{"code":"termii_template_invalid"}}`, "termii_rejected_or_template_invalid", "Termii"},
		{"Termii connections_unavailable", `{"details":{"code":"connections_unavailable"}}`, "termii_connections_unavailable", "Termii"},
		{"Termii HTTP 422 context", `Termii returned HTTP 422`, "termii_http_400_422_validation", "Termii"},
		{"Termii HTTP 429 context", `Termii HTTP 429 too many requests`, "termii_http_429_rate_limit", "Termii"},
		{"Termii HTTP 503 context", `Termii HTTP 503 server error`, "termii_http_5xx", "Termii"},

		// Brevo (https://developers.brevo.com/docs/how-it-works)
		{"Brevo invalid_parameter", `{"code":"invalid_parameter","message":"Invalid email"}`, "brevo_invalid_parameter", "Brevo"},
		{"Brevo missing_parameter", `{"code":"missing_parameter","message":"Missing to"}`, "brevo_missing_parameter", "Brevo"},
		{"Brevo out_of_range", `{"code":"out_of_range","message":"limit out of range"}`, "brevo_out_of_range", "Brevo"},
		{"Brevo duplicate_parameter", `{"code":"duplicate_parameter","message":"duplicate field"}`, "brevo_duplicate_parameter", "Brevo"},
		{"Brevo account_under_validation", `{"code":"account_under_validation","message":"Account under validation"}`, "brevo_account_under_validation", "Brevo"},
		{"Brevo unauthorized", `Brevo {"code":"unauthorized","message":"Key not found"}`, "brevo_unauthorized", "Brevo"},
		{"Brevo permission_denied", `{"code":"permission_denied","message":"Not allowed"}`, "brevo_permission_denied", "Brevo"},
		{"Brevo not_enough_credits", `{"code":"not_enough_credits","message":"Not enough credits"}`, "brevo_not_enough_credits", "Brevo"},
		{"Brevo document_not_found", `{"code":"document_not_found","message":"Not found"}`, "brevo_document_not_found", "Brevo"},
		{"Brevo method_not_allowed", `{"code":"method_not_allowed","message":"Method not allowed"}`, "brevo_method_not_allowed", "Brevo"},
		{"Brevo HTTP 406", `Brevo HTTP 406 not acceptable`, "brevo_http_406", "Brevo"},
		{"Brevo HTTP 429", `Brevo HTTP 429 rate limit`, "brevo_http_429_rate_limit", "Brevo"},

		// Mobile Sasa (https://docs.mobilesasa.com/responses)
		{"Mobile Sasa 0401 auth", `{"responseCode":"0401","message":"Authentication failed"}`, "mobilesasa_0401_auth", "Mobile Sasa"},
		{"Mobile Sasa 0402 billing", `{"responseCode": "0402"}`, "mobilesasa_0402_insufficient_balance", "Mobile Sasa"},
		{"Mobile Sasa 0403 permission", `responseCode: 0403`, "mobilesasa_0403_permission_scope", "Mobile Sasa"},
		{"Mobile Sasa 0404 not found", `{"responseCode":"0404"}`, "mobilesasa_0404_not_found", "Mobile Sasa"},
		{"Mobile Sasa 0409 duplicate", `{"responseCode":"0409"}`, "mobilesasa_0409_duplicate_send", "Mobile Sasa"},
		{"Mobile Sasa 0422 validation", `{"responseCode":"0422","message":"Opted out"}`, "mobilesasa_0422_validation_opted_out", "Mobile Sasa"},
		{"Mobile Sasa HTTP 400", `Mobile Sasa /api/v1 HTTP 400 bad request`, "mobilesasa_http_400_422", "Mobile Sasa"},
		{"Mobile Sasa HTTP 409", `Mobile Sasa HTTP 409 conflict`, "mobilesasa_http_409", "Mobile Sasa"},
		{"Mobile Sasa HTTP 500", `Mobile Sasa HTTP 500 server error`, "mobilesasa_http_500", "Mobile Sasa"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule, found := Explain(tc.input)
			if !found {
				t.Fatalf("expected match for %q, got none", tc.input)
			}
			if rule.ID != tc.expectRuleID {
				t.Errorf("rule ID = %q, want %q", rule.ID, tc.expectRuleID)
			}
			if rule.Provider != tc.expectProvider {
				t.Errorf("provider = %q, want %q", rule.Provider, tc.expectProvider)
			}
		})
	}
}

func TestNewProviderRulesScopedAndNegativeCases(t *testing.T) {
	scoped := []struct {
		provider string
		input    string
		wantID   string
	}{
		{"flutterwave", `{"status":"error","message":"Authorization required"}`, "flutterwave_http_401_auth"},
		{"termii", `{"details":{"code":"fraud_guard_blocked"}}`, "termii_fraud_guard_blocked"},
		{"brevo", `{"code":"not_enough_credits","message":"Not enough credits"}`, "brevo_not_enough_credits"},
		{"mobilesasa", `{"responseCode":"0409"}`, "mobilesasa_0409_duplicate_send"},
	}
	for _, tc := range scoped {
		rule, ok := ExplainForProvider(tc.input, tc.provider)
		if !ok || rule.ID != tc.wantID {
			t.Errorf("ExplainForProvider(%q, %q) = %+v, %v; want %s", tc.input, tc.provider, rule, ok, tc.wantID)
		}
	}

	// Cross-provider scoping must not leak rules.
	cross := []struct {
		provider string
		input    string
	}{
		{"flutterwave", `{"code":"not_enough_credits","message":"Not enough credits"}`},
		{"brevo", `{"responseCode":"0402"}`},
		{"termii", `{"status":"error","message":"Authorization required"}`},
		{"mobilesasa", `{"details":{"code":"fraud_guard_blocked"}}`},
	}
	for _, tc := range cross {
		if rule, ok := ExplainForProvider(tc.input, tc.provider); ok {
			t.Errorf("ExplainForProvider(%q, %q) unexpectedly matched %+v", tc.input, tc.provider, rule)
		}
	}

	// Generic/ambiguous payloads must not false-match the new rules.
	negatives := []string{
		`HTTP 400 Bad Request`,
		`HTTP 500 internal server error`,
		`{"message":"Insufficient funds"}`,
		`{"code":"unauthorized"}`,
		`{"responseCode":"0000"}`,
		`{"provider":"paystack","amount":500}`,
	}
	for _, input := range negatives {
		if rule, ok := Explain(input); ok {
			t.Errorf("Explain(%q) unexpectedly matched %q (%s)", input, rule.ID, rule.Provider)
		}
	}

	// Every new rule is reachable via its canonical provider and listed by explain --list.
	for _, slug := range []string{"flutterwave", "termii", "brevo", "mobilesasa"} {
		rules, ok := RulesForProvider(slug)
		if !ok || len(rules) == 0 {
			t.Fatalf("RulesForProvider(%q) = %d rules, %v; want non-empty", slug, len(rules), ok)
		}
		for _, r := range rules {
			if !strings.Contains(normalizeExplainProviderToken(r.Provider), slug) {
				t.Errorf("RulesForProvider(%q) returned rule %q from %q", slug, r.ID, r.Provider)
			}
		}
	}
}
