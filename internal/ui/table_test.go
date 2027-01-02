package ui

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ClayMichael2004/apinot/internal/engine"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/translator"
)

func captureUIStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()

	fn()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		length int
		want   string
	}{
		{name: "ascii within cap", input: "hello", length: 10, want: "hello"},
		{name: "ascii exact length", input: "hello", length: 5, want: "hello"},
		{name: "ascii truncated", input: "hello world", length: 8, want: "hello..."},
		{name: "empty input", input: "", length: 5, want: ""},
		{name: "zero cap", input: "hello", length: 0, want: ""},
		{name: "negative cap", input: "hello", length: -4, want: ""},
		{name: "cap one", input: "hello", length: 1, want: "h"},
		{name: "cap two", input: "hello", length: 2, want: "he"},
		{name: "cap three", input: "hello", length: 3, want: "hel"},
		{name: "cap four uses ellipsis", input: "hello", length: 4, want: "h..."},
		{name: "utf8 within cap", input: "café", length: 4, want: "café"},
		{name: "utf8 exact length", input: "café", length: 4, want: "café"},
		{name: "utf8 truncated on rune boundary", input: "café au lait", length: 7, want: "café..."},
		{name: "utf8 small cap keeps whole runes", input: "héllo", length: 2, want: "hé"},
		{name: "multibyte emoji exact length", input: "🔴🟡🟢⚪", length: 4, want: "🔴🟡🟢⚪"},
		{name: "multibyte emoji truncated", input: "🔴🟡🟢⚪⚫", length: 4, want: "🔴..."},
		{name: "multibyte emoji cap three", input: "🔴🟡🟢⚪", length: 3, want: "🔴🟡🟢"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := truncate(tc.input, tc.length); got != tc.want {
				t.Fatalf("truncate(%q, %d) = %q, want %q", tc.input, tc.length, got, tc.want)
			}
		})
	}
}

func TestShouldUseColorNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if ShouldUseColor() {
		t.Fatal("expected ShouldUseColor to be false when NO_COLOR=1")
	}
}

func TestShouldUseColorNoColorEmptyValue(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	if ShouldUseColor() {
		t.Fatal("expected ShouldUseColor to be false when NO_COLOR is set to an empty value")
	}
}

func TestShouldUseColorNonTTY(t *testing.T) {
	old, had := os.LookupEnv("NO_COLOR")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv("NO_COLOR", old)
		} else {
			_ = os.Unsetenv("NO_COLOR")
		}
	})

	f, err := os.CreateTemp(t.TempDir(), "ui-non-tty-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	oldStdout := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = oldStdout }()

	if ShouldUseColor() {
		t.Fatal("expected ShouldUseColor to be false when stdout is not a terminal")
	}
}

func TestFormatSummaryLine(t *testing.T) {
	tests := []struct {
		name string
		res  *engine.EngineResult
		want string
	}{
		{
			name: "healthy",
			res:  &engine.EngineResult{Total: 1, OKCount: 1},
			want: "Total: 1 | OK: 1 | Warnings: 0 | Critical: 0",
		},
		{
			name: "degraded warning",
			res:  &engine.EngineResult{Total: 2, OKCount: 1, WarnCount: 1},
			want: "Total: 2 | OK: 1 | Warnings: 1 | Critical: 0",
		},
		{
			name: "down critical",
			res:  &engine.EngineResult{Total: 1, CritCount: 1},
			want: "Total: 1 | OK: 0 | Warnings: 0 | Critical: 1",
		},
		{
			name: "rate limited counts as warning",
			res:  &engine.EngineResult{Total: 2, OKCount: 1, WarnCount: 1},
			want: "Total: 2 | OK: 1 | Warnings: 1 | Critical: 0",
		},
		{
			name: "mixed with unverified and unknown",
			res:  &engine.EngineResult{Total: 5, OKCount: 2, WarnCount: 1, CritCount: 1, UnverifiedCount: 1, UnknownCount: 1},
			want: "Total: 5 | OK: 2 | Warnings: 1 | Critical: 1 | Unverified: 1 | Unknown: 1",
		},
		{
			name: "empty result",
			res:  &engine.EngineResult{},
			want: "Total: 0 | OK: 0 | Warnings: 0 | Critical: 0",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatSummaryLine(tc.res); got != tc.want {
				t.Fatalf("formatSummaryLine() = %q, want %q", got, tc.want)
			}
		})
	}
}

