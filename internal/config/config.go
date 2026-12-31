package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

var inlineQuerySecretRe = regexp.MustCompile(`(?i)\b(api_?key|access_token|auth_token|token|secret|password)=([^\s&"'<>]+)`)

// BoolPtr returns a pointer to the given bool value.
func BoolPtr(v bool) *bool {
	return &v
}

// ProviderConfig defines user configuration and thresholds for a provider.
type ProviderConfig struct {
	Enabled           *bool              `yaml:"enabled,omitempty"`
	Environment       string             `yaml:"environment,omitempty"`
	MinBalanceKES     float64            `yaml:"min_balance_kes,omitempty"`
	MinBalanceUSD     float64            `yaml:"min_balance_usd,omitempty"`
	MinUnits          int                `yaml:"min_units,omitempty"`
	MinCredits        int                `yaml:"min_credits,omitempty"`
	WarnBelow         map[string]float64 `yaml:"warn_below,omitempty"`
	CriticalBelow     map[string]float64 `yaml:"critical_below,omitempty"`
	APIKeyEnv         string             `yaml:"api_key_env,omitempty"`
	UsernameEnv       string             `yaml:"username_env,omitempty"`
	TokenEnv          string             `yaml:"token_env,omitempty"`
	SecretKeyEnv      string             `yaml:"secret_key_env,omitempty"`
	AccountSIDEnv     string             `yaml:"account_sid_env,omitempty"`
	AuthTokenEnv      string             `yaml:"auth_token_env,omitempty"`
	ConsumerKeyEnv    string             `yaml:"consumer_key_env,omitempty"`
	ConsumerSecretEnv string             `yaml:"consumer_secret_env,omitempty"`
}

// IsEnabled returns true unless Enabled is explicitly set to false.
func (p ProviderConfig) IsEnabled() bool {
	return p.Enabled == nil || *p.Enabled
}

// ResolveCurrencyThresholds determines the warning and critical thresholds for a currency wallet.
func (p ProviderConfig) ResolveCurrencyThresholds(currency string, defaultWarn float64) (warn float64, crit float64, hasCrit bool) {
	curr := strings.ToUpper(strings.TrimSpace(currency))

	for k, v := range p.WarnBelow {
		if strings.ToUpper(strings.TrimSpace(k)) == curr && v > 0 {
			warn = v
			break
		}
	}
	if warn <= 0 {
		if curr == "USD" && p.MinBalanceUSD > 0 {
			warn = p.MinBalanceUSD
		} else if (curr == "KES" || curr == "") && p.MinBalanceKES > 0 {
			warn = p.MinBalanceKES
		} else {
			warn = defaultWarn
		}
	}

	for k, v := range p.CriticalBelow {
		if strings.ToUpper(strings.TrimSpace(k)) == curr && v >= 0 {
			return warn, v, true
		}
	}
	return warn, 0, false
}

// WebhookConfig defines webhook URL and triggers.
type WebhookConfig struct {
	URL        string            `yaml:"url,omitempty"`  // Legacy single webhook field
	URLs       map[string]string `yaml:"urls,omitempty"` // Named multiple webhooks (e.g. "discord", "slack")
	OnWarning  *bool             `yaml:"on_warning,omitempty"`
	OnCritical *bool             `yaml:"on_critical,omitempty"`
}

// AlertConfig defines alerting settings.
type AlertConfig struct {
	Webhook WebhookConfig `yaml:"webhook,omitempty"`
}

// CheckConfig defines a named multi-account or environment check under `checks:`.
type CheckConfig struct {
	Name              string             `yaml:"name"`
	Provider          string             `yaml:"provider"`
	Enabled           *bool              `yaml:"enabled,omitempty"`
	Tags              []string           `yaml:"tags,omitempty"`
	Environment       string             `yaml:"environment,omitempty"`
	MinBalanceKES     float64            `yaml:"min_balance_kes,omitempty"`
	MinBalanceUSD     float64            `yaml:"min_balance_usd,omitempty"`
	MinUnits          int                `yaml:"min_units,omitempty"`
	MinCredits        int                `yaml:"min_credits,omitempty"`
	WarnBelow         map[string]float64 `yaml:"warn_below,omitempty"`
	CriticalBelow     map[string]float64 `yaml:"critical_below,omitempty"`
	APIKeyEnv         string             `yaml:"api_key_env,omitempty"`
	UsernameEnv       string             `yaml:"username_env,omitempty"`
	TokenEnv          string             `yaml:"token_env,omitempty"`
	SecretKeyEnv      string             `yaml:"secret_key_env,omitempty"`
	AccountSIDEnv     string             `yaml:"account_sid_env,omitempty"`
	AuthTokenEnv      string             `yaml:"auth_token_env,omitempty"`
	ConsumerKeyEnv    string             `yaml:"consumer_key_env,omitempty"`
	ConsumerSecretEnv string             `yaml:"consumer_secret_env,omitempty"`
}

