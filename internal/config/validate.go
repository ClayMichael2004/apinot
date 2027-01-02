package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// ValidateOptions configures an offline configuration and credential validation run.
type ValidateOptions struct {
	Dir        string
	ConfigPath string
	EnvFile    string
	NoDotenv   bool
}

// ValidationIssue represents an error or warning discovered during offline validation.
type ValidationIssue struct {
	Scope   string
	Message string
}

// WebhookValidation records the offline validation outcome for a single configured webhook.
type WebhookValidation struct {
	Name        string
	Source      string
	RedactedURL string
	Valid       bool
	Error       string
}

// CredentialCheck describes the presence and redaction status of a single credential slot.
type CredentialCheck struct {
	Label         string
	EnvVar        string
	Aliases       []string
	IsOverride    bool
	Present       bool
	RedactedValue string
}

// TargetReadiness summarizes credential readiness for a flat provider or named check.
type TargetReadiness struct {
	Target      string
	ProviderID  string
	IsNamed     bool
	Enabled     bool
	Status      string // "ready", "missing", "disabled", "unconfigured"
	Credentials []CredentialCheck
}

// ValidationReport holds the complete offline validation summary.
type ValidationReport struct {
	ConfigPath       string
	ConfigExists     bool
	GlobalConfigPath string
	GlobalExists     bool
	EnvSource        string
	Errors           []ValidationIssue
	Warnings         []ValidationIssue
	Webhooks         []WebhookValidation
	Providers        []TargetReadiness

	secrets []string
}

// HasErrors returns true if any blocking configuration error was found.
func (r *ValidationReport) HasErrors() bool {
	return r != nil && len(r.Errors) > 0
}

// HasWarnings returns true if any warning (such as missing provider credentials) was found.
func (r *ValidationReport) HasWarnings() bool {
	return r != nil && len(r.Warnings) > 0
}

// Scrub masks all known secret values in text using ScrubSecrets.
func (r *ValidationReport) Scrub(text string) string {
	if r == nil {
		return text
	}
	return ScrubSecrets(text, r.secrets)
}

type credentialSlot struct {
	FieldName   string
	Label       string
	DefaultEnvs []string
	GetOverride func(ProviderConfig) string
}

// AllProviderOrder lists all built-in apinot providers in deterministic display order.
var AllProviderOrder = []string{
	"africas_talking",
	"mobilesasa",
	"paystack",
	"flutterwave",
	"termii",
	"twilio",
	"brevo",
	"daraja",
	"wasiliana",
	"openai",
	"gemini",
	"resend",
}

