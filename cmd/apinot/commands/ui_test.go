package commands

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func resetUIStateForTest(t *testing.T) {
	t.Helper()
	origOpen := openBrowserFn
	origLocal := flagUILocal
	origNoOpen := flagUINoOpen
	origPort := flagUIPort
	origHost := flagUIHost

	t.Cleanup(func() {
		openBrowserFn = origOpen
		flagUILocal = origLocal
		flagUINoOpen = origNoOpen
		flagUIPort = origPort
		flagUIHost = origHost
		uiCmd.SetOut(nil)
	})

	flagUILocal = false
	flagUINoOpen = false
	flagUIPort = 8080
	flagUIHost = "127.0.0.1"
}

func TestUICmdOpensHostedURLByDefault(t *testing.T) {
	resetUIStateForTest(t)

	var openedURL string
	openBrowserFn = func(rawURL string) error {
		openedURL = rawURL
		return nil
	}

	var buf bytes.Buffer
	uiCmd.SetOut(&buf)

	if err := uiCmd.RunE(uiCmd, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if openedURL != DefaultUIURL {
		t.Fatalf("expected browser to open %q, got %q", DefaultUIURL, openedURL)
	}
	out := buf.String()
	if !strings.Contains(out, DefaultUIURL) {
		t.Fatalf("expected output to contain %q, got:\n%s", DefaultUIURL, out)
	}
	if !strings.Contains(out, "Opened in your default browser.") {
		t.Fatalf("expected browser opened confirmation, got:\n%s", out)
	}
}

func TestUICmdNoOpenPrintsURLWithoutLaunchingBrowser(t *testing.T) {
	resetUIStateForTest(t)
	flagUINoOpen = true

	called := false
	openBrowserFn = func(rawURL string) error {
		called = true
		return nil
	}

	var buf bytes.Buffer
	uiCmd.SetOut(&buf)

	if err := uiCmd.RunE(uiCmd, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if called {
		t.Fatal("expected browser launcher not to be called when --no-open is set")
	}
	out := buf.String()
	if !strings.Contains(out, DefaultUIURL) {
		t.Fatalf("expected output to contain %q, got:\n%s", DefaultUIURL, out)
	}
}

func TestUICmdHeadlessBrowserErrorStillSucceeds(t *testing.T) {
	resetUIStateForTest(t)

	openBrowserFn = func(rawURL string) error {
		return errors.New("xdg-open not found")
	}

	var buf bytes.Buffer
	uiCmd.SetOut(&buf)

	if err := uiCmd.RunE(uiCmd, nil); err != nil {
		t.Fatalf("expected nil error on browser launch failure, got: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, DefaultUIURL) {
		t.Fatalf("expected output to contain %q, got:\n%s", DefaultUIURL, out)
	}
	if !strings.Contains(out, "Could not open your browser automatically") {
		t.Fatalf("expected fallback browser message, got:\n%s", out)
	}
}

func TestResolveUIURL(t *testing.T) {
	t.Setenv("APINOT_UI_URL", "")
	if got := resolveUIURL(); got != DefaultUIURL {
		t.Fatalf("expected %q, got %q", DefaultUIURL, got)
	}

	t.Setenv("APINOT_UI_URL", "https://example.com/ui")
	if got := resolveUIURL(); got != "https://example.com/ui" {
		t.Fatalf("expected custom URL, got %q", got)
	}

	t.Setenv("APINOT_UI_URL", "javascript:alert(1)")
	if got := resolveUIURL(); got != DefaultUIURL {
		t.Fatalf("expected invalid scheme to fall back to %q, got %q", DefaultUIURL, got)
	}
}
