package commands

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ClayMichael2004/apinot/internal/ui"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-isatty"
)

const wantPlainWatchBanner = "\n" +
	"⚡ apinot Background Watchdog Started\n" +
	"   Interval: 15m0s | Cooldown: 4h0m0s\n" +
	"   Desktop Notifications: true\n" +
	"   Webhook Alerts: (disabled - set --webhook or `apinot config set webhook <url>`)\n" +
	"   Press Ctrl+C to stop.\n" +
	"\n"

var sgrPattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	if value, ok := os.LookupEnv(key); ok {
		t.Cleanup(func() { _ = os.Setenv(key, value) })
	} else {
		t.Cleanup(func() { _ = os.Unsetenv(key) })
	}
	_ = os.Unsetenv(key)
}

// forcedColorRenderer returns a renderer whose profile is forced to a
// color profile via CLICOLOR_FORCE, so styled rendering emits real SGR
// sequences even though the test process stdout is not a TTY. Without
// this, an ambient Ascii profile would make plain-output assertions
// pass even if the color gate were removed.
func forcedColorRenderer(t *testing.T) *lipgloss.Renderer {
	t.Helper()
	unsetEnv(t, "NO_COLOR")
	unsetEnv(t, "CLICOLOR")
	t.Setenv("CLICOLOR_FORCE", "1")
	return lipgloss.NewRenderer(&bytes.Buffer{})
}

func TestRenderWatchBannerPlain(t *testing.T) {
	got := renderWatchBanner(forcedColorRenderer(t), false, false, 15*time.Minute, 4*time.Hour, true, false, "", nil)
	if strings.Contains(got, "\x1b") {
		t.Fatalf("plain banner contains ESC: %q", got)
	}
	if got != wantPlainWatchBanner {
		t.Fatalf("plain banner mismatch:\ngot:  %q\nwant: %q", got, wantPlainWatchBanner)
	}
}

func TestRenderWatchBannerStyled(t *testing.T) {
	got := renderWatchBanner(forcedColorRenderer(t), false, true, 15*time.Minute, 4*time.Hour, true, false, "", nil)
	if !sgrPattern.MatchString(got) {
		t.Fatalf("styled banner contains no SGR sequence: %q", got)
	}
	if stripped := sgrPattern.ReplaceAllString(got, ""); stripped != wantPlainWatchBanner {
		t.Fatalf("styled banner stripped of SGR mismatch:\ngot:  %q\nwant: %q", stripped, wantPlainWatchBanner)
	}
}

func TestRenderWatchBannerNoColor(t *testing.T) {
	renderer := forcedColorRenderer(t)
	t.Setenv("NO_COLOR", "1")
	got := renderWatchBanner(renderer, false, ui.ShouldUseColor(), 15*time.Minute, 4*time.Hour, true, false, "", nil)
	if strings.Contains(got, "\x1b") {
		t.Fatalf("banner under NO_COLOR=1 contains ESC: %q", got)
	}
	if got != wantPlainWatchBanner {
		t.Fatalf("banner under NO_COLOR=1 mismatch:\ngot:  %q\nwant: %q", got, wantPlainWatchBanner)
	}
}

func TestRenderWatchBannerQuiet(t *testing.T) {
	for _, useColor := range []bool{true, false} {
		if got := renderWatchBanner(forcedColorRenderer(t), true, useColor, 15*time.Minute, 4*time.Hour, true, false, "", nil); got != "" {
			t.Fatalf("quiet banner (useColor=%v) = %q, want empty", useColor, got)
		}
	}
}

func TestShouldUseColor(t *testing.T) {
	for _, value := range []string{"", "0", "1"} {
		t.Run("NO_COLOR="+value, func(t *testing.T) {
			t.Setenv("NO_COLOR", value)
			if ui.ShouldUseColor() {
				t.Fatalf("ShouldUseColor() = true with NO_COLOR=%q, want false", value)
			}
		})
	}
	t.Run("NO_COLOR unset", func(t *testing.T) {
		unsetEnv(t, "NO_COLOR")
		want := isatty.IsTerminal(os.Stdout.Fd()) || isatty.IsCygwinTerminal(os.Stdout.Fd())
		if got := ui.ShouldUseColor(); got != want {
			t.Fatalf("ShouldUseColor() = %v with NO_COLOR unset, want %v (stdout TTY check)", got, want)
		}
	})
}
