package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/spf13/cobra"
)

var (
	flagConfigLocal        bool
	flagConfigDir          string
	flagConfigCurrency     string
	flagConfigClearAll     bool
	flagValidateConfigPath string
	flagValidateDir        string
	flagValidateEnvFile    string
	flagValidateNoDotenv   bool
	flagValidateStrict     bool
	flagValidateJSON       bool
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage saved webhooks, alert thresholds, and defaults",
	Long: `View, save, or reset webhooks and low-balance warning thresholds.
Global settings live in ~/.config/apinot/config.yaml and apply across all projects unless overridden in a project's .apinot.yaml.`,
}

func runConfigSetWebhook(args []string) error {
	if flagConfigLocal {
		return fmt.Errorf("--local is only supported for 'threshold'; webhooks are stored globally in %s (or set APINOT_WEBHOOK_URL in local .env)", config.GetGlobalConfigPath())
	}
	var name, urlStr string
	switch len(args) {
	case 1:
		urlStr = strings.TrimSpace(args[0])
	case 2:
		name = strings.TrimSpace(args[0])
		urlStr = strings.TrimSpace(args[1])
	default:
		return fmt.Errorf("usage: apinot config webhook [name] <url>")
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
}

func runConfigSetThreshold(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: apinot config threshold <provider> <value> [--local] [--currency usd]")
	}
	providerArg := args[0]
	valStr := strings.TrimSpace(args[1])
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
}

var configSetCmd = &cobra.Command{
	Use:   "set <webhook|threshold> ...",
	Short: "Save a webhook or low-balance warning threshold",
	Example: `  # Save a global threshold (shorthand 'apinot config threshold at 2000' also works):
  apinot config set threshold at 2000
  apinot config threshold twilio 15
  apinot config threshold mbs 500

  # Save a threshold only for this project's .apinot.yaml:
  apinot config threshold at 3500 --local

  # Save a Discord or Slack webhook globally:
  apinot config webhook discord "https://discord.com/api/webhooks/..."
  apinot config set webhook slack "https://hooks.slack.com/services/..."`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return fmt.Errorf("usage: apinot config set <webhook|threshold> ...")
		}

		key := strings.ToLower(strings.TrimSpace(args[0]))
		switch key {
		case "webhook", "webhooks":
			return runConfigSetWebhook(args[1:])
		case "threshold", "thresholds":
			return runConfigSetThreshold(args[1:])
		default:
			return fmt.Errorf("unknown config key %q (supported: webhook, threshold)", key)
		}
	},
}

var configThresholdCmd = &cobra.Command{
	Use:     "threshold <provider> <value>",
	Aliases: []string{"limit"},
	Short:   "Save a custom low-balance threshold (shortcut for 'config set threshold')",
	Example: `  apinot config threshold at 2000
  apinot config threshold at 3500 --local
  apinot config threshold flutterwave 50 --currency usd`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runConfigSetThreshold(args)
	},
}

var configWebhookCmd = &cobra.Command{
	Use:   "webhook [name] <url>",
	Short: "Save a Discord/Slack/HTTP webhook globally (shortcut for 'config set webhook')",
	Example: `  apinot config webhook discord "https://discord.com/api/webhooks/..."
  apinot config webhook "https://hooks.slack.com/services/..."`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runConfigSetWebhook(args)
	},
}