// IsEnabled returns true unless explicitly set to false.
func (c CheckConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// HasTag returns true if the check contains at least one tag from requested.
func (c CheckConfig) HasTag(requested map[string]bool) bool {
	for _, t := range c.Tags {
		if requested[strings.ToLower(strings.TrimSpace(t))] {
			return true
		}
	}
	return false
}

// ToProviderConfig converts a named CheckConfig into a ProviderConfig for adapter execution.
func (c CheckConfig) ToProviderConfig() ProviderConfig {
	return ProviderConfig{
		Enabled:           BoolPtr(c.IsEnabled()),
		Environment:       c.Environment,
		MinBalanceKES:     c.MinBalanceKES,
		MinBalanceUSD:     c.MinBalanceUSD,
		MinUnits:          c.MinUnits,
		MinCredits:        c.MinCredits,
		WarnBelow:         c.WarnBelow,
		CriticalBelow:     c.CriticalBelow,
		APIKeyEnv:         c.APIKeyEnv,
		UsernameEnv:       c.UsernameEnv,
		TokenEnv:          c.TokenEnv,
		SecretKeyEnv:      c.SecretKeyEnv,
		AccountSIDEnv:     c.AccountSIDEnv,
		AuthTokenEnv:      c.AuthTokenEnv,
		ConsumerKeyEnv:    c.ConsumerKeyEnv,
		ConsumerSecretEnv: c.ConsumerSecretEnv,
	}
}

// Config represents the full .apinot.yaml schema.
type Config struct {
	Version           int                       `yaml:"version"`
	Providers         map[string]ProviderConfig `yaml:"providers"`
	Checks            []CheckConfig             `yaml:"checks,omitempty"`
	Alerts            AlertConfig               `yaml:"alerts,omitempty"`
	ExplicitProviders map[string]bool           `yaml:"-"`
}

// SecretResolver safely resolves secret keys from config, host env, or .env files.
type SecretResolver struct {
	envMap map[string]string
	mu     sync.RWMutex
	seen   map[string]struct{}
}

// NewSecretResolver creates a resolver scanning .env in the given dir or current working dir.
func NewSecretResolver(dir string) *SecretResolver {
	r, err := NewSecretResolverWithOptions(dir, "", false)
	if err != nil || r == nil {
		return &SecretResolver{
			envMap: make(map[string]string),
			seen:   make(map[string]struct{}),
		}
	}
	return r
}

// NewSecretResolverWithOptions creates a resolver supporting explicit --env-file or --no-dotenv (host env only).
func NewSecretResolverWithOptions(dir, envFile string, noDotenv bool) (*SecretResolver, error) {
	envMap := make(map[string]string)

	if !noDotenv {
		explicit := strings.TrimSpace(envFile) != ""
		targetFile := filepath.Join(dir, ".env")
		if explicit {
			targetFile = strings.TrimSpace(envFile)
		}

		loaded, err := godotenv.Read(targetFile)
		if err != nil {
			if explicit || !os.IsNotExist(err) {
				return nil, fmt.Errorf("failed to read env file %s: %w", targetFile, err)
			}
		} else {
			for k, v := range loaded {
				envMap[k] = strings.TrimSpace(v)
			}
		}
	}

	return &SecretResolver{
		envMap: envMap,
		seen:   make(map[string]struct{}),
	}, nil
}

func (r *SecretResolver) recordSecret(val string) {
	if len(val) < 6 {
		return
	}
	r.mu.Lock()
	if r.seen == nil {
		r.seen = make(map[string]struct{})
	}
	r.seen[val] = struct{}{}
	r.mu.Unlock()
}

// ResolvedSecrets returns all non-empty secret values resolved during this run.
func (r *SecretResolver) ResolvedSecrets() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	secrets := make([]string, 0, len(r.seen))
	for s := range r.seen {
		secrets = append(secrets, s)
	}
	return secrets
}

// Get resolves a key by checking host env first, then loaded .env map.
// The resolved value is recorded as a secret so ScrubSecrets can mask it
// wherever it might be echoed back in output.
func (r *SecretResolver) Get(key string) string {
	return r.get(key, true)
}

// GetNonSecret resolves a key like Get but does not record the value as a
// secret. Use it for plain configuration values (an environment name, a
// base URL) that diagnostics deliberately quote: recording them would make
// ScrubSecrets redact the very value an error message asks the user to fix.
func (r *SecretResolver) GetNonSecret(key string) string {
	return r.get(key, false)
}

func (r *SecretResolver) get(key string, record bool) string {
	if r == nil || strings.TrimSpace(key) == "" {
		return ""
	}
	if val := os.Getenv(key); strings.TrimSpace(val) != "" {
		clean := strings.TrimSpace(val)
		if record {
			r.recordSecret(clean)
		}
		return clean
	}
	clean := r.envMap[key]
	if clean != "" && record {
		r.recordSecret(clean)
	}
	return clean
}

func decodeStrictYAML(data []byte, out interface{}) error {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	// Reject any further document instead of silently ignoring it: config
	// after a "---" separator would otherwise never take effect, and a
	// later save that rewrites the file would drop it entirely. Empty
	// trailing documents (comments only) are harmless and allowed.
	for {
		var extra interface{}
		err := dec.Decode(&extra)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if extra != nil {
			return fmt.Errorf("config must contain a single YAML document (found an extra document after '---')")
		}
	}
}

// ResolveFirst returns the first non-empty value among a list of candidate aliases.
func (r *SecretResolver) ResolveFirst(aliases ...string) (string, string) {
	for _, alias := range aliases {
		if val := r.Get(alias); val != "" {
			return val, alias
		}
	}
	return "", ""
}

// ResolveFirstNonSecret is ResolveFirst for plain configuration values that
// must not be recorded as secrets (see GetNonSecret).
func (r *SecretResolver) ResolveFirstNonSecret(aliases ...string) (string, string) {
	for _, alias := range aliases {
		if val := r.GetNonSecret(alias); val != "" {
			return val, alias
		}
	}
	return "", ""
}

// ResolveWithOverride strictly resolves the configured overrideEnv when provided (preventing silent
// cross-account fallbacks), or falls back to default aliases when overrideEnv is empty.
func (r *SecretResolver) ResolveWithOverride(overrideEnv string, aliases ...string) (string, string) {
	if clean := strings.TrimSpace(overrideEnv); clean != "" {
		return r.Get(clean), clean
	}
	return r.ResolveFirst(aliases...)
}

