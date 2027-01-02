package commands

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/translator"
)

func TestExplainProviderFlagFiltersMatches(t *testing.T) {
	input := "ResultCode: 1037 Twilio error 30007"

	for _, tc := range []struct {
		name     string
		args     []string
		wantID   string
		wantProv string
	}{
		{"long flag daraja", []string{"--provider", "daraja", "--json", input}, "daraja_1037", "M-Pesa Daraja"},
		{"short flag daraja", []string{"-p", "daraja", "--json", input}, "daraja_1037", "M-Pesa Daraja"},
		{"long flag twilio", []string{"--provider", "twilio", "--json", input}, "twilio_30007", "Twilio"},
		{"short flag twilio", []string{"-p", "twilio", "--json", input}, "twilio_30007", "Twilio"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runExplain(t, "", tc.args...)
			if err != nil {
				t.Fatalf("explain %v: %v", tc.args, err)
			}
			var doc explainJSONDoc
			if err := json.Unmarshal([]byte(out), &doc); err != nil {
				t.Fatalf("output is not JSON: %v\n%s", err, out)
			}
			if !doc.Matched || len(doc.Results) != 1 {
				t.Fatalf("matched = %v, results = %d, want exactly one scoped match\n%s", doc.Matched, len(doc.Results), out)
			}
			if doc.Results[0].ID != tc.wantID {
				t.Fatalf("rule ID = %q, want %q", doc.Results[0].ID, tc.wantID)
			}
			if !strings.Contains(doc.Results[0].Provider, tc.wantProv) {
				t.Fatalf("provider = %q, want %q", doc.Results[0].Provider, tc.wantProv)
			}
		})
	}
}

func TestExplainProviderShortNumericCodeUnambiguous(t *testing.T) {
	out, err := runExplain(t, "", "--provider", "twilio", "--json", "21211")
	if err != nil {
		t.Fatalf("explain --provider twilio 21211: %v", err)
	}
	var doc explainJSONDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if !doc.Matched || len(doc.Results) != 1 || doc.Results[0].ID != "twilio_21211" {
		t.Fatalf("unexpected scoped twilio result: %s", out)
	}

	// The same code scoped to a different provider must not silently fall back.
	out, err = runExplain(t, "", "--provider", "daraja", "--json", "21211")
	if err != nil {
		t.Fatalf("explain --provider daraja 21211: %v", err)
	}
	doc = explainJSONDoc{}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if doc.Matched || len(doc.Results) != 0 {
		t.Fatalf("expected no daraja match for 21211, got %s", out)
	}
}

func TestExplainUnknownProviderFailsCleanly(t *testing.T) {
	for _, args := range [][]string{
		{"--provider", "not-a-provider", "1037"},
		{"-p", "not-a-provider", "1037"},
		{"--list", "--provider", "not-a-provider"},
	} {
		_, err := runExplain(t, "", args...)
		if err == nil {
			t.Fatalf("explain %v: expected an error", args)
		}
		msg := err.Error()
		if !strings.Contains(msg, "unknown provider") {
			t.Errorf("error %q should explain that the provider is unknown", msg)
		}
		for _, slug := range translator.ExplainProviderSlugs() {
			if !strings.Contains(msg, slug) {
				t.Errorf("error %q should list supported provider %q", msg, slug)
			}
		}
	}
}

func TestExplainListProviderListsOnlyThatProvider(t *testing.T) {
	out, err := runExplain(t, "", "--list", "--provider", "africastalking", "--json")
	if err != nil {
		t.Fatalf("explain --list --provider africastalking --json: %v", err)
	}
	var doc explainListDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if doc.Provider != "africastalking" {
		t.Fatalf("provider = %q, want africastalking", doc.Provider)
	}
	if doc.Count != 24 || doc.Count != len(doc.Rules) {
		t.Fatalf("count = %d with %d rules, want 24", doc.Count, len(doc.Rules))
	}
	for _, r := range doc.Rules {
		if !strings.Contains(r.Provider, "Africa's Talking") {
			t.Fatalf("africastalking list included %q from %q", r.ID, r.Provider)
		}
	}

	out, err = runExplain(t, "", "--list", "-p", "gemini", "--json")
	if err != nil {
		t.Fatalf("explain --list -p gemini --json: %v", err)
	}
	doc = explainListDoc{}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if doc.Provider != "gemini" || doc.Count != 12 || len(doc.Rules) != 12 {
		t.Fatalf("gemini list = provider %q, count %d, rules %d; want 12 Gemini rules", doc.Provider, doc.Count, len(doc.Rules))
	}
	for _, r := range doc.Rules {
		if r.Provider != "Google Gemini" {
			t.Fatalf("gemini list included %q from %q", r.ID, r.Provider)
		}
	}

	out, err = runExplain(t, "", "--list", "--provider", "twilio", "--json")
	if err != nil {
		t.Fatalf("explain --list --provider twilio --json: %v", err)
	}
	doc = explainListDoc{}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if doc.Provider != "twilio" || doc.Count != 3047 || len(doc.Rules) != 3047 {
		t.Fatalf("twilio list = provider %q, count %d, rules %d; want 3047 Twilio rules", doc.Provider, doc.Count, len(doc.Rules))
	}
	for _, r := range doc.Rules {
		if r.Provider != "Twilio" {
			t.Fatalf("twilio list included %q from %q", r.ID, r.Provider)
		}
	}
}

func TestExplainListProviderTerminalOutput(t *testing.T) {
	out := captureStdout(t, func() {
		if _, err := runExplain(t, "", "--list", "--provider", "gmail"); err != nil {
			t.Fatalf("explain --list --provider gmail: %v", err)
		}
	})
	if !strings.Contains(out, `provider "gmail"`) || !strings.Contains(out, "(58 total)") {
		t.Fatalf("unexpected gmail list header:\n%s", out)
	}
	if !strings.Contains(out, "[Gmail SMTP]") {
		t.Fatalf("gmail list missing Gmail rules:\n%s", out)
	}
	if strings.Contains(out, "[Twilio]") || strings.Contains(out, "[Paystack]") {
		t.Fatalf("gmail list leaked other providers:\n%s", out)
	}
}
