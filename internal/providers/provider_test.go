package providers

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ClayMichael2004/apinot/internal/model"
)

func TestTruncateErrorSnippet(t *testing.T) {
	longASCII := strings.Repeat("a", 300)
	longEuro := strings.Repeat("€", 300)

	tests := []struct {
		name     string
		body     []byte
		maxRunes int
		want     string
	}{
		{
			name:     "nil body",
			body:     nil,
			maxRunes: 280,
			want:     "",
		},
		{
			name:     "under the limit is unchanged",
			body:     []byte("HTTP 500: internal error"),
			maxRunes: 280,
			want:     "HTTP 500: internal error",
		},
		{
			name:     "exactly at the limit is unchanged",
			body:     []byte(strings.Repeat("x", 280)),
			maxRunes: 280,
			want:     strings.Repeat("x", 280),
		},
		{
			name:     "over the limit keeps 280 runes and a marker",
			body:     []byte(longASCII),
			maxRunes: 280,
			want:     strings.Repeat("a", 280) + "...",
		},
		{
			name:     "multibyte input is cut on rune boundaries",
			body:     []byte(longEuro),
			maxRunes: 280,
			want:     strings.Repeat("€", 280) + "...",
		},
		{
			name:     "whitespace is collapsed to single spaces",
			body:     []byte("a\nb\tc   d \r\n"),
			maxRunes: 280,
			want:     "a b c d",
		},
		{
			name:     "collapsed body under the limit keeps no trailing space",
			body:     []byte(strings.Repeat("a ", 100)),
			maxRunes: 280,
			want:     strings.TrimRight(strings.Repeat("a ", 100), " "),
		},
		{
			name:     "zero max falls back to 280",
			body:     []byte(longASCII),
			maxRunes: 0,
			want:     strings.Repeat("a", 280) + "...",
		},
		{
			name:     "custom max is honored",
			body:     []byte("0123456789abc"),
			maxRunes: 10,
			want:     "0123456789...",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := TruncateErrorSnippet(tt.body, tt.maxRunes)
			if got != tt.want {
				t.Fatalf("TruncateErrorSnippet(%q, %d) = %q, want %q", tt.body, tt.maxRunes, got, tt.want)
			}
			if !utf8.ValidString(got) {
				t.Fatalf("TruncateErrorSnippet returned invalid UTF-8: %q", got)
			}
		})
	}
}

func TestEvaluateNumericThreshold(t *testing.T) {
	tests := []struct {
		name               string
		amount, warn, crit float64
		hasCrit            bool
		want               model.StatusLevel
		message            string
		wantWarn, wantCrit bool
	}{
		{"NaN", math.NaN(), 10, 5, true, model.StatusUnknown, "non-finite", false, false},
		{"positive infinity", math.Inf(1), 10, 5, true, model.StatusUnknown, "non-finite", false, false},
		{"negative infinity", math.Inf(-1), 10, 5, true, model.StatusUnknown, "non-finite", false, false},
		{"zero", 0, 10, 5, true, model.StatusCritical, "depleted", true, true},
		{"negative", -1, 0, 0, false, model.StatusCritical, "depleted", false, false},
		{"below critical", 4, 10, 5, true, model.StatusCritical, "critical threshold", true, true},
		{"equal critical", 5, 10, 5, true, model.StatusCritical, "critical threshold", true, true},
		{"above critical below warn", 6, 10, 5, true, model.StatusWarn, "warning threshold", true, true},
		{"equal warn", 10, 10, 5, true, model.StatusOK, "", true, true},
		{"above warn", 11, 10, 5, true, model.StatusOK, "", true, true},
		{"critical disabled", 4, 10, 5, false, model.StatusWarn, "warning threshold", true, false},
		{"warn disabled", 6, 0, 5, true, model.StatusOK, "", false, true},
		{"both disabled", 1, 0, 0, false, model.StatusOK, "", false, false},
		{"explicit zero critical", 1, -1, 0, true, model.StatusOK, "", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, message, warn, crit := EvaluateNumericThreshold("fixture", tt.amount, tt.warn, tt.crit, tt.hasCrit)
			if status != tt.want {
				t.Errorf("status = %q, want %q", status, tt.want)
			}
			if tt.message == "" {
				if message != "" {
					t.Errorf("message = %q, want empty", message)
				}
			} else if !strings.Contains(message, "fixture") || !strings.Contains(message, tt.message) {
				t.Errorf("message = %q, want fixture and %q", message, tt.message)
			}
			for _, threshold := range []struct {
				name    string
				got     *float64
				enabled bool
				value   float64
			}{
				{"warning", warn, tt.wantWarn, tt.warn},
				{"critical", crit, tt.wantCrit, tt.crit},
			} {
				if !threshold.enabled {
					if threshold.got != nil {
						t.Errorf("%s threshold = %v, want nil", threshold.name, *threshold.got)
					}
				} else if threshold.got == nil {
					t.Errorf("%s threshold is nil, want %v", threshold.name, threshold.value)
				} else if *threshold.got != threshold.value {
					t.Errorf("%s threshold = %v, want %v", threshold.name, *threshold.got, threshold.value)
				}
			}
		})
	}
}

func TestStatusSeverity(t *testing.T) {
	tests := []struct {
		status model.StatusLevel
		want   int
	}{
		{model.StatusOK, 0},
		{model.StatusUnverified, 0},
		{model.StatusUnknown, 1},
		{model.StatusWarn, 2},
		{model.StatusCritical, 3},
	}
	for _, tt := range tests {
		if got := StatusSeverity(tt.status); got != tt.want {
			t.Errorf("StatusSeverity(%q) = %d, want %d", tt.status, got, tt.want)
		}
	}
}

// The embedded Provider supplies unused methods without accessing credentials.
type registryFixture struct {
	Provider
	id string
}

func (p *registryFixture) ID() string { return p.id }

func TestProviderRegistry(t *testing.T) {
	registryLock.Lock()
	savedRegistry, savedOrder := registry, order
	registry, order = make(map[string]Provider), nil
	registryLock.Unlock()
	t.Cleanup(func() {
		registryLock.Lock()
		defer registryLock.Unlock()
		registry, order = savedRegistry, savedOrder
	})

	first := &registryFixture{id: "fixture-first"}
	second := &registryFixture{id: "fixture-second"}
	replacement := &registryFixture{id: first.id}
	if got, ok := Get(first.id); ok || got != nil {
		t.Fatalf("Get missing = (%v, %v), want (nil, false)", got, ok)
	}
	if got := GetAll(); len(got) != 0 {
		t.Fatalf("empty registry returned %d providers", len(got))
	}
	Register(first)
	Register(second)
	if got, ok := Get(first.id); !ok || got != first {
		t.Fatalf("Get first = (%v, %v), want first provider", got, ok)
	}
	Register(replacement)
	if got, ok := Get(first.id); !ok || got != replacement {
		t.Errorf("Get existing = (%v, %v), want replacement", got, ok)
	}
	got := GetAll()
	if len(got) != 2 || got[0] != replacement || got[1] != second {
		t.Fatalf("GetAll = %v, want replacement then second without duplicates", got)
	}
}
