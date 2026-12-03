package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

// ProviderConfig defines user configuration and thresholds for a provider.
type ProviderConfig struct {
	Enabled           bool               `yaml:"enabled"`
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
		} else if curr != "USD" && p.MinBalanceKES > 0 {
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
		Enabled:           c.IsEnabled(),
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
	r, _ := NewSecretResolverWithOptions(dir, "", false)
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
func (r *SecretResolver) Get(key string) string {
	if strings.TrimSpace(key) == "" {
		return ""
	}
	if val := os.Getenv(key); strings.TrimSpace(val) != "" {
		clean := strings.TrimSpace(val)
		r.recordSecret(clean)
		return clean
	}
	clean := r.envMap[key]
	if clean != "" {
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
	return nil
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

// ResolveWithOverride checks an explicit env variable override first before falling back to aliases.
func (r *SecretResolver) ResolveWithOverride(overrideEnv string, aliases ...string) (string, string) {
	if clean := strings.TrimSpace(overrideEnv); clean != "" {
		if val := r.Get(clean); val != "" {
			return val, clean
		}
	}
	return r.ResolveFirst(aliases...)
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

	// Layer 2: Global user thresholds (~/.config/apinot/config.yaml)
	if globalCfg, err := LoadGlobalConfig(); err == nil && globalCfg != nil {
		for id, gp := range globalCfg.Providers {
			base := merged.Providers[id]
			if gp.MinBalanceKES > 0 {
				base.MinBalanceKES = gp.MinBalanceKES
			}
			if gp.MinBalanceUSD > 0 {
				base.MinBalanceUSD = gp.MinBalanceUSD
			}
			if gp.MinUnits > 0 {
				base.MinUnits = gp.MinUnits
			}
			if gp.MinCredits > 0 {
				base.MinCredits = gp.MinCredits
			}
			if len(gp.WarnBelow) > 0 {
				base.WarnBelow = mergeThresholdMap(base.WarnBelow, gp.WarnBelow)
			}
			if len(gp.CriticalBelow) > 0 {
				base.CriticalBelow = mergeThresholdMap(base.CriticalBelow, gp.CriticalBelow)
			}
			merged.Providers[id] = base
		}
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

	for id, lp := range localCfg.Providers {
		base, exists := merged.Providers[id]
		if !exists {
			base = ProviderConfig{}
		}
		base.Enabled = lp.Enabled
		if lp.Enabled {
			merged.ExplicitProviders[id] = true
		}
		if lp.Environment != "" {
			base.Environment = lp.Environment
		}
		if lp.MinBalanceKES > 0 {
			base.MinBalanceKES = lp.MinBalanceKES
		}
		if lp.MinBalanceUSD > 0 {
			base.MinBalanceUSD = lp.MinBalanceUSD
		}
		if lp.MinUnits > 0 {
			base.MinUnits = lp.MinUnits
		}
		if lp.MinCredits > 0 {
			base.MinCredits = lp.MinCredits
		}
		if len(lp.WarnBelow) > 0 {
			base.WarnBelow = mergeThresholdMap(base.WarnBelow, lp.WarnBelow)
		}
		if len(lp.CriticalBelow) > 0 {
			base.CriticalBelow = mergeThresholdMap(base.CriticalBelow, lp.CriticalBelow)
		}
		if lp.APIKeyEnv != "" {
			base.APIKeyEnv = lp.APIKeyEnv
		}
		if lp.UsernameEnv != "" {
			base.UsernameEnv = lp.UsernameEnv
		}
		if lp.TokenEnv != "" {
			base.TokenEnv = lp.TokenEnv
		}
		if lp.SecretKeyEnv != "" {
			base.SecretKeyEnv = lp.SecretKeyEnv
		}
		if lp.AccountSIDEnv != "" {
			base.AccountSIDEnv = lp.AccountSIDEnv
		}
		if lp.AuthTokenEnv != "" {
			base.AuthTokenEnv = lp.AuthTokenEnv
		}
		if lp.ConsumerKeyEnv != "" {
			base.ConsumerKeyEnv = lp.ConsumerKeyEnv
		}
		if lp.ConsumerSecretEnv != "" {
			base.ConsumerSecretEnv = lp.ConsumerSecretEnv
		}
		merged.Providers[id] = base
	}

	if localCfg.Alerts.Webhook.URL != "" || len(localCfg.Alerts.Webhook.URLs) > 0 || localCfg.Alerts.Webhook.OnWarning != nil || localCfg.Alerts.Webhook.OnCritical != nil {
		merged.Alerts = localCfg.Alerts
	}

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
			"africas_talking": {Enabled: true, MinBalanceKES: 500.0},
			"mobilesasa":      {Enabled: true, MinUnits: 300},
			"paystack":        {Enabled: true, MinBalanceKES: 5000.0},
			"twilio":          {Enabled: true, MinBalanceUSD: 5.0},
			"brevo":           {Enabled: true, MinCredits: 500},
			"flutterwave":     {Enabled: true, MinBalanceKES: 5000.0},
			"termii":          {Enabled: true, MinBalanceKES: 1000.0},
			"wasiliana":       {Enabled: true},
			"daraja":          {Enabled: true, Environment: "sandbox"},
			"openai":          {Enabled: true},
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

// ResolvedWebhook represents a destination webhook with its identifier and origin.
type ResolvedWebhook struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Source string `json:"source"`
}

// ValidateWebhookURL ensures a webhook URL uses HTTP/HTTPS and has a non-empty host.
func ValidateWebhookURL(raw string) error {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return fmt.Errorf("webhook URL cannot be empty")
	}
	u, err := url.ParseRequestURI(clean)
	if err != nil {
		return fmt.Errorf("invalid webhook URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("webhook URL must use http or https scheme (got %q)", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("webhook URL must contain a valid host")
	}
	return nil
}

// SaveGlobalWebhook writes a webhook URL to ~/.config/apinot/config.yaml with 0600 permissions.
func SaveGlobalWebhook(name, webhookURL string) error {
	if err := ValidateWebhookURL(webhookURL); err != nil {
		return err
	}

	path := GetGlobalConfigPath()
	if path == "" {
		return fmt.Errorf("unable to determine user home directory")
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create config directory %s: %w", dir, err)
	}

	cfg, _ := LoadGlobalConfig()
	if cfg == nil {
		cfg = &Config{
			Version:   1,
			Providers: make(map[string]ProviderConfig),
		}
	}
	if cfg.Providers == nil {
		cfg.Providers = make(map[string]ProviderConfig)
	}

	cleanURL := strings.TrimSpace(webhookURL)
	cleanName := strings.ToLower(strings.TrimSpace(name))
	if cleanName == "" {
		if strings.Contains(strings.ToLower(cleanURL), "discord.com") {
			cleanName = "discord"
		} else if strings.Contains(strings.ToLower(cleanURL), "slack.com") {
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
	boolTrue := true
	cfg.Alerts.Webhook.OnWarning = &boolTrue
	cfg.Alerts.Webhook.OnCritical = &boolTrue

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}

	header := "# APINot Global Configuration\n# Saved automatically by APINot\n\n"
	full := append([]byte(header), data...)
	return os.WriteFile(path, full, 0600)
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
		if cleanName == "default" || (deletedURL != "" && legacy == deletedURL) || len(cfg.Alerts.Webhook.URLs) == 0 {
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

	header := "# APINot Global Configuration\n# Saved automatically by APINot\n\n"
	full := append([]byte(header), data...)
	return true, os.WriteFile(path, full, 0600)
}

// ClearGlobalWebhooks removes all configured webhooks.
func ClearGlobalWebhooks() error {
	path := GetGlobalConfigPath()
	if path == "" {
		return fmt.Errorf("unable to determine user home directory")
	}

	cfg, err := LoadGlobalConfig()
	if err != nil || cfg == nil {
		return nil
	}

	cfg.Alerts.Webhook.URL = ""
	cfg.Alerts.Webhook.URLs = make(map[string]string)

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	header := "# APINot Global Configuration\n# Saved automatically by APINot\n\n"
	full := append([]byte(header), data...)
	return os.WriteFile(path, full, 0600)
}

// ResolveWebhooks returns all active webhooks across CLI flags, local env, and global config.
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

	// 3. Local .apinot.yaml
	if localCfg != nil {
		if localCfg.Alerts.Webhook.URL != "" {
			add("local", localCfg.Alerts.Webhook.URL, "local .apinot.yaml")
		}
		for k, v := range localCfg.Alerts.Webhook.URLs {
			add(k, v, "local .apinot.yaml")
		}
	}

	// 4. Global config (~/.config/apinot/config.yaml)
	if globalCfg, _ := LoadGlobalConfig(); globalCfg != nil {
		for k, v := range globalCfg.Alerts.Webhook.URLs {
			add(k, v, "global config")
		}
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
	default:
		return clean
	}
}

// IsValidProviderID returns true for built-in APINot provider IDs (and test_* fixtures).
func IsValidProviderID(id string) bool {
	switch NormalizeProviderID(id) {
	case "africas_talking", "mobilesasa", "paystack", "flutterwave", "termii", "twilio", "brevo", "daraja", "wasiliana", "openai":
		return true
	default:
		return strings.HasPrefix(id, "test_")
	}
}

// ApplyThreshold validates and sets a custom threshold for a provider on cfg.
func ApplyThreshold(cfg *Config, providerName string, value float64, currency string) (string, error) {
	if cfg == nil {
		return "", fmt.Errorf("config cannot be nil")
	}
	if value <= 0 {
		return "", fmt.Errorf("threshold value must be greater than 0 (got %.2f)", value)
	}

	id := NormalizeProviderID(providerName)
	curr := strings.ToUpper(strings.TrimSpace(currency))

	if cfg.Providers == nil {
		cfg.Providers = make(map[string]ProviderConfig)
	}
	pCfg, exists := cfg.Providers[id]
	if !exists {
		pCfg = ProviderConfig{Enabled: true}
	}

	switch id {
	case "africas_talking", "paystack", "flutterwave", "termii":
		if curr == "USD" {
			pCfg.MinBalanceUSD = value
		} else {
			pCfg.MinBalanceKES = value
		}
	case "twilio":
		pCfg.MinBalanceUSD = value
	case "mobilesasa":
		pCfg.MinUnits = int(value)
		if pCfg.MinUnits <= 0 {
			return "", fmt.Errorf("mobilesasa unit threshold must be at least 1")
		}
	case "brevo":
		pCfg.MinCredits = int(value)
		if pCfg.MinCredits <= 0 {
			return "", fmt.Errorf("brevo credit threshold must be at least 1")
		}
	case "daraja", "wasiliana", "openai":
		return "", fmt.Errorf("provider %q is a health probe and does not have a balance threshold", id)
	default:
		return "", fmt.Errorf("unknown provider %q (supported balance providers: africas_talking, mobilesasa, paystack, flutterwave, termii, twilio, brevo)", providerName)
	}

	cfg.Providers[id] = pCfg
	return id, nil
}

// ParseThresholdArg parses a CLI threshold override like "at=2000", "twilio=10", or "at:usd=15".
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
	if err != nil {
		return "", fmt.Errorf("invalid numeric threshold %q: %w", valPart, err)
	}

	return ApplyThreshold(cfg, provPart, val, currency)
}

// SaveGlobalThreshold persists a custom provider threshold to ~/.config/apinot/config.yaml.
func SaveGlobalThreshold(providerName string, value float64, currency string) (string, error) {
	path := GetGlobalConfigPath()
	if path == "" {
		return "", fmt.Errorf("unable to determine user home directory")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", fmt.Errorf("failed to create config directory: %w", err)
	}

	cfg, _ := LoadGlobalConfig()
	if cfg == nil {
		cfg = &Config{Version: 1, Providers: make(map[string]ProviderConfig)}
	}

	id, err := ApplyThreshold(cfg, providerName, value, currency)
	if err != nil {
		return "", err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("failed to encode config: %w", err)
	}
	header := "# APINot Global Configuration\n# Saved automatically by APINot\n\n"
	return id, os.WriteFile(path, append([]byte(header), data...), 0600)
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
	pCfg, exists := cfg.Providers[id]
	if !exists || (pCfg.MinBalanceKES == 0 && pCfg.MinBalanceUSD == 0 && pCfg.MinUnits == 0 && pCfg.MinCredits == 0) {
		return id, false, nil
	}

	pCfg.MinBalanceKES = 0
	pCfg.MinBalanceUSD = 0
	pCfg.MinUnits = 0
	pCfg.MinCredits = 0
	if !pCfg.Enabled && pCfg.Environment == "" && pCfg.APIKeyEnv == "" && pCfg.TokenEnv == "" && pCfg.SecretKeyEnv == "" {
		delete(cfg.Providers, id)
	} else {
		cfg.Providers[id] = pCfg
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return id, false, err
	}
	header := "# APINot Global Configuration\n# Saved automatically by APINot\n\n"
	return id, true, os.WriteFile(path, append([]byte(header), data...), 0600)
}

// SaveLocalThreshold writes a custom provider threshold into <dir>/.apinot.yaml.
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
		cfg = DefaultConfig()
	} else {
		return "", err
	}

	id, err := ApplyThreshold(cfg, providerName, value, currency)
	if err != nil {
		return "", err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("failed to encode config: %w", err)
	}
	header := "# APINot Configuration File\n\n"
	return id, os.WriteFile(configPath, append([]byte(header), data...), 0644)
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
	pCfg, exists := cfg.Providers[id]
	if !exists || (pCfg.MinBalanceKES == 0 && pCfg.MinBalanceUSD == 0 && pCfg.MinUnits == 0 && pCfg.MinCredits == 0) {
		return id, false, nil
	}

	pCfg.MinBalanceKES = 0
	pCfg.MinBalanceUSD = 0
	pCfg.MinUnits = 0
	pCfg.MinCredits = 0
	cfg.Providers[id] = pCfg

	out, err := yaml.Marshal(&cfg)
	if err != nil {
		return id, false, err
	}
	header := "# APINot Configuration File\n\n"
	return id, true, os.WriteFile(configPath, append([]byte(header), out...), 0644)
}

// ClearGlobalThresholds resets all custom global thresholds while keeping saved webhooks intact.
func ClearGlobalThresholds() error {
	path := GetGlobalConfigPath()
	if path == "" {
		return fmt.Errorf("unable to determine user home directory")
	}
	cfg, err := LoadGlobalConfig()
	if err != nil || cfg == nil {
		return nil
	}
	cfg.Providers = make(map[string]ProviderConfig)
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	header := "# APINot Global Configuration\n# Saved automatically by APINot\n\n"
	return os.WriteFile(path, append([]byte(header), data...), 0600)
}

// FormatThreshold formats the effective threshold for display along with whether it is customized.
func FormatThreshold(id string, effective ProviderConfig, globalCfg *Config) (string, bool) {
	isCustom := false
	if globalCfg != nil {
		if gp, ok := globalCfg.Providers[id]; ok {
			if gp.MinBalanceKES > 0 || gp.MinBalanceUSD > 0 || gp.MinUnits > 0 || gp.MinCredits > 0 {
				isCustom = true
			}
		}
	}

	switch id {
	case "africas_talking", "paystack", "flutterwave":
		if effective.MinBalanceUSD > 0 {
			return fmt.Sprintf("KES %.2f / USD %.2f", effective.MinBalanceKES, effective.MinBalanceUSD), isCustom
		}
		return fmt.Sprintf("KES %.2f", effective.MinBalanceKES), isCustom
	case "termii":
		if effective.MinBalanceUSD > 0 {
			return fmt.Sprintf("%.2f (NGN/KES) / USD %.2f", effective.MinBalanceKES, effective.MinBalanceUSD), isCustom
		}
		return fmt.Sprintf("%.2f (NGN/KES)", effective.MinBalanceKES), isCustom
	case "twilio":
		return fmt.Sprintf("USD %.2f", effective.MinBalanceUSD), isCustom
	case "mobilesasa":
		return fmt.Sprintf("%d SMS units", effective.MinUnits), isCustom
	case "brevo":
		return fmt.Sprintf("%d email credits", effective.MinCredits), isCustom
	default:
		return "N/A", false
	}
}

// Redact safely masks a secret string so it can be logged without risk of leakage.
func Redact(secret string) string {
	clean := strings.TrimSpace(secret)
	if len(clean) == 0 {
		return "(empty)"
	}
	if len(clean) <= 6 {
		return "***"
	}
	prefix := clean[:3]
	suffix := clean[len(clean)-3:]
	return fmt.Sprintf("%s...%s", prefix, suffix)
}

// ScrubSecrets masks any resolved API keys or sensitive values present in error or detail text.
func ScrubSecrets(text string, secrets []string) string {
	if text == "" || len(secrets) == 0 {
		return text
	}
	sorted := make([]string, len(secrets))
	copy(sorted, secrets)
	sort.Slice(sorted, func(i, j int) bool {
		return len(sorted[i]) > len(sorted[j])
	})
	out := text
	for _, s := range sorted {
		if len(s) >= 6 && strings.Contains(out, s) {
			out = strings.ReplaceAll(out, s, "[REDACTED]")
		}
	}
	return out
}

// SanitizeError removes sensitive URL query parameters, userinfo, and webhook tokens from errors.
func SanitizeError(err error) string {
	if err == nil {
		return ""
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		safeURL := sanitizeURLString(urlErr.URL, false)
		return fmt.Sprintf("%s %q: %v", urlErr.Op, safeURL, urlErr.Err)
	}
	return err.Error()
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
		return fmt.Sprintf("%s %q: %v", urlErr.Op, safeURL, urlErr.Err)
	}
	return err.Error()
}

func sanitizeURLString(raw string, redactPath bool) string {
	u, err := url.Parse(raw)
	if err != nil {
		return Redact(raw)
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
	lowerHost := strings.ToLower(u.Host)
	if strings.Contains(lowerHost, "discord.com") && strings.Contains(u.Path, "/api/webhooks/") {
		u.Path = "/api/webhooks/***"
	} else if strings.Contains(lowerHost, "hooks.slack.com") && strings.Contains(u.Path, "/services/") {
		u.Path = "/services/***"
	}
	return u.String()
}
