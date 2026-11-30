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
	URL        string `yaml:"url,omitempty"`
	OnWarning  bool   `yaml:"on_warning,omitempty"`
	OnCritical bool   `yaml:"on_critical,omitempty"`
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

// SaveGlobalWebhook writes the webhook URL to ~/.config/apipulse/config.yaml
func SaveGlobalWebhook(webhookURL string) error {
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
	cfg.Alerts.Webhook.URL = strings.TrimSpace(webhookURL)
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

// ResolveWebhook checks CLI flag, local .env, local .apipulse.yaml, and global config.
func ResolveWebhook(flagVal string, localCfg *Config, resolver *SecretResolver) (string, string) {
	if clean := strings.TrimSpace(flagVal); clean != "" {
		return clean, "CLI flag (--webhook)"
	}

	if envVal := resolver.Get("APIPULSE_WEBHOOK_URL"); envVal != "" {
		return envVal, ".env (APIPULSE_WEBHOOK_URL)"
	}

	if localCfg != nil && strings.TrimSpace(localCfg.Alerts.Webhook.URL) != "" {
		return strings.TrimSpace(localCfg.Alerts.Webhook.URL), "local .apipulse.yaml"
	}

	if globalCfg, _ := LoadGlobalConfig(); globalCfg != nil {
		if strings.TrimSpace(globalCfg.Alerts.Webhook.URL) != "" {
			return strings.TrimSpace(globalCfg.Alerts.Webhook.URL), "global config (~/.config/apipulse/config.yaml)"
		}
	}

	return "", "none"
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