var configUnsetCmd = &cobra.Command{
	Use:     "unset <webhook|threshold> <name>",
	Aliases: []string{"rm", "remove", "delete"},
	Short:   "Remove a saved webhook or revert a threshold to its default",
	Args:    cobra.ExactArgs(2),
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
	Use:     "get",
	Aliases: []string{"show", "list", "ls"},
	Short:   "Show saved webhooks and active balance thresholds (custom vs default)",
	Args:    cobra.NoArgs,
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

var configValidateCmd = &cobra.Command{
	Use:     "validate",
	Aliases: []string{"lint"},
	Short:   "Validate .apinot.yaml syntax, webhooks, and provider env vars offline",
	Long: `Lints .apinot.yaml (or --config <path>) and global configuration completely offline.
Checks YAML syntax and recognized fields, validates webhook URLs, and reports per-provider
credential readiness and override env vars without printing raw secrets or making HTTP calls.`,
	Example: `  apinot config validate
  apinot config validate --config .apinot.yaml
  apinot config validate --strict --no-dotenv
  apinot config validate --dir ./service --env-file .env.staging`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		report := config.ValidateConfig(config.ValidateOptions{
			Dir:        flagValidateDir,
			ConfigPath: flagValidateConfigPath,
			EnvFile:    flagValidateEnvFile,
			NoDotenv:   flagValidateNoDotenv,
		})

		var output string
		if flagValidateJSON {
			encoded, err := json.MarshalIndent(validateJSONFromReport(report, flagValidateStrict), "", "  ")
			if err != nil {
				return err
			}
			output = string(encoded) + "\n"
		} else {
			output = report.Scrub(formatValidationReport(report, flagValidateStrict))
		}
		fmt.Fprint(cmd.OutOrStdout(), output)

		if report.HasErrors() {
			return &ExitError{Code: 1}
		}
		if flagValidateStrict && report.HasWarnings() {
			return &ExitError{Code: 2}
		}
		return nil
	},
}

// The JSON document carries the same findings as the terminal report, with the
// same scrubbing applied, so a CI script reads one stable shape and the exit code
// contract (0 valid, 1 errors, 2 --strict with warnings) stays identical.
type validateJSONIssue struct {
	Scope   string `json:"scope"`
	Message string `json:"message"`
}

type validateJSONSource struct {
	ConfigPath       string `json:"config_path"`
	ConfigExists     bool   `json:"config_exists"`
	GlobalConfigPath string `json:"global_config_path"`
	GlobalExists     bool   `json:"global_exists"`
	EnvSource        string `json:"env_source"`
}

type validateJSONWebhook struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	URL    string `json:"url"`
	Valid  bool   `json:"valid"`
	Error  string `json:"error,omitempty"`
}

type validateJSONCredential struct {
	Label    string   `json:"label"`
	EnvVar   string   `json:"env_var"`
	Aliases  []string `json:"aliases"`
	Override bool     `json:"override"`
	Present  bool     `json:"present"`
	Redacted string   `json:"redacted_value,omitempty"`
}

type validateJSONProvider struct {
	Target      string                   `json:"target"`
	ProviderID  string                   `json:"provider_id"`
	Named       bool                     `json:"named"`
	Enabled     bool                     `json:"enabled"`
	Status      string                   `json:"status"`
	Credentials []validateJSONCredential `json:"credentials"`
}

type validateJSONReport struct {
	Valid     bool                   `json:"valid"`
	Strict    bool                   `json:"strict"`
	Sources   validateJSONSource     `json:"sources"`
	Webhooks  []validateJSONWebhook  `json:"webhooks"`
	Providers []validateJSONProvider `json:"providers"`
	Errors    []validateJSONIssue    `json:"errors"`
	Warnings  []validateJSONIssue    `json:"warnings"`
}

