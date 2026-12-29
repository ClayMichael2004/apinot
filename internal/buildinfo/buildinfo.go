package buildinfo

import (
	"strings"
	"sync"
)

// DefaultVersion is the fallback version used when no release tag was injected at build time.
const DefaultVersion = "0.1.0-dev"

var (
	mu      sync.RWMutex
	version = DefaultVersion
)

func normalizeVersion(v string) string {
	trimmed := strings.TrimSpace(v)
	trimmed = strings.TrimPrefix(trimmed, "v")
	if trimmed == "" {
		return DefaultVersion
	}
	return trimmed
}

// SetVersion updates the active build version used for outbound User-Agent headers.
// A leading "v" is stripped and an empty value falls back to DefaultVersion.
func SetVersion(v string) {
	mu.Lock()
	version = normalizeVersion(v)
	mu.Unlock()
}

// Version returns the active normalized build version.
func Version() string {
	mu.RLock()
	v := version
	mu.RUnlock()
	return v
}

// CLIUserAgent returns the outbound HTTP User-Agent header for apinot provider checks.
func CLIUserAgent() string {
	return "apinot-CLI/" + Version()
}

// AlertUserAgent returns the outbound HTTP User-Agent header for apinot webhook alerts.
func AlertUserAgent() string {
	return "apinot-AlertEngine/" + Version()
}
