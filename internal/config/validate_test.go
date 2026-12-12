package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/config"
)

func isolateValidationEnv(t *testing.T) {
	t.Helper()
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)
	t.Setenv("APINOT_WEBHOOK_URL", "")
	for _, key := range []string{
		"AT_API_KEY", "AFRICASTALKING_API_KEY", "AFRICA_TALKING_KEY", "AFRICAS_TALKING_API_KEY",
		"AT_USERNAME", "AFRICASTALKING_USERNAME", "AFRICA_TALKING_USERNAME", "AFRICAS_TALKING_USERNAME",
		"MOBILESASA_TOKEN", "MOBILESASA_API_KEY", "MBS_TOKEN", "MBS_API_KEY",
		"PAYSTACK_SECRET_KEY", "PAYSTACK_SECRET", "PAYSTACK_KEY",
		"FLW_SECRET_KEY", "FLUTTERWAVE_SECRET_KEY", "FLWSECK", "FLW_SEC_KEY",
		"TERMII_API_KEY", "TERMII_KEY",
		"TWILIO_ACCOUNT_SID", "TWILIO_SID", "TWILIO_AUTH_TOKEN", "TWILIO_TOKEN",
		"BREVO_API_KEY", "SENDINBLUE_API_KEY", "SIB_API_KEY",
		"MPESA_CONSUMER_KEY", "DARAJA_CONSUMER_KEY", "MPESA_KEY",
		"MPESA_CONSUMER_SECRET", "DARAJA_CONSUMER_SECRET", "MPESA_SECRET",
		"MPESA_ENV", "DARAJA_ENV",
		"WASILIANA_API_KEY", "WASILIANA_KEY", "WASILIANA_TOKEN",
		"OPENAI_API_KEY", "OPENAI_KEY",
	} {
		t.Setenv(key, "")
	}
}

func TestValidateConfigValidAndExampleYAML(t *testing.T) {
	isolateValidationEnv(t)
	projDir := t.TempDir()

	yamlBody := `version: 1
providers:
  paystack:
    enabled: true
    secret_key_env: PAYSTACK_SECRET_KEY
    warn_below:
      KES: 5000
    critical_below:
      KES: 1000
  twilio:
    enabled: false
checks:
  - name: paystack-ke
    provider: paystack
    secret_key_env: PAYSTACK_KE_KEY
    tags: [prod]
    warn_below:
      KES: 8000
alerts:
  webhook:
    urls:
      discord: https://discord.com/api/webhooks/12345/fake_token_xyz
      local: http://localhost:8080/hook
`
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(yamlBody), 0600); err != nil {
		t.Fatal(err)
	}
	envBody := "PAYSTACK_SECRET_KEY=sk_live_default_secret_123456\nPAYSTACK_KE_KEY=sk_live_kenya_secret_654321\n"
	if err := os.WriteFile(filepath.Join(projDir, ".env"), []byte(envBody), 0600); err != nil {
		t.Fatal(err)
	}

	report := config.ValidateConfig(config.ValidateOptions{Dir: projDir})
	if report.HasErrors() {
		t.Fatalf("expected valid config without errors, got: %+v", report.Errors)
	}
	if report.HasWarnings() {
		t.Fatalf("expected valid config without warnings, got: %+v", report.Warnings)
	}
	if len(report.Webhooks) != 2 {
		t.Fatalf("expected 2 validated webhooks, got %d", len(report.Webhooks))
	}
	for _, wh := range report.Webhooks {
		if !wh.Valid {
			t.Fatalf("expected webhook %s to be valid, got error: %s", wh.Name, wh.Error)
		}
		if strings.Contains(wh.RedactedURL, "fake_token_xyz") {
			t.Fatalf("webhook URL leaked secret token: %s", wh.RedactedURL)
		}
	}

	foundPaystack := false
	foundCheck := false
	foundDisabledTwilio := false
	for _, p := range report.Providers {
		switch p.Target {
		case "paystack":
			foundPaystack = true
			if p.Status != "ready" || len(p.Credentials) != 1 || !p.Credentials[0].Present || !p.Credentials[0].IsOverride {
				t.Fatalf("unexpected paystack readiness: %+v", p)
			}
			if strings.Contains(p.Credentials[0].RedactedValue, "sk_live_default_secret_123456") {
				t.Fatalf("plaintext secret appeared in RedactedValue")
			}
		case "paystack-ke":
			foundCheck = true
			if !p.IsNamed || p.Status != "ready" {
				t.Fatalf("unexpected paystack-ke readiness: %+v", p)
			}
		case "twilio":
			foundDisabledTwilio = true
			if p.Status != "disabled" {
				t.Fatalf("expected disabled twilio status, got %+v", p)
			}
		}
	}
	if !foundPaystack || !foundCheck || !foundDisabledTwilio {
		t.Fatalf("missing expected readiness entries: paystack=%v check=%v twilio=%v", foundPaystack, foundCheck, foundDisabledTwilio)
	}

	// Verify repo .apinot.example.yaml passes schema & webhook validation with zero errors.
	exampleReport := config.ValidateConfig(config.ValidateOptions{
		Dir:        projDir,
		ConfigPath: filepath.Join("..", "..", ".apinot.example.yaml"),
		NoDotenv:   true,
	})
	if exampleReport.HasErrors() {
		t.Fatalf("expected .apinot.example.yaml to validate with 0 errors, got: %+v", exampleReport.Errors)
	}
	if !exampleReport.HasWarnings() {
		t.Fatalf("expected missing-credential warnings for enabled providers in .apinot.example.yaml with --no-dotenv")
	}
}

