package translator

import "regexp"

// Rule represents a pre-compiled error pattern and its human-readable diagnostic remediation.
type Rule struct {
	ID          string         `json:"id"`
	Provider    string         `json:"provider"`
	PatternRaw  string         `json:"pattern"`
	Pattern     *regexp.Regexp `json:"-"`
	Hints       []string       `json:"-"` // Optional lowercase ASCII substrings checked via SIMD before regex execution
	Title       string         `json:"title"`
	Explanation string         `json:"explanation"`
	Action      string         `json:"action"`
}
