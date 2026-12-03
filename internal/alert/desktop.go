package alert

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// IsHeadless returns true in CI, containers, or Linux environments without a display server.
func IsHeadless() bool {
	for _, key := range []string{"CI", "GITHUB_ACTIONS", "KUBERNETES_SERVICE_HOST", "APIPULSE_HEADLESS"} {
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

// SendDesktopNotification triggers a native OS notification on Linux, macOS, or Windows.
func SendDesktopNotification(title, message string) error {
	switch runtime.GOOS {
	case "linux":
		if path, err := exec.LookPath("notify-send"); err == nil {
			cmd := exec.Command(path, "-u", "critical", "-a", "APIPulse", "--", title, message)
			return cmd.Run()
		}
		return fmt.Errorf("notify-send not found on Linux")

	case "darwin":
		cmd := exec.Command(
			"osascript",
			"-e", "on run argv",
			"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
			"-e", "end run",
			"--", title, message,
		)
		return cmd.Run()

	case "windows":
		// Pass text via environment variables so apostrophes (e.g. "Africa's Talking") and quotes never break or inject PowerShell.
		psScript := `$ErrorActionPreference = 'Stop'
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null
$template = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$text = $template.GetElementsByTagName('text')
$text[0].AppendChild($template.CreateTextNode($env:APIPULSE_NOTIFY_TITLE)) > $null
$text[1].AppendChild($template.CreateTextNode($env:APIPULSE_NOTIFY_MSG)) > $null
$toast = [Windows.UI.Notifications.ToastNotification]::new($template)
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('APIPulse').Show($toast)`
		cmd := exec.Command("powershell", "-NoProfile", "-Command", psScript)
		cmd.Env = append(os.Environ(),
			"APIPULSE_NOTIFY_TITLE="+title,
			"APIPULSE_NOTIFY_MSG="+message,
		)
		return cmd.Run()

	default:
		return fmt.Errorf("unsupported OS for desktop notifications: %s", runtime.GOOS)
	}
}
