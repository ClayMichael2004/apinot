package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildTestBinary(t *testing.T) string {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), "apinot")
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

	// 6. shell completion generators exist for all supported shells
	completionHelp, code := runCLI(t, binPath, workDir, "completion", "--help")
	if code != 0 {
		t.Fatalf("completion --help failed (code=%d): %s", code, completionHelp)
	}
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		if !strings.Contains(completionHelp, shell) {
			t.Fatalf("completion --help missing shell %q:\n%s", shell, completionHelp)
		}
		scriptOut, scriptCode := runCLI(t, binPath, workDir, "completion", shell)
		if scriptCode != 0 || strings.TrimSpace(scriptOut) == "" {
			t.Fatalf("completion %s failed (code=%d): %s", shell, scriptCode, scriptOut)
		}
		helpOut, helpCode := runCLI(t, binPath, workDir, "completion", shell, "--help")
		if helpCode != 0 || !strings.Contains(helpOut, "--no-descriptions") {
			t.Fatalf("completion %s --help missing --no-descriptions (code=%d): %s", shell, helpCode, helpOut)
		}
	}
}

func TestShellCompletionDocsMatchCLIHelp(t *testing.T) {
	binPath := buildTestBinary(t)
	workDir := t.TempDir()

	documented := map[string][]string{
		"bash": {
			"source <(apinot completion bash)",
			"apinot completion bash > /etc/bash_completion.d/apinot",
			"apinot completion bash > $(brew --prefix)/etc/bash_completion.d/apinot",
		},
		"zsh": {
			"source <(apinot completion zsh)",
			`apinot completion zsh > "${fpath[1]}/_apinot"`,
			"apinot completion zsh > $(brew --prefix)/share/zsh/site-functions/_apinot",
		},
		"fish": {
			"apinot completion fish | source",
			"apinot completion fish > ~/.config/fish/completions/apinot.fish",
		},
		"powershell": {
			"apinot completion powershell | Out-String | Invoke-Expression",
		},
	}

	normalize := func(s string) string {
		return strings.Join(strings.Fields(s), " ")
	}

	for shell, commands := range documented {
		helpOut, code := runCLI(t, binPath, workDir, "completion", shell, "--help")
		if code != 0 {
			t.Fatalf("completion %s --help failed (code=%d): %s", shell, code, helpOut)
		}
		normalizedHelp := normalize(helpOut)
		for _, cmd := range commands {
			if !strings.Contains(normalizedHelp, normalize(cmd)) {
				t.Fatalf("completion %s --help does not contain documented command %q:\n%s", shell, cmd, helpOut)
			}
		}
	}

	for _, docPath := range []string{
		filepath.Join("..", "..", "README.md"),
		filepath.Join("..", "..", "docs", "INSTALL.md"),
	} {
		data, err := os.ReadFile(docPath)
		if err != nil {
			t.Fatalf("failed to read %s: %v", docPath, err)
		}
		content := string(data)
		for _, heading := range []string{"## Shell Autocompletion", "## Shell autocompletion"} {
			if strings.Contains(content, heading) {
				content = content[strings.Index(content, heading):]
				break
			}
		}
		if !strings.Contains(content, "apinot completion") {
			t.Fatalf("%s missing shell completion documentation", docPath)
		}
		for shell, commands := range documented {
			for _, cmd := range commands {
				if !strings.Contains(content, cmd) {
					t.Fatalf("%s missing documented %s completion command %q", docPath, shell, cmd)
				}
			}
		}
		if !strings.Contains(content, "--no-descriptions") {
			t.Fatalf("%s missing --no-descriptions note", docPath)
		}
	}
}
