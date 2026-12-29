package config_test

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/config"
)

func setTempHome(t *testing.T) string {
	t.Helper()
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(fakeHome, ".config"))
	return fakeHome
}

func TestRedact(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"", "(empty)"},
		{"abc", "***"},
		{"abcdef", "***"},
		{"abcdefgh", "abc...fgh"},
		{"sk_live_1234567890abcdef", "sk_...def"},
	}

	for _, tc := range tests {
		got := config.Redact(tc.input)
		if got != tc.expected {
			t.Errorf("Redact(%q) = %q, expected %q", tc.input, got, tc.expected)
		}
	}
}

func TestSecretResolver(t *testing.T) {
	tempDir := t.TempDir()
	envPath := filepath.Join(tempDir, ".env")
	envContent := "AT_API_KEY=test_at_key_123\nPAYSTACK_SECRET=test_paystack_secret_456\nCUSTOM_AT_KEY=override_key_999\n"

	if err := os.WriteFile(envPath, []byte(envContent), 0644); err != nil {
		t.Fatalf("failed to write test .env: %v", err)
	}

	resolver := config.NewSecretResolver(tempDir)

	if val := resolver.Get("AT_API_KEY"); val != "test_at_key_123" {
		t.Errorf("expected 'test_at_key_123', got %q", val)
	}

	val, matchedAlias := resolver.ResolveFirst("PAYSTACK_SECRET_KEY", "PAYSTACK_SECRET", "PAYSTACK_KEY")
	if val != "test_paystack_secret_456" || matchedAlias != "PAYSTACK_SECRET" {
		t.Errorf("expected ('test_paystack_secret_456', 'PAYSTACK_SECRET'), got (%q, %q)", val, matchedAlias)
	}

	overrideVal, overrideKey := resolver.ResolveWithOverride("CUSTOM_AT_KEY", "AT_API_KEY")
	if overrideVal != "override_key_999" || overrideKey != "CUSTOM_AT_KEY" {
		t.Errorf("expected ('override_key_999', 'CUSTOM_AT_KEY'), got (%q, %q)", overrideVal, overrideKey)
	}

	if val := resolver.Get("NON_EXISTENT_KEY"); val != "" {
		t.Errorf("expected empty string for missing key, got %q", val)
	}
}

func TestSanitizeError(t *testing.T) {
	termiiErr := &url.Error{
		Op:  "Get",
		URL: "https://api.ng.termii.com/api/get-balance?api_key=SUPER_SECRET_TERMII_KEY",
		Err: errors.New("dial tcp: i/o timeout"),
	}
	sanitized := config.SanitizeError(termiiErr)
	if strings.Contains(sanitized, "SUPER_SECRET_TERMII_KEY") {
		t.Fatalf("SanitizeError leaked Termii api_key: %s", sanitized)
	}
	if !strings.Contains(sanitized, "api.ng.termii.com") {
		t.Fatalf("SanitizeError stripped host unexpectedly: %s", sanitized)
	}

	discordErr := &url.Error{
		Op:  "Post",
		URL: "https://discord.com/api/webhooks/131234567890/SECRET_DISCORD_TOKEN_XYZ",
		Err: errors.New("connection refused"),
	}
	sanitizedDiscord := config.SanitizeError(discordErr)
	if strings.Contains(sanitizedDiscord, "SECRET_DISCORD_TOKEN_XYZ") {
		t.Fatalf("SanitizeError leaked Discord token: %s", sanitizedDiscord)
	}
}

func TestValidateWebhookURL(t *testing.T) {
	valid := []string{
		"https://discord.com/api/webhooks/123/abc",
		"https://hooks.slack.com/services/T00/B00/X00",
		"http://localhost:8080/hook",
	}
	for _, u := range valid {
		if err := config.ValidateWebhookURL(u); err != nil {
			t.Errorf("expected valid URL %q, got error: %v", u, err)
		}
	}

	invalid := []string{
		"",
		"not-a-url",
		"file:///etc/passwd",
		"ftp://example.com/hook",
		"https://",
	}
	for _, u := range invalid {
		if err := config.ValidateWebhookURL(u); err == nil {
			t.Errorf("expected error for invalid URL %q, got nil", u)
		}
	}
}

