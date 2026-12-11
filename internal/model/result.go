package model

import (
	"encoding/json"
	"time"
)

// StatusLevel represents the health status of a provider check.
type StatusLevel string

const (
	StatusOK         StatusLevel = "OK"
	StatusWarn       StatusLevel = "WARN"
	StatusCritical   StatusLevel = "CRITICAL"
	StatusUnknown    StatusLevel = "UNKNOWN"
	StatusUnverified StatusLevel = "UNVERIFIED"
)

// ProviderMode differentiates between exact balance tracking and health probes.
type ProviderMode string

const (
	ModeBalance ProviderMode = "BALANCE"
	ModeProbe   ProviderMode = "PROBE"
)

// BalanceMetric provides machine-readable numeric balance and threshold values.
type BalanceMetric struct {
	Amount        float64  `json:"amount"`
	Currency      string   `json:"currency,omitempty"`
	Unit          string   `json:"unit,omitempty"`
	WarnBelow     *float64 `json:"warn_below,omitempty"`
	CriticalBelow *float64 `json:"critical_below,omitempty"`
}

// ProviderResult holds the normalized output of any provider check.
type ProviderResult struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Mode       ProviderMode    `json:"mode"`
	Category   string          `json:"category"`
	Status     StatusLevel     `json:"status"`
	Value      string          `json:"value"`
	Balances   []BalanceMetric `json:"balances,omitempty"`
	Details    string          `json:"details,omitempty"`
	Latency    time.Duration   `json:"-"`
	Timestamp  time.Time       `json:"timestamp"`
	Error      string          `json:"error,omitempty"`
	Suggestion string          `json:"suggestion,omitempty"`
}

// MarshalJSON provides clean JSON serialization (converting latency to ms).
func (r ProviderResult) MarshalJSON() ([]byte, error) {
	type Alias ProviderResult
	return json.Marshal(&struct {
		Alias
		LatencyMs int64 `json:"latency_ms"`
	}{
		Alias:     Alias(r),
		LatencyMs: r.Latency.Milliseconds(),
	})
}
