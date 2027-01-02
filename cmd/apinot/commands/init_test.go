package commands

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/config"
	_ "github.com/ClayMichael2004/apinot/internal/providers/openai"
	_ "github.com/ClayMichael2004/apinot/internal/providers/paystack"
)

func TestInitEnvFileAndNoDotenvFlags(t *testing.T) {
	t.Run("env-file scans specified file instead of default .env", func(t *testing.T) {
		isolateCommandValidationEnv(t)
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("PAYSTACK_SECRET_KEY=sk_test_default_123456\n"), 0600); err != nil {
			t.Fatal(err)
		}
		customEnv := filepath.Join(dir, ".env.staging")
		if err := os.WriteFile(customEnv, []byte("OPENAI_API_KEY=sk-test-staging-123456\n"), 0600); err != nil {
			t.Fatal(err)
		}

		prevDir, prevForce, prevEnv, prevNoDotenv := flagInitDir, flagInitForce, flagInitEnvFile, flagInitNoDotenv
		t.Cleanup(func() {
			flagInitDir, flagInitForce, flagInitEnvFile, flagInitNoDotenv = prevDir, prevForce, prevEnv, prevNoDotenv
		})

		flagInitDir = dir
		flagInitForce = true
		flagInitEnvFile = customEnv
		flagInitNoDotenv = false

		if err := initCmd.RunE(initCmd, nil); err != nil {
			t.Fatalf("initCmd failed: %v", err)
		}

		cfg, err := config.LoadConfig(dir)
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		if cfg.Providers["paystack"].Enabled != nil && *cfg.Providers["paystack"].Enabled {
			t.Fatalf("expected paystack to be disabled when scanning %s", customEnv)
		}
		if cfg.Providers["openai"].Enabled == nil || !*cfg.Providers["openai"].Enabled {
			t.Fatalf("expected openai to be enabled from %s", customEnv)
		}
	})

	t.Run("no-dotenv ignores disk .env and reads host env only", func(t *testing.T) {
		isolateCommandValidationEnv(t)
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("PAYSTACK_SECRET_KEY=sk_test_disk_123456\n"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("OPENAI_API_KEY", "sk-test-host-123456")

		prevDir, prevForce, prevEnv, prevNoDotenv := flagInitDir, flagInitForce, flagInitEnvFile, flagInitNoDotenv
		t.Cleanup(func() {
			flagInitDir, flagInitForce, flagInitEnvFile, flagInitNoDotenv = prevDir, prevForce, prevEnv, prevNoDotenv
		})

		flagInitDir = dir
		flagInitForce = true
		flagInitEnvFile = ""
		flagInitNoDotenv = true

		if err := initCmd.RunE(initCmd, nil); err != nil {
			t.Fatalf("initCmd failed: %v", err)
		}

		cfg, err := config.LoadConfig(dir)
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		if cfg.Providers["paystack"].Enabled != nil && *cfg.Providers["paystack"].Enabled {
			t.Fatalf("expected paystack from .env to be ignored with --no-dotenv")
		}
		if cfg.Providers["openai"].Enabled == nil || !*cfg.Providers["openai"].Enabled {
			t.Fatalf("expected openai from host env to be enabled with --no-dotenv")
		}
	})

	t.Run("missing explicit env-file returns error without creating config", func(t *testing.T) {
		isolateCommandValidationEnv(t)
		dir := t.TempDir()
		missingEnv := filepath.Join(dir, ".env.missing")

		prevDir, prevForce, prevEnv, prevNoDotenv := flagInitDir, flagInitForce, flagInitEnvFile, flagInitNoDotenv
		t.Cleanup(func() {
			flagInitDir, flagInitForce, flagInitEnvFile, flagInitNoDotenv = prevDir, prevForce, prevEnv, prevNoDotenv
		})

		flagInitDir = dir
		flagInitForce = true
		flagInitEnvFile = missingEnv
		flagInitNoDotenv = false

		if err := initCmd.RunE(initCmd, nil); err == nil {
			t.Fatalf("expected error for missing --env-file %s, got nil", missingEnv)
		}

		targetFile := filepath.Join(dir, ".apinot.yaml")
		if _, statErr := os.Stat(targetFile); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("expected %s not to exist after missing --env-file error, statErr=%v", targetFile, statErr)
		}
	})
}
