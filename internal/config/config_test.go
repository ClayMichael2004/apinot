package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ClayMichael2004/apipulse/internal/config"
)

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
	envContent := "AT_API_KEY=test_at_key_123\nPAYSTACK_SECRET=test_paystack_secret_456\n"

	if err := os.WriteFile(envPath, []byte(envContent), 0644); err != nil {
		t.Fatalf("failed to write test .env: %v", err)
	}

	resolver := config.NewSecretResolver(tempDir)

	// Test direct match
	if val := resolver.Get("AT_API_KEY"); val != "test_at_key_123" {
		t.Errorf("expected 'test_at_key_123', got %q", val)
	}

	// Test alias resolution
	val, matchedAlias := resolver.ResolveFirst("PAYSTACK_SECRET_KEY", "PAYSTACK_SECRET", "PAYSTACK_KEY")
	if val != "test_paystack_secret_456" {
		t.Errorf("expected 'test_paystack_secret_456', got %q", val)
	}
	if matchedAlias != "PAYSTACK_SECRET" {
		t.Errorf("expected matched alias 'PAYSTACK_SECRET', got %q", matchedAlias)
	}

	// Test missing
	if val := resolver.Get("NON_EXISTENT_KEY"); val != "" {
		t.Errorf("expected empty string for missing key, got %q", val)
	}
}
