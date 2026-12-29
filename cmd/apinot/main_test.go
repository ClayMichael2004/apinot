package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func buildTestBinary(t *testing.T) string {
	t.Helper()
	binName := "apinot"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(t.TempDir(), binName)
	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to compile CLI binary: %v\n%s", err, string(out))
	}
	return binPath
}

func runCLI(t *testing.T, binPath, workDir string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Dir = workDir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + workDir,
		"USERPROFILE=" + workDir,
	}
	for _, key := range []string{"SYSTEMROOT", "TEMP", "TMP", "COMSPEC"} {
		if val := os.Getenv(key); val != "" {
			cmd.Env = append(cmd.Env, key+"="+val)
		}
	}
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return string(out), exitErr.ExitCode()
	}
	t.Fatalf("unexpected error executing %v: %v", args, err)
	return string(out), -1
}

func TestCompiledCLIEndToEnd(t *testing.T) {
	binPath := buildTestBinary(t)
	workDir := t.TempDir()

	// 1. version command exits 0
	out, code := runCLI(t, binPath, workDir, "version")
	if code != 0 || !strings.Contains(out, "apinot CLI") {
		t.Fatalf("version failed (code=%d): %s", code, out)
	}

	// 2. explain translates Daraja ResultCode offline
	out, code = runCLI(t, binPath, workDir, "explain", "ResultCode: 1037")
	if code != 0 || !strings.Contains(out, "DS Timeout") {
		t.Fatalf("explain failed (code=%d): %s", code, out)
	}

	// 3. strict zero-provider CI guard exits 1 (never false-green)
	out, code = runCLI(t, binPath, workDir, "check", "--strict", "--no-dotenv")
	if code != 1 {
		t.Fatalf("expected check --strict with 0 providers to exit 1, got %d:\n%s", code, out)
	}

	// 4. dry-run inspects locally and exits 0
	out, code = runCLI(t, binPath, workDir, "check", "--dry-run", "--provider", "paystack")
	if code != 0 || !strings.Contains(out, "DRY-RUN") {
		t.Fatalf("expected dry-run exit 0 with DRY-RUN output, got code=%d:\n%s", code, out)
	}

	// 5. strict YAML KnownFields rejects typos and exits 1
	badCfg := filepath.Join(workDir, "bad.yaml")
	if err := os.WriteFile(badCfg, []byte("version: 1\nproviders:\n  paystack:\n    enbled: true\n"), 0644); err != nil {
		t.Fatal(err)
	}
	out, code = runCLI(t, binPath, workDir, "check", "--config", badCfg)
	if code != 1 {
		t.Fatalf("expected invalid YAML key to fail with exit 1, got code=%d:\n%s", code, out)
	}
}
