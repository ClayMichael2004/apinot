package commands

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateCommandValidationEnv(t *testing.T) {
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

func resetValidateFlags() {
	flagValidateConfigPath = ""
	flagValidateDir = "."
	flagValidateEnvFile = ""
	flagValidateNoDotenv = false
	flagValidateStrict = false
	flagValidateJSON = false
	for _, name := range []string{"config", "dir", "env-file", "no-dotenv", "strict", "json"} {
		if f := configValidateCmd.Flags().Lookup(name); f != nil {
			f.Changed = false
		}
	}
}

func runConfigValidate(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	resetValidateFlags()

	t.Cleanup(func() {
		resetValidateFlags()
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})

	outBuf := &bytes.Buffer{}
	errBuf := &bytes.Buffer{}
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(errBuf)
	rootCmd.SetArgs(append([]string{"config", "validate"}, args...))
	err := rootCmd.Execute()
	return outBuf.String(), errBuf.String(), err
}

func assertExitCode(t *testing.T, err error, want int) {
	t.Helper()
	if want == 0 {
		if err != nil {
			t.Fatalf("expected nil error (exit 0), got: %v", err)
		}
		return
	}
	if err == nil {
		t.Fatalf("expected exit code %d, got nil error", want)
	}
	var ec *ExitError
	if !errors.As(err, &ec) {
		t.Fatalf("expected *ExitError with code %d, got %T: %v", want, err, err)
	}
	if ec.ExitCode() != want {
		t.Fatalf("expected exit code %d, got %d", want, ec.ExitCode())
	}
}

func TestConfigValidateCommandValid(t *testing.T) {
	isolateCommandValidationEnv(t)
	dir := t.TempDir()

	const apiKeySecret = "sk_live_cmd_valid_secret_98765"
	yamlBody := `version: 1
providers:
  paystack:
    enabled: true
    secret_key_env: PAYSTACK_SECRET_KEY
alerts:
  webhook:
    urls:
      discord: https://discord.com/api/webhooks/12345/fake_token_xyz
`
	if err := os.WriteFile(filepath.Join(dir, ".apinot.yaml"), []byte(yamlBody), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("PAYSTACK_SECRET_KEY="+apiKeySecret+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := runConfigValidate(t, "--dir", dir)
	assertExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("expected empty stderr, got: %s", stderr)
	}
	if !strings.Contains(stdout, "apinot config validate (offline)") {
		t.Fatalf("expected lowercase apinot header, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "Result: valid configuration (0 errors, 0 warnings)") {
		t.Fatalf("expected clean validation summary, got:\n%s", stdout)
	}
	if strings.Contains(stdout, apiKeySecret) || strings.Contains(stdout, "fake_token_xyz") {
		t.Fatalf("secret leaked in stdout:\n%s", stdout)
	}
	if strings.Contains(stdout, "Apinot") {
		t.Fatalf("found non-lowercase branding 'Apinot' in output:\n%s", stdout)
	}
}

func TestConfigValidateCommandExampleAndStrictExitCodes(t *testing.T) {
	isolateCommandValidationEnv(t)
	examplePath := filepath.Join("..", "..", "..", ".apinot.example.yaml")

	// Without --strict: .apinot.example.yaml has 0 schema errors, exits 0 with warnings.
	stdout, _, err := runConfigValidate(t, "--config", examplePath, "--no-dotenv")
	assertExitCode(t, err, 0)
	if !strings.Contains(stdout, "warning(s)") {
		t.Fatalf("expected warnings in output, got:\n%s", stdout)
	}

	// With --strict: missing credentials cause exit code 2.
	stdoutStrict, _, errStrict := runConfigValidate(t, "--config", examplePath, "--no-dotenv", "--strict")
	assertExitCode(t, errStrict, 2)
	if !strings.Contains(stdoutStrict, "failed strict validation") {
		t.Fatalf("expected strict validation failure summary, got:\n%s", stdoutStrict)
	}
}

func TestConfigValidateCommandErrorsAndSecretRedaction(t *testing.T) {
	isolateCommandValidationEnv(t)
	dir := t.TempDir()

	// 1. Missing explicit --config file exits 1
	_, _, err := runConfigValidate(t, "--config", filepath.Join(dir, "missing.yaml"))
	assertExitCode(t, err, 1)

	// 2. Invalid YAML syntax / unknown field exits 1
	badPath := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(badPath, []byte("version: 1\nproviders:\n  paystack:\n    enbled: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	stdoutBad, _, errBad := runConfigValidate(t, "--config", badPath)
	assertExitCode(t, errBad, 1)
	if !strings.Contains(stdoutBad, "enbled") {
		t.Fatalf("expected unknown field error in stdout, got:\n%s", stdoutBad)
	}

	// 3. Unsafe webhook URL + secret in .env must exit 1 and never leak tokens anywhere
	const hookSecret = "super_secret_webhook_token_777"
	const envSecret = "sk_live_never_print_this_654321"
	unsafePath := filepath.Join(dir, "unsafe.yaml")
	unsafeYAML := "version: 1\nproviders:\n  paystack:\n    enabled: true\nalerts:\n  webhook:\n    url: http://insecure.example.com/hook/" + hookSecret + "\n"
	if err := os.WriteFile(unsafePath, []byte(unsafeYAML), 0600); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(dir, ".env.custom")
	if err := os.WriteFile(envPath, []byte("PAYSTACK_SECRET_KEY="+envSecret+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	stdoutUnsafe, stderrUnsafe, errUnsafe := runConfigValidate(t, "--config", unsafePath, "--env-file", envPath)
	assertExitCode(t, errUnsafe, 1)
	combined := stdoutUnsafe + "\n" + stderrUnsafe
	if strings.Contains(combined, hookSecret) || strings.Contains(combined, envSecret) {
		t.Fatalf("plaintext secret leaked in command output:\n%s", combined)
	}
}

func TestConfigValidateBrandingAndFlags(t *testing.T) {
	if f := configValidateCmd.Flags().ShorthandLookup("s"); f == nil || f.Name != "strict" {
		t.Fatalf("expected -s on config validate to map to strict, got %v", f)
	}
	if strings.Contains(configValidateCmd.Short, "Apinot") || strings.Contains(configValidateCmd.Long, "Apinot") || strings.Contains(configValidateCmd.Example, "Apinot") {
		t.Fatalf("expected strict lowercase apinot branding in command help")
	}
}
