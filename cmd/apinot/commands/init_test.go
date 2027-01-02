package commands

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/config"
	_ "github.com/ClayMichael2004/apinot/internal/providers/africastalking"
	_ "github.com/ClayMichael2004/apinot/internal/providers/brevo"
	_ "github.com/ClayMichael2004/apinot/internal/providers/daraja"
	_ "github.com/ClayMichael2004/apinot/internal/providers/flutterwave"
	_ "github.com/ClayMichael2004/apinot/internal/providers/mobilesasa"
	_ "github.com/ClayMichael2004/apinot/internal/providers/openai"
	_ "github.com/ClayMichael2004/apinot/internal/providers/paystack"
	_ "github.com/ClayMichael2004/apinot/internal/providers/termii"
	_ "github.com/ClayMichael2004/apinot/internal/providers/twilio"
	_ "github.com/ClayMichael2004/apinot/internal/providers/wasiliana"
	"github.com/spf13/cobra"
)

func resetInitFlags() {
	flagInitDir = "."
	flagInitForce = false
	for _, name := range []string{"dir", "force"} {
		if f := initCmd.Flags().Lookup(name); f != nil {
			f.Changed = false
		}
	}
}

func runInit(t *testing.T, args ...string) (string, error) {
	t.Helper()
	resetInitFlags()
	t.Cleanup(resetInitFlags)
	return executeRootCaptured(t, append([]string{"init"}, args...)...)
}

func resetCommandFlagSet(cmd *cobra.Command, names []string) {
	for _, name := range names {
		if f := cmd.Flags().Lookup(name); f != nil {
			f.Changed = false
		}
	}
}

func resetConfigMutationFlags() {
	flagConfigLocal = false
	flagConfigDir = "."
	flagConfigCurrency = ""
	flagConfigClearAll = false
	resetCommandFlagSet(configSetCmd, []string{"local", "dir", "currency"})
	resetCommandFlagSet(configThresholdCmd, []string{"local", "dir", "currency"})
	resetCommandFlagSet(configUnsetCmd, []string{"local", "dir"})
	resetCommandFlagSet(configClearCmd, []string{"all"})
}

func isolateCommandEnv(t *testing.T) {
	t.Helper()
	isolateCommandValidationEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("NO_COLOR", "1")
}

func executeRootCaptured(t *testing.T, args ...string) (string, error) {
	t.Helper()
	rootCmd.SetArgs(args)
	t.Cleanup(func() {
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})
	var execErr error
	out := captureStdout(t, func() {
		execErr = rootCmd.Execute()
	})
	return out, execErr
}

func TestInitGeneratesConfigWith0600AndDetectsEnvProviders(t *testing.T) {
	isolateCommandEnv(t)
	dir := t.TempDir()

	const paystackSecret = "sk_test_fake_init_paystack_0001"
	const twilioToken = "fake_twilio_auth_token_0002"
	envBody := "PAYSTACK_SECRET_KEY=" + paystackSecret + "\n" +
		"TWILIO_ACCOUNT_SID=ACfakeinit000000000000000000000000\n" +
		"TWILIO_AUTH_TOKEN=" + twilioToken + "\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(envBody), 0600); err != nil {
		t.Fatal(err)
	}

	out, err := runInit(t, "--dir", dir)
	if err != nil {
		t.Fatalf("init failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Found credentials for: Paystack") {
		t.Fatalf("expected Paystack detection message, got:\n%s", out)
	}
	if !strings.Contains(out, "Found credentials for: Twilio") {
		t.Fatalf("expected Twilio detection message, got:\n%s", out)
	}
	if !strings.Contains(out, "Successfully generated configuration") {
		t.Fatalf("expected success message, got:\n%s", out)
	}
	if strings.Contains(out, paystackSecret) || strings.Contains(out, twilioToken) {
		t.Fatalf("init output leaked credentials:\n%s", out)
	}

	configPath := filepath.Join(dir, ".apinot.yaml")
	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatalf("expected generated config: %v", err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Fatalf(".apinot.yaml permissions = %o, want 0600", perm)
		}
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "apinot Configuration File") {
		t.Fatalf("missing generated header:\n%s", content)
	}
	if strings.Contains(content, paystackSecret) || strings.Contains(content, twilioToken) {
		t.Fatalf("generated config leaked credentials:\n%s", content)
	}

	cfg, err := config.LoadLocalConfigFile(dir)
	if err != nil {
		t.Fatalf("generated config is not valid: %v", err)
	}
	if !cfg.Providers["paystack"].IsEnabled() {
		t.Fatalf("expected paystack enabled in generated config")
	}
	if !cfg.Providers["twilio"].IsEnabled() {
		t.Fatalf("expected twilio enabled in generated config")
	}
	if cfg.Providers["openai"].IsEnabled() {
		t.Fatalf("expected undetected openai to be disabled in generated config")
	}
}

func TestInitSkipsExistingConfigUnlessForce(t *testing.T) {
	isolateCommandEnv(t)
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("PAYSTACK_SECRET_KEY=sk_test_fake_init_force_0003\n"), 0600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, ".apinot.yaml")
	const sentinel = "# sentinel-keep-me\nversion: 1\nproviders: {}\n"
	if err := os.WriteFile(configPath, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}

	out, err := runInit(t, "--dir", dir)
	if err != nil {
		t.Fatalf("init without --force failed: %v", err)
	}
	if !strings.Contains(out, "already exists. Use --force to overwrite.") {
		t.Fatalf("expected overwrite warning, got:\n%s", out)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != sentinel {
		t.Fatalf("existing config was overwritten without --force:\n%s", data)
	}

	out, err = runInit(t, "--dir", dir, "--force")
	if err != nil {
		t.Fatalf("init --force failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Successfully generated configuration") {
		t.Fatalf("expected success message with --force, got:\n%s", out)
	}
	data, err = os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sentinel-keep-me") {
		t.Fatalf("expected --force to overwrite existing config:\n%s", data)
	}
	if !strings.Contains(string(data), "apinot Configuration File") {
		t.Fatalf("expected generated config after --force:\n%s", data)
	}
}
