package commands

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/config"
	"gopkg.in/yaml.v3"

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
)

func resetInitFlags() {
	flagInitDir = "."
	flagInitForce = false
	flagInitEnvFile = ""
	flagInitNoDotenv = false
	for _, name := range []string{"dir", "force", "env-file", "no-dotenv"} {
		if f := initCmd.Flags().Lookup(name); f != nil {
			f.Changed = false
		}
	}
}

func runInit(t *testing.T, args ...string) error {
	t.Helper()
	resetInitFlags()

	t.Cleanup(func() {
		resetInitFlags()
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})

	rootCmd.SetArgs(append([]string{"init"}, args...))
	return rootCmd.Execute()
}

func readInitConfig(t *testing.T, dir string) config.Config {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".apinot.yaml"))
	if err != nil {
		t.Fatalf("failed to read generated .apinot.yaml: %v", err)
	}
	var cfg config.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("failed to parse generated .apinot.yaml: %v", err)
	}
	return cfg
}

func isProviderEnabled(t *testing.T, cfg config.Config, id string) bool {
	t.Helper()
	p, ok := cfg.Providers[id]
	if !ok {
		t.Fatalf("provider %q missing from generated config", id)
	}
	if p.Enabled == nil {
		t.Fatalf("provider %q enabled flag is nil", id)
	}
	return *p.Enabled
}

func TestInitEnvFileCustomPath(t *testing.T) {
	isolateCommandValidationEnv(t)
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("TWILIO_ACCOUNT_SID=AC_local\nTWILIO_AUTH_TOKEN=local_token_123456\n"), 0600); err != nil {
		t.Fatal(err)
	}
	stagingPath := filepath.Join(dir, ".env.staging")
	if err := os.WriteFile(stagingPath, []byte("PAYSTACK_SECRET_KEY=sk_test_staging_123456\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := runInit(t, "--dir", dir, "--env-file", stagingPath); err != nil {
		t.Fatalf("init --env-file failed: %v", err)
	}

	cfg := readInitConfig(t, dir)
	if !isProviderEnabled(t, cfg, "paystack") {
		t.Fatalf("expected paystack to be enabled from custom --env-file")
	}
	if isProviderEnabled(t, cfg, "twilio") {
		t.Fatalf("expected twilio from default .env to be ignored when --env-file is set")
	}
}

func TestInitNoDotenvUsesHostEnvOnly(t *testing.T) {
	isolateCommandValidationEnv(t)
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("PAYSTACK_SECRET_KEY=sk_test_local_123456\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", "sk-host-openai-123456")

	if err := runInit(t, "--dir", dir, "--no-dotenv"); err != nil {
		t.Fatalf("init --no-dotenv failed: %v", err)
	}

	cfg := readInitConfig(t, dir)
	if isProviderEnabled(t, cfg, "paystack") {
		t.Fatalf("expected local .env paystack key to be ignored with --no-dotenv")
	}
	if !isProviderEnabled(t, cfg, "openai") {
		t.Fatalf("expected openai to be enabled from host environment")
	}
}

func TestInitMissingEnvFileFailsWithoutWritingConfig(t *testing.T) {
	isolateCommandValidationEnv(t)
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.env")

	err := runInit(t, "--dir", dir, "--env-file", missing)
	if err == nil {
		t.Fatalf("expected error for missing explicit --env-file")
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".apinot.yaml")); !os.IsNotExist(statErr) {
		t.Fatalf("expected no .apinot.yaml to be written when --env-file is missing, stat err: %v", statErr)
	}
}