var providerCredentialSpecs = map[string][]credentialSlot{
	"africas_talking": {
		{
			FieldName:   "api_key_env",
			Label:       "API key",
			DefaultEnvs: []string{"AT_API_KEY", "AFRICASTALKING_API_KEY", "AFRICA_TALKING_KEY", "AFRICAS_TALKING_API_KEY"},
			GetOverride: func(p ProviderConfig) string { return p.APIKeyEnv },
		},
		{
			FieldName:   "username_env",
			Label:       "username",
			DefaultEnvs: []string{"AT_USERNAME", "AFRICASTALKING_USERNAME", "AFRICA_TALKING_USERNAME", "AFRICAS_TALKING_USERNAME"},
			GetOverride: func(p ProviderConfig) string { return p.UsernameEnv },
		},
	},
	"mobilesasa": {
		{
			FieldName:   "token_env",
			Label:       "token",
			DefaultEnvs: []string{"MOBILESASA_TOKEN", "MOBILESASA_API_KEY", "MBS_TOKEN", "MBS_API_KEY"},
			GetOverride: func(p ProviderConfig) string { return p.TokenEnv },
		},
	},
	"paystack": {
		{
			FieldName:   "secret_key_env",
			Label:       "secret key",
			DefaultEnvs: []string{"PAYSTACK_SECRET_KEY", "PAYSTACK_SECRET", "PAYSTACK_KEY"},
			GetOverride: func(p ProviderConfig) string { return p.SecretKeyEnv },
		},
	},
	"flutterwave": {
		{
			FieldName:   "secret_key_env",
			Label:       "secret key",
			DefaultEnvs: []string{"FLW_SECRET_KEY", "FLUTTERWAVE_SECRET_KEY", "FLWSECK", "FLW_SEC_KEY"},
			GetOverride: func(p ProviderConfig) string { return p.SecretKeyEnv },
		},
	},
	"termii": {
		{
			FieldName:   "api_key_env",
			Label:       "API key",
			DefaultEnvs: []string{"TERMII_API_KEY", "TERMII_KEY"},
			GetOverride: func(p ProviderConfig) string { return p.APIKeyEnv },
		},
	},
	"twilio": {
		{
			FieldName:   "account_sid_env",
			Label:       "account SID",
			DefaultEnvs: []string{"TWILIO_ACCOUNT_SID", "TWILIO_SID"},
			GetOverride: func(p ProviderConfig) string { return p.AccountSIDEnv },
		},
		{
			FieldName:   "auth_token_env",
			Label:       "auth token",
			DefaultEnvs: []string{"TWILIO_AUTH_TOKEN", "TWILIO_TOKEN"},
			GetOverride: func(p ProviderConfig) string { return p.AuthTokenEnv },
		},
	},
	"brevo": {
		{
			FieldName:   "api_key_env",
			Label:       "API key",
			DefaultEnvs: []string{"BREVO_API_KEY", "SENDINBLUE_API_KEY", "SIB_API_KEY"},
			GetOverride: func(p ProviderConfig) string { return p.APIKeyEnv },
		},
	},
	"daraja": {
		{
			FieldName:   "consumer_key_env",
			Label:       "consumer key",
			DefaultEnvs: []string{"MPESA_CONSUMER_KEY", "DARAJA_CONSUMER_KEY", "MPESA_KEY"},
			GetOverride: func(p ProviderConfig) string { return p.ConsumerKeyEnv },
		},
		{
			FieldName:   "consumer_secret_env",
			Label:       "consumer secret",
			DefaultEnvs: []string{"MPESA_CONSUMER_SECRET", "DARAJA_CONSUMER_SECRET", "MPESA_SECRET"},
			GetOverride: func(p ProviderConfig) string { return p.ConsumerSecretEnv },
		},
	},
	"wasiliana": {
		{
			FieldName:   "api_key_env",
			Label:       "API key",
			DefaultEnvs: []string{"WASILIANA_API_KEY", "WASILIANA_KEY", "WASILIANA_TOKEN"},
			GetOverride: func(p ProviderConfig) string { return p.APIKeyEnv },
		},
	},
	"openai": {
		{
			FieldName:   "api_key_env",
			Label:       "API key",
			DefaultEnvs: []string{"OPENAI_API_KEY", "OPENAI_KEY"},
			GetOverride: func(p ProviderConfig) string { return p.APIKeyEnv },
		},
	},
	"gemini": {
		{
			FieldName:   "api_key_env",
			Label:       "API key",
			DefaultEnvs: []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GEMINI_API_KEY"},
			GetOverride: func(p ProviderConfig) string { return p.APIKeyEnv },
		},
	},
	"resend": {
		{
			FieldName:   "api_key_env",
			Label:       "API key",
			DefaultEnvs: []string{"RESEND_API_KEY"},
			GetOverride: func(p ProviderConfig) string { return p.APIKeyEnv },
		},
	},
}

var validEnvVarNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type overrideFieldEntry struct {
	name string
	val  string
}

func providerOverrideFields(p ProviderConfig) []overrideFieldEntry {
	return []overrideFieldEntry{
		{name: "account_sid_env", val: p.AccountSIDEnv},
		{name: "api_key_env", val: p.APIKeyEnv},
		{name: "auth_token_env", val: p.AuthTokenEnv},
		{name: "consumer_key_env", val: p.ConsumerKeyEnv},
		{name: "consumer_secret_env", val: p.ConsumerSecretEnv},
		{name: "secret_key_env", val: p.SecretKeyEnv},
		{name: "token_env", val: p.TokenEnv},
		{name: "username_env", val: p.UsernameEnv},
	}
}

func supportedOverrideFieldNames(providerID string) []string {
	slots := providerCredentialSpecs[providerID]
	names := make([]string, 0, len(slots))
	for _, s := range slots {
		names = append(names, s.FieldName)
	}
	return names
}

func providerSupportsOverrideField(providerID, fieldName string) bool {
	if strings.HasPrefix(providerID, "test_") {
		return true
	}
	for _, s := range providerCredentialSpecs[providerID] {
		if s.FieldName == fieldName {
			return true
		}
	}
	return false
}

