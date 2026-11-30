package commands

import (
	"fmt"
	"strings"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage global APIPulse configuration (saved webhooks & defaults)",
	Long:  `View or update global settings saved in ~/.config/apipulse/config.yaml. Settings apply across all projects.`,
}

var configSetCmd = &cobra.Command{
	Use:   "set [key] [value]",
	Short: "Set a global configuration value (e.g. webhook)",
	Example: `  apipulse config set webhook "https://discord.com/api/webhooks/..."
  apipulse config set webhook "https://hooks.slack.com/services/..."`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := strings.ToLower(strings.TrimSpace(args[0]))
		val := strings.TrimSpace(args[1])

		switch key {
		case "webhook", "webhook_url", "webhook-url":
			if err := config.SaveGlobalWebhook(val); err != nil {
				return fmt.Errorf("failed to save webhook: %w", err)
			}
			fmt.Printf("✅ Global webhook saved successfully to: %s\n", config.GetGlobalConfigPath())
			fmt.Printf("   URL: %s\n", config.Redact(val))
			fmt.Println("From now on, running `apipulse watch` will automatically use this webhook!")
		default:
			return fmt.Errorf("unknown configuration key %q (supported keys: webhook)", key)
		}
		return nil
	},
}

var configGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Print current global configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		path := config.GetGlobalConfigPath()
		cfg, err := config.LoadGlobalConfig()
		if err != nil {
			return fmt.Errorf("failed to read global config: %w", err)
		}

		fmt.Printf("📁 Config Path: %s\n\n", path)
		if cfg == nil || strings.TrimSpace(cfg.Alerts.Webhook.URL) == "" {
			fmt.Println("No global webhook configured.")
			fmt.Println("To save one, run:")
			fmt.Println("  apipulse config set webhook \"<YOUR_WEBHOOK_URL>\"")
			return nil
		}

		fmt.Printf("Global Webhook: %s\n", config.Redact(cfg.Alerts.Webhook.URL))
		return nil
	},
}

func init() {
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configGetCmd)
}
