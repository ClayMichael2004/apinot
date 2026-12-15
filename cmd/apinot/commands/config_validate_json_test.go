package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func decodeValidateJSON(t *testing.T, stdout string) validateJSONReport {
	t.Helper()
	var doc validateJSONReport
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, stdout)
	}
	return doc
}

func TestConfigValidateJSONValid(t *testing.T) {
	isolateCommandValidationEnv(t)
	dir := t.TempDir()

	yamlBody := `version: 1
providers:
  paystack:
    enabled: true
    secret_key_env: PAYSTACK_SECRET_KEY
`
	if err := os.WriteFile(filepath.Join(dir, ".apinot.yaml"), []byte(yamlBody), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("PAYSTACK_SECRET_KEY=sk_live_json_valid_123456\n"), 0600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := runConfigValidate(t, "--dir", dir, "--json")
	assertExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("expected empty stderr, got: %s", stderr)
	}
	doc := decodeValidateJSON(t, stdout)
	if !doc.Valid {
		t.Fatalf("valid config reported invalid: %s", stdout)
	}
	if len(doc.Errors) != 0 || len(doc.Warnings) != 0 {
		t.Fatalf("expected no findings, got %s", stdout)
	}
	// Empty collections are [] rather than null so a CI script can index them.
	if !strings.Contains(stdout, `"webhooks": []`) || !strings.Contains(stdout, `"errors": []`) {
		t.Fatalf("empty collections are not JSON arrays:\n%s", stdout)
	}
	if strings.Contains(stdout, "sk_live_json_valid_123456") {
		t.Fatalf("secret leaked in JSON output:\n%s", stdout)
	}
}

// The -j shorthand is the one CI scripts will use, and the exit code contract must
// not change with the output format.
func TestConfigValidateJSONShorthandAndStrictExitCode(t *testing.T) {
	isolateCommandValidationEnv(t)
	examplePath := filepath.Join("..", "..", "..", ".apinot.example.yaml")

	stdout, _, err := runConfigValidate(t, "--config", examplePath, "--no-dotenv", "-j")
	assertExitCode(t, err, 0)
	doc := decodeValidateJSON(t, stdout)
	if !doc.Valid || doc.Strict {
		t.Fatalf("plain JSON run: valid=%v strict=%v\n%s", doc.Valid, doc.Strict, stdout)
	}
	if len(doc.Warnings) == 0 {
		t.Fatalf("expected warnings from the example config, got:\n%s", stdout)
	}

	stdoutStrict, _, errStrict := runConfigValidate(t, "--config", examplePath, "--no-dotenv", "--json", "--strict")
	assertExitCode(t, errStrict, 2)
	docStrict := decodeValidateJSON(t, stdoutStrict)
	if docStrict.Valid || !docStrict.Strict {
		t.Fatalf("strict JSON run: valid=%v strict=%v\n%s", docStrict.Valid, docStrict.Strict, stdoutStrict)
	}
}

func TestConfigValidateJSONErrorsAndRedaction(t *testing.T) {
	isolateCommandValidationEnv(t)
	dir := t.TempDir()

	badPath := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(badPath, []byte("version: 1\nproviders:\n  paystack:\n    enbled: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	stdout, _, err := runConfigValidate(t, "--config", badPath, "--json")
	assertExitCode(t, err, 1)
	doc := decodeValidateJSON(t, stdout)
	if doc.Valid || len(doc.Errors) == 0 {
		t.Fatalf("invalid config reported valid or without errors:\n%s", stdout)
	}
	if !strings.Contains(stdout, "enbled") {
		t.Fatalf("expected the unknown field in the JSON errors:\n%s", stdout)
	}

	const hookSecret = "super_secret_webhook_token_999"
	const envSecret = "sk_live_never_print_json_654321"
	unsafePath := filepath.Join(dir, "unsafe.yaml")
	unsafeYAML := "version: 1\nproviders:\n  paystack:\n    enabled: true\nalerts:\n  webhook:\n    url: http://insecure.example.com/hook/" + hookSecret + "\n"
	if err := os.WriteFile(unsafePath, []byte(unsafeYAML), 0600); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(dir, ".env.custom")
	if err := os.WriteFile(envPath, []byte("PAYSTACK_SECRET_KEY="+envSecret+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	stdoutUnsafe, stderrUnsafe, errUnsafe := runConfigValidate(t, "--config", unsafePath, "--env-file", envPath, "--json")
	assertExitCode(t, errUnsafe, 1)
	combined := stdoutUnsafe + "\n" + stderrUnsafe
	if strings.Contains(combined, hookSecret) || strings.Contains(combined, envSecret) {
		t.Fatalf("plaintext secret leaked in JSON output:\n%s", combined)
	}
}