func hasAnySupportedOverride(providerID string, p ProviderConfig) bool {
	for _, s := range providerCredentialSpecs[providerID] {
		if strings.TrimSpace(s.GetOverride(p)) != "" {
			return true
		}
	}
	return false
}

type secretCollector struct {
	seen map[string]struct{}
	list []string
}

func newSecretCollector() *secretCollector {
	return &secretCollector{
		seen: make(map[string]struct{}),
	}
}

func (sc *secretCollector) add(val string) {
	clean := strings.TrimSpace(val)
	if len(clean) >= 6 {
		if _, ok := sc.seen[clean]; !ok {
			sc.seen[clean] = struct{}{}
			sc.list = append(sc.list, clean)
		}
	}
	if val != clean && len(val) >= 6 {
		if _, ok := sc.seen[val]; !ok {
			sc.seen[val] = struct{}{}
			sc.list = append(sc.list, val)
		}
	}
}

// ValidateConfig performs a strictly offline lint and readiness check on local/global apinot configs and env vars.
func ValidateConfig(opts ValidateOptions) *ValidationReport {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = "."
	}

	report := &ValidationReport{}
	secrets := newSecretCollector()

	addError := func(scope, msg string) {
		report.Errors = append(report.Errors, ValidationIssue{
			Scope:   scope,
			Message: msg,
		})
	}
	addWarning := func(scope, msg string) {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Scope:   scope,
			Message: msg,
		})
	}

	// 1. Load environment variables (.env + host env) without making network calls.
	switch {
	case opts.NoDotenv:
		report.EnvSource = "host env only (--no-dotenv)"
	case strings.TrimSpace(opts.EnvFile) != "":
		report.EnvSource = fmt.Sprintf("%s + host env", strings.TrimSpace(opts.EnvFile))
	default:
		dotEnvPath := filepath.Join(dir, ".env")
		if _, err := os.Stat(dotEnvPath); err == nil {
			report.EnvSource = fmt.Sprintf("%s + host env", dotEnvPath)
		} else {
			report.EnvSource = "host env (no .env file found)"
		}
	}

	resolver, envErr := NewSecretResolverWithOptions(dir, opts.EnvFile, opts.NoDotenv)
	if envErr != nil {
		addError("env", SanitizeError(envErr))
		resolver = &SecretResolver{
			envMap: make(map[string]string),
			seen:   make(map[string]struct{}),
		}
	}
	for _, v := range resolver.envMap {
		secrets.add(v)
	}

	validateWebhook := func(name, source, raw string) {
		clean := strings.TrimSpace(raw)
		if clean != "" {
			secrets.add(raw)
			secrets.add(clean)
		}
		err := ValidateWebhookURL(clean)
		entry := WebhookValidation{
			Name:        name,
			Source:      source,
			RedactedURL: Redact(clean),
			Valid:       err == nil,
		}
		if err != nil {
			safeErr := SanitizeWebhookError(err)
			entry.Error = safeErr
			addError("webhook."+name, fmt.Sprintf("%s (%s): %s", name, source, safeErr))
		}
		report.Webhooks = append(report.Webhooks, entry)
	}

	// 2. Validate global configuration (~/.config/apinot/config.yaml) if present.
	globalNormalizedProviders := make(map[string]ProviderConfig)
	globalPath := GetGlobalConfigPath()
	report.GlobalConfigPath = globalPath
	if globalPath != "" {
		if _, statErr := os.Stat(globalPath); statErr == nil {
			report.GlobalExists = true
			data, readErr := os.ReadFile(globalPath)
			if readErr != nil {
				addError("global", fmt.Sprintf("failed to read %s: %v", globalPath, readErr))
			} else {
				var globalCfg Config
				if decErr := decodeStrictYAML(data, &globalCfg); decErr != nil {
					addError("global", fmt.Sprintf("failed to parse %s: %v", globalPath, decErr))
				} else {
					if globalCfg.Version != 0 && globalCfg.Version != 1 {
						addError("global.version", fmt.Sprintf("%s: unsupported config version %d (expected 1)", globalPath, globalCfg.Version))
					}
					globalNormalizedProviders = validateProvidersSection("global.providers", &globalCfg, secrets, addError)
					if strings.TrimSpace(globalCfg.Alerts.Webhook.URL) != "" {
						validateWebhook("global", "global config", globalCfg.Alerts.Webhook.URL)
					}
					if len(globalCfg.Alerts.Webhook.URLs) > 0 {
						names := sortedStringKeys(globalCfg.Alerts.Webhook.URLs)
						for _, name := range names {
							validateWebhook(name, "global config", globalCfg.Alerts.Webhook.URLs[name])
						}
					}
				}
			}
		} else if !os.IsNotExist(statErr) {
			addError("global", fmt.Sprintf("failed to inspect %s: %v", globalPath, statErr))
		}
	}

	// 3. Parse and validate explicit --config or <dir>/.apinot.yaml.
	explicitConfig := strings.TrimSpace(opts.ConfigPath) != ""
	targetPath := filepath.Join(dir, ".apinot.yaml")
	if explicitConfig {
		targetPath = strings.TrimSpace(opts.ConfigPath)
	}
	report.ConfigPath = targetPath

	var localCfg *Config
	localParsedOK := false

	if _, statErr := os.Stat(targetPath); statErr != nil {
		if os.IsNotExist(statErr) {
			report.ConfigExists = false
			if explicitConfig {
				addError("config", fmt.Sprintf("config file not found: %s", targetPath))
			} else {
				localParsedOK = true
			}
		} else {
			addError("config", fmt.Sprintf("failed to inspect %s: %v", targetPath, statErr))
		}
	} else {
		report.ConfigExists = true
		data, readErr := os.ReadFile(targetPath)
		if readErr != nil {
			addError("config", fmt.Sprintf("failed to read %s: %v", targetPath, readErr))
		} else {
			var parsed Config
			if decErr := decodeStrictYAML(data, &parsed); decErr != nil {
				addError("yaml", fmt.Sprintf("%s: %v", targetPath, decErr))
			} else {
				localCfg = &parsed
				localParsedOK = true
			}
		}
	}

	localNormalizedProviders := make(map[string]ProviderConfig)

	if localCfg != nil {
		if localCfg.Version != 0 && localCfg.Version != 1 {
			addError("version", fmt.Sprintf("unsupported config version %d (expected 1)", localCfg.Version))
		}

		localNormalizedProviders = validateProvidersSection("providers", localCfg, secrets, addError)

		// Validate named checks.
		seenCheckNames := make(map[string]bool, len(localCfg.Checks))
		for i, chk := range localCfg.Checks {
			cleanName := strings.TrimSpace(chk.Name)
			scope := fmt.Sprintf("checks[%d]", i)
			if cleanName != "" {
				scope = fmt.Sprintf("checks[%d] (%s)", i, cleanName)
			}
			if cleanName == "" {
				addError(scope, "'name' is required")
			} else {
				lowerName := strings.ToLower(cleanName)
				if seenCheckNames[lowerName] {
					addError(scope, fmt.Sprintf("duplicate check name %q", cleanName))
				}
				seenCheckNames[lowerName] = true
			}

			rawProv := strings.TrimSpace(chk.Provider)
			if rawProv == "" {
				addError(scope, "'provider' is required")
				continue
			}
			normProv := NormalizeProviderID(rawProv)
			if !IsValidProviderID(normProv) {
				addError(scope, fmt.Sprintf("unknown provider %q", chk.Provider))
				continue
			}

			pCfg := chk.ToProviderConfig()
			validateThresholds(scope, pCfg, addError)
			validateProviderEnvironment(scope, normProv, pCfg.Environment, addError)
			validateOverrideFields(scope, normProv, pCfg, secrets, addError)
		}

		// Validate local webhooks (empty legacy `url: ""` is treated as unset).
		if strings.TrimSpace(localCfg.Alerts.Webhook.URL) != "" {
			validateWebhook("local", "config", localCfg.Alerts.Webhook.URL)
		}
		if len(localCfg.Alerts.Webhook.URLs) > 0 {
			names := sortedStringKeys(localCfg.Alerts.Webhook.URLs)
			for _, name := range names {
				validateWebhook(name, "config", localCfg.Alerts.Webhook.URLs[name])
			}
		}
	}

	// 4. Validate APINOT_WEBHOOK_URL from .env / host env when set.
	if envWebhook := resolver.Get("APINOT_WEBHOOK_URL"); envWebhook != "" {
		validateWebhook("env", ".env / env (APINOT_WEBHOOK_URL)", envWebhook)
	}

	// 5. Evaluate credential readiness for named checks and flat providers.
	if localParsedOK {
		if localCfg != nil {
			for i, chk := range localCfg.Checks {
				normProv := NormalizeProviderID(chk.Provider)
				if strings.TrimSpace(chk.Provider) == "" || !IsValidProviderID(normProv) {
					continue
				}
				targetName := strings.TrimSpace(chk.Name)
				if targetName == "" {
					targetName = fmt.Sprintf("checks[%d]", i)
				}
				pCfg := chk.ToProviderConfig()
				if !chk.IsEnabled() {
					report.Providers = append(report.Providers, TargetReadiness{
						Target:     targetName,
						ProviderID: normProv,
						IsNamed:    true,
						Enabled:    false,
						Status:     "disabled",
					})
					continue
				}

				readiness, missingDesc := evaluateTargetCredentials(targetName, normProv, true, pCfg, resolver, secrets)
				report.Providers = append(report.Providers, readiness)
				if len(missingDesc) > 0 {
					addWarning("check."+targetName, fmt.Sprintf("%s (%s): missing credentials (%s)", targetName, normProv, strings.Join(missingDesc, "; ")))
				}
				if normProv == "daraja" && strings.TrimSpace(chk.Environment) == "" {
					if envVal, _ := resolver.ResolveFirstNonSecret("MPESA_ENV", "DARAJA_ENV"); envVal != "" {
						validateProviderEnvironment("check."+targetName, normProv, envVal, addError)
					}
				}
			}
		}

		mergedProviders := make(map[string]ProviderConfig, len(globalNormalizedProviders)+len(localNormalizedProviders))
		for id, gp := range globalNormalizedProviders {
			mergedProviders[id] = mergeProviderConfig(ProviderConfig{}, gp)
		}
		for id, lp := range localNormalizedProviders {
			mergedProviders[id] = mergeProviderConfig(mergedProviders[id], lp)
		}

		for _, id := range AllProviderOrder {
			pCfg, inConfig := mergedProviders[id]
			if inConfig && !pCfg.IsEnabled() {
				report.Providers = append(report.Providers, TargetReadiness{
					Target:     id,
					ProviderID: id,
					IsNamed:    false,
					Enabled:    false,
					Status:     "disabled",
				})
				continue
			}

			readiness, missingDesc := evaluateTargetCredentials(id, id, false, pCfg, resolver, secrets)
			presentCount := 0
			for _, c := range readiness.Credentials {
				if c.Present {
					presentCount++
				}
			}

			explicitlyEnabled := inConfig && pCfg.Enabled != nil && *pCfg.Enabled
			hasOverride := inConfig && hasAnySupportedOverride(id, pCfg)

			switch {
			case readiness.Status == "ready":
				report.Providers = append(report.Providers, readiness)
			case explicitlyEnabled || hasOverride || presentCount > 0:
				readiness.Status = "missing"
				report.Providers = append(report.Providers, readiness)
				if len(missingDesc) > 0 {
					addWarning("provider."+id, fmt.Sprintf("%s: missing credentials (%s)", id, strings.Join(missingDesc, "; ")))
				}
			case inConfig:
				readiness.Status = "unconfigured"
				report.Providers = append(report.Providers, readiness)
			}

			if (readiness.Status == "ready" || readiness.Status == "missing") && id == "daraja" && strings.TrimSpace(pCfg.Environment) == "" {
				if envVal, _ := resolver.ResolveFirstNonSecret("MPESA_ENV", "DARAJA_ENV"); envVal != "" {
					validateProviderEnvironment("provider."+id, id, envVal, addError)
				}
			}
		}
	}

	// 6. Merge all resolved secrets and scrub every output message.
	for _, s := range resolver.ResolvedSecrets() {
		secrets.add(s)
	}
	report.secrets = secrets.list

	for i := range report.Errors {
		report.Errors[i].Message = ScrubSecrets(SanitizeError(errors.New(report.Errors[i].Message)), report.secrets)
	}
	for i := range report.Warnings {
		report.Warnings[i].Message = ScrubSecrets(SanitizeError(errors.New(report.Warnings[i].Message)), report.secrets)
	}
	for i := range report.Webhooks {
		report.Webhooks[i].Error = ScrubSecrets(SanitizeError(errors.New(report.Webhooks[i].Error)), report.secrets)
	}

	return report
}

