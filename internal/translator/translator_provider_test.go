package translator

import (
	"strings"
	"testing"
)

func TestExplainProviderSlugsAndNormalization(t *testing.T) {
	wantSlugs := []string{"daraja", "africastalking", "paystack", "twilio", "wasiliana", "openai", "gemini", "resend", "gmail", "flutterwave", "termii", "brevo", "mobilesasa"}
	got := ExplainProviderSlugs()
	if strings.Join(got, ",") != strings.Join(wantSlugs, ",") {
		t.Fatalf("ExplainProviderSlugs() = %v, want %v", got, wantSlugs)
	}

	// Caller mutation must not alter the canonical list.
	got[0] = "mutated"
	if ExplainProviderSlugs()[0] != "daraja" {
		t.Fatal("ExplainProviderSlugs returned an alias to internal state")
	}

	aliases := map[string]string{
		"daraja":           "daraja",
		"mpesa":            "daraja",
		"africastalking":   "africastalking",
		"africas_talking":  "africastalking",
		"at":               "africastalking",
		"Africa's Talking": "africastalking",
		"paystack":         "paystack",
		"twilio":           "twilio",
		"wasiliana":        "wasiliana",
		"openai":           "openai",
		"gemini":           "gemini",
		"google":           "gemini",
		"resend":           "resend",
		"gmail":            "gmail",
		"gmailsmtp":        "gmail",
		"smtp":             "gmail",
		"flutterwave":      "flutterwave",
		"flw":              "flutterwave",
		"termii":           "termii",
		"brevo":            "brevo",
		"sib":              "brevo",
		"mobilesasa":       "mobilesasa",
		"Mobile Sasa":      "mobilesasa",
		"mbs":              "mobilesasa",
	}
	for raw, want := range aliases {
		gotSlug, ok := NormalizeExplainProvider(raw)
		if !ok || gotSlug != want {
			t.Errorf("NormalizeExplainProvider(%q) = %q, %v; want %q, true", raw, gotSlug, ok, want)
		}
	}
	for _, bad := range []string{"", "unknown", "slack", "daraja2"} {
		if slug, ok := NormalizeExplainProvider(bad); ok || slug != "" {
			t.Errorf("NormalizeExplainProvider(%q) = %q, %v; want \"\", false", bad, slug, ok)
		}
	}
}

func TestExplainAllForProviderScopesStrictly(t *testing.T) {
	input := "ResultCode: 1037\nTwilio error 30007\n550-5.7.26 Unauthenticated\nRESOURCE_EXHAUSTED\ninsufficient_quota\n"

	cases := []struct {
		provider string
		wantIDs  []string
	}{
		{"daraja", []string{"daraja_1037"}},
		{"twilio", []string{"twilio_30007"}},
		{"gmail", []string{"gmail_smtp_550_5_7_26"}},
		{"gemini", []string{"gemini_resource_exhausted"}},
		{"openai", []string{"openai_insufficient_quota"}},
	}
	for _, tc := range cases {
		matches := ExplainAllForProvider(input, tc.provider)
		var ids []string
		for _, r := range matches {
			ids = append(ids, r.ID)
			if !strings.Contains(normalizeExplainProviderToken(r.Provider), tc.provider) {
				t.Errorf("provider %q returned rule %q from %q", tc.provider, r.ID, r.Provider)
			}
		}
		if strings.Join(ids, ",") != strings.Join(tc.wantIDs, ",") {
			t.Errorf("ExplainAllForProvider(%q) = %v; want %v", tc.provider, ids, tc.wantIDs)
		}
	}

	if matches := ExplainAllForProvider(input, "not-a-provider"); len(matches) != 0 {
		t.Fatalf("unknown provider returned matches: %+v", matches)
	}
	if matches := ExplainAllForProvider("   ", "daraja"); len(matches) != 0 {
		t.Fatalf("blank input returned matches: %+v", matches)
	}
}