func mergeProviderConfig(base, ov ProviderConfig) ProviderConfig {
	if ov.Enabled != nil {
		val := *ov.Enabled
		base.Enabled = &val
	}
	if ov.Environment != "" {
		base.Environment = ov.Environment
	}
	if ov.MinBalanceKES > 0 {
		base.MinBalanceKES = ov.MinBalanceKES
	}
	if ov.MinBalanceUSD > 0 {
		base.MinBalanceUSD = ov.MinBalanceUSD
	}
	if ov.MinUnits > 0 {
		base.MinUnits = ov.MinUnits
	}
	if ov.MinCredits > 0 {
		base.MinCredits = ov.MinCredits
	}
	if len(ov.WarnBelow) > 0 {
		base.WarnBelow = mergeThresholdMap(base.WarnBelow, ov.WarnBelow)
	}
	if len(ov.CriticalBelow) > 0 {
		base.CriticalBelow = mergeThresholdMap(base.CriticalBelow, ov.CriticalBelow)
	}
	if ov.APIKeyEnv != "" {
		base.APIKeyEnv = ov.APIKeyEnv
	}
	if ov.UsernameEnv != "" {
		base.UsernameEnv = ov.UsernameEnv
	}
	if ov.TokenEnv != "" {
		base.TokenEnv = ov.TokenEnv
	}
	if ov.SecretKeyEnv != "" {
		base.SecretKeyEnv = ov.SecretKeyEnv
	}
	if ov.AccountSIDEnv != "" {
		base.AccountSIDEnv = ov.AccountSIDEnv
	}
	if ov.AuthTokenEnv != "" {
		base.AuthTokenEnv = ov.AuthTokenEnv
	}
	if ov.ConsumerKeyEnv != "" {
		base.ConsumerKeyEnv = ov.ConsumerKeyEnv
	}
	if ov.ConsumerSecretEnv != "" {
		base.ConsumerSecretEnv = ov.ConsumerSecretEnv
	}
	return base
}

func mergeWebhookConfig(dst *WebhookConfig, src WebhookConfig) {
	if src.URL != "" {
		dst.URL = src.URL
	}
	if len(src.URLs) > 0 {
		if dst.URLs == nil {
			dst.URLs = make(map[string]string, len(src.URLs))
		}
		for k, v := range src.URLs {
			dst.URLs[k] = v
		}
	}
	if src.OnWarning != nil {
		val := *src.OnWarning
		dst.OnWarning = &val
	}
	if src.OnCritical != nil {
		val := *src.OnCritical
		dst.OnCritical = &val
	}
}

// LoadLocalConfigFile reads only <dir>/.apinot.yaml (without defaults or global layers).
func LoadLocalConfigFile(dir string) (*Config, error) {
	targetPath := filepath.Join(dir, ".apinot.yaml")
	data, err := os.ReadFile(targetPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var cfg Config
	if err := decodeStrictYAML(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", targetPath, err)
	}
	return &cfg, nil
}

// LoadConfig merges built-in defaults -> global thresholds -> local .apinot.yaml overrides.
func LoadConfig(dir string) (*Config, error) {
	return LoadConfigFromPath(dir, "")
}

// LoadConfigFromPath merges built-in defaults -> global thresholds -> explicit configPath or <dir>/.apinot.yaml.
func LoadConfigFromPath(dir, configPath string) (*Config, error) {
	merged := DefaultConfig()
	if merged.ExplicitProviders == nil {
		merged.ExplicitProviders = make(map[string]bool)
	}

	// Layer 2: Global user thresholds & alerts (~/.config/apinot/config.yaml)
	globalCfg, err := LoadGlobalConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to load global config %s: %w", GetGlobalConfigPath(), err)
	}
	if globalCfg != nil {
		seenGlobal := make(map[string]string, len(globalCfg.Providers))
		for _, rawID := range sortedProviderKeys(globalCfg.Providers) {
			gp := globalCfg.Providers[rawID]
			id := NormalizeProviderID(rawID)
			if !IsValidProviderID(id) {
				return nil, fmt.Errorf("global config providers.%s: unknown provider", rawID)
			}
			if prevRaw, dup := seenGlobal[id]; dup {
				return nil, fmt.Errorf("global config providers.%s: duplicate provider entry %q (conflicts with %q, both normalize to %q)", rawID, rawID, prevRaw, id)
			}
			seenGlobal[id] = rawID
			merged.Providers[id] = mergeProviderConfig(merged.Providers[id], gp)
		}
		mergeWebhookConfig(&merged.Alerts.Webhook, globalCfg.Alerts.Webhook)
	}

	// Layer 3: Explicit --config or project-local .apinot.yaml
	explicit := strings.TrimSpace(configPath) != ""
	targetPath := filepath.Join(dir, ".apinot.yaml")
	if explicit {
		targetPath = strings.TrimSpace(configPath)
	}
	if _, err := os.Stat(targetPath); os.IsNotExist(err) {
		if explicit {
			return nil, fmt.Errorf("config file not found: %s", targetPath)
		}
		return merged, nil
	}

	data, err := os.ReadFile(targetPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", targetPath, err)
	}

	var localCfg Config
	if err := decodeStrictYAML(data, &localCfg); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", targetPath, err)
	}

	if localCfg.Version > 0 {
		merged.Version = localCfg.Version
	}

	seenLocal := make(map[string]string, len(localCfg.Providers))
	for _, rawID := range sortedProviderKeys(localCfg.Providers) {
		lp := localCfg.Providers[rawID]
		id := NormalizeProviderID(rawID)
		if !IsValidProviderID(id) {
			return nil, fmt.Errorf("providers.%s: unknown provider", rawID)
		}
		if prevRaw, dup := seenLocal[id]; dup {
			return nil, fmt.Errorf("providers.%s: duplicate provider entry %q (conflicts with %q, both normalize to %q)", rawID, rawID, prevRaw, id)
		}
		seenLocal[id] = rawID
		base := merged.Providers[id]
		merged.Providers[id] = mergeProviderConfig(base, lp)
		if lp.Enabled != nil && *lp.Enabled {
			merged.ExplicitProviders[id] = true
		}
	}

	mergeWebhookConfig(&merged.Alerts.Webhook, localCfg.Alerts.Webhook)

	if len(localCfg.Checks) > 0 {
		seenNames := make(map[string]bool, len(localCfg.Checks))
		for i, chk := range localCfg.Checks {
			cleanName := strings.TrimSpace(chk.Name)
			if cleanName == "" {
				return nil, fmt.Errorf("checks[%d]: 'name' is required", i)
			}
			lowerName := strings.ToLower(cleanName)
			if seenNames[lowerName] {
				return nil, fmt.Errorf("checks[%d]: duplicate check name %q", i, cleanName)
			}
			seenNames[lowerName] = true

			normProv := NormalizeProviderID(chk.Provider)
			if !IsValidProviderID(normProv) {
				return nil, fmt.Errorf("checks[%d] (%s): unknown provider %q", i, cleanName, chk.Provider)
			}
			chk.Name = cleanName
			chk.Provider = normProv
			if len(chk.WarnBelow) > 0 {
				chk.WarnBelow = mergeThresholdMap(nil, chk.WarnBelow)
			}
			if len(chk.CriticalBelow) > 0 {
				chk.CriticalBelow = mergeThresholdMap(nil, chk.CriticalBelow)
			}
			merged.Checks = append(merged.Checks, chk)
		}
	}

	return merged, nil
}