func validateProvidersSection(scopePrefix string, cfg *Config, secrets *secretCollector, addError func(scope, msg string)) map[string]ProviderConfig {
	normalized := make(map[string]ProviderConfig, len(cfg.Providers))
	seenRawByNorm := make(map[string]string, len(cfg.Providers))

	rawKeys := make([]string, 0, len(cfg.Providers))
	for k := range cfg.Providers {
		rawKeys = append(rawKeys, k)
	}
	sort.Strings(rawKeys)

	for _, rawID := range rawKeys {
		pCfg := cfg.Providers[rawID]
		normID := NormalizeProviderID(rawID)
		scope := scopePrefix + "." + rawID
		if !IsValidProviderID(normID) {
			addError(scope, fmt.Sprintf("unknown provider %q", rawID))
			continue
		}
		if prevRaw, dup := seenRawByNorm[normID]; dup {
			addError(scope, fmt.Sprintf("duplicate provider entry %q (conflicts with %q, both normalize to %q)", rawID, prevRaw, normID))
			continue
		}
		seenRawByNorm[normID] = rawID
		normalized[normID] = pCfg

		validateThresholds(scope, pCfg, addError)
		validateProviderEnvironment(scope, normID, pCfg.Environment, addError)
		validateOverrideFields(scope, normID, pCfg, secrets, addError)
	}
	return normalized
}

