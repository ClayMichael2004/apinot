package commands

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/config"
)

func resetConfigGetFlags() {
	flagConfigDir = "."
	if f := configGetCmd.Flags().Lookup("dir"); f != nil {
		f.Changed = false
	}
	if f := configGetCmd.Flags().Lookup("json"); f != nil {
		_ = f.Value.Set("false")
		f.Changed = false
	}
}

func runConfigGet(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	resetConfigGetFlags()
	t.Cleanup(resetConfigGetFlags)

	var stdout, stderr bytes.Buffer
	rootCmd.SetOut(&stdout)
	rootCmd.SetErr(&stderr)
	rootCmd.SetArgs(append([]string{"config", "get"}, args...))
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})

	err := rootCmd.Execute()
	return stdout.String(), stderr.String(), err
}

func TestConfigGetJSONSchemaOrderingAndRedaction(t *testing.T) {
	isolateCommandValidationEnv(t)
	dir := t.TempDir()

	globalSecret := "https://hooks.slack.com/services/T11/B11/globalSecretToken99999"
	alphaSecret := "https://discord.com/api/webhooks/123456789/alphaSecretToken88888"
	projectSecret := "https://hooks.example.com/webhook/projectSecretToken77777"

	if err := config.SaveGlobalWebhook("zeta", globalSecret); err != nil {
		t.Fatalf("SaveGlobalWebhook zeta: %v", err)
	}
	if err := config.SaveGlobalWebhook("alpha", alphaSecret); err != nil {
		t.Fatalf("SaveGlobalWebhook alpha: %v", err)
	}
	if _, err := config.SaveGlobalThreshold("africas_talking", 2500, ""); err != nil {
		t.Fatalf("SaveGlobalThreshold: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("APINOT_WEBHOOK_URL="+projectSecret+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := runConfigGet(t, "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("config get --json failed: %v (stderr: %s)", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("expected empty stderr, got: %s", stderr)
	}

	// Ensure raw webhook tokens never leak into JSON output.
	for _, secret := range []string{"globalSecretToken99999", "alphaSecretToken88888", "projectSecretToken77777"} {
		if strings.Contains(stdout, secret) {
			t.Fatalf("raw webhook secret %q leaked in JSON output:\n%s", secret, stdout)
		}
	}

	var doc struct {
		GlobalConfigPath string `json:"global_config_path"`
		GlobalWebhooks   []struct {
			Name        string `json:"name"`
			RedactedURL string `json:"redacted_url"`
		} `json:"global_webhooks"`
		ProjectWebhooks []struct {
			Name        string `json:"name"`
			RedactedURL string `json:"redacted_url"`
			Source      string `json:"source"`
		} `json:"project_webhooks"`
		Thresholds []struct {
			Provider string `json:"provider"`
			Display  string `json:"display"`
			Source   string `json:"source"`
		} `json:"thresholds"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, stdout)
	}

	if doc.GlobalConfigPath != config.GetGlobalConfigPath() {
		t.Fatalf("global_config_path = %q, want %q", doc.GlobalConfigPath, config.GetGlobalConfigPath())
	}
	if len(doc.GlobalWebhooks) != 2 || doc.GlobalWebhooks[0].Name != "alpha" || doc.GlobalWebhooks[1].Name != "zeta" {
		t.Fatalf("expected sorted global_webhooks [alpha, zeta], got %+v", doc.GlobalWebhooks)
	}
	if doc.GlobalWebhooks[0].RedactedURL != config.Redact(alphaSecret) {
		t.Fatalf("alpha redacted_url = %q, want %q", doc.GlobalWebhooks[0].RedactedURL, config.Redact(alphaSecret))
	}
	if len(doc.ProjectWebhooks) != 1 || doc.ProjectWebhooks[0].RedactedURL != config.Redact(projectSecret) || doc.ProjectWebhooks[0].Source == "" {
		t.Fatalf("unexpected project_webhooks: %+v", doc.ProjectWebhooks)
	}
	if len(doc.Thresholds) != len(config.BalanceProviderOrder) {
		t.Fatalf("thresholds len = %d, want %d", len(doc.Thresholds), len(config.BalanceProviderOrder))
	}
	for i, wantID := range config.BalanceProviderOrder {
		if doc.Thresholds[i].Provider != wantID {
			t.Fatalf("thresholds[%d].provider = %q, want %q", i, doc.Thresholds[i].Provider, wantID)
		}
		if doc.Thresholds[i].Display == "" {
			t.Fatalf("thresholds[%d] missing display: %+v", i, doc.Thresholds[i])
		}
		wantSource := "default"
		if wantID == "africas_talking" {
			wantSource = "custom (global)"
		}
		if doc.Thresholds[i].Source != wantSource {
			t.Fatalf("thresholds[%d].source = %q, want %q", i, doc.Thresholds[i].Source, wantSource)
		}
	}
}

func TestConfigGetJSONShorthandAndEmptyArrays(t *testing.T) {
	isolateCommandValidationEnv(t)
	dir := t.TempDir()

	stdout, stderr, err := runConfigGet(t, "--dir", dir, "-j")
	if err != nil {
		t.Fatalf("config get -j failed: %v (stderr: %s)", err, stderr)
	}
	if !strings.Contains(stdout, `"global_webhooks": []`) || !strings.Contains(stdout, `"project_webhooks": []`) {
		t.Fatalf("expected empty JSON arrays, got:\n%s", stdout)
	}
}

func TestConfigGetHumanReadableDefaultUnchanged(t *testing.T) {
	isolateCommandValidationEnv(t)
	dir := t.TempDir()

	stdout, stderr, err := runConfigGet(t, "--dir", dir)
	if err != nil {
		t.Fatalf("config get failed: %v (stderr: %s)", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("expected empty stderr, got: %s", stderr)
	}
	for _, want := range []string{"Global Config:", "Saved Global Webhooks: (none)", "Balance Thresholds (active in current directory):"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected %q in human-readable output, got:\n%s", want, stdout)
		}
	}
}