func validateJSONFromReport(report *config.ValidationReport, strict bool) validateJSONReport {
	scrub := func(s string) string { return report.Scrub(s) }
	out := validateJSONReport{
		Valid:  !report.HasErrors() && !(strict && report.HasWarnings()),
		Strict: strict,
		Sources: validateJSONSource{
			ConfigPath:       scrub(report.ConfigPath),
			ConfigExists:     report.ConfigExists,
			GlobalConfigPath: scrub(report.GlobalConfigPath),
			GlobalExists:     report.GlobalExists,
			EnvSource:        scrub(report.EnvSource),
		},
		Webhooks:  make([]validateJSONWebhook, 0, len(report.Webhooks)),
		Providers: make([]validateJSONProvider, 0, len(report.Providers)),
		Errors:    make([]validateJSONIssue, 0, len(report.Errors)),
		Warnings:  make([]validateJSONIssue, 0, len(report.Warnings)),
	}
	for _, w := range report.Webhooks {
		out.Webhooks = append(out.Webhooks, validateJSONWebhook{
			Name:   scrub(w.Name),
			Source: scrub(w.Source),
			URL:    scrub(w.RedactedURL),
			Valid:  w.Valid,
			Error:  scrub(w.Error),
		})
	}
	for _, p := range report.Providers {
		provider := validateJSONProvider{
			Target:      scrub(p.Target),
			ProviderID:  scrub(p.ProviderID),
			Named:       p.IsNamed,
			Enabled:     p.Enabled,
			Status:      scrub(p.Status),
			Credentials: make([]validateJSONCredential, 0, len(p.Credentials)),
		}
		for _, c := range p.Credentials {
			aliases := make([]string, 0, len(c.Aliases))
			for _, a := range c.Aliases {
				aliases = append(aliases, scrub(a))
			}
			provider.Credentials = append(provider.Credentials, validateJSONCredential{
				Label:    scrub(c.Label),
				EnvVar:   scrub(c.EnvVar),
				Aliases:  aliases,
				Override: c.IsOverride,
				Present:  c.Present,
				Redacted: scrub(c.RedactedValue),
			})
		}
		out.Providers = append(out.Providers, provider)
	}
	for _, e := range report.Errors {
		out.Errors = append(out.Errors, validateJSONIssue{Scope: scrub(e.Scope), Message: scrub(e.Message)})
	}
	for _, w := range report.Warnings {
		out.Warnings = append(out.Warnings, validateJSONIssue{Scope: scrub(w.Scope), Message: scrub(w.Message)})
	}
	return out
}

func formatValidationReport(report *config.ValidationReport, strict bool) string {
	var b bytes.Buffer

	b.WriteString("apinot config validate (offline)\n\n")
	b.WriteString("Sources:\n")
	localStatus := "not found"
	if report.ConfigExists {
		localStatus = "found"
	}
	fmt.Fprintf(&b, "  • local config  : %s (%s)\n", report.ConfigPath, localStatus)
	if report.GlobalConfigPath != "" {
		globalStatus := "not found"
		if report.GlobalExists {
			globalStatus = "found"
		}
		fmt.Fprintf(&b, "  • global config : %s (%s)\n", report.GlobalConfigPath, globalStatus)
	}
	fmt.Fprintf(&b, "  • env source    : %s\n", report.EnvSource)

	b.WriteString("\nWebhooks:\n")
	if len(report.Webhooks) == 0 {
		b.WriteString("  (none configured)\n")
	} else {
		for _, wh := range report.Webhooks {
			if wh.Valid {
				fmt.Fprintf(&b, "  ✓ %-12s : %s [%s]\n", wh.Name, wh.RedactedURL, wh.Source)
			} else {
				fmt.Fprintf(&b, "  ✗ %-12s : %s [%s] — %s\n", wh.Name, wh.RedactedURL, wh.Source, wh.Error)
			}
		}
	}

	b.WriteString("\nProviders & Checks:\n")
	if len(report.Providers) == 0 {
		b.WriteString("  (none enabled or detected)\n")
	} else {
		for _, p := range report.Providers {
			label := p.Target
			if p.IsNamed {
				label = fmt.Sprintf("%s (%s)", p.Target, p.ProviderID)
			}
			switch p.Status {
			case "ready":
				parts := make([]string, 0, len(p.Credentials))
				for _, c := range p.Credentials {
					tag := c.EnvVar + "=" + c.RedactedValue
					if c.IsOverride {
						tag += " [override]"
					}
					parts = append(parts, tag)
				}
				fmt.Fprintf(&b, "  ✓ %-24s : ready (%s)\n", label, strings.Join(parts, ", "))
			case "missing":
				parts := make([]string, 0, len(p.Credentials))
				for _, c := range p.Credentials {
					if c.Present {
						tag := c.EnvVar + "=" + c.RedactedValue
						if c.IsOverride {
							tag += " [override]"
						}
						parts = append(parts, "set: "+tag)
						continue
					}
					if c.IsOverride {
						parts = append(parts, fmt.Sprintf("missing %s (%s [override])", c.Label, c.EnvVar))
					} else {
						parts = append(parts, fmt.Sprintf("missing %s (%s)", c.Label, strings.Join(c.Aliases, " / ")))
					}
				}
				fmt.Fprintf(&b, "  ! %-24s : %s\n", label, strings.Join(parts, "; "))
			case "disabled":
				fmt.Fprintf(&b, "  - %-24s : disabled\n", label)
			case "unconfigured":
				fmt.Fprintf(&b, "  • %-24s : threshold configured (credentials not set)\n", label)
			}
		}
	}

	if len(report.Errors) > 0 {
		fmt.Fprintf(&b, "\nErrors (%d):\n", len(report.Errors))
		for _, e := range report.Errors {
			fmt.Fprintf(&b, "  ✗ [%s] %s\n", e.Scope, e.Message)
		}
	}

	if len(report.Warnings) > 0 {
		fmt.Fprintf(&b, "\nWarnings (%d):\n", len(report.Warnings))
		for _, w := range report.Warnings {
			fmt.Fprintf(&b, "  ! [%s] %s\n", w.Scope, w.Message)
		}
	}

	b.WriteString("\n")
	switch {
	case report.HasErrors():
		fmt.Fprintf(&b, "Result: invalid configuration (%d error(s), %d warning(s))\n", len(report.Errors), len(report.Warnings))
	case strict && report.HasWarnings():
		fmt.Fprintf(&b, "Result: failed strict validation (0 errors, %d warning(s))\n", len(report.Warnings))
	case report.HasWarnings():
		fmt.Fprintf(&b, "Result: valid configuration with %d warning(s) (run with --strict to fail on missing credentials)\n", len(report.Warnings))
	default:
		b.WriteString("Result: valid configuration (0 errors, 0 warnings)\n")
	}

	return b.String()
}