func validateThresholds(scope string, pCfg ProviderConfig, addError func(scope, msg string)) {
	if math.IsNaN(pCfg.MinBalanceKES) || math.IsInf(pCfg.MinBalanceKES, 0) || pCfg.MinBalanceKES < 0 {
		addError(scope+".min_balance_kes", fmt.Sprintf("min_balance_kes must be >= 0 (got %v)", pCfg.MinBalanceKES))
	}
	if math.IsNaN(pCfg.MinBalanceUSD) || math.IsInf(pCfg.MinBalanceUSD, 0) || pCfg.MinBalanceUSD < 0 {
		addError(scope+".min_balance_usd", fmt.Sprintf("min_balance_usd must be >= 0 (got %v)", pCfg.MinBalanceUSD))
	}
	if pCfg.MinUnits < 0 {
		addError(scope+".min_units", fmt.Sprintf("min_units must be >= 0 (got %d)", pCfg.MinUnits))
	}
	if pCfg.MinCredits < 0 {
		addError(scope+".min_credits", fmt.Sprintf("min_credits must be >= 0 (got %d)", pCfg.MinCredits))
	}

	warnNorm := make(map[string]float64, len(pCfg.WarnBelow))
	for _, k := range sortedFloatMapKeys(pCfg.WarnBelow) {
		v := pCfg.WarnBelow[k]
		cleanKey := strings.ToUpper(strings.TrimSpace(k))
		if cleanKey == "" {
			addError(scope+".warn_below", "currency key cannot be empty")
			continue
		}
		if _, dup := warnNorm[cleanKey]; dup {
			addError(scope+".warn_below", fmt.Sprintf("duplicate currency key %q", cleanKey))
			continue
		}
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			addError(scope+".warn_below."+cleanKey, fmt.Sprintf("warn_below[%s] must be > 0 (got %v)", cleanKey, v))
			continue
		}
		warnNorm[cleanKey] = v
	}

	critNorm := make(map[string]float64, len(pCfg.CriticalBelow))
	for _, k := range sortedFloatMapKeys(pCfg.CriticalBelow) {
		v := pCfg.CriticalBelow[k]
		cleanKey := strings.ToUpper(strings.TrimSpace(k))
		if cleanKey == "" {
			addError(scope+".critical_below", "currency key cannot be empty")
			continue
		}
		if _, dup := critNorm[cleanKey]; dup {
			addError(scope+".critical_below", fmt.Sprintf("duplicate currency key %q", cleanKey))
			continue
		}
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			addError(scope+".critical_below."+cleanKey, fmt.Sprintf("critical_below[%s] must be >= 0 (got %v)", cleanKey, v))
			continue
		}
		critNorm[cleanKey] = v
	}

	for _, curr := range sortedFloatMapKeys(critNorm) {
		if warnVal, ok := warnNorm[curr]; ok && critNorm[curr] > warnVal {
			addError(scope+".critical_below."+curr, fmt.Sprintf("critical_below[%s] (%.2f) cannot exceed warn_below[%s] (%.2f)", curr, critNorm[curr], curr, warnVal))
		}
	}
}

