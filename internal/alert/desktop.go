package alert

import (
	"context"
	"fmt"
	"html"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const desktopNotifyTimeout = 5 * time.Second

// IsHeadless returns true in CI, containers, or Linux environments without a display server.
func IsHeadless() bool {
	for _, key := range []string{"CI", "GITHUB_ACTIONS", "KUBERNETES_SERVICE_HOST", "APINOT_HEADLESS"} {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return true
		}
	}
	if runtime.GOOS == "linux" {
		if strings.TrimSpace(os.Getenv("DISPLAY")) == "" && strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) == "" {
			return true
		}
	}
	return false
}

// SendDesktopNotification triggers a native OS notification with a bounded 5-second timeout.
func SendDesktopNotification(title, message string) error {
	return SendDesktopNotificationContext(context.Background(), title, message, "normal")
}

// SendDesktopNotificationContext triggers a native OS notification respecting ctx cancellation
// and a bounded execution timeout so desktop daemons can never hang background watch loops.
func SendDesktopNotificationContext(parentCtx context.Context, title, message, urgency string) error {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, desktopNotifyTimeout)
	defer cancel()

	switch urgency {
	case "low", "normal", "critical":
	default:
		urgency = "normal"
	}

	switch runtime.GOOS {
	case "linux":
		if path, err := exec.LookPath("notify-send"); err == nil {
			// Escape Pango XML entities because notify-send renders message body as Pango markup.
			safeMsg := html.EscapeString(message)
			cmd := exec.CommandContext(ctx, path, "-u", urgency, "-a", "apinot", "--", title, safeMsg)
			return cmd.Run()
		}
		return fmt.Errorf("notify-send not found on Linux")

	case "darwin":
		cmd := exec.CommandContext(
			ctx,
			"osascript",
			"-e", "on run argv",
			"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
			"-e", "end run",
			"--", title, message,
		)
		return cmd.Run()

	case "windows":
		// Pass text via environment variables so apostrophes and quotes never break or inject PowerShell.
		psScript := `$ErrorActionPreference = 'Stop'
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null
$template = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$text = $template.GetElementsByTagName('text')
$text[0].AppendChild($template.CreateTextNode($env:APINOT_NOTIFY_TITLE)) > $null
$text[1].AppendChild($template.CreateTextNode($env:APINOT_NOTIFY_MSG)) > $null
$toast = [Windows.UI.Notifications.ToastNotification]::new($template)
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('apinot').Show($toast)`
		cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", psScript)
		cmd.Env = append(os.Environ(),
			"APINOT_NOTIFY_TITLE="+title,
			"APINOT_NOTIFY_MSG="+message,
		)
		return cmd.Run()

	default:
		return fmt.Errorf("unsupported OS for desktop notifications: %s", runtime.GOOS)
	}
}