// Webhook URLs embed secret tokens in their path/query, so a validation
// error must never echo the raw URL back to the terminal or logs.
func TestValidateWebhookURLErrorDoesNotEchoSecret(t *testing.T) {
	cases := []string{
		// Plain http to a remote host: rejected, but the token must not leak.
		"http://hooks.slack.com/services/T000/B000/synthetic-secret-token?api_key=synthetic-query-secret",
		// Unparseable URL (bad port): the wrapped parse error must not leak it either.
		"https://hooks.slack.com:badport/services/T000/B000/synthetic-secret-token",
		// Credentials in userinfo must not leak.
		"http://user:synthetic-password@hooks.slack.com/services/T000/B000/synthetic-secret-token",
	}
	for _, raw := range cases {
		err := config.ValidateWebhookURL(raw)
		if err == nil {
			t.Fatalf("expected ValidateWebhookURL to reject %q", raw)
		}
		for _, secret := range []string{"synthetic-secret-token", "synthetic-query-secret", "synthetic-password"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("ValidateWebhookURL error leaked %q: %v", secret, err)
			}
		}
	}
}

func TestDeleteWebhookDoesNotResurrectAndPermissions(t *testing.T) {
	setTempHome(t)

	discordURL := "https://discord.com/api/webhooks/111/secret_discord"
	slackURL := "https://hooks.slack.com/services/T11/B11/secret_slack"

	if err := config.SaveGlobalWebhook("discord", discordURL); err != nil {
		t.Fatalf("SaveGlobalWebhook discord failed: %v", err)
	}
	if err := config.SaveGlobalWebhook("slack", slackURL); err != nil {
		t.Fatalf("SaveGlobalWebhook slack failed: %v", err)
	}

	// Verify file permissions are restrictive 0600
	info, err := os.Stat(config.GetGlobalConfigPath())
	if err != nil {
		t.Fatalf("stat global config failed: %v", err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Fatalf("expected global config permissions 0600, got %o", perm)
		}
	}

	deleted, err := config.DeleteGlobalWebhook("slack")
	if err != nil || !deleted {
		t.Fatalf("DeleteGlobalWebhook slack failed: deleted=%v err=%v", deleted, err)
	}

	resolved := config.ResolveWebhooks("", nil, nil)
	if len(resolved) != 1 {
		t.Fatalf("expected exactly 1 webhook after deleting slack, got %d: %+v", len(resolved), resolved)
	}
	if resolved[0].URL != discordURL {
		t.Fatalf("expected remaining webhook %q, got %q", discordURL, resolved[0].URL)
	}
}