func mixedEngineResult() *engine.EngineResult {
	return &engine.EngineResult{
		Total:        5,
		OKCount:      1,
		WarnCount:    2,
		CritCount:    1,
		UnknownCount: 1,
		Duration:     1500 * time.Millisecond,
		Results: []model.ProviderResult{
			{
				ID:       "daraja",
				Name:     "M-Pesa Daraja",
				Mode:     model.ModeBalance,
				Category: "Payments",
				Status:   model.StatusOK,
				Value:    "KES 1,250.00",
				Balances: []model.BalanceMetric{{Amount: 1250, Currency: "KES"}},
				Latency:  120 * time.Millisecond,
			},
			{
				ID:         "africas_talking",
				Name:       "Africa's Talking",
				Mode:       model.ModeBalance,
				Category:   "SMS",
				Status:     model.StatusWarn,
				Value:      "KES 10.00 (low balance)",
				Details:    "Balance is below warning threshold",
				Latency:    230 * time.Millisecond,
				Suggestion: "Top up your wallet",
			},
			{
				ID:         "twilio",
				Name:       "Twilio",
				Mode:       model.ModeProbe,
				Category:   "SMS",
				Status:     model.StatusCritical,
				Value:      "UNVERIFIED",
				Error:      "HTTP 401 authentication failed",
				Latency:    80 * time.Millisecond,
				Suggestion: "Rotate your auth token",
			},
			{
				ID:       "paystack",
				Name:     "Paystack",
				Mode:     model.ModeProbe,
				Category: "Payments",
				Status:   model.StatusWarn,
				Value:    "Rate limited",
				Details:  "HTTP 429 Too Many Requests",
				Latency:  300 * time.Millisecond,
			},
			{
				ID:       "openai",
				Name:     "OpenAI",
				Mode:     model.ModeProbe,
				Category: "AI",
				Status:   model.StatusUnknown,
				Value:    "Unknown",
				Latency:  50 * time.Millisecond,
			},
		},
	}
}

func TestRenderPlain(t *testing.T) {
	tests := []struct {
		name       string
		res        *engine.EngineResult
		wantSubstr []string
		forbid     []string
	}{
		{
			name: "healthy balance provider",
			res: &engine.EngineResult{
				Total:    1,
				OKCount:  1,
				Duration: 25 * time.Millisecond,
				Results: []model.ProviderResult{{
					Name:     "M-Pesa Daraja",
					Mode:     model.ModeBalance,
					Category: "Payments",
					Status:   model.StatusOK,
					Value:    "KES 500.00",
					Details:  "hidden for healthy rows",
					Latency:  25 * time.Millisecond,
				}},
			},
			wantSubstr: []string{
				"apinot Check (1 providers in 25ms)",
				"[OK] M-Pesa Daraja (Payments): KES 500.00 (25ms)",
				"Total: 1 | OK: 1 | Warnings: 0 | Critical: 0",
			},
			forbid: []string{"Details: hidden for healthy rows"},
		},
		{
			name: "degraded warning probe provider",
			res: &engine.EngineResult{
				Total:     1,
				WarnCount: 1,
				Duration:  40 * time.Millisecond,
				Results: []model.ProviderResult{{
					Name:       "Twilio",
					Mode:       model.ModeProbe,
					Category:   "SMS",
					Status:     model.StatusWarn,
					Value:      "WARN",
					Details:    "Credential present but scope unverified",
					Latency:    40 * time.Millisecond,
					Suggestion: "Check token scope",
				}},
			},
			wantSubstr: []string{
				"[WARN] Twilio (SMS): WARN (40ms)",
				"  Details: Credential present but scope unverified",
				"  Fix: Check token scope",
				"Total: 1 | OK: 0 | Warnings: 1 | Critical: 0",
			},
		},
		{
			name: "down invalid provider",
			res: &engine.EngineResult{
				Total:     1,
				CritCount: 1,
				Duration:  60 * time.Millisecond,
				Results: []model.ProviderResult{{
					Name:       "OpenAI",
					Mode:       model.ModeProbe,
					Category:   "AI",
					Status:     model.StatusCritical,
					Value:      "INVALID",
					Error:      "HTTP 401 invalid_api_key",
					Latency:    60 * time.Millisecond,
					Suggestion: "Rotate OPENAI_API_KEY",
				}},
			},
			wantSubstr: []string{
				"[CRITICAL] OpenAI (AI): INVALID (60ms)",
				"  Error: HTTP 401 invalid_api_key",
				"  Fix: Rotate OPENAI_API_KEY",
				"Total: 1 | OK: 0 | Warnings: 0 | Critical: 1",
			},
		},
		{
			name: "rate limited provider",
			res: &engine.EngineResult{
				Total:     1,
				WarnCount: 1,
				Duration:  90 * time.Millisecond,
				Results: []model.ProviderResult{{
					Name:     "Paystack",
					Mode:     model.ModeProbe,
					Category: "Payments",
					Status:   model.StatusWarn,
					Value:    "Rate limited",
					Details:  "HTTP 429",
					Latency:  90 * time.Millisecond,
				}},
			},
			wantSubstr: []string{
				"[WARN] Paystack (Payments): Rate limited (90ms)",
				"  Details: HTTP 429",
				"Total: 1 | OK: 0 | Warnings: 1 | Critical: 0",
			},
		},
		{
			name: "mixed balance and probe results",
			res:  mixedEngineResult(),
			wantSubstr: []string{
				"apinot Check (5 providers in 1.5s)",
				"[OK] M-Pesa Daraja (Payments): KES 1,250.00 (120ms)",
				"[WARN] Africa's Talking (SMS): KES 10.00 (low balance) (230ms)",
				"  Details: Balance is below warning threshold",
				"  Fix: Top up your wallet",
				"[CRITICAL] Twilio (SMS): UNVERIFIED (80ms)",
				"  Error: HTTP 401 authentication failed",
				"  Fix: Rotate your auth token",
				"[WARN] Paystack (Payments): Rate limited (300ms)",
				"  Details: HTTP 429 Too Many Requests",
				"[UNKNOWN] OpenAI (AI): Unknown (50ms)",
				"Total: 5 | OK: 1 | Warnings: 2 | Critical: 1 | Unknown: 1",
			},
			forbid: []string{"Details: hidden"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureUIStdout(t, func() { renderPlain(tc.res) })
			for _, want := range tc.wantSubstr {
				if !strings.Contains(out, want) {
					t.Fatalf("renderPlain output missing %q:\n%s", want, out)
				}
			}
			for _, bad := range tc.forbid {
				if strings.Contains(out, bad) {
					t.Fatalf("renderPlain output unexpectedly contained %q:\n%s", bad, out)
				}
			}
		})
	}
}

func TestRenderTableFallsBackToPlainWhenNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	res := &engine.EngineResult{
		Total:    1,
		OKCount:  1,
		Duration: 10 * time.Millisecond,
		Results: []model.ProviderResult{{
			Name:     "M-Pesa Daraja",
			Mode:     model.ModeBalance,
			Category: "Payments",
			Status:   model.StatusOK,
			Value:    "KES 100.00",
			Latency:  10 * time.Millisecond,
		}},
	}
	out := captureUIStdout(t, func() { RenderTable(res) })
	if !strings.Contains(out, "apinot Check (1 providers in 10ms)") {
		t.Fatalf("expected plain fallback output, got:\n%s", out)
	}
	if !strings.Contains(out, "[OK] M-Pesa Daraja (Payments): KES 100.00 (10ms)") {
		t.Fatalf("expected plain row output, got:\n%s", out)
	}
}

func TestRenderTableEmptyResults(t *testing.T) {
	out := captureUIStdout(t, func() { RenderTable(&engine.EngineResult{}) })
	for _, want := range []string{
		"No active provider credentials detected in .env or environment.",
		"Run `apinot init` to set up your configuration, or add keys to .env.",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output, got:\n%s", want, out)
		}
	}
}

func TestRenderStyledCoversAllStatuses(t *testing.T) {
	res := mixedEngineResult()
	res.Results = append(res.Results,
		model.ProviderResult{
			Name:     "Gmail SMTP",
			Mode:     model.ModeProbe,
			Category: "Email",
			Status:   model.StatusUnverified,
			Value:    "UNVERIFIED",
			Details:  "No live probe",
			Latency:  5 * time.Millisecond,
		},
		model.ProviderResult{
			Name:     "Wasiliana",
			Mode:     model.ModeProbe,
			Category: "SMS",
			Status:   "OTHER",
			Value:    "N/A",
			Latency:  5 * time.Millisecond,
		},
	)
	out := captureUIStdout(t, func() { renderStyled(res) })
	for _, want := range []string{
		"apinot API Health & Quota Monitor",
		"PROVIDER",
		"UNVERIF",
		"UNKNOWN",
		"Fix: Top up your wallet",
		"Total: 5",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderStyled output missing %q:\n%s", want, out)
		}
	}
}

