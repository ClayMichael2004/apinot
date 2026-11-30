package commands

import (
	"fmt"
	"strings"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage saved webhooks (Discord, Slack, etc.) and global defaults",
	Long:  `View, add, remove, or clear persistent webhooks in ~/.config/apipulse/config.yaml. Settings apply across all projects.`,
}

var configSetCmd = &cobra.Command{
	Use:   "set webhook [name] <url>",
	Short: "Save a named webhook (supports multiple destinations simultaneously)",
	Example: `  # Save Discord:
  apipulse config set webhook discord "https://discord.com/api/webhooks/..."

  # Save Slack at the same time:
  apipulse config set webhook slack "https://hooks.slack.com/services/..."

  # Save with auto-detected name:
  apipulse config set webhook "https://discord.com/api/webhooks/..."`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return fmt.Errorf("usage: apipulse config set webhook [name] <url>")
		}

		key := strings.ToLower(strings.TrimSpace(args[0]))
		if key != "webhook" && key != "webhooks" {
			return fmt.Errorf("unknown config key %q (supported: webhook)", key)
		}

		var name, url string
		if len(args) == 2 {
			url = strings.TrimSpace(args[1])
		} else if len(args) >= 3 {
			name = strings.TrimSpace(args[1])
			url = strings.TrimSpace(args[2])
		} else {
			return fmt.Errorf("missing webhook URL. Usage: apipulse config set webhook [name] <url>")
		}

		if err := config.SaveGlobalWebhook(name, url); err != nil {
			return fmt.Errorf("failed to save webhook: %w", err)
		}

		// Read back to show updated list
		cfg, _ := config.LoadGlobalConfig()
		fmt.Printf("✅ Webhook saved successfully to %s\n\n", config.GetGlobalConfigPath())
		fmt.Println("Active Global Webhooks:")
		if cfg != nil {
			for k, v := range cfg.Alerts.Webhook.URLs {
				fmt.Printf("  • %-10s : %s\n", k, config.Redact(v))
			}
		}
		fmt.Println("\nAPIPulse will now notify all configured channels simultaneously!")
		return nil
	},
}

var configUnsetCmd = &cobra.Command{
	Use:   "unset webhook <name>",
	Short: "Remove a saved webhook by name (e.g. discord or slack)",
	Example: `  apipulse config unset webhook discord
  apipulse config unset webhook slack`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) < 2 {
			return fmt.Errorf("usage: apipulse config unset webhook <name>")
		}

		key := strings.ToLower(strings.TrimSpace(args[0]))
		name := strings.ToLower(strings.TrimSpace(args[1]))

		if key != "webhook" && key != "webhooks" {
			return fmt.Errorf("unknown config key %q (supported: webhook)", key)
		}

		deleted, err := config.DeleteGlobalWebhook(name)
		if err != nil {
			return fmt.Errorf("failed to delete webhook: %w", err)
		}

		if !deleted {
			fmt.Printf("⚠️  No webhook named %q found in global config.\n", name)
			return nil
		}

		fmt.Printf("🗑️  Successfully removed webhook %q.\n", name)
		return nil
	},
}

var configClearCmd = &cobra.Command{
	Use:   "clear",
	Short: "Clear all saved webhooks and reset global alert config",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := config.ClearGlobalWebhooks(); err != nil {
			return fmt.Errorf("failed to clear global webhooks: %w", err)
		}
		fmt.Println("🗑️  Cleared all saved webhooks from global config.")
		return nil
	},
}

var configGetCmd = &cobra.Command{
	Use:   "get",
	Short: "List all saved global webhooks and configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		path := config.GetGlobalConfigPath()
		cfg, err := config.LoadGlobalConfig()
		if err != nil {
			return fmt.Errorf("failed to read global config: %w", err)
		}

		fmt.Printf("📁 Global Config: %s\n\n", path)
		if cfg == nil || (len(cfg.Alerts.Webhook.URLs) == 0 && cfg.Alerts.Webhook.URL == "") {
			fmt.Println("No saved global webhooks found.")
			fmt.Println("\nTo save one, run:")
			fmt.Println("  apipulse config set webhook discord \"<DISCORD_URL>\"")
			fmt.Println("  apipulse config set webhook slack   \"<SLACK_URL>\"")
			return nil
		}

		fmt.Println("Configured Webhooks (all receive alerts simultaneously):")
		if len(cfg.Alerts.Webhook.URLs) > 0 {
			for name, url := range cfg.Alerts.Webhook.URLs {
				fmt.Printf("  • %-10s : %s\n", name, config.Redact(url))
			}
		} else if cfg.Alerts.Webhook.URL != "" {
			fmt.Printf("  • default    : %s\n", config.Redact(cfg.Alerts.Webhook.URL))
		}
		return nil
	},
}

func init() {
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configUnsetCmd)
	configCmd.AddCommand(configClearCmd)
	configCmd.AddCommand(configGetCmd)
}
