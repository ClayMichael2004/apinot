package commands

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/config"
)

func runConfigMutation(t *testing.T, args ...string) (string, error) {
	t.Helper()
	resetConfigMutationFlags()
	t.Cleanup(resetConfigMutationFlags)
	return executeRootCaptured(t, args...)
}

func lineContaining(output, needle string) string {
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, needle) {
			return line
		}
	}
	return ""
}

func TestConfigWebhookSetUnsetClearValidationAndRedaction(t *testing.T) {
	isolateCommandEnv(t)
	const (
		urlOne    = "https://hooks.example.com/webhook/fake_global_secret_111111"
		urlTwo    = "https://alerts.example.com/hook/fake_global_secret_222222"
		secretOne = "fake_global_secret_111111"
		secretTwo = "fake_global_secret_222222"
	)

	out, err := runConfigMutation(t, "config", "set", "webhook", "alerts", urlOne)
	if err != nil {
		t.Fatalf("config set webhook failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Webhook saved successfully") {
		t.Fatalf("expected save confirmation, got:\n%s", out)
	}
	if !strings.Contains(out, "alerts") || !strings.Contains(out, config.Redact(urlOne)) {
		t.Fatalf("expected named webhook and masked URL, got:\n%s", out)
	}
	if strings.Contains(out, secretOne) || strings.Contains(out, urlOne) {
		t.Fatalf("raw webhook URL leaked in stdout:\n%s", out)
	}
	info, err := os.Stat(config.GetGlobalConfigPath())
	if err != nil {
		t.Fatalf("expected global config file: %v", err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Fatalf("global config permissions = %o, want 0600", perm)
		}
	}

	out, err = runConfigMutation(t, "config", "set", "webhook", urlTwo)
	if err != nil {
		t.Fatalf("config set default webhook failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "default") || !strings.Contains(out, config.Redact(urlTwo)) {
		t.Fatalf("expected default-named masked webhook, got:\n%s", out)
	}
	if strings.Contains(out, secretTwo) || strings.Contains(out, urlTwo) {
		t.Fatalf("raw webhook URL leaked in stdout:\n%s", out)
	}

	out, err = runConfigMutation(t, "config", "set", "webhook", "--local", "alerts", urlOne)
	if err == nil || !strings.Contains(err.Error(), "--local is only supported") {
		t.Fatalf("expected --local webhook rejection, got err=%v out=%s", err, out)
	}

	out, err = runConfigMutation(t, "config", "unset", "webhook", "alerts")
	if err != nil {
		t.Fatalf("config unset webhook failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, `Removed webhook "alerts".`) {
		t.Fatalf("expected removal confirmation, got:\n%s", out)
	}
	cfg, err := config.LoadGlobalConfig()
	if err != nil || cfg == nil {
		t.Fatalf("load global config: cfg=%v err=%v", cfg, err)
	}
	if _, exists := cfg.Alerts.Webhook.URLs["alerts"]; exists {
		t.Fatalf("expected alerts webhook removed, got %+v", cfg.Alerts.Webhook.URLs)
	}
	if cfg.Alerts.Webhook.URLs["default"] != urlTwo {
		t.Fatalf("expected default webhook preserved, got %+v", cfg.Alerts.Webhook.URLs)
	}

	out, err = runConfigMutation(t, "config", "unset", "webhook", "alerts")
	if err != nil {
		t.Fatalf("second unset should be a no-op: %v", err)
	}
	if !strings.Contains(out, `No webhook named "alerts" found`) {
		t.Fatalf("expected missing-webhook message, got:\n%s", out)
	}

	out, err = runConfigMutation(t, "config", "unset", "webhook", "--local", "default")
	if err == nil || !strings.Contains(err.Error(), "--local is only supported") {
		t.Fatalf("expected --local unset webhook rejection, got err=%v out=%s", err, out)
	}

	out, err = runConfigMutation(t, "config", "clear")
	if err != nil {
		t.Fatalf("config clear failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Cleared all saved webhooks from global config.") {
		t.Fatalf("expected webhook clear message, got:\n%s", out)
	}
	cfg, err = config.LoadGlobalConfig()
	if err != nil || cfg == nil {
		t.Fatalf("load global config after clear: cfg=%v err=%v", cfg, err)
	}
	if len(cfg.Alerts.Webhook.URLs) != 0 || cfg.Alerts.Webhook.URL != "" {
		t.Fatalf("expected all webhooks cleared, got %+v", cfg.Alerts.Webhook)
	}

	if _, err := runConfigMutation(t, "config", "set", "threshold", "paystack", "4321"); err != nil {
		t.Fatalf("save threshold before clear --all: %v", err)
	}
	out, err = runConfigMutation(t, "config", "clear", "--all")
	if err != nil {
		t.Fatalf("config clear --all failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Cleared all saved webhooks and reset all global thresholds to defaults.") {
		t.Fatalf("expected clear --all message, got:\n%s", out)
	}
	cfg, err = config.LoadGlobalConfig()
	if err != nil || cfg == nil {
		t.Fatalf("load global config after clear --all: cfg=%v err=%v", cfg, err)
	}
	if len(cfg.Providers) != 0 {
		t.Fatalf("expected global thresholds reset by clear --all, got %+v", cfg.Providers)
	}
}

func TestConfigWebhookRejectsUnsafeURLsWithoutLeakingSecrets(t *testing.T) {
	cases := []struct {
		name   string
		url    string
		secret string
	}{
		{"remote http", "http://hooks.example.com/hook/fake_remote_secret_333333", "fake_remote_secret_333333"},
		{"metadata link-local", "http://169.254.169.254/latest/meta-data/fake_metadata_secret_444444", "fake_metadata_secret_444444"},
		{"file scheme", "file:///etc/passwd", ""},
		{"ftp scheme", "ftp://hooks.example.com/hook/fake_ftp_secret_555555", "fake_ftp_secret_555555"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateCommandEnv(t)
			out, err := runConfigMutation(t, "config", "set", "webhook", "alerts", tc.url)
			if err == nil {
				t.Fatalf("expected unsafe webhook rejection for %q, got output:\n%s", tc.url, out)
			}
			if tc.secret != "" {
				if strings.Contains(err.Error(), tc.secret) || strings.Contains(out, tc.secret) {
					t.Fatalf("validation error leaked secret %q: err=%v out=%s", tc.secret, err, out)
				}
			}
			if _, statErr := os.Stat(config.GetGlobalConfigPath()); !os.IsNotExist(statErr) {
				t.Fatalf("expected no global config written for rejected webhook, stat err=%v", statErr)
			}
		})
	}
}

func TestConfigThresholdSetUnsetGlobalAndLocal(t *testing.T) {
	isolateCommandEnv(t)
	dir := t.TempDir()

	out, err := runConfigMutation(t, "config", "set", "threshold", "paystack", "4321")
	if err != nil {
		t.Fatalf("global threshold set failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Saved global threshold for paystack") {
		t.Fatalf("expected global threshold confirmation, got:\n%s", out)
	}
	globalCfg, err := config.LoadGlobalConfig()
	if err != nil || globalCfg == nil {
		t.Fatalf("load global config: cfg=%v err=%v", globalCfg, err)
	}
	if got := globalCfg.Providers["paystack"].MinBalanceKES; got != 4321 {
		t.Fatalf("global paystack MinBalanceKES = %v, want 4321", got)
	}

	out, err = runConfigMutation(t, "config", "threshold", "at", "250", "--currency", "usd")
	if err != nil {
		t.Fatalf("global threshold shorthand with currency failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Saved global threshold for africas_talking") {
		t.Fatalf("expected alias normalization message, got:\n%s", out)
	}
	globalCfg, err = config.LoadGlobalConfig()
	if err != nil || globalCfg == nil {
		t.Fatalf("reload global config: cfg=%v err=%v", globalCfg, err)
	}
	if got := globalCfg.Providers["africas_talking"].MinBalanceUSD; got != 250 {
		t.Fatalf("global africas_talking MinBalanceUSD = %v, want 250", got)
	}

	out, err = runConfigMutation(t, "config", "set", "threshold", "twilio", "12", "--local", "--dir", dir, "--currency", "usd")
	if err != nil {
		t.Fatalf("local threshold set failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Saved project-local threshold for twilio in") {
		t.Fatalf("expected local threshold confirmation, got:\n%s", out)
	}
	localPath := filepath.Join(dir, ".apinot.yaml")
	info, err := os.Stat(localPath)
	if err != nil {
		t.Fatalf("expected local .apinot.yaml: %v", err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Fatalf("local .apinot.yaml permissions = %o, want 0600", perm)
		}
	}
	localCfg, err := config.LoadLocalConfigFile(dir)
	if err != nil || localCfg == nil {
		t.Fatalf("load local config: cfg=%v err=%v", localCfg, err)
	}
	if got := localCfg.Providers["twilio"].MinBalanceUSD; got != 12 {
		t.Fatalf("local twilio MinBalanceUSD = %v, want 12", got)
	}

	out, err = runConfigMutation(t, "config", "unset", "threshold", "twilio", "--local", "--dir", dir)
	if err != nil {
		t.Fatalf("local threshold unset failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Removed local threshold override for twilio") {
		t.Fatalf("expected local unset confirmation, got:\n%s", out)
	}
	localCfg, err = config.LoadLocalConfigFile(dir)
	if err != nil {
		t.Fatalf("reload local config: %v", err)
	}
	if localCfg == nil {
		t.Fatalf("expected local config to remain after unset")
	}
	if localCfg.Providers["twilio"].MinBalanceUSD != 0 {
		t.Fatalf("expected local twilio threshold removed, got %+v", localCfg.Providers["twilio"])
	}

	out, err = runConfigMutation(t, "config", "unset", "threshold", "twilio", "--local", "--dir", dir)
	if err != nil {
		t.Fatalf("second local unset should be a no-op: %v", err)
	}
	if !strings.Contains(out, "No local threshold override found for \"twilio\"") {
		t.Fatalf("expected missing local threshold message, got:\n%s", out)
	}

	out, err = runConfigMutation(t, "config", "unset", "threshold", "paystack")
	if err != nil {
		t.Fatalf("global threshold unset failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Removed custom threshold for paystack") {
		t.Fatalf("expected global unset confirmation, got:\n%s", out)
	}
	globalCfg, err = config.LoadGlobalConfig()
	if err != nil {
		t.Fatalf("reload global config: %v", err)
	}
	if globalCfg == nil {
		t.Fatalf("expected global config to remain after unset")
	}
	if globalCfg.Providers["paystack"].MinBalanceKES != 0 {
		t.Fatalf("expected global paystack threshold removed, got %+v", globalCfg.Providers["paystack"])
	}

	out, err = runConfigMutation(t, "config", "unset", "threshold", "paystack")
	if err != nil {
		t.Fatalf("second global unset should be a no-op: %v", err)
	}
	if !strings.Contains(out, "No custom global threshold found for \"paystack\"") {
		t.Fatalf("expected missing global threshold message, got:\n%s", out)
	}

	if _, err := runConfigMutation(t, "config", "set", "threshold", "paystack", "not-a-number"); err == nil || !strings.Contains(err.Error(), "invalid threshold number") {
		t.Fatalf("expected invalid threshold error, got %v", err)
	}
	if _, err := runConfigMutation(t, "config", "set", "threshold", "daraja", "10"); err == nil || !strings.Contains(err.Error(), "does not have a balance threshold") {
		t.Fatalf("expected probe-provider threshold error, got %v", err)
	}
}

func TestConfigGetShowsThresholdSourcesAndMaskedWebhooks(t *testing.T) {
	isolateCommandEnv(t)
	dir := t.TempDir()
	const hookURL = "https://hooks.example.com/webhook/fake_get_secret_666666"
	const hookSecret = "fake_get_secret_666666"

	if _, err := runConfigMutation(t, "config", "set", "webhook", "alerts", hookURL); err != nil {
		t.Fatalf("set webhook: %v", err)
	}
	if _, err := runConfigMutation(t, "config", "set", "threshold", "paystack", "7777"); err != nil {
		t.Fatalf("set global threshold: %v", err)
	}
	if _, err := runConfigMutation(t, "config", "set", "threshold", "twilio", "15", "--local", "--dir", dir, "--currency", "usd"); err != nil {
		t.Fatalf("set local threshold: %v", err)
	}

	stdout, stderr, err := runConfigGet(t, "--dir", dir)
	if err != nil {
		t.Fatalf("config get failed: %v (stderr: %s)", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("expected empty stderr, got: %s", stderr)
	}
	if strings.Contains(stdout, hookSecret) || strings.Contains(stdout, hookURL) {
		t.Fatalf("raw webhook leaked in get output:\n%s", stdout)
	}
	if !strings.Contains(stdout, config.Redact(hookURL)) || !strings.Contains(stdout, "alerts") {
		t.Fatalf("expected masked webhook [alerts] in get output:\n%s", stdout)
	}

	paystackLine := lineContaining(stdout, "paystack")
	if !strings.Contains(paystackLine, "[custom (global)]") {
		t.Fatalf("expected paystack [custom (global)], got line %q\n%s", paystackLine, stdout)
	}
	twilioLine := lineContaining(stdout, "twilio")
	if !strings.Contains(twilioLine, "[custom (local)]") {
		t.Fatalf("expected twilio [custom (local)], got line %q\n%s", twilioLine, stdout)
	}
	defaultLine := lineContaining(stdout, "flutterwave")
	if !strings.Contains(defaultLine, "[default]") {
		t.Fatalf("expected flutterwave [default], got line %q\n%s", defaultLine, stdout)
	}
}