func validateProviderEnvironment(scope, providerID, env string, addError func(scope, msg string)) {
	clean := strings.ToLower(strings.TrimSpace(env))
	if clean == "" {
		return
	}
	if providerID == "daraja" {
		switch clean {
		case "sandbox", "production", "prod":
		default:
			addError(scope+".environment", fmt.Sprintf("unsupported daraja environment %q (expected 'sandbox' or 'production')", env))
		}
	}
}

func validateOverrideFields(scope, providerID string, pCfg ProviderConfig, secrets *secretCollector, addError func(scope, msg string)) {
	supported := supportedOverrideFieldNames(providerID)
	for _, field := range providerOverrideFields(pCfg) {
		cleanVal := strings.TrimSpace(field.val)
		if cleanVal == "" {
			continue
		}
		if !providerSupportsOverrideField(providerID, field.name) {
			addError(scope+"."+field.name, fmt.Sprintf("provider %q does not use %s (supported: %s)", providerID, field.name, strings.Join(supported, ", ")))
			continue
		}
		if !validEnvVarNameRe.MatchString(cleanVal) {
			secrets.add(cleanVal)
			addError(scope+"."+field.name, fmt.Sprintf("%s must be an environment variable name (e.g. MY_API_KEY), got invalid value %s", field.name, Redact(cleanVal)))
		}
	}
}