func TestRenderJSONStructure(t *testing.T) {
	res := mixedEngineResult()
	out := captureUIStdout(t, func() {
		if err := RenderJSON(res); err != nil {
			t.Fatalf("RenderJSON failed: %v", err)
		}
	})

	var doc struct {
		Results         []model.ProviderResult `json:"results"`
		DurationMs      int64                  `json:"duration_ms"`
		Total           int                    `json:"total"`
		OKCount         int                    `json:"ok_count"`
		WarnCount       int                    `json:"warn_count"`
		CriticalCount   int                    `json:"critical_count"`
		UnknownCount    int                    `json:"unknown_count"`
		UnverifiedCount int                    `json:"unverified_count"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("RenderJSON produced invalid JSON: %v\n%s", err, out)
	}
	if doc.Total != 5 || doc.OKCount != 1 || doc.WarnCount != 2 || doc.CriticalCount != 1 || doc.UnknownCount != 1 {
		t.Fatalf("unexpected counts in JSON: %+v", doc)
	}
	if doc.DurationMs != 1500 {
		t.Fatalf("expected duration_ms 1500, got %d", doc.DurationMs)
	}
	if len(doc.Results) != 5 {
		t.Fatalf("expected 5 results, got %d", len(doc.Results))
	}
	if doc.Results[0].Name != "M-Pesa Daraja" || doc.Results[0].Mode != model.ModeBalance {
		t.Fatalf("unexpected first JSON result: %+v", doc.Results[0])
	}
	if doc.Results[2].Mode != model.ModeProbe {
		t.Fatalf("expected third result to be probe mode, got %+v", doc.Results[2])
	}
	if !strings.Contains(out, `"latency_ms": 120`) {
		t.Fatalf("expected latency_ms field in JSON:\n%s", out)
	}
}

func TestRenderJSONEmptyAndPartialResults(t *testing.T) {
	tests := []struct {
		name string
		res  *engine.EngineResult
	}{
		{name: "empty result", res: &engine.EngineResult{}},
		{name: "nil results slice", res: &engine.EngineResult{Total: 1, OKCount: 1}},
		{
			name: "partial provider result",
			res: &engine.EngineResult{
				Total:    1,
				OKCount:  1,
				Duration: 2 * time.Millisecond,
				Results:  []model.ProviderResult{{Name: "Partial", Status: model.StatusOK}},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureUIStdout(t, func() {
				if err := RenderJSON(tc.res); err != nil {
					t.Fatalf("RenderJSON failed: %v", err)
				}
			})
			var raw map[string]json.RawMessage
			if err := json.Unmarshal([]byte(out), &raw); err != nil {
				t.Fatalf("RenderJSON produced invalid JSON: %v\n%s", err, out)
			}
			if _, ok := raw["results"]; !ok {
				t.Fatalf("expected results key in JSON:\n%s", out)
			}
			if strings.TrimSpace(string(raw["results"])) == "null" {
				t.Fatalf("expected results array not null:\n%s", out)
			}
			var results []model.ProviderResult
			if err := json.Unmarshal(raw["results"], &results); err != nil {
				t.Fatalf("results is not an array: %v\n%s", err, out)
			}
			if _, ok := raw["duration_ms"]; !ok {
				t.Fatalf("expected duration_ms key in JSON:\n%s", out)
			}
		})
	}
}

func TestRenderExplanationMatchedRulePlain(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	rule := &translator.Rule{
		ID:          "daraja_1037",
		Provider:    "M-Pesa Daraja",
		Title:       "HTTP 401: Invalid Access Token",
		Explanation: "Your access token is expired or malformed.",
		Action:      "Refresh your OAuth token and retry.",
	}
	out := captureUIStdout(t, func() { RenderExplanation(rule, "ResultCode: 1037") })
	for _, want := range []string{
		"[M-Pesa Daraja] HTTP 401: Invalid Access Token",
		"  What Happened: Your access token is expired or malformed.",
		"  How to Fix: Refresh your OAuth token and retry.",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("RenderExplanation output missing %q:\n%s", want, out)
		}
	}
}

func TestRenderExplanationMatchedRuleStyled(t *testing.T) {
	rule := &translator.Rule{
		ID:          "openai_invalid_api_key",
		Provider:    "OpenAI",
		Title:       "HTTP 401: Invalid API Key",
		Explanation: "The key is revoked.",
		Action:      "Rotate OPENAI_API_KEY.",
	}
	out := captureUIStdout(t, func() { RenderExplanation(rule, "invalid_api_key") })
	for _, want := range []string{
		"OpenAI",
		"HTTP 401: Invalid API Key",
		"What Happened:",
		"The key is revoked.",
		"How to Fix:",
		"Rotate OPENAI_API_KEY.",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("RenderExplanation output missing %q:\n%s", want, out)
		}
	}
}

func TestRenderExplanationNilRuleDoesNotPanic(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	out := captureUIStdout(t, func() { RenderExplanation(nil, "ResultCode: 1037") })
	if out != "" {
		t.Fatalf("expected no output for nil rule, got:\n%s", out)
	}
}

func TestRenderExplanationDoesNotEchoSecretInRawInput(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	const secret = "sk_live_9d2c7b41syntheticsecret"
	rule := &translator.Rule{
		ID:          "daraja_1037",
		Provider:    "M-Pesa Daraja",
		Title:       "HTTP 401: Invalid Access Token",
		Explanation: "Your access token is expired or malformed.",
		Action:      "Refresh your OAuth token and retry.",
	}
	out := captureUIStdout(t, func() {
		RenderExplanation(rule, "Authorization: Bearer "+secret+" ResultCode: 1037")
	})
	if strings.Contains(out, secret) {
		t.Fatalf("RenderExplanation echoed secret from rawInput:\n%s", out)
	}
}
