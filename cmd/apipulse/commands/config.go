package commands

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/spf13/cobra"
)

var (
	flagConfigLocal    bool
	flagConfigDir      string
	flagConfigCurrency string
	flagConfigClearAll bool
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage saved webhooks, alert thresholds, and global defaults",
	Long: `View, set, or reset persistent webhooks and custom balance thresholds.
Global settings live in ~/.config/apipulse/config.yaml and apply across all projects unless overridden locally in .apipulse.yaml.`,
}

var configSetCmd = &cobra.Command{
	Use:   "set <webhook|threshold> ...",
	Short: "Save a webhook or custom alert threshold",
	Example: `  # Save a global threshold (falls back to built-in defaults for all other providers):
  apipulse config set threshold africas_talking 2000
  apipulse config set threshold at 2000
  apipulse config set threshold twilio 15
  apipulse config set threshold mobilesasa 500

  # Save a threshold only for the current project's .apipulse.yaml:
  apipulse config set threshold at 3500 --local

  # Save a Discord or Slack webhook globally:
  apipulse config set webhook discord "https://discord.com/api/webhooks/..."
  apipulse config set webhook slack "https://hooks.slack.com/services/..."`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return fmt.Errorf("usage: apipulse config set <webhook|threshold> ...")
		}

		key := strings.ToLower(strings.TrimSpace(args[0]))
		switch key {
		case "webhook", "webhooks":
			var name, urlStr string
			if len(args) == 2 {
				urlStr = strings.TrimSpace(args[1])
			} else if len(args) >= 3 {
				name = strings.TrimSpace(args[1])
				urlStr = strings.TrimSpace(args[2])
			} else {
				return fmt.Errorf("missing webhook URL. Usage: apipulse config set webhook [name] <url>")
			}

			if err := config.SaveGlobalWebhook(name, urlStr); err != nil {
				return fmt.Errorf("failed to save webhook: %w", err)
			}

			cfg, _ := config.LoadGlobalConfig()
			fmt.Printf("Webhook saved successfully to %s\n\n", config.GetGlobalConfigPath())
			fmt.Println("Active Global Webhooks:")
			if cfg != nil {
				for k, v := range cfg.Alerts.Webhook.URLs {
					fmt.Printf("  • %-10s : %s\n", k, config.Redact(v))
				}
			}
			fmt.Println("\nAPIPulse will now notify all configured channels simultaneously.")
			return nil

		case "threshold", "thresholds":
			if len(args) < 3 {
				return fmt.Errorf("usage: apipulse config set threshold <provider> <value> [--local] [--currency usd]")
			}
			providerArg := args[1]
			valStr := strings.TrimSpace(args[2])
			val, err := strconv.ParseFloat(valStr, 64)
			if err != nil {
				return fmt.Errorf("invalid threshold number %q: %w", valStr, err)
			}

			dir := flagConfigDir
			if dir == "" {
				dir = "."
			}

			if flagConfigLocal {
				id, err := config.SaveLocalThreshold(dir, providerArg, val, flagConfigCurrency)
				if err != nil {
					return err
				}
				fmt.Printf("Saved project-local threshold for %s in %s/.apipulse.yaml.\n", id, dir)
				return nil
			}

			id, err := config.SaveGlobalThreshold(providerArg, val, flagConfigCurrency)
			if err != nil {
				return err
			}
			fmt.Printf("Saved global threshold for %s in %s.\n", id, config.GetGlobalConfigPath())
			fmt.Println("All other providers continue to use their built-in defaults.")
			return nil

		default:
			return fmt.Errorf("unknown config key %q (supported: webhook, threshold)", key)
		}
	},
}

var configUnsetCmd = &cobra.Command{
	Use:   "unset <webhook|threshold> <name>",
	Short: "Remove a saved webhook or revert a threshold to its default",
	Example: `  apipulse config unset webhook slack
  apipulse config unset threshold africas_talking
  apipulse config unset threshold at --local`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) < 2 {
			return fmt.Errorf("usage: apipulse config unset <webhook|threshold> <name>")
		}

		key := strings.ToLower(strings.TrimSpace(args[0]))
		name := strings.TrimSpace(args[1])

		switch key {
		case "webhook", "webhooks":
			deleted, err := config.DeleteGlobalWebhook(strings.ToLower(name))
			if err != nil {
				return fmt.Errorf("failed to delete webhook: %w", err)
			}
			if !deleted {
				fmt.Printf("No webhook named %q found in global config.\n", name)
				return nil
			}
			fmt.Printf("Removed webhook %q.\n", name)
			return nil

		case "threshold", "thresholds":
			dir := flagConfigDir
			if dir == "" {
				dir = "."
			}

			if flagConfigLocal {
				id, deleted, err := config.DeleteLocalThreshold(dir, name)
				if err != nil {
					return err
				}
				if !deleted {
					fmt.Printf("No local threshold override found for %q in %s/.apipulse.yaml.\n", id, dir)
					return nil
				}
				fmt.Printf("Removed local threshold override for %s (reverted to global/default).\n", id)
				return nil
			}

			id, deleted, err := config.DeleteGlobalThreshold(name)
			if err != nil {
				return err
			}
			if !deleted {
				fmt.Printf("No custom global threshold found for %q (already using default).\n", id)
				return nil
			}
			fmt.Printf("Removed custom threshold for %s (reverted to built-in default).\n", id)
			return nil

		default:
			return fmt.Errorf("unknown config key %q (supported: webhook, threshold)", key)
		}
	},
}

