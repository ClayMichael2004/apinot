package alert

import (
	"fmt"
	"os/exec"
	"runtime"
)

// SendDesktopNotification triggers a native OS notification on Linux, macOS, or Windows.
func SendDesktopNotification(title, message string) error {
	switch runtime.GOOS {
	case "linux":
		if path, err := exec.LookPath("notify-send"); err == nil {
			cmd := exec.Command(path, "-u", "critical", "-a", "APIPulse", title, message)
			return cmd.Run()
		}
		return fmt.Errorf("notify-send not found on Linux")

	case "darwin":
		script := fmt.Sprintf(`display notification %q with title %q`, message, title)
		cmd := exec.Command("osascript", "-e", script)
		return cmd.Run()

	case "windows":
		psScript := fmt.Sprintf(`[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null; $template = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02); $text = $template.GetElementsByTagName('text'); $text[0].AppendChild($template.CreateTextNode('%s')) > $null; $text[1].AppendChild($template.CreateTextNode('%s')) > $null; $toast = [Windows.UI.Notifications.ToastNotification]::new($template); [Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('APIPulse').Show($toast);`, title, message)
		cmd := exec.Command("powershell", "-NoProfile", "-Command", psScript)
		return cmd.Run()

	default:
		return fmt.Errorf("unsupported OS for desktop notifications: %s", runtime.GOOS)
	}
}