func mergeThresholdMap(dst, src map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(dst)+len(src))
	for k, v := range dst {
		out[strings.ToUpper(strings.TrimSpace(k))] = v
	}
	for k, v := range src {
		out[strings.ToUpper(strings.TrimSpace(k))] = v
	}
	return out
}

// DefaultConfig returns reasonable defaults when no .apinot.yaml is present.
func DefaultConfig() *Config {
	return &Config{
		Version: 1,
		Providers: map[string]ProviderConfig{
			"africas_talking": {MinBalanceKES: 500.0},
			"mobilesasa":      {MinUnits: 300},
			"paystack":        {MinBalanceKES: 5000.0},
			"twilio":          {MinBalanceUSD: 5.0},
			"brevo":           {MinCredits: 500},
			"flutterwave":     {MinBalanceKES: 5000.0},
			"termii":          {MinBalanceKES: 1000.0},
			"wasiliana":       {},
			"daraja":          {},
			"openai":          {},
			"gemini":          {},
			"resend":          {},
		},
	}
}

// GetGlobalConfigPath returns the path to ~/.config/apinot/config.yaml.
func GetGlobalConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "apinot", "config.yaml")
}

// LoadGlobalConfig reads the user's global configuration file.
func LoadGlobalConfig() (*Config, error) {
	path := GetGlobalConfigPath()
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var cfg Config
	if err := decodeStrictYAML(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// WriteFileAtomic writes content safely via a temp file in the destination directory,
// enforces exact permissions (fixing any weaker pre-existing file mode), syncs, and renames.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	dirPerm := os.FileMode(0700)
	if perm&0077 != 0 {
		dirPerm = 0755
	}
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".apinot-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temporary file: %w", err)
	}
	tmpPath := tmp.Name()
	cleaned := false
	defer func() {
		if !cleaned {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleaned = true
	return nil
}

// ResolvedWebhook represents a destination webhook with its identifier and origin.
type ResolvedWebhook struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Source string `json:"source"`
}

func isLoopbackHost(host string) bool {
	clean := strings.ToLower(strings.TrimSpace(host))
	if clean == "localhost" {
		return true
	}
	if ip := net.ParseIP(clean); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func isBlockedWebhookHost(host string) bool {
	clean := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if clean == "metadata.google.internal" || clean == "metadata" {
		return true
	}
	if ip := net.ParseIP(clean); ip != nil {
		return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
	}
	return false
}

// ValidateWebhookURL ensures webhook URLs use HTTPS (or HTTP only on localhost/loopback)
// and rejects cloud metadata / link-local endpoints. Errors never echo the
// raw URL: webhook providers embed secret tokens in the path/query, and
// callers print these errors next to a redacted URL.
func ValidateWebhookURL(raw string) error {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return fmt.Errorf("webhook URL cannot be empty")
	}
	u, err := url.ParseRequestURI(clean)
	if err != nil {
		// The parse error embeds the full URL, so sanitize it instead of wrapping.
		return fmt.Errorf("invalid webhook URL: %s", SanitizeWebhookError(err))
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("webhook URL must contain a valid host")
	}
	if isBlockedWebhookHost(host) {
		return fmt.Errorf("webhook URL host %q is blocked (link-local/metadata endpoint)", host)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		if !isLoopbackHost(host) {
			// Scheme + host only: the path/query/userinfo may carry the secret token.
			return fmt.Errorf("non-localhost webhook URL must use https:// (got %q)", u.Scheme+"://"+u.Host)
		}
		return nil
	default:
		return fmt.Errorf("webhook URL must use https (or http for localhost); got %q", u.Scheme)
	}
}

// SaveGlobalWebhook writes a webhook URL to ~/.config/apinot/config.yaml atomically with 0600 permissions.
func SaveGlobalWebhook(name, webhookURL string) error {
	if err := ValidateWebhookURL(webhookURL); err != nil {
		return err
	}

	path := GetGlobalConfigPath()
	if path == "" {
		return fmt.Errorf("unable to determine user home directory")
	}

	cfg, err := LoadGlobalConfig()
	if err != nil {
		return fmt.Errorf("existing global config %s is invalid (%w); fix or clear it before updating", path, err)
	}
	if cfg == nil {
		cfg = &Config{
			Version:   1,
			Providers: make(map[string]ProviderConfig),
		}
	}
	if cfg.Version == 0 {
		cfg.Version = 1
	}
	if cfg.Providers == nil {
		cfg.Providers = make(map[string]ProviderConfig)
	}

	cleanURL := strings.TrimSpace(webhookURL)
	cleanName := strings.ToLower(strings.TrimSpace(name))
	if cleanName == "" {
		u, _ := url.Parse(cleanURL)
		lowerHost := ""
		if u != nil {
			lowerHost = strings.ToLower(u.Hostname())
		}
		if lowerHost == "discord.com" || strings.HasSuffix(lowerHost, ".discord.com") || lowerHost == "discordapp.com" || strings.HasSuffix(lowerHost, ".discordapp.com") {
			cleanName = "discord"
		} else if lowerHost == "slack.com" || strings.HasSuffix(lowerHost, ".slack.com") {
			cleanName = "slack"
		} else {
			cleanName = "default"
		}
	}

	if cfg.Alerts.Webhook.URLs == nil {
		cfg.Alerts.Webhook.URLs = make(map[string]string)
	}

	// Migrate any legacy single URL before clearing it so named deletions never resurrect old URLs.
	if legacy := strings.TrimSpace(cfg.Alerts.Webhook.URL); legacy != "" {
		alreadyPresent := false
		for _, existing := range cfg.Alerts.Webhook.URLs {
			if strings.TrimSpace(existing) == legacy {
				alreadyPresent = true
				break
			}
		}
		if !alreadyPresent {
			cfg.Alerts.Webhook.URLs["default"] = legacy
		}
		cfg.Alerts.Webhook.URL = ""
	}

	cfg.Alerts.Webhook.URLs[cleanName] = cleanURL
	if cfg.Alerts.Webhook.OnWarning == nil {
		cfg.Alerts.Webhook.OnWarning = BoolPtr(true)
	}
	if cfg.Alerts.Webhook.OnCritical == nil {
		cfg.Alerts.Webhook.OnCritical = BoolPtr(true)
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}

	header := "# apinot Global Configuration\n# Saved automatically by apinot\n\n"
	return WriteFileAtomic(path, append([]byte(header), data...), 0600)
}