func TestThresholdFallbackAndPrecedence(t *testing.T) {
	setTempHome(t)
	projDir := t.TempDir()

	// 1. No custom config -> built-in defaults
	cfg, err := config.LoadConfig(projDir)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.Providers["africas_talking"].MinBalanceKES != 500.0 {
		t.Fatalf("expected AT default 500.0, got %v", cfg.Providers["africas_talking"].MinBalanceKES)
	}
	if cfg.Providers["mobilesasa"].MinUnits != 300 {
		t.Fatalf("expected Mobile Sasa default 300, got %v", cfg.Providers["mobilesasa"].MinUnits)
	}
	if cfg.Providers["twilio"].MinBalanceUSD != 5.0 {
		t.Fatalf("expected Twilio default 5.0, got %v", cfg.Providers["twilio"].MinBalanceUSD)
	}

	// 2. Save global threshold for AT -> overrides AT while others remain at defaults
	id, err := config.SaveGlobalThreshold("at", 2500, "")
	if err != nil || id != "africas_talking" {
		t.Fatalf("SaveGlobalThreshold failed: id=%q err=%v", id, err)
	}
	cfg, err = config.LoadConfig(projDir)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.Providers["africas_talking"].MinBalanceKES != 2500.0 {
		t.Fatalf("expected global AT threshold 2500.0, got %v", cfg.Providers["africas_talking"].MinBalanceKES)
	}
	if cfg.Providers["twilio"].MinBalanceUSD != 5.0 {
		t.Fatalf("expected Twilio to remain at default 5.0, got %v", cfg.Providers["twilio"].MinBalanceUSD)
	}

	// 3. Local .apinot.yaml without AT threshold inherits global 2500, while Paystack override takes precedence
	localYAML := "version: 1\nproviders:\n  africas_talking:\n    enabled: true\n  paystack:\n    enabled: true\n    min_balance_kes: 9000\n"
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(localYAML), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.LoadConfig(projDir)
	if err != nil {
		t.Fatalf("LoadConfig with local yaml failed: %v", err)
	}
	if cfg.Providers["africas_talking"].MinBalanceKES != 2500.0 {
		t.Fatalf("expected local omitting threshold to inherit global 2500.0, got %v", cfg.Providers["africas_talking"].MinBalanceKES)
	}
	if cfg.Providers["paystack"].MinBalanceKES != 9000.0 {
		t.Fatalf("expected local Paystack threshold 9000.0, got %v", cfg.Providers["paystack"].MinBalanceKES)
	}

	// 4. Local override on AT beats global 2500
	if _, err := config.SaveLocalThreshold(projDir, "at", 4000, ""); err != nil {
		t.Fatalf("SaveLocalThreshold failed: %v", err)
	}
	cfg, _ = config.LoadConfig(projDir)
	if cfg.Providers["africas_talking"].MinBalanceKES != 4000.0 {
		t.Fatalf("expected local AT threshold 4000.0, got %v", cfg.Providers["africas_talking"].MinBalanceKES)
	}

	// 5. CLI --threshold override beats local and global
	if _, err := config.ParseThresholdArg(cfg, "at=7500"); err != nil {
		t.Fatalf("ParseThresholdArg failed: %v", err)
	}
	if cfg.Providers["africas_talking"].MinBalanceKES != 7500.0 {
		t.Fatalf("expected CLI override 7500.0, got %v", cfg.Providers["africas_talking"].MinBalanceKES)
	}

	// 6. Delete local & global thresholds -> reverts cleanly back to default 500.0
	_, _, _ = config.DeleteLocalThreshold(projDir, "at")
	_, deleted, err := config.DeleteGlobalThreshold("at")
	if err != nil || !deleted {
		t.Fatalf("DeleteGlobalThreshold failed: deleted=%v err=%v", deleted, err)
	}
	cfg, _ = config.LoadConfig(projDir)
	if cfg.Providers["africas_talking"].MinBalanceKES != 500.0 {
		t.Fatalf("expected AT to revert to default 500.0, got %v", cfg.Providers["africas_talking"].MinBalanceKES)
	}

	// 7. Reject invalid thresholds (negative/zero and health-probe-only providers)
	if _, err := config.SaveGlobalThreshold("at", 0, ""); err == nil {
		t.Fatalf("expected error for zero threshold")
	}
	if _, err := config.SaveGlobalThreshold("daraja", 100, ""); err == nil {
		t.Fatalf("expected error for health probe provider daraja")
	}
}

