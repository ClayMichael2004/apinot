package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

// ProviderConfig defines user configuration and thresholds for a provider.
type ProviderConfig struct {
	Enabled       bool              `yaml:"enabled"`
	Environment   string            `yaml:"environment,omitempty"`
	MinBalanceKES float64           `yaml:"min_balance_kes,omitempty"`
	MinBalanceUSD float64           `yaml:"min_balance_usd,omitempty"`
	MinUnits      int               `yaml:"min_units,omitempty"`
	MinCredits    int               `yaml:"min_credits,omitempty"`
	CustomKeys    map[string]string `yaml:"keys,omitempty"`
}

// WebhookConfig defines webhook URL and triggers.
type WebhookConfig struct {
	URL        string            `yaml:"url,omitempty"`  // Single webhook support
	URLs       map[string]string `yaml:"urls,omitempty"` // Named multiple webhooks (e.g. "discord", "slack")
	OnWarning  bool              `yaml:"on_warning,omitempty"`
	OnCritical bool              `yaml:"on_critical,omitempty"`
}

// AlertConfig defines alerting settings.
type AlertConfig struct {
	Webhook WebhookConfig `yaml:"webhook,omitempty"`
}

// Config represents the full .apipulse.yaml schema.
type Config struct {
	Version   int                       `yaml:"version"`
	Providers map[string]ProviderConfig `yaml:"providers"`
	Alerts    AlertConfig               `yaml:"alerts,omitempty"`
}

// SecretResolver safely resolves secret keys from config, host env, or .env files.
type SecretResolver struct {
	envMap map[string]string
}

// NewSecretResolver creates a resolver scanning .env in the given dir or current working dir.
func NewSecretResolver(dir string) *SecretResolver {
	envMap := make(map[string]string)

	targetFile := filepath.Join(dir, ".env")
	if loaded, err := godotenv.Read(targetFile); err == nil {
		for k, v := range loaded {
			envMap[k] = strings.TrimSpace(v)
		}
	}

	return &SecretResolver{envMap: envMap}
}

// Get resolves a key by checking host env first, then loaded .env map.
func (r *SecretResolver) Get(key string) string {
	if val := os.Getenv(key); strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return r.envMap[key]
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

// LoadConfig loads an optional .apipulse.yaml config file, or creates defaults.
func LoadConfig(dir string) (*Config, error) {
	configPath := filepath.Join(dir, ".apipulse.yaml")
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		// Return standard defaults if file does not exist
		return DefaultConfig(), nil
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", configPath, err)
	}

	return &cfg, nil
}

// DefaultConfig returns reasonable defaults when no .apipulse.yaml is present.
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

// GetGlobalConfigPath returns the path to ~/.config/apipulse/config.yaml
func GetGlobalConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "apipulse", "config.yaml")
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
	if err := yaml.Unmarshal(data, &cfg); err != nil {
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

// SaveGlobalWebhook writes a webhook URL to ~/.config/apipulse/config.yaml.
// If name is empty, it defaults to "default".
func SaveGlobalWebhook(name, webhookURL string) error {
	path := GetGlobalConfigPath()
	if path == "" {
		return fmt.Errorf("unable to determine user home directory")
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory %s: %w", dir, err)
	}

	cfg, _ := LoadGlobalConfig()
	if cfg == nil {
		cfg = DefaultConfig()
	}

	cleanURL := strings.TrimSpace(webhookURL)
	cleanName := strings.ToLower(strings.TrimSpace(name))
	if cleanName == "" {
		// Infer name if possible
		if strings.Contains(cleanURL, "discord.com") {
			cleanName = "discord"
		} else if strings.Contains(cleanURL, "slack.com") {
			cleanName = "slack"
		} else {
			cleanName = "default"
		}
	}

	if cfg.Alerts.Webhook.URLs == nil {
		cfg.Alerts.Webhook.URLs = make(map[string]string)
	}
	cfg.Alerts.Webhook.URLs[cleanName] = cleanURL
	cfg.Alerts.Webhook.URL = cleanURL // Keep legacy field populated
	cfg.Alerts.Webhook.OnWarning = true
	cfg.Alerts.Webhook.OnCritical = true

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}

	header := "# APIPulse Global Configuration\n# Saved automatically by APIPulse\n\n"
	full := append([]byte(header), data...)
	return os.WriteFile(path, full, 0644)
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

	if cfg.Alerts.Webhook.URLs != nil {
		if _, exists := cfg.Alerts.Webhook.URLs[cleanName]; exists {
			delete(cfg.Alerts.Webhook.URLs, cleanName)
			deleted = true
		}
	}

	if cleanName == "default" || cfg.Alerts.Webhook.URL != "" {
		if cleanName == "default" || (len(cfg.Alerts.Webhook.URLs) == 0) {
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

	header := "# APIPulse Global Configuration\n# Saved automatically by APIPulse\n\n"
	full := append([]byte(header), data...)
	return true, os.WriteFile(path, full, 0644)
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

	header := "# APIPulse Global Configuration\n# Saved automatically by APIPulse\n\n"
	full := append([]byte(header), data...)
	return os.WriteFile(path, full, 0644)
}

// ResolveWebhooks returns all active webhooks across CLI flags, local env, and global config.
func ResolveWebhooks(flagVal string, localCfg *Config, resolver *SecretResolver) []ResolvedWebhook {
	seenURLs := make(map[string]bool)
	var result []ResolvedWebhook

	add := func(name, url, source string) {
		clean := strings.TrimSpace(url)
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
	if envVal := resolver.Get("APIPULSE_WEBHOOK_URL"); envVal != "" {
		add("env", envVal, ".env (APIPULSE_WEBHOOK_URL)")
	}

	// 3. Local .apipulse.yaml
	if localCfg != nil {
		if localCfg.Alerts.Webhook.URL != "" {
			add("local", localCfg.Alerts.Webhook.URL, "local .apipulse.yaml")
		}
		for k, v := range localCfg.Alerts.Webhook.URLs {
			add(k, v, "local .apipulse.yaml")
		}
	}

	// 4. Global config (~/.config/apipulse/config.yaml)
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