// DeleteGlobalWebhook removes a specific named webhook from global config.
func DeleteGlobalWebhook(name string) (bool, error) {
	path := GetGlobalConfigPath()
	if path == "" {
		return false, fmt.Errorf("unable to determine user home directory")
	}

	cfg, err := LoadGlobalConfig()
	if err != nil || cfg == nil {
		return false, err
	}

	cleanName := strings.ToLower(strings.TrimSpace(name))
	deleted := false
	var deletedURL string

	if cfg.Alerts.Webhook.URLs != nil {
		if existing, exists := cfg.Alerts.Webhook.URLs[cleanName]; exists {
			deletedURL = strings.TrimSpace(existing)
			delete(cfg.Alerts.Webhook.URLs, cleanName)
			deleted = true
		}
	}

	if legacy := strings.TrimSpace(cfg.Alerts.Webhook.URL); legacy != "" {
		if cleanName == "default" || (deletedURL != "" && legacy == deletedURL) {
			cfg.Alerts.Webhook.URL = ""
			deleted = true
		}
	}

	if !deleted {
		return false, nil
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return false, err
	}

	header := "# apinot Global Configuration\n# Saved automatically by apinot\n\n"
	return true, WriteFileAtomic(path, append([]byte(header), data...), 0600)
}

// ClearGlobalWebhooks removes all configured webhooks.
func ClearGlobalWebhooks() error {
	path := GetGlobalConfigPath()
	if path == "" {
		return fmt.Errorf("unable to determine user home directory")
	}

	cfg, err := LoadGlobalConfig()
	if err != nil {
		return err
	}
	if cfg == nil {
		return nil
	}

	cfg.Alerts.Webhook.URL = ""
	cfg.Alerts.Webhook.URLs = make(map[string]string)

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	header := "# apinot Global Configuration\n# Saved automatically by apinot\n\n"
	return WriteFileAtomic(path, append([]byte(header), data...), 0600)
}

// ResolveWebhooks returns all active webhooks across CLI flags, local env, and global config in deterministic order.
func ResolveWebhooks(flagVal string, localCfg *Config, resolver *SecretResolver) []ResolvedWebhook {
	seenURLs := make(map[string]bool)
	var result []ResolvedWebhook

	add := func(name, urlStr, source string) {
		clean := strings.TrimSpace(urlStr)
		if clean == "" || seenURLs[clean] {
			return
		}
		seenURLs[clean] = true
		result = append(result, ResolvedWebhook{
			Name:   name,
			URL:    clean,
			Source: source,
		})
	}

	addSortedMap := func(m map[string]string, source string) {
		if len(m) == 0 {
			return
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(k, m[k], source)
		}
	}

	// 1. CLI flag
	if clean := strings.TrimSpace(flagVal); clean != "" {
		add("cli", clean, "CLI flag (--webhook)")
	}

	// 2. Local .env
	if resolver != nil {
		if envVal := resolver.Get("APINOT_WEBHOOK_URL"); envVal != "" {
			add("env", envVal, ".env (APINOT_WEBHOOK_URL)")
		}
	}

	// 3. Local .apinot.yaml (and merged global webhooks if localCfg came from LoadConfig)
	if localCfg != nil {
		if localCfg.Alerts.Webhook.URL != "" {
			add("local", localCfg.Alerts.Webhook.URL, "config")
		}
		addSortedMap(localCfg.Alerts.Webhook.URLs, "config")
	}

	// 4. Global config (~/.config/apinot/config.yaml) for direct callers passing nil/unmerged localCfg
	if globalCfg, err := LoadGlobalConfig(); err == nil && globalCfg != nil {
		addSortedMap(globalCfg.Alerts.Webhook.URLs, "global config")
		if globalCfg.Alerts.Webhook.URL != "" {
			add("global", globalCfg.Alerts.Webhook.URL, "global config")
		}
	}

	return result
}

// BalanceProviderOrder lists balance-capable providers in display order.
var BalanceProviderOrder = []string{
	"africas_talking",
	"mobilesasa",
	"paystack",
	"flutterwave",
	"termii",
	"twilio",
	"brevo",
}

// NormalizeProviderID maps common provider aliases to canonical provider IDs.
func NormalizeProviderID(raw string) string {
	clean := strings.ToLower(strings.TrimSpace(raw))
	clean = strings.ReplaceAll(clean, "-", "_")
	switch clean {
	case "at", "africastalking", "africas_talking", "africa_talking", "africas":
		return "africas_talking"
	case "mbs", "mobilesasa", "mobile_sasa":
		return "mobilesasa"
	case "flw", "flutterwave":
		return "flutterwave"
	case "paystack":
		return "paystack"
	case "termii":
		return "termii"
	case "twilio":
		return "twilio"
	case "brevo", "sendinblue", "sib":
		return "brevo"
	case "daraja", "mpesa", "m_pesa":
		return "daraja"
	case "wasiliana":
		return "wasiliana"
	case "openai":
		return "openai"
	case "gemini", "google", "google_gemini", "google_ai":
		return "gemini"
	case "resend":
		return "resend"
	default:
		return clean
	}
}