func TestStrictYAMLKnownFieldsAndExampleValid(t *testing.T) {
	setTempHome(t)
	projDir := t.TempDir()

	// Typo in config key should fail loudly under KnownFields(true)
	badYAML := "version: 1\nproviders:\n  africas_talking:\n    enbled: true\n"
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(badYAML), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadConfig(projDir); err == nil {
		t.Fatalf("expected strict YAML parser to reject unknown field 'enbled'")
	}

	// Copy repo .apinot.example.yaml into projDir and verify it parses cleanly
	exampleBytes, err := os.ReadFile(filepath.Join("..", "..", ".apinot.example.yaml"))
	if err != nil {
		t.Fatalf("failed to read .apinot.example.yaml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), exampleBytes, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadConfig(projDir); err != nil {
		t.Fatalf("expected .apinot.example.yaml to pass strict YAML parsing, got: %v", err)
	}
}

func TestStrictYAMLRejectsSecondDocument(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	projDir := t.TempDir()

	// A second YAML document must not be silently ignored: everything after
	// the "---" separator (here a threshold override) would otherwise never
	// take effect, and a later threshold save would drop it from the file.
	multiDoc := "version: 1\nproviders:\n  twilio:\n    min_balance_usd: 5\n---\nproviders:\n  twilio:\n    min_balance_usd: 99\n"
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(multiDoc), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadConfig(projDir); err == nil {
		t.Fatalf("expected strict YAML parser to reject a second document instead of silently ignoring it")
	}

	// A single document with an explicit document marker still parses.
	singleDoc := "---\nversion: 1\nproviders:\n  twilio:\n    min_balance_usd: 7\n"
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(singleDoc), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadConfig(projDir)
	if err != nil {
		t.Fatalf("expected single-document config to parse, got: %v", err)
	}
	if got := cfg.Providers["twilio"].MinBalanceUSD; got != 7 {
		t.Fatalf("expected twilio min_balance_usd 7, got %v", got)
	}
}

func TestScrubSecrets(t *testing.T) {
	dir := t.TempDir()
	secretVal := "sk_live_SUPER_SECRET_VALUE_98765"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("PAYSTACK_SECRET_KEY="+secretVal+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	resolver := config.NewSecretResolver(dir)
	got := resolver.Get("PAYSTACK_SECRET_KEY")
	if got != secretVal {
		t.Fatalf("expected resolved secret, got %q", got)
	}

	scrubbed := config.ScrubSecrets("upstream echoed token "+secretVal+" in body", resolver.ResolvedSecrets())
	if strings.Contains(scrubbed, secretVal) {
		t.Fatalf("ScrubSecrets did not redact resolved secret: %s", scrubbed)
	}
	if !strings.Contains(scrubbed, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] placeholder, got: %s", scrubbed)
	}
}

// Plain configuration values (MPESA_ENV, TERMII_BASE_URL) are quoted back in
// diagnostics, so resolving them must not record them as secrets; otherwise
// ScrubSecrets redacts the very value the error asks the user to fix, e.g.
// `unsupported daraja environment "[REDACTED]"`.
func TestResolveFirstNonSecretNotScrubbed(t *testing.T) {
	t.Setenv("MPESA_ENV", "staging")
	t.Setenv("PAYSTACK_SECRET_KEY", "sk_live_SUPER_SECRET_VALUE_98765")
	resolver := config.NewSecretResolver(t.TempDir())

	envVal, _ := resolver.ResolveFirstNonSecret("MPESA_ENV", "DARAJA_ENV")
	if envVal != "staging" {
		t.Fatalf("expected resolved env value, got %q", envVal)
	}
	if _, alias := resolver.ResolveFirst("PAYSTACK_SECRET_KEY"); alias != "PAYSTACK_SECRET_KEY" {
		t.Fatalf("expected secret alias to resolve, got %q", alias)
	}

	msg := config.ScrubSecrets(
		`unsupported daraja environment "staging" (key sk_live_SUPER_SECRET_VALUE_98765)`,
		resolver.ResolvedSecrets(),
	)
	if !strings.Contains(msg, `"staging"`) {
		t.Fatalf("non-secret env value was scrubbed from diagnostic: %s", msg)
	}
	if strings.Contains(msg, "sk_live_SUPER_SECRET_VALUE_98765") {
		t.Fatalf("secret value was not scrubbed: %s", msg)
	}
}

func TestConfigAndEnvOptionsAndCurrencyThresholds(t *testing.T) {
	setTempHome(t)
	projDir := t.TempDir()

	// Write .env file, verify --no-dotenv ignores it and falls back only to host env
	if err := os.WriteFile(filepath.Join(projDir, ".env"), []byte("PAYSTACK_SECRET_KEY=dotenv_only_123456\n"), 0644); err != nil {
		t.Fatal(err)
	}
	resNoDotenv, err := config.NewSecretResolverWithOptions(projDir, "", true)
	if err != nil {
		t.Fatalf("NewSecretResolverWithOptions failed: %v", err)
	}
	if val := resNoDotenv.Get("PAYSTACK_SECRET_KEY"); val != "" {
		t.Fatalf("expected --no-dotenv to ignore .env file, got %q", val)
	}

	// Missing explicit --env-file and --config must fail loudly
	if _, err := config.NewSecretResolverWithOptions(projDir, filepath.Join(projDir, "missing.env"), false); err == nil {
		t.Fatalf("expected error for missing explicit --env-file")
	}
	if _, err := config.LoadConfigFromPath(projDir, filepath.Join(projDir, "missing.yaml")); err == nil {
		t.Fatalf("expected error for missing explicit --config")
	}

	// Verify explicit config populates ExplicitProviders and currency-aware warn_below / critical_below
	customCfgPath := filepath.Join(projDir, "custom.yaml")
	customYAML := `version: 1
providers:
  paystack:
    enabled: true
    warn_below:
      NGN: 50000
      USD: 25
    critical_below:
      NGN: 10000
`
	if err := os.WriteFile(customCfgPath, []byte(customYAML), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadConfigFromPath(projDir, customCfgPath)
	if err != nil {
		t.Fatalf("LoadConfigFromPath failed: %v", err)
	}
	if !cfg.ExplicitProviders["paystack"] {
		t.Fatalf("expected paystack in ExplicitProviders")
	}
	warnNGN, critNGN, hasCrit := cfg.Providers["paystack"].ResolveCurrencyThresholds("ngn", 5000)
	if warnNGN != 50000 || critNGN != 10000 || !hasCrit {
		t.Fatalf("unexpected NGN thresholds: warn=%v crit=%v hasCrit=%v", warnNGN, critNGN, hasCrit)
	}
	warnUSD, _, hasUSDCrit := cfg.Providers["paystack"].ResolveCurrencyThresholds("USD", 5)
	if warnUSD != 25 || hasUSDCrit {
		t.Fatalf("unexpected USD thresholds: warn=%v hasCrit=%v", warnUSD, hasUSDCrit)
	}
}

func TestNamedChecksValidation(t *testing.T) {
	setTempHome(t)
	projDir := t.TempDir()

	validYAML := `version: 1
checks:
  - name: paystack-ke
    provider: paystack
    secret_key_env: PAYSTACK_KE_KEY
    tags: [prod, kenya]
    warn_below:
      KES: 8000
  - name: paystack-ng
    provider: paystack
    secret_key_env: PAYSTACK_NG_KEY
    tags: [prod, nigeria]
`
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(validYAML), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadConfig(projDir)
	if err != nil {
		t.Fatalf("expected valid checks yaml to parse, got: %v", err)
	}
	if len(cfg.Checks) != 2 || cfg.Checks[0].Name != "paystack-ke" || cfg.Checks[1].Name != "paystack-ng" {
		t.Fatalf("unexpected parsed checks: %+v", cfg.Checks)
	}

	// Duplicate names must fail loudly
	dupYAML := "version: 1\nchecks:\n  - name: same\n    provider: paystack\n  - name: same\n    provider: twilio\n"
	dupPath := filepath.Join(projDir, "dup.yaml")
	_ = os.WriteFile(dupPath, []byte(dupYAML), 0644)
	if _, err := config.LoadConfigFromPath(projDir, dupPath); err == nil {
		t.Fatalf("expected duplicate check name to fail")
	}

	// Unknown provider must fail loudly
	unkYAML := "version: 1\nchecks:\n  - name: bad\n    provider: not_a_real_provider\n"
	unkPath := filepath.Join(projDir, "unk.yaml")
	_ = os.WriteFile(unkPath, []byte(unkYAML), 0644)
	if _, err := config.LoadConfigFromPath(projDir, unkPath); err == nil {
		t.Fatalf("expected unknown provider in checks to fail")
	}
}

func TestQAConfigAndSecurityRegressions(t *testing.T) {
	setTempHome(t)
	projDir := t.TempDir()

	// 1. SaveLocalThreshold when .apinot.yaml does not exist must NOT enable unrelated providers
	if _, err := config.SaveLocalThreshold(projDir, "at", 2500, ""); err != nil {
		t.Fatalf("SaveLocalThreshold failed: %v", err)
	}
	cfg, err := config.LoadConfig(projDir)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.ExplicitProviders["paystack"] || cfg.ExplicitProviders["twilio"] || cfg.ExplicitProviders["africas_talking"] {
		t.Fatalf("expected SaveLocalThreshold not to enable unrelated providers: %+v", cfg.ExplicitProviders)
	}
	// Setting only threshold in YAML without `enabled: false` must keep provider enabled if detected
	if !cfg.Providers["africas_talking"].IsEnabled() {
		t.Fatalf("expected africas_talking IsEnabled()=true when enabled is omitted")
	}

	// 2. Local threshold source provenance reports "custom (local)" vs global vs default
	localOnly, err := config.LoadLocalConfigFile(projDir)
	if err != nil {
		t.Fatalf("LoadLocalConfigFile failed: %v", err)
	}
	_, src := config.FormatThresholdWithSource("africas_talking", cfg.Providers["africas_talking"], nil, localOnly)
	if src != "custom (local)" {
		t.Fatalf("expected 'custom (local)', got %q", src)
	}

	// 3. Unknown provider key in local providers: map fails strictly
	badYAML := "version: 1\nproviders:\n  paystck:\n    min_balance_kes: 5000\n"
	badPath := filepath.Join(projDir, "unknown_prov.yaml")
	_ = os.WriteFile(badPath, []byte(badYAML), 0644)
	if _, err := config.LoadConfigFromPath(projDir, badPath); err == nil {
		t.Fatalf("expected unknown provider key 'paystck' to fail")
	}

	// 4. ResolveWithOverride must NOT silently fall back to default env var when override is missing
	_ = os.WriteFile(filepath.Join(projDir, ".env"), []byte("PAYSTACK_SECRET_KEY=default_key_12345\n"), 0644)
	res := config.NewSecretResolver(projDir)
	if v, _ := res.ResolveWithOverride("PAYSTACK_NG_KEY", "PAYSTACK_SECRET_KEY"); v != "" {
		t.Fatalf("expected missing explicit override env to return empty (no cross-account fallback), got %q", v)
	}

	// 5. URL-encoded ScrubSecrets & UTF-8 Redact
	encSecret := "sec+ret/val=123"
	scrubbed := config.ScrubSecrets("err?key=sec%2Bret%2Fval%3D123", []string{encSecret})
	if strings.Contains(scrubbed, "sec%2B") {
		t.Fatalf("expected URL-escaped secret to be scrubbed, got %q", scrubbed)
	}
	if r := config.Redact("🔑alpha🔑omega🔑"); !strings.Contains(r, "...") {
		t.Fatalf("unexpected UTF-8 Redact result: %q", r)
	}

	// 6. SSRF / HTTPS webhook validation
	for _, blocked := range []string{
		"http://example.com/hook",
		"http://169.254.169.254/latest/meta-data/",
		"https://metadata.google.internal/computeMetadata/v1/",
	} {
		if err := config.ValidateWebhookURL(blocked); err == nil {
			t.Fatalf("expected ValidateWebhookURL to block %q", blocked)
		}
	}

	// 7. Non-USD currency fallback does not falsely apply MinBalanceKES to GBP/EUR
	pCfg := config.ProviderConfig{MinBalanceKES: 5000}
	if w, _, _ := pCfg.ResolveCurrencyThresholds("GBP", 5.0); w != 5.0 {
		t.Fatalf("expected GBP default warn 5.0 (not KES 5000), got %v", w)
	}
}

func TestLoadConfigRejectsDuplicateProviderAliases(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	projDir := t.TempDir()
	dupYAML := "version: 1\nproviders:\n  at:\n    min_balance_kes: 111\n  africas_talking:\n    min_balance_kes: 222\n"
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(dupYAML), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadConfig(projDir); err == nil {
		t.Fatalf("expected duplicate provider aliases in local config to fail")
	} else if !strings.Contains(err.Error(), "duplicate provider entry") {
		t.Fatalf("expected duplicate provider entry error, got: %v", err)
	}
	globalDir := filepath.Join(fakeHome, ".config", "apinot")
	if err := os.MkdirAll(globalDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(globalDir, "config.yaml"), []byte(dupYAML), 0644); err != nil {
		t.Fatal(err)
	}
	emptyProj := t.TempDir()
	if _, err := config.LoadConfig(emptyProj); err == nil {
		t.Fatalf("expected duplicate provider aliases in global config to fail")
	} else if !strings.Contains(err.Error(), "duplicate provider entry") {
		t.Fatalf("expected duplicate provider entry error, got: %v", err)
	}
}

func TestThresholdCommandsCanonicalizeProviderAlias(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	projDir := t.TempDir()
	aliasYAML := "version: 1\nproviders:\n  at:\n    min_balance_kes: 111\n    api_key_env: CUSTOM_AT_KEY\n"
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(aliasYAML), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.SaveLocalThreshold(projDir, "at", 333, ""); err != nil {
		t.Fatalf("SaveLocalThreshold failed: %v", err)
	}
	cfg, err := config.LoadConfig(projDir)
	if err != nil {
		t.Fatalf("LoadConfig after SaveLocalThreshold failed: %v", err)
	}
	if got := cfg.Providers["africas_talking"].MinBalanceKES; got != 333 {
		t.Fatalf("expected saved threshold 333, got %v", got)
	}
	if got := cfg.Providers["africas_talking"].APIKeyEnv; got != "CUSTOM_AT_KEY" {
		t.Fatalf("expected alias entry fields to be preserved, api_key_env=%q", got)
	}
	if err := os.WriteFile(filepath.Join(projDir, ".apinot.yaml"), []byte(aliasYAML), 0644); err != nil {
		t.Fatal(err)
	}
	_, deleted, err := config.DeleteLocalThreshold(projDir, "at")
	if err != nil {
		t.Fatalf("DeleteLocalThreshold failed: %v", err)
	}
	if !deleted {
		t.Fatalf("expected DeleteLocalThreshold to remove alias-key threshold")
	}
	cfg, err = config.LoadConfig(projDir)
	if err != nil {
		t.Fatalf("LoadConfig after DeleteLocalThreshold failed: %v", err)
	}
	if got := cfg.Providers["africas_talking"].MinBalanceKES; got != 500 {
		t.Fatalf("expected threshold to revert to default 500, got %v", got)
	}
	if got := cfg.Providers["africas_talking"].APIKeyEnv; got != "CUSTOM_AT_KEY" {
		t.Fatalf("expected non-threshold fields to survive delete, api_key_env=%q", got)
	}
}
