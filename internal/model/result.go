package model

import (
	"encoding/json"
	"time"
)

// StatusLevel represents the health status of a provider check.
type StatusLevel string

const (
	StatusOK       StatusLevel = "OK"
	StatusWarn     StatusLevel = "WARN"
	StatusCritical StatusLevel = "CRITICAL"
	StatusUnknown  StatusLevel = "UNKNOWN"
)

// ProviderMode differentiates between exact balance tracking and health probes.
type ProviderMode string

const (
	ModeBalance ProviderMode = "BALANCE"
	ModeProbe   ProviderMode = "PROBE"
)

// ProviderResult holds the normalized output of any provider check.
type ProviderResult struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Mode      ProviderMode  `json:"mode"`
	Category  string        `json:"category"`
	Status    StatusLevel   `json:"status"`
	Value     string        `json:"value"`
	Details   string        `json:"details,omitempty"`
	Latency   time.Duration `json:"latency"`
	Timestamp time.Time     `json:"timestamp"`
	Error     string        `json:"error,omitempty"`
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