// IsValidProviderID returns true for built-in apinot provider IDs (and test_* fixtures).
func IsValidProviderID(id string) bool {
	switch NormalizeProviderID(id) {
	case "africas_talking", "mobilesasa", "paystack", "flutterwave", "termii", "twilio", "brevo", "daraja", "wasiliana", "openai", "gemini", "resend":
		return true
	default:
		return strings.HasPrefix(id, "test_")
	}
}

func sortedProviderKeys(m map[string]ProviderConfig) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// canonicalizeProviderKey folds any alias keys for id (e.g. "at") into the
// canonical key, so threshold writes never leave two entries for one provider.
// The canonical entry wins on conflicting fields.
func canonicalizeProviderKey(cfg *Config, id string) {
	if cfg == nil || len(cfg.Providers) == 0 {
		return
	}
	var aliasKeys []string
	for rawID := range cfg.Providers {
		if rawID != id && NormalizeProviderID(rawID) == id {
			aliasKeys = append(aliasKeys, rawID)
		}
	}
	if len(aliasKeys) == 0 {
		return
	}
	sort.Strings(aliasKeys)
	merged := ProviderConfig{}
	for _, rawID := range aliasKeys {
		merged = mergeProviderConfig(merged, cfg.Providers[rawID])
		delete(cfg.Providers, rawID)
	}
	if canonical, ok := cfg.Providers[id]; ok {
		merged = mergeProviderConfig(merged, canonical)
	}
	cfg.Providers[id] = merged
}

// ApplyThreshold validates and sets a custom threshold for a provider on cfg.
func ApplyThreshold(cfg *Config, providerName string, value float64, currency string) (string, error) {
	if cfg == nil {
		return "", fmt.Errorf("config cannot be nil")
	}
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
		return "", fmt.Errorf("threshold value must be a finite number greater than 0 (got %v)", value)
	}

	id := NormalizeProviderID(providerName)
	curr := strings.ToUpper(strings.TrimSpace(currency))

	if cfg.Providers == nil {
		cfg.Providers = make(map[string]ProviderConfig)
	}
	switch id {
	case "africas_talking", "paystack", "flutterwave", "termii", "twilio", "mobilesasa", "brevo":
		canonicalizeProviderKey(cfg, id)
	}
	pCfg := cfg.Providers[id]

	switch id {
	case "africas_talking", "paystack", "flutterwave", "termii":
		switch curr {
		case "":
			pCfg.MinBalanceKES = value
		case "USD":
			pCfg.MinBalanceUSD = value
		case "KES":
			pCfg.MinBalanceKES = value
		default:
			if pCfg.WarnBelow == nil {
				pCfg.WarnBelow = make(map[string]float64)
			}
			pCfg.WarnBelow[curr] = value
		}
	case "twilio":
		if curr == "" || curr == "USD" {
			pCfg.MinBalanceUSD = value
		} else {
			if pCfg.WarnBelow == nil {
				pCfg.WarnBelow = make(map[string]float64)
			}
			pCfg.WarnBelow[curr] = value
		}
	case "mobilesasa":
		if curr == "KES" {
			pCfg.MinBalanceKES = value
		} else {
			pCfg.MinUnits = int(value)
			if pCfg.MinUnits <= 0 {
				return "", fmt.Errorf("mobilesasa unit threshold must be at least 1")
			}
		}
	case "brevo":
		pCfg.MinCredits = int(value)
		if pCfg.MinCredits <= 0 {
			return "", fmt.Errorf("brevo credit threshold must be at least 1")
		}
	case "daraja", "wasiliana", "openai", "gemini", "resend":
		return "", fmt.Errorf("provider %q is a health probe and does not have a balance threshold", id)
	default:
		return "", fmt.Errorf("unknown provider %q (supported balance providers: africas_talking, mobilesasa, paystack, flutterwave, termii, twilio, brevo)", providerName)
	}

	cfg.Providers[id] = pCfg
	return id, nil
}

// ParseThresholdArg parses a CLI threshold override like "at=2000", "twilio=10", or "paystack:ngn=50000".
func ParseThresholdArg(cfg *Config, spec string) (string, error) {
	parts := strings.SplitN(spec, "=", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid threshold %q (expected format: <provider>=<value>, e.g. at=2000)", spec)
	}

	provPart := strings.TrimSpace(parts[0])
	valPart := strings.TrimSpace(parts[1])

	currency := ""
	if sub := strings.SplitN(provPart, ":", 2); len(sub) == 2 {
		provPart = strings.TrimSpace(sub[0])
		currency = strings.TrimSpace(sub[1])
	}

	val, err := strconv.ParseFloat(valPart, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return "", fmt.Errorf("invalid finite numeric threshold %q", valPart)
	}

	return ApplyThreshold(cfg, provPart, val, currency)
}

func isProviderConfigEmpty(p ProviderConfig) bool {
	return p.Enabled == nil &&
		p.Environment == "" &&
		p.MinBalanceKES == 0 &&
		p.MinBalanceUSD == 0 &&
		p.MinUnits == 0 &&
		p.MinCredits == 0 &&
		len(p.WarnBelow) == 0 &&
		len(p.CriticalBelow) == 0 &&
		p.APIKeyEnv == "" &&
		p.UsernameEnv == "" &&
		p.TokenEnv == "" &&
		p.SecretKeyEnv == "" &&
		p.AccountSIDEnv == "" &&
		p.AuthTokenEnv == "" &&
		p.ConsumerKeyEnv == "" &&
		p.ConsumerSecretEnv == ""
}

// SaveGlobalThreshold persists a custom provider threshold to ~/.config/apinot/config.yaml.
func SaveGlobalThreshold(providerName string, value float64, currency string) (string, error) {
	path := GetGlobalConfigPath()
	if path == "" {
		return "", fmt.Errorf("unable to determine user home directory")
	}

	cfg, err := LoadGlobalConfig()
	if err != nil {
		return "", fmt.Errorf("existing global config %s is invalid (%w); fix or clear it before updating", path, err)
	}
	if cfg == nil {
		cfg = &Config{Version: 1, Providers: make(map[string]ProviderConfig)}
	}
	if cfg.Version == 0 {
		cfg.Version = 1
	}

	id, err := ApplyThreshold(cfg, providerName, value, currency)
	if err != nil {
		return "", err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("failed to encode config: %w", err)
	}
	header := "# apinot Global Configuration\n# Saved automatically by apinot\n\n"
	return id, WriteFileAtomic(path, append([]byte(header), data...), 0600)
}

