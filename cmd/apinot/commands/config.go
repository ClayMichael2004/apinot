package commands

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ClayMichael2004/apinot/internal/config"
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
Global settings live in ~/.config/apinot/config.yaml and apply across all projects unless overridden locally in .apinot.yaml.`,
}

var configSetCmd = &cobra.Command{
	Use:   "set <webhook|threshold> ...",
	Short: "Save a webhook or custom alert threshold",
	Example: `  # Save a global threshold (falls back to built-in defaults for all other providers):
  apinot config set threshold africas_talking 2000
  apinot config set threshold at 2000
  apinot config set threshold twilio 15
  apinot config set threshold mobilesasa 500

  # Save a threshold only for the current project's .apinot.yaml:
  apinot config set threshold at 3500 --local

  # Save a Discord or Slack webhook globally:
  apinot config set webhook discord "https://discord.com/api/webhooks/..."
  apinot config set webhook slack "https://hooks.slack.com/services/..."`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return fmt.Errorf("usage: apinot config set <webhook|threshold> ...")
		}

		key := strings.ToLower(strings.TrimSpace(args[0]))
		switch key {
		case "webhook", "webhooks":
			if flagConfigLocal {
				return fmt.Errorf("--local is only supported for 'threshold'; webhooks are stored globally in %s (or set APINOT_WEBHOOK_URL in local .env)", config.GetGlobalConfigPath())
			}
			var name, urlStr string
			switch len(args) {
			case 2:
				urlStr = strings.TrimSpace(args[1])
			case 3:
				name = strings.TrimSpace(args[1])
				urlStr = strings.TrimSpace(args[2])
			default:
				return fmt.Errorf("usage: apinot config set webhook [name] <url>")
			}

			if err := config.SaveGlobalWebhook(name, urlStr); err != nil {
				return fmt.Errorf("failed to save webhook: %w", err)
			}

			cfg, _ := config.LoadGlobalConfig()
			fmt.Printf("Webhook saved successfully to %s\n\n", config.GetGlobalConfigPath())
			fmt.Println("Active Global Webhooks:")
			if cfg != nil {
				names := make([]string, 0, len(cfg.Alerts.Webhook.URLs))
				for k := range cfg.Alerts.Webhook.URLs {
					names = append(names, k)
				}
				sort.Strings(names)
				for _, k := range names {
					fmt.Printf("  • %-10s : %s\n", k, config.Redact(cfg.Alerts.Webhook.URLs[k]))
				}
			}
			fmt.Println("\napinot will now notify all configured channels simultaneously.")
			return nil

		case "threshold", "thresholds":
			if len(args) != 3 {
				return fmt.Errorf("usage: apinot config set threshold <provider> <value> [--local] [--currency usd]")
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
				fmt.Printf("Saved project-local threshold for %s in %s/.apinot.yaml.\n", id, dir)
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
	Args:  cobra.ExactArgs(2),
	Example: `  apinot config unset webhook slack
  apinot config unset threshold africas_talking
  apinot config unset threshold at --local`,
	RunE: func(cmd *cobra.Command, args []string) error {
		key := strings.ToLower(strings.TrimSpace(args[0]))
		name := strings.TrimSpace(args[1])

		switch key {
		case "webhook", "webhooks":
			if flagConfigLocal {
				return fmt.Errorf("--local is only supported for 'threshold'; remove global webhooks without --local or edit local .apinot.yaml/.env directly")
			}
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
					fmt.Printf("No local threshold override found for %q in %s/.apinot.yaml.\n", id, dir)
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
	Args:  cobra.NoArgs,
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
	Args:  cobra.NoArgs,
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
		localCfg, err := config.LoadLocalConfigFile(dir)
		if err != nil {
			return fmt.Errorf("failed to read local config: %w", err)
		}
		effectiveCfg, err := config.LoadConfig(dir)
		if err != nil {
			return fmt.Errorf("failed to load effective config: %w", err)
		}
		resolver, _ := config.NewSecretResolverWithOptions(dir, "", false)

		fmt.Printf("Global Config: %s\n\n", path)
		if globalCfg == nil || (len(globalCfg.Alerts.Webhook.URLs) == 0 && globalCfg.Alerts.Webhook.URL == "") {
			fmt.Println("Saved Global Webhooks: (none)")
		} else {
			fmt.Println("Configured Global Webhooks (all receive alerts simultaneously):")
			if len(globalCfg.Alerts.Webhook.URLs) > 0 {
				names := make([]string, 0, len(globalCfg.Alerts.Webhook.URLs))
				for name := range globalCfg.Alerts.Webhook.URLs {
					names = append(names, name)
				}
				sort.Strings(names)
				for _, name := range names {
					fmt.Printf("  • %-12s : %s\n", name, config.Redact(globalCfg.Alerts.Webhook.URLs[name]))
				}
			} else if globalCfg.Alerts.Webhook.URL != "" {
				fmt.Printf("  • %-12s : %s\n", "default", config.Redact(globalCfg.Alerts.Webhook.URL))
			}
		}

		// Show any active local .apinot.yaml or .env webhooks too
		if localHooks := config.ResolveWebhooks("", localCfg, resolver); len(localHooks) > 0 {
			var extraHooks []config.ResolvedWebhook
			for _, h := range localHooks {
				if h.Source != "global config" {
					extraHooks = append(extraHooks, h)
				}
			}
			if len(extraHooks) > 0 {
				fmt.Println("\nActive Project / Env Webhooks:")
				for _, h := range extraHooks {
					fmt.Printf("  • %-12s : %s [%s]\n", h.Name, config.Redact(h.URL), h.Source)
				}
			}
		}

		fmt.Println("\nBalance Thresholds (active in current directory):")
		for _, id := range config.BalanceProviderOrder {
			pCfg := effectiveCfg.Providers[id]
			formatted, sourceTag := config.FormatThresholdWithSource(id, pCfg, globalCfg, localCfg)
			fmt.Printf("  • %-16s : %-28s [%s]\n", id, formatted, sourceTag)
		}

		return nil
	},
}

func init() {
	configSetCmd.Flags().BoolVarP(&flagConfigLocal, "local", "l", false, "Save threshold in current directory's .apinot.yaml instead of global config")
	configSetCmd.Flags().StringVarP(&flagConfigDir, "dir", "d", ".", "Project directory when using --local")
	configSetCmd.Flags().StringVar(&flagConfigCurrency, "currency", "", "Currency override for multi-currency accounts (e.g. usd, ngn)")

	configUnsetCmd.Flags().BoolVarP(&flagConfigLocal, "local", "l", false, "Remove threshold from local .apinot.yaml instead of global config")
	configUnsetCmd.Flags().StringVarP(&flagConfigDir, "dir", "d", ".", "Project directory when using --local")

	configGetCmd.Flags().StringVarP(&flagConfigDir, "dir", "d", ".", "Project directory to evaluate effective thresholds")
	configClearCmd.Flags().BoolVar(&flagConfigClearAll, "all", false, "Also reset all custom global thresholds to built-in defaults")

	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configUnsetCmd)
	configCmd.AddCommand(configClearCmd)
	configCmd.AddCommand(configGetCmd)
}
