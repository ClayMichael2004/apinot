package model

import (
	"encoding/json"
	"testing"
	"time"
)

func marshalProviderResult(t *testing.T, r ProviderResult) map[string]any {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal marshaled result: %v", err)
	}
	return m
}

func TestProviderResultMarshalJSON(t *testing.T) {
	warn, crit := 100.0, 20.0
	ts := time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)

	tests := []struct {
		name     string
		result   ProviderResult
		wantKeys []string
		goneKeys []string
		wantMode string
	}{
		{
			name: "balance mode with balances and every optional field",
			result: ProviderResult{
				ID:         "paystack",
				Name:       "Paystack",
				Mode:       ModeBalance,
				Category:   "payments",
				Status:     StatusWarn,
				Value:      "587.30 NGN",
				Balances:   []BalanceMetric{{Amount: 587.3, Currency: "NGN", Unit: "main", WarnBelow: &warn, CriticalBelow: &crit}},
				Details:    "wallet balance",
				Latency:    1500 * time.Millisecond,
				Timestamp:  ts,
				Error:      "HTTP 429: rate limited",
				Suggestion: "top up soon",
			},
			wantKeys: []string{"id", "name", "mode", "category", "status", "value", "balances", "details", "timestamp", "error", "suggestion", "latency_ms"},
			wantMode: "BALANCE",
		},
		{
			name: "probe mode omits empty optional fields",
			result: ProviderResult{
				ID:        "twilio",
				Name:      "Twilio",
				Mode:      ModeProbe,
				Category:  "sms",
				Status:    StatusOK,
				Value:     "healthy",
				Latency:   250 * time.Millisecond,
				Timestamp: ts,
			},
			wantKeys: []string{"id", "mode", "status", "value", "latency_ms"},
			goneKeys: []string{"balances", "details", "error", "suggestion", "latency"},
			wantMode: "PROBE",
		},
		{
			name:     "zero value marshals without panicking",
			result:   ProviderResult{},
			wantKeys: []string{"id", "name", "mode", "category", "status", "value", "timestamp", "latency_ms"},
			goneKeys: []string{"balances", "details", "error", "suggestion", "latency"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := marshalProviderResult(t, tt.result)
			for _, k := range tt.wantKeys {
				if _, ok := m[k]; !ok {
					t.Errorf("missing key %q in %v", k, m)
				}
			}
			for _, k := range tt.goneKeys {
				if _, ok := m[k]; ok {
					t.Errorf("unexpected key %q in %v", k, m)
				}
			}
			if tt.wantMode != "" && m["mode"] != tt.wantMode {
				t.Errorf("mode = %v, want %q", m["mode"], tt.wantMode)
			}
			if tt.result.Timestamp.IsZero() {
				if m["timestamp"] != "0001-01-01T00:00:00Z" {
					t.Errorf("zero timestamp = %v, want 0001-01-01T00:00:00Z", m["timestamp"])
				}
			} else if m["timestamp"] != ts.Format(time.RFC3339) {
				t.Errorf("timestamp = %v, want %q", m["timestamp"], ts.Format(time.RFC3339))
			}
			if got := m["latency_ms"]; got != float64(tt.result.Latency.Milliseconds()) {
				t.Errorf("latency_ms = %v, want %d", got, tt.result.Latency.Milliseconds())
			}
		})
	}
}

func TestProviderResultMarshalJSONBalanceFields(t *testing.T) {
	warn, crit := 100.0, 20.0
	r := ProviderResult{
		ID:        "paystack",
		Mode:      ModeBalance,
		Status:    StatusWarn,
		Timestamp: time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC),
		Balances: []BalanceMetric{
			{Amount: 587.3, Currency: "NGN", Unit: "main", WarnBelow: &warn, CriticalBelow: &crit},
			{Amount: 12, Currency: "USD"},
		},
	}

	m := marshalProviderResult(t, r)
	balances, ok := m["balances"].([]any)
	if !ok || len(balances) != 2 {
		t.Fatalf("balances = %v, want 2 entries", m["balances"])
	}

	first, ok := balances[0].(map[string]any)
	if !ok {
		t.Fatalf("balances[0] = %v, want an object", balances[0])
	}
	if first["amount"] != 587.3 || first["currency"] != "NGN" || first["unit"] != "main" {
		t.Errorf("balances[0] = %v, want amount 587.3, currency NGN, unit main", first)
	}
	if first["warn_below"] != 100.0 || first["critical_below"] != 20.0 {
		t.Errorf("balances[0] thresholds = %v/%v, want 100/20", first["warn_below"], first["critical_below"])
	}

	second, ok := balances[1].(map[string]any)
	if !ok {
		t.Fatalf("balances[1] = %v, want an object", balances[1])
	}
	if second["amount"] != float64(12) {
		t.Errorf("balances[1].amount = %v, want 12", second["amount"])
	}
	for _, k := range []string{"unit", "warn_below", "critical_below"} {
		if _, ok := second[k]; ok {
			t.Errorf("balances[1] has unexpected key %q", k)
		}
	}
}