// DeleteGlobalThreshold removes a custom provider threshold so it falls back to the built-in default.
func DeleteGlobalThreshold(providerName string) (string, bool, error) {
	path := GetGlobalConfigPath()
	if path == "" {
		return "", false, fmt.Errorf("unable to determine user home directory")
	}

	cfg, err := LoadGlobalConfig()
	if err != nil || cfg == nil || cfg.Providers == nil {
		return NormalizeProviderID(providerName), false, err
	}

	id := NormalizeProviderID(providerName)
	canonicalizeProviderKey(cfg, id)
	pCfg, exists := cfg.Providers[id]
	if !exists || (pCfg.MinBalanceKES == 0 && pCfg.MinBalanceUSD == 0 && pCfg.MinUnits == 0 && pCfg.MinCredits == 0 && len(pCfg.WarnBelow) == 0 && len(pCfg.CriticalBelow) == 0) {
		return id, false, nil
	}

	pCfg.MinBalanceKES = 0
	pCfg.MinBalanceUSD = 0
	pCfg.MinUnits = 0
	pCfg.MinCredits = 0
	pCfg.WarnBelow = nil
	pCfg.CriticalBelow = nil
	if isProviderConfigEmpty(pCfg) {
		delete(cfg.Providers, id)
	} else {
		cfg.Providers[id] = pCfg
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return id, false, err
	}
	header := "# apinot Global Configuration\n# Saved automatically by apinot\n\n"
	return id, true, WriteFileAtomic(path, append([]byte(header), data...), 0600)
}

// SaveLocalThreshold writes a custom provider threshold into <dir>/.apinot.yaml without enabling unrelated providers.
func SaveLocalThreshold(dir, providerName string, value float64, currency string) (string, error) {
	configPath := filepath.Join(dir, ".apinot.yaml")
	var cfg *Config
	if data, err := os.ReadFile(configPath); err == nil {
		var parsed Config
		if err := decodeStrictYAML(data, &parsed); err != nil {
			return "", fmt.Errorf("failed to parse %s: %w", configPath, err)
		}
		cfg = &parsed
	} else if os.IsNotExist(err) {
		cfg = &Config{Version: 1, Providers: make(map[string]ProviderConfig)}
	} else {
		return "", err
	}
	if cfg.Version == 0 {
		cfg.Version = 1
	}

	id, err := ApplyThreshold(cfg, providerName, value, currency)
	if err != nil {
		return "", err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("failed to encode config: %w", err)
	}
	header := "# apinot Configuration File\n\n"
	return id, WriteFileAtomic(configPath, append([]byte(header), data...), 0600)
}

// DeleteLocalThreshold resets a provider's threshold in <dir>/.apinot.yaml back to default/global.
func DeleteLocalThreshold(dir, providerName string) (string, bool, error) {
	configPath := filepath.Join(dir, ".apinot.yaml")
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return NormalizeProviderID(providerName), false, nil
		}
		return "", false, err
	}

	var cfg Config
	if err := decodeStrictYAML(data, &cfg); err != nil {
		return "", false, err
	}

	id := NormalizeProviderID(providerName)
	canonicalizeProviderKey(&cfg, id)
	pCfg, exists := cfg.Providers[id]
	if !exists || (pCfg.MinBalanceKES == 0 && pCfg.MinBalanceUSD == 0 && pCfg.MinUnits == 0 && pCfg.MinCredits == 0 && len(pCfg.WarnBelow) == 0 && len(pCfg.CriticalBelow) == 0) {
		return id, false, nil
	}

	pCfg.MinBalanceKES = 0
	pCfg.MinBalanceUSD = 0
	pCfg.MinUnits = 0
	pCfg.MinCredits = 0
	pCfg.WarnBelow = nil
	pCfg.CriticalBelow = nil
	if isProviderConfigEmpty(pCfg) {
		delete(cfg.Providers, id)
	} else {
		cfg.Providers[id] = pCfg
	}

	out, err := yaml.Marshal(&cfg)
	if err != nil {
		return id, false, err
	}
	header := "# apinot Configuration File\n\n"
	return id, true, WriteFileAtomic(configPath, append([]byte(header), out...), 0600)
}

// ClearGlobalThresholds resets all custom global thresholds while keeping saved webhooks intact.
func ClearGlobalThresholds() error {
	path := GetGlobalConfigPath()
	if path == "" {
		return fmt.Errorf("unable to determine user home directory")
	}
	cfg, err := LoadGlobalConfig()
	if err != nil {
		return err
	}
	if cfg == nil {
		return nil
	}
	cfg.Providers = make(map[string]ProviderConfig)
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	header := "# apinot Global Configuration\n# Saved automatically by apinot\n\n"
	return WriteFileAtomic(path, append([]byte(header), data...), 0600)
}

func hasThresholdOverride(p ProviderConfig) bool {
	return p.MinBalanceKES > 0 || p.MinBalanceUSD > 0 || p.MinUnits > 0 || p.MinCredits > 0 || len(p.WarnBelow) > 0 || len(p.CriticalBelow) > 0
}

// FormatThresholdWithSource formats the effective threshold and returns its provenance tag
// ("custom (local)", "custom (global)", or "default").
func FormatThresholdWithSource(id string, effective ProviderConfig, globalCfg, localCfg *Config) (string, string) {
	source := "default"
	if globalCfg != nil {
		if gp, ok := globalCfg.Providers[id]; ok && hasThresholdOverride(gp) {
			source = "custom (global)"
		}
	}
	if localCfg != nil {
		for rawID, lp := range localCfg.Providers {
			if NormalizeProviderID(rawID) == id && hasThresholdOverride(lp) {
				source = "custom (local)"
				break
			}
		}
	}

	formatted, _ := FormatThreshold(id, effective, globalCfg)
	return formatted, source
}