func init() {
	configSetCmd.Flags().BoolVarP(&flagConfigLocal, "local", "l", false, "Save threshold in current directory's .apinot.yaml instead of global config")
	configSetCmd.Flags().StringVarP(&flagConfigDir, "dir", "d", ".", "Project directory when using --local")
	configSetCmd.Flags().StringVar(&flagConfigCurrency, "currency", "", "Currency override for multi-currency accounts (e.g. usd, ngn)")

	configThresholdCmd.Flags().BoolVarP(&flagConfigLocal, "local", "l", false, "Save threshold in current directory's .apinot.yaml instead of global config")
	configThresholdCmd.Flags().StringVarP(&flagConfigDir, "dir", "d", ".", "Project directory when using --local")
	configThresholdCmd.Flags().StringVar(&flagConfigCurrency, "currency", "", "Currency override for multi-currency accounts (e.g. usd, ngn)")

	configUnsetCmd.Flags().BoolVarP(&flagConfigLocal, "local", "l", false, "Remove threshold from local .apinot.yaml instead of global config")
	configUnsetCmd.Flags().StringVarP(&flagConfigDir, "dir", "d", ".", "Project directory when using --local")

	configGetCmd.Flags().StringVarP(&flagConfigDir, "dir", "d", ".", "Project directory to evaluate effective thresholds")
	configClearCmd.Flags().BoolVar(&flagConfigClearAll, "all", false, "Also reset all custom global thresholds to built-in defaults")

	configValidateCmd.Flags().StringVarP(&flagValidateConfigPath, "config", "c", "", "Path to a specific .apinot.yaml file")
	configValidateCmd.Flags().StringVarP(&flagValidateDir, "dir", "d", ".", "Project folder containing .env or .apinot.yaml")
	configValidateCmd.Flags().StringVar(&flagValidateEnvFile, "env-file", "", "Path to a specific .env file")
	configValidateCmd.Flags().BoolVar(&flagValidateNoDotenv, "no-dotenv", false, "Ignore .env files and read system environment variables only")
	configValidateCmd.Flags().BoolVarP(&flagValidateStrict, "strict", "s", false, "Exit non-zero if any warnings or missing credentials are detected")
	configValidateCmd.Flags().BoolVarP(&flagValidateJSON, "json", "j", false, "Print the validation report as JSON")

	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configThresholdCmd)
	configCmd.AddCommand(configWebhookCmd)
	configCmd.AddCommand(configUnsetCmd)
	configCmd.AddCommand(configClearCmd)
	configCmd.AddCommand(configGetCmd)
	configCmd.AddCommand(configValidateCmd)
}