var configClearCmd = &cobra.Command{
	Use:   "clear",
	Short: "Clear saved webhooks (or pass --all to also reset custom global thresholds)",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := config.ClearGlobalWebhooks(); err != nil {
			return fmt.Errorf("failed to clear global webhooks: %w", err)
		}
		if flagConfigClearAll {
			if err := config.ClearGlobalThresholds(); err != nil {
				return fmt.Errorf("failed to clear global thresholds: %w", err)
			}
			fmt.Println("Cleared all saved webhooks and reset all global thresholds to defaults.")
			return nil
		}
		fmt.Println("Cleared all saved webhooks from global config.")
		return nil
	},
}

var configGetCmd = &cobra.Command{
	Use:   "get",
	Short: "List saved webhooks and active balance thresholds (custom vs default)",
	RunE: func(cmd *cobra.Command, args []string) error {
		path := config.GetGlobalConfigPath()
		globalCfg, err := config.LoadGlobalConfig()
		if err != nil {
			return fmt.Errorf("failed to read global config: %w", err)
		}

		dir := flagConfigDir
		if dir == "" {
			dir = "."
		}
		effectiveCfg, err := config.LoadConfig(dir)
		if err != nil {
			return fmt.Errorf("failed to load effective config: %w", err)
		}

		fmt.Printf("Global Config: %s\n\n", path)
		if globalCfg == nil || (len(globalCfg.Alerts.Webhook.URLs) == 0 && globalCfg.Alerts.Webhook.URL == "") {
			fmt.Println("Saved Webhooks: (none)")
		} else {
			fmt.Println("Configured Webhooks (all receive alerts simultaneously):")
			if len(globalCfg.Alerts.Webhook.URLs) > 0 {
				for name, urlStr := range globalCfg.Alerts.Webhook.URLs {
					fmt.Printf("  • %-12s : %s\n", name, config.Redact(urlStr))
				}
			} else if globalCfg.Alerts.Webhook.URL != "" {
				fmt.Printf("  • %-12s : %s\n", "default", config.Redact(globalCfg.Alerts.Webhook.URL))
			}
		}

		fmt.Println("\nBalance Thresholds (active in current directory):")
		for _, id := range config.BalanceProviderOrder {
			pCfg := effectiveCfg.Providers[id]
			formatted, isCustom := config.FormatThreshold(id, pCfg, globalCfg)
			sourceTag := "default"
			if isCustom {
				sourceTag = "custom (global)"
			}
			fmt.Printf("  • %-16s : %-24s [%s]\n", id, formatted, sourceTag)
		}

		return nil
	},
}

func init() {
	configSetCmd.Flags().BoolVarP(&flagConfigLocal, "local", "l", false, "Save threshold in current directory's .apipulse.yaml instead of global config")
	configSetCmd.Flags().StringVarP(&flagConfigDir, "dir", "d", ".", "Project directory when using --local")
	configSetCmd.Flags().StringVar(&flagConfigCurrency, "currency", "", "Currency override for multi-currency accounts (e.g. usd)")

	configUnsetCmd.Flags().BoolVarP(&flagConfigLocal, "local", "l", false, "Remove threshold from local .apipulse.yaml instead of global config")
	configUnsetCmd.Flags().StringVarP(&flagConfigDir, "dir", "d", ".", "Project directory when using --local")

	configGetCmd.Flags().StringVarP(&flagConfigDir, "dir", "d", ".", "Project directory to evaluate effective thresholds")
	configClearCmd.Flags().BoolVar(&flagConfigClearAll, "all", false, "Also reset all custom global thresholds to built-in defaults")

	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configUnsetCmd)
	configCmd.AddCommand(configClearCmd)
	configCmd.AddCommand(configGetCmd)
}