// FormatThreshold formats the effective threshold for display along with whether it is customized globally.
func FormatThreshold(id string, effective ProviderConfig, globalCfg *Config) (string, bool) {
	isCustom := false
	if globalCfg != nil {
		if gp, ok := globalCfg.Providers[id]; ok && hasThresholdOverride(gp) {
			isCustom = true
		}
	}

	var extra []string
	if len(effective.WarnBelow) > 0 {
		keys := make([]string, 0, len(effective.WarnBelow))
		for k := range effective.WarnBelow {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			extra = append(extra, fmt.Sprintf("%s %.2f", strings.ToUpper(k), effective.WarnBelow[k]))
		}
	}

	baseStr := "N/A"
	switch id {
	case "africas_talking", "paystack", "flutterwave":
		if effective.MinBalanceUSD > 0 {
			baseStr = fmt.Sprintf("KES %.2f / USD %.2f", effective.MinBalanceKES, effective.MinBalanceUSD)
		} else {
			baseStr = fmt.Sprintf("KES %.2f", effective.MinBalanceKES)
		}
	case "termii":
		if effective.MinBalanceUSD > 0 {
			baseStr = fmt.Sprintf("%.2f (NGN/KES) / USD %.2f", effective.MinBalanceKES, effective.MinBalanceUSD)
		} else {
			baseStr = fmt.Sprintf("%.2f (NGN/KES)", effective.MinBalanceKES)
		}
	case "twilio":
		baseStr = fmt.Sprintf("USD %.2f", effective.MinBalanceUSD)
	case "mobilesasa":
		if effective.MinBalanceKES > 0 {
			baseStr = fmt.Sprintf("%d SMS units / KES %.2f", effective.MinUnits, effective.MinBalanceKES)
		} else {
			baseStr = fmt.Sprintf("%d SMS units", effective.MinUnits)
		}
	case "brevo":
		baseStr = fmt.Sprintf("%d email credits", effective.MinCredits)
	default:
		return "N/A", false
	}

	if len(extra) > 0 {
		baseStr += " / " + strings.Join(extra, " / ")
	}
	return baseStr, isCustom
}

// Redact safely masks a secret string in a UTF-8 safe manner so it can be logged without leakage.
func Redact(secret string) string {
	clean := strings.TrimSpace(secret)
	runes := []rune(clean)
	if len(runes) == 0 {
		return "(empty)"
	}
	if len(runes) <= 6 {
		return "***"
	}
	return fmt.Sprintf("%s...%s", string(runes[:3]), string(runes[len(runes)-3:]))
}

// ScrubSecrets masks resolved API keys (including URL query/path-escaped variants) in output strings.
func ScrubSecrets(text string, secrets []string) string {
	if text == "" || len(secrets) == 0 {
		return text
	}
	candidates := make([]string, 0, len(secrets)*3)
	for _, s := range secrets {
		if len(s) < 6 {
			continue
		}
		candidates = append(candidates, s)
		if qe := url.QueryEscape(s); qe != s && len(qe) >= 6 {
			candidates = append(candidates, qe)
		}
		if pe := url.PathEscape(s); pe != s && pe != url.QueryEscape(s) && len(pe) >= 6 {
			candidates = append(candidates, pe)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		return len(candidates[i]) > len(candidates[j])
	})
	out := text
	for _, c := range candidates {
		if strings.Contains(out, c) {
			out = strings.ReplaceAll(out, c, "[REDACTED]")
		}
	}
	return out
}

// SanitizeError removes sensitive URL query parameters, userinfo, Twilio account SIDs, and webhook tokens from errors.
func SanitizeError(err error) string {
	if err == nil {
		return ""
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		safeURL := sanitizeURLString(urlErr.URL, false)
		innerErr := ""
		if urlErr.Err != nil {
			innerErr = inlineQuerySecretRe.ReplaceAllString(urlErr.Err.Error(), "$1=***")
		}
		return fmt.Sprintf("%s %q: %s", urlErr.Op, safeURL, innerErr)
	}
	return inlineQuerySecretRe.ReplaceAllString(err.Error(), "$1=***")
}

// SanitizeWebhookError removes the entire URL path and query string from webhook errors,
// because webhook providers embed secret tokens directly in URL paths.
func SanitizeWebhookError(err error) string {
	if err == nil {
		return ""
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		safeURL := sanitizeURLString(urlErr.URL, true)
		innerErr := ""
		if urlErr.Err != nil {
			innerErr = inlineQuerySecretRe.ReplaceAllString(urlErr.Err.Error(), "$1=***")
		}
		return fmt.Sprintf("%s %q: %s", urlErr.Op, safeURL, innerErr)
	}
	return inlineQuerySecretRe.ReplaceAllString(err.Error(), "$1=***")
}

func sanitizeURLString(raw string, redactPath bool) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "[REDACTED_URL]"
	}
	u.User = nil
	if u.RawQuery != "" {
		q := u.Query()
		for k := range q {
			q.Set(k, "***")
		}
		u.RawQuery = q.Encode()
	}
	if redactPath && u.Path != "" && u.Path != "/" {
		u.Path = "/***"
		u.RawPath = ""
		return u.String()
	}
	lowerHost := strings.ToLower(u.Hostname())
	if (strings.Contains(lowerHost, "discord.com") || strings.Contains(lowerHost, "discordapp.com")) && strings.Contains(u.Path, "/api/webhooks/") {
		u.Path = "/api/webhooks/***"
	} else if strings.Contains(lowerHost, "slack.com") && strings.Contains(u.Path, "/services/") {
		u.Path = "/services/***"
	} else if idx := strings.Index(u.Path, "/Accounts/"); idx >= 0 {
		rest := u.Path[idx+len("/Accounts/"):]
		if slash := strings.Index(rest, "/"); slash >= 0 {
			u.Path = u.Path[:idx] + "/Accounts/***" + rest[slash:]
		} else {
			u.Path = u.Path[:idx] + "/Accounts/***"
		}
		u.RawPath = ""
	}
	return u.String()
}