func TestExplainForProviderHandlesSharedRulesAndUnknowns(t *testing.T) {
	const input = `{"name":"validation_error","message":"bad input"}`
	for _, provider := range []string{"paystack", "resend"} {
		rule, ok := ExplainForProvider(input, provider)
		if !ok || rule.ID != "validation_error_shared" {
			t.Fatalf("ExplainForProvider(%q) = %+v, %v; want validation_error_shared", provider, rule, ok)
		}
	}
	if rule, ok := ExplainForProvider(input, "unknown"); ok || rule != nil {
		t.Fatalf("unknown provider returned %+v, %v; want nil, false", rule, ok)
	}
	if rule, ok := ExplainForProvider("", "daraja"); ok || rule != nil {
		t.Fatalf("blank input returned %+v, %v; want nil, false", rule, ok)
	}
}

func TestRulesForProviderReturnsOnlyProviderRules(t *testing.T) {
	wantCounts := map[string]int{
		"africastalking": 24,
		"twilio":         3047,
		"gmail":          58,
		"gemini":         12,
	}
	for _, slug := range ExplainProviderSlugs() {
		rules, ok := RulesForProvider(slug)
		if !ok {
			t.Fatalf("RulesForProvider(%q) reported unknown", slug)
		}
		if len(rules) == 0 {
			t.Fatalf("RulesForProvider(%q) returned no rules", slug)
		}
		if want, has := wantCounts[slug]; has && len(rules) != want {
			t.Errorf("RulesForProvider(%q) returned %d rules; want %d", slug, len(rules), want)
		}
		for _, r := range rules {
			if !strings.Contains(normalizeExplainProviderToken(r.Provider), slug) {
				t.Errorf("RulesForProvider(%q) returned rule %q from %q", slug, r.ID, r.Provider)
			}
		}
	}

	if rules, ok := RulesForProvider("bogus"); ok || rules != nil {
		t.Fatalf("RulesForProvider(bogus) = %v, %v; want nil, false", rules, ok)
	}

	// Every core rule must be reachable through at least one canonical provider.
	covered := make(map[string]bool)
	for _, slug := range ExplainProviderSlugs() {
		rules, _ := RulesForProvider(slug)
		for _, r := range rules {
			covered[r.ID] = true
		}
	}
	for _, r := range GetCoreRules() {
		if !covered[r.ID] {
			t.Errorf("core rule %q (%s) is not covered by any explain provider slug", r.ID, r.Provider)
		}
	}
}

func TestProviderScopedTwilioShortCodesAndAfricasTalkingJSON(t *testing.T) {
	for _, code := range []string{"400", "403", "404"} {
		matches := ExplainAllForProvider(code, "twilio")
		if len(matches) != 1 || matches[0].ID != "twilio_"+code {
			t.Fatalf("ExplainAllForProvider(%q, twilio) = %+v; want twilio_%s", code, matches, code)
		}
		if rule, ok := ExplainForProvider(code, "twilio"); !ok || rule.ID != "twilio_"+code {
			t.Fatalf("ExplainForProvider(%q, twilio) = %+v, %v; want twilio_%s", code, rule, ok, code)
		}
	}
	// Unscoped bare short codes stay conservative (no false HTTP status matches).
	if matches := ExplainAllForProvider("400", "daraja"); len(matches) != 0 {
		t.Fatalf("daraja matched bare 400: %+v", matches)
	}

	const resendish = `{"statusCode": 401, "name": "validation_error", "message": "bad"}`
	matches := ExplainAllForProvider(resendish, "africastalking")
	if len(matches) == 0 || matches[0].ID != "at_risk_hold" {
		t.Fatalf("scoped africastalking lookup = %+v; want at_risk_hold", matches)
	}
	if rule, ok := ExplainForProvider(resendish, "africastalking"); !ok || rule.ID != "at_risk_hold" {
		t.Fatalf("ExplainForProvider(%q, africastalking) = %+v, %v; want at_risk_hold", resendish, rule, ok)
	}
}