func TestValidateConfigRejectsInvalidYAMLAndSchema(t *testing.T) {
	isolateValidationEnv(t)
	projDir := t.TempDir()

	// 1. Malformed YAML syntax
	badSyntaxPath := filepath.Join(projDir, "syntax.yaml")
	if err := os.WriteFile(badSyntaxPath, []byte("version: 1\nproviders:\n  paystack: [\n"), 0600); err != nil {
		t.Fatal(err)
	}
	syntaxReport := config.ValidateConfig(config.ValidateOptions{Dir: projDir, ConfigPath: badSyntaxPath})
	if !syntaxReport.HasErrors() || syntaxReport.Errors[0].Scope != "yaml" {
		t.Fatalf("expected yaml syntax error, got: %+v", syntaxReport.Errors)
	}

	// 2. Unrecognized field under KnownFields(true)
	typoPath := filepath.Join(projDir, "typo.yaml")
	if err := os.WriteFile(typoPath, []byte("version: 1\nproviders:\n  paystack:\n    enbled: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	typoReport := config.ValidateConfig(config.ValidateOptions{Dir: projDir, ConfigPath: typoPath})
	if !typoReport.HasErrors() || !strings.Contains(typoReport.Errors[0].Message, "enbled") {
		t.Fatalf("expected unrecognized field error for 'enbled', got: %+v", typoReport.Errors)
	}

	// 3. Semantic errors: bad version, duplicate normalized provider, unknown provider, bad daraja env, crit > warn, duplicate check name
	semanticYAML := `version: 2
providers:
  at:
    enabled: true
  africas_talking:
    enabled: true
  not_real:
    enabled: true
  daraja:
    enabled: true
    environment: staging
  paystack:
    warn_below:
      KES: 100
    critical_below:
      KES: 500
checks:
  - name: dup
    provider: paystack
  - name: DUP
    provider: unknown_prov
`
	semanticPath := filepath.Join(projDir, "semantic.yaml")
	if err := os.WriteFile(semanticPath, []byte(semanticYAML), 0600); err != nil {
		t.Fatal(err)
	}
	semReport := config.ValidateConfig(config.ValidateOptions{Dir: projDir, ConfigPath: semanticPath})
	if len(semReport.Errors) < 6 {
		t.Fatalf("expected multiple semantic validation errors, got %d: %+v", len(semReport.Errors), semReport.Errors)
	}
}

func TestValidateConfigRejectsUnsafeWebhooksAndRedactsTokens(t *testing.T) {
	isolateValidationEnv(t)
	projDir := t.TempDir()

	const unsafeHookToken = "super_secret_hook_token_999"
	const envHookToken = "env_secret_webhook_token_888"

	yamlBody := "version: 1\nalerts:\n  webhook:\n    url: http://insecure.example.com/hook/" + unsafeHookToken + "\n    urls:\n      metadata: http://169.254.169.254/latest/meta-data/\n      gcp: https://metadata.google.internal/computeMetadata/v1/\n      empty: \"\"\n"
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(yamlBody), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APINOT_WEBHOOK_URL", "ftp://hooks.example.com/"+envHookToken)

	report := config.ValidateConfig(config.ValidateOptions{Dir: projDir})
	if !report.HasErrors() {
		t.Fatalf("expected unsafe webhook errors, got none")
	}
	if len(report.Webhooks) != 5 {
		t.Fatalf("expected 5 webhook checks (local, 3 urls, env), got %d", len(report.Webhooks))
	}
	for _, wh := range report.Webhooks {
		if wh.Valid {
			t.Fatalf("expected webhook %s to fail validation", wh.Name)
		}
		if strings.Contains(wh.Error, unsafeHookToken) || strings.Contains(wh.Error, envHookToken) {
			t.Fatalf("webhook error leaked secret token: %s", wh.Error)
		}
		if strings.Contains(wh.RedactedURL, unsafeHookToken) || strings.Contains(wh.RedactedURL, envHookToken) {
			t.Fatalf("redacted URL leaked secret token: %s", wh.RedactedURL)
		}
	}
	for _, e := range report.Errors {
		if strings.Contains(e.Message, unsafeHookToken) || strings.Contains(e.Message, envHookToken) {
			t.Fatalf("error message leaked secret token: %s", e.Message)
		}
	}
}

func TestValidateConfigOverrideEnvVarsAndSecretSafety(t *testing.T) {
	isolateValidationEnv(t)
	projDir := t.TempDir()

	const defaultSecret = "sk_live_default_secret_abc123"
	const rawSecretInEnvField = "sk_live_pasted_directly_987654"
	const badEnvWithSpaces = "BAD ENV VALUE SECRET 12345"

	if err := os.WriteFile(filepath.Join(projDir, ".env"), []byte("PAYSTACK_SECRET_KEY="+defaultSecret+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// 1. Missing override must NOT silently fall back to default PAYSTACK_SECRET_KEY.
	// 2. Unsupported override field (api_key_env on paystack) must fail.
	// 3. Invalid env var name containing spaces/secret must fail AND be redacted.
	yamlBody := `version: 1
providers:
  africas_talking:
    enabled: true
    api_key_env: "` + badEnvWithSpaces + `"
  paystack:
    enabled: true
    api_key_env: WRONG_FIELD_FOR_PAYSTACK
checks:
  - name: paystack-prod
    provider: paystack
    secret_key_env: PAYSTACK_PROD_KEY
  - name: openai-bad
    provider: openai
    api_key_env: "sk-proj-not-an-env-var-name"
`
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(yamlBody), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", rawSecretInEnvField)

	report := config.ValidateConfig(config.ValidateOptions{Dir: projDir})
	if !report.HasErrors() {
		t.Fatalf("expected override validation errors, got none")
	}
	if !report.HasWarnings() {
		t.Fatalf("expected missing credential warning for paystack-prod override, got none")
	}

	foundPaystackProdMissing := false
	for _, p := range report.Providers {
		if p.Target == "paystack-prod" {
			foundPaystackProdMissing = true
			if p.Status != "missing" {
				t.Fatalf("expected paystack-prod to be 'missing' when PAYSTACK_PROD_KEY is unset (even though PAYSTACK_SECRET_KEY is set), got %q", p.Status)
			}
			if len(p.Credentials) != 1 || p.Credentials[0].EnvVar != "PAYSTACK_PROD_KEY" || !p.Credentials[0].IsOverride {
				t.Fatalf("unexpected credential check for paystack-prod: %+v", p.Credentials)
			}
		}
	}
	if !foundPaystackProdMissing {
		t.Fatalf("expected paystack-prod entry in report.Providers")
	}

	// Ensure no raw secrets appear anywhere in Errors, Warnings, or Providers.
	for _, e := range report.Errors {
		if strings.Contains(e.Message, badEnvWithSpaces) || strings.Contains(e.Message, defaultSecret) || strings.Contains(e.Message, rawSecretInEnvField) {
			t.Fatalf("error leaked secret: %s", e.Message)
		}
	}
	for _, w := range report.Warnings {
		if strings.Contains(w.Message, badEnvWithSpaces) || strings.Contains(w.Message, defaultSecret) || strings.Contains(w.Message, rawSecretInEnvField) {
			t.Fatalf("warning leaked secret: %s", w.Message)
		}
	}
}

func TestValidateConfigMergesGlobalAndLocalProviders(t *testing.T) {
	isolateValidationEnv(t)
	projDir := t.TempDir()

	globalPath := config.GetGlobalConfigPath()
	if err := os.MkdirAll(filepath.Dir(globalPath), 0700); err != nil {
		t.Fatal(err)
	}

	globalYAML := `version: 1
providers:
  twilio:
    enabled: false
  paystack:
    secret_key_env: GLOBAL_PAYSTACK_KEY
  termii:
    api_key_env: GLOBAL_TERMII_KEY
  daraja:
    environment: production
  openai:
    enabled: false
`
	if err := os.WriteFile(globalPath, []byte(globalYAML), 0600); err != nil {
		t.Fatal(err)
	}

	localYAML := `version: 1
providers:
  paystack:
    warn_below:
      KES: 2000
  openai:
    enabled: true
`
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(localYAML), 0600); err != nil {
		t.Fatal(err)
	}

	envBody := strings.Join([]string{
		"TWILIO_ACCOUNT_SID=AC00000000000000000000000000000000",
		"TWILIO_AUTH_TOKEN=twilio_auth_secret_123456",
		"GLOBAL_PAYSTACK_KEY=sk_live_global_paystack_123456",
		"TERMII_API_KEY=termii_default_should_not_be_used_123456",
		"MPESA_CONSUMER_KEY=mpesa_key_123456",
		"MPESA_CONSUMER_SECRET=mpesa_secret_123456",
		"MPESA_ENV=invalid_env",
		"OPENAI_API_KEY=openai_test_secret_123456",
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(projDir, ".env"), []byte(envBody), 0600); err != nil {
		t.Fatal(err)
	}

	report := config.ValidateConfig(config.ValidateOptions{Dir: projDir})
	if report.HasErrors() {
		t.Fatalf("expected merged global+local config to have 0 errors, got: %+v", report.Errors)
	}

	byTarget := make(map[string]config.TargetReadiness, len(report.Providers))
	for _, p := range report.Providers {
		byTarget[p.Target] = p
	}

	if tw, ok := byTarget["twilio"]; !ok || tw.Status != "disabled" || tw.Enabled {
		t.Fatalf("expected twilio to be disabled by global config, got: %+v (present=%v)", tw, ok)
	}
	if ps, ok := byTarget["paystack"]; !ok || ps.Status != "ready" || len(ps.Credentials) != 1 || !ps.Credentials[0].IsOverride || ps.Credentials[0].EnvVar != "GLOBAL_PAYSTACK_KEY" {
		t.Fatalf("expected paystack to retain global override GLOBAL_PAYSTACK_KEY, got: %+v (present=%v)", ps, ok)
	}
	if tm, ok := byTarget["termii"]; !ok || tm.Status != "missing" || len(tm.Credentials) != 1 || !tm.Credentials[0].IsOverride || tm.Credentials[0].EnvVar != "GLOBAL_TERMII_KEY" {
		t.Fatalf("expected termii to report missing global override GLOBAL_TERMII_KEY, got: %+v (present=%v)", tm, ok)
	}
	if dj, ok := byTarget["daraja"]; !ok || dj.Status != "ready" {
		t.Fatalf("expected daraja to be ready with global environment=production overriding invalid MPESA_ENV, got: %+v (present=%v)", dj, ok)
	}
	if oa, ok := byTarget["openai"]; !ok || oa.Status != "ready" || !oa.Enabled {
		t.Fatalf("expected local enabled: true to override global disabled openai, got: %+v (present=%v)", oa, ok)
	}

	foundTermiiWarning := false
	for _, w := range report.Warnings {
		if w.Scope == "provider.termii" && strings.Contains(w.Message, "GLOBAL_TERMII_KEY") {
			foundTermiiWarning = true
		}
	}
	if !foundTermiiWarning {
		t.Fatalf("expected warning for missing GLOBAL_TERMII_KEY on provider.termii, got: %+v", report.Warnings)
	}
}

func TestValidateConfigSanitizesInlineParseErrors(t *testing.T) {
	isolateValidationEnv(t)
	projDir := t.TempDir()

	const dotenvSecret = "dotenv_inline_secret_12345"
	const yamlAPISecret = "yaml_inline_secret_98765"
	const yamlTokenSecret = "yaml_token_secret_54321"

	// Malformed .env containing an inline secret query parameter.
	badEnv := "FOO=\"https://api.example.com/v1?api_key=" + dotenvSecret + "\n"
	if err := os.WriteFile(filepath.Join(projDir, ".env"), []byte(badEnv), 0600); err != nil {
		t.Fatal(err)
	}

	// Strict YAML error that echoes an unrecognized field containing inline ?api_key=...&token=...
	badYAML := "version: 1\n\"https://api.example.com/v1?api_key=" + yamlAPISecret + "&token=" + yamlTokenSecret + "\": true\n"
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(badYAML), 0600); err != nil {
		t.Fatal(err)
	}

	report := config.ValidateConfig(config.ValidateOptions{Dir: projDir})
	if !report.HasErrors() {
		t.Fatalf("expected parse errors from malformed .env and .apinot.yaml")
	}

	var sawEnvErr, sawYAMLErr bool
	for _, e := range report.Errors {
		if e.Scope == "env" {
			sawEnvErr = true
		}
		if e.Scope == "yaml" {
			sawYAMLErr = true
			if !strings.Contains(e.Message, "api_key=***") || !strings.Contains(e.Message, "token=***") {
				t.Fatalf("expected yaml error to mask inline secrets with ***, got: %s", e.Message)
			}
		}
		for _, secret := range []string{dotenvSecret, yamlAPISecret, yamlTokenSecret} {
			if strings.Contains(e.Message, secret) {
				t.Fatalf("error message leaked inline secret %q: %s", secret, e.Message)
			}
		}
	}
	if !sawEnvErr || !sawYAMLErr {
		t.Fatalf("expected both env and yaml errors, got: %+v", report.Errors)
	}
}