// EvaluateTargetCredentials checks all required credential slots for a known
// provider ID using the same slot definitions as ValidateConfig. The final
// boolean reports whether providerID has a registered credential spec.
func EvaluateTargetCredentials(targetName, providerID string, isNamed bool, pCfg ProviderConfig, resolver *SecretResolver) (TargetReadiness, []string, bool) {
	normID := NormalizeProviderID(providerID)
	if _, ok := providerCredentialSpecs[normID]; !ok {
		return TargetReadiness{}, nil, false
	}
	readiness, missing := evaluateTargetCredentials(targetName, normID, isNamed, pCfg, resolver, nil)
	return readiness, missing, true
}

func evaluateTargetCredentials(targetName, providerID string, isNamed bool, pCfg ProviderConfig, resolver *SecretResolver, secrets *secretCollector) (TargetReadiness, []string) {
	slots := providerCredentialSpecs[providerID]
	readiness := TargetReadiness{
		Target:      targetName,
		ProviderID:  providerID,
		IsNamed:     isNamed,
		Enabled:     true,
		Credentials: make([]CredentialCheck, 0, len(slots)),
	}

	var missing []string
	allPresent := true

	for _, slot := range slots {
		overrideName := strings.TrimSpace(slot.GetOverride(pCfg))
		isOverride := overrideName != ""

		var val, resolvedVar string
		if isOverride {
			if validEnvVarNameRe.MatchString(overrideName) {
				val, resolvedVar = resolver.ResolveWithOverride(overrideName, slot.DefaultEnvs...)
			} else {
				resolvedVar = overrideName
			}
		} else {
			val, resolvedVar = resolver.ResolveWithOverride("", slot.DefaultEnvs...)
		}

		if val != "" {
			if secrets != nil {
				secrets.add(val)
			}
			readiness.Credentials = append(readiness.Credentials, CredentialCheck{
				Label:         slot.Label,
				EnvVar:        resolvedVar,
				Aliases:       slot.DefaultEnvs,
				IsOverride:    isOverride,
				Present:       true,
				RedactedValue: Redact(val),
			})
			continue
		}

		allPresent = false
		if isOverride {
			displayVar := overrideName
			if !validEnvVarNameRe.MatchString(overrideName) {
				displayVar = Redact(overrideName)
			}
			readiness.Credentials = append(readiness.Credentials, CredentialCheck{
				Label:      slot.Label,
				EnvVar:     displayVar,
				Aliases:    slot.DefaultEnvs,
				IsOverride: true,
				Present:    false,
			})
			missing = append(missing, fmt.Sprintf("%s: %s (override)", slot.Label, displayVar))
		} else {
			readiness.Credentials = append(readiness.Credentials, CredentialCheck{
				Label:      slot.Label,
				Aliases:    slot.DefaultEnvs,
				IsOverride: false,
				Present:    false,
			})
			missing = append(missing, fmt.Sprintf("%s: %s", slot.Label, strings.Join(slot.DefaultEnvs, " / ")))
		}
	}

	if allPresent {
		readiness.Status = "ready"
	} else {
		readiness.Status = "missing"
	}
	return readiness, missing
}

func sortedStringKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedFloatMapKeys(m map[string]float64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
