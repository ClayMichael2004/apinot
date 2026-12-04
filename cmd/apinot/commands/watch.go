package commands

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ClayMichael2004/apinot/internal/alert"
	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/engine"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/ui"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var (
	flagWatchInterval   string
	flagWatchNotify     bool
	flagWatchWebhook    string
	flagWatchCooldown   string
	flagWatchOnce       bool
	flagWatchTest       bool
	flagWatchSave       bool
	flagWatchStrict     bool
	flagWatchQuiet      bool
	flagWatchTimeout    int
	flagWatchDir        string
	flagWatchThresholds []string
	flagWatchStateFile  string
	flagWatchConfig     string
	flagWatchEnvFile    string
	flagWatchNoDotenv   bool
	flagWatchProviders  []string
	flagWatchTags       []string
	flagWatchFailOn     string
)

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Run background watchdog with desktop & webhook alerts",
	Long: `Periodically checks all configured API balances and dispatches instant alerts
(desktop notifications and Slack/Discord/generic webhooks) when any balance drops below threshold.`,
	Example: `  apinot watch
  apinot watch --interval 10m
  apinot watch --webhook https://hooks.slack.com/services/...
  apinot watch --once # Runs once and alerts (ideal for cron jobs)`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if flagWatchTimeout <= 0 {
			return fmt.Errorf("--timeout must be greater than 0 ms (got %d)", flagWatchTimeout)
		}
		if err := validateFailOn(flagWatchFailOn); err != nil {
			return err
		}

		dir := flagWatchDir
		if dir == "" {
			dir = "."
		}

		interval, err := time.ParseDuration(flagWatchInterval)
		if err != nil {
			return fmt.Errorf("invalid interval %q: %w", flagWatchInterval, err)
		}
		if interval <= 0 {
			return fmt.Errorf("interval must be greater than 0 (got %s)", interval)
		}

		cooldown, err := time.ParseDuration(flagWatchCooldown)
		if err != nil {
			return fmt.Errorf("invalid cooldown %q: %w", flagWatchCooldown, err)
		}
		if cooldown <= 0 {
			return fmt.Errorf("cooldown must be greater than 0 (got %s)", cooldown)
		}

		if strings.TrimSpace(flagWatchWebhook) != "" {
			if err := config.ValidateWebhookURL(flagWatchWebhook); err != nil {
				return err
			}
		}

		cfg, err := config.LoadConfigFromPath(dir, flagWatchConfig)
		if err != nil {
			return fmt.Errorf("config error: %w", err)
		}

		for _, spec := range flagWatchThresholds {
			if _, err := config.ParseThresholdArg(cfg, spec); err != nil {
				return err
			}
		}

		resolver, err := config.NewSecretResolverWithOptions(dir, flagWatchEnvFile, flagWatchNoDotenv)
		if err != nil {
			return err
		}
		resolvedWebhooks := config.ResolveWebhooks(flagWatchWebhook, cfg, resolver)

		if flagWatchSave && strings.TrimSpace(flagWatchWebhook) != "" {
			if err := config.SaveGlobalWebhook("", flagWatchWebhook); err != nil {
				fmt.Fprintf(os.Stderr, "⚠️  Failed to save global webhook: %v\n", err)
			} else {
				fmt.Println("💾 Webhook saved globally to ~/.config/apinot/config.yaml!")
			}
		}

		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()

		if flagWatchTest {
			fmt.Println("🚀 Sending test alert...")
			testRes := model.ProviderResult{
				ID:        "test_connection",
				Name:      "apinot Watchdog",
				Category:  "Channel Verification",
				Status:    model.StatusOK,
				Value:     "Webhook Connected Successfully",
				Details:   "Test alert confirming your notification channel is receiving apinot alerts.",
				Timestamp: time.Now(),
			}

			webhookSucceeded := 0
			var lastWebhookErr error
			if len(resolvedWebhooks) > 0 {
				for _, rw := range resolvedWebhooks {
					if err := alert.SendWebhook(ctx, nil, rw.URL, testRes); err != nil {
						fmt.Fprintf(os.Stderr, "❌ Failed to send to %s (%s): %v\n", rw.Name, config.Redact(rw.URL), err)
						lastWebhookErr = err
					} else {
						webhookSucceeded++
						fmt.Printf("✅ Test alert sent to %s [%s] successfully!\n", rw.Name, config.Redact(rw.URL))
					}
				}
			} else {
				fmt.Fprintln(os.Stderr, "⚠️  No webhook URL provided. Use --webhook <url>, `apinot config set webhook <url>`, or set APINOT_WEBHOOK_URL.")
			}

			desktopOK := false
			if flagWatchNotify {
				if err := alert.SendDesktopNotificationContext(ctx, "apinot Test", "Desktop notifications are working!", "normal"); err != nil {
					fmt.Fprintf(os.Stderr, "⚠️  Desktop notification unavailable: %v\n", err)
				} else {
					desktopOK = true
					fmt.Println("✅ Desktop test notification sent!")
				}
			}

			if len(resolvedWebhooks) > 0 && webhookSucceeded < len(resolvedWebhooks) {
				return fmt.Errorf("test alert delivery failed (%w)", lastWebhookErr)
			}
			if len(resolvedWebhooks) == 0 && !desktopOK {
				return fmt.Errorf("no notification channels succeeded or configured")
			}
			return nil
		}

		toDestinations := func(list []config.ResolvedWebhook) []alert.WebhookDestination {
			out := make([]alert.WebhookDestination, 0, len(list))
			for _, rw := range list {
				out = append(out, alert.WebhookDestination{
					Name: rw.Name,
					URL:  rw.URL,
				})
			}
			return out
		}

		desktopEnabled := flagWatchNotify
		headlessSkipped := false
		if desktopEnabled && !cmd.Flags().Changed("notify") && alert.IsHeadless() {
			desktopEnabled = false
			headlessSkipped = true
		}

		alertMgr := alert.NewManager(alert.Options{
			EnableDesktop: desktopEnabled,
			Webhooks:      toDestinations(resolvedWebhooks),
			Cooldown:      cooldown,
			OnWarning:     cfg.Alerts.Webhook.OnWarning,
			OnCritical:    cfg.Alerts.Webhook.OnCritical,
			StateFile:     flagWatchStateFile,
		})

		if !flagWatchQuiet {
			bannerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#10B981"))
			metaStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7280"))

			fmt.Println()
			fmt.Println(bannerStyle.Render("⚡ apinot Background Watchdog Started"))
			fmt.Printf("   Interval: %s | Cooldown: %s\n", interval, cooldown)
			if headlessSkipped {
				fmt.Println("   Desktop Notifications: auto-disabled (headless environment)")
			} else {
				fmt.Printf("   Desktop Notifications: %v\n", desktopEnabled)
			}
			if strings.TrimSpace(flagWatchStateFile) != "" {
				fmt.Printf("   State File: %s\n", flagWatchStateFile)
			}
			if len(resolvedWebhooks) > 0 {
				fmt.Println("   Active Webhooks:")
				for _, rw := range resolvedWebhooks {
					fmt.Printf("     • %-10s : %s (%s)\n", rw.Name, config.Redact(rw.URL), rw.Source)
				}
			} else {
				fmt.Println(metaStyle.Render("   Webhook Alerts: (disabled - set --webhook or `apinot config set webhook <url>`)"))
			}
			fmt.Println(metaStyle.Render("   Press Ctrl+C to stop."))
			fmt.Println()
		}

		runCheck := func(t time.Time) (*engine.EngineResult, error) {
			// Reload config, webhooks, and .env per cycle so updated keys or thresholds take effect without restarting.
			cycleCfg, loadErr := config.LoadConfigFromPath(dir, flagWatchConfig)
			if loadErr != nil {
				fmt.Fprintf(os.Stderr, "[%s] ❌ Config reload error: %v\n", t.Format("15:04:05"), loadErr)
				return nil, loadErr
			}
			for _, spec := range flagWatchThresholds {
				if _, pErr := config.ParseThresholdArg(cycleCfg, spec); pErr != nil {
					fmt.Fprintf(os.Stderr, "[%s] ❌ Threshold error: %v\n", t.Format("15:04:05"), pErr)
					return nil, pErr
				}
			}
			cycleResolver, resErr := config.NewSecretResolverWithOptions(dir, flagWatchEnvFile, flagWatchNoDotenv)
			if resErr != nil {
				fmt.Fprintf(os.Stderr, "[%s] ❌ Env reload error: %v\n", t.Format("15:04:05"), resErr)
				return nil, resErr
			}
			cycleWebhooks := config.ResolveWebhooks(flagWatchWebhook, cycleCfg, cycleResolver)
			alertMgr.UpdateDestinations(toDestinations(cycleWebhooks), cycleCfg.Alerts.Webhook.OnWarning, cycleCfg.Alerts.Webhook.OnCritical)

			eng := engine.NewEngine(cycleCfg, cycleResolver)
			defer eng.CloseIdleConnections()

			opts := engine.CheckOptions{
				Timeout:   time.Duration(flagWatchTimeout) * time.Millisecond,
				Directory: dir,
				All:       false,
				Providers: flagWatchProviders,
				Tags:      flagWatchTags,
			}

			res, runErr := eng.Run(ctx, opts)
			if runErr != nil {
				fmt.Fprintf(os.Stderr, "[%s] ❌ Engine run error: %v\n", t.Format("15:04:05"), runErr)
				return nil, runErr
			}

			// Abort before rendering or mutating state.json if interrupted via Ctrl+C / SIGTERM.
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}

			if !flagWatchQuiet || res.HasFailures() {
				ui.RenderTable(res)
			}

			alertErrors := alertMgr.Process(ctx, res.Results)
			for _, aErr := range alertErrors {
				fmt.Fprintf(os.Stderr, "[%s] ⚠️ Alert error: %v\n", t.Format("15:04:05"), aErr)
			}
			return res, nil
		}

		// Initial check immediately on startup
		firstRes, firstErr := runCheck(time.Now())

		if flagWatchOnce {
			if ctx.Err() != nil {
				return &ExitError{Code: 130}
			}
			if firstErr != nil {
				return firstErr
			}
			if !flagWatchQuiet {
				fmt.Println("Completed single watch cycle (--once). Exiting.")
			}
			if flagWatchStrict || flagWatchFailOn != "" {
				if exitCode := evaluateCIExitCode(firstRes, flagWatchStrict, flagWatchFailOn); exitCode != 0 {
					return &ExitError{Code: exitCode}
				}
			}
			return nil
		}

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				fmt.Println("\n🛑 Stopping apinot watchdog...")
				return nil
			case t := <-ticker.C:
				_, _ = runCheck(t)
			}
		}
	},
}

func init() {
	watchCmd.Flags().StringVarP(&flagWatchInterval, "interval", "i", "15m", "Polling interval (e.g. 15m, 1h, 30s)")
	watchCmd.Flags().BoolVarP(&flagWatchNotify, "notify", "n", true, "Send native OS desktop notifications")
	watchCmd.Flags().StringVarP(&flagWatchWebhook, "webhook", "w", "", "Slack, Discord, or generic webhook URL")
	watchCmd.Flags().StringVar(&flagWatchCooldown, "cooldown", "4h", "Re-alert cooldown duration for unchanged warnings")
	watchCmd.Flags().BoolVar(&flagWatchOnce, "once", false, "Run check once, dispatch alerts, and exit (for cron)")
	watchCmd.Flags().BoolVar(&flagWatchTest, "test", false, "Send an immediate test alert to verify webhook/desktop and exit")
	watchCmd.Flags().BoolVarP(&flagWatchSave, "save", "s", false, "Save webhook URL globally to ~/.config/apinot/config.yaml")
	watchCmd.Flags().BoolVar(&flagWatchStrict, "strict", false, "With --once, exit non-zero if any provider fails or is low")
	watchCmd.Flags().BoolVarP(&flagWatchQuiet, "quiet", "q", false, "Suppress banners and healthy tables in cron/background output")
	watchCmd.Flags().IntVarP(&flagWatchTimeout, "timeout", "t", 6000, "Global timeout in milliseconds per cycle")
	watchCmd.Flags().StringVarP(&flagWatchDir, "dir", "d", ".", "Target directory containing .env or .apinot.yaml")
	watchCmd.Flags().StringArrayVar(&flagWatchThresholds, "threshold", nil, "Override provider warning threshold (e.g. --threshold at=2000)")
	watchCmd.Flags().StringVar(&flagWatchStateFile, "state-file", alert.DefaultStatePath(), "Path to persist alert cooldown/recovery state (empty disables)")
	watchCmd.Flags().StringVarP(&flagWatchConfig, "config", "c", "", "Explicit path to .apinot.yaml config file")
	watchCmd.Flags().StringVar(&flagWatchEnvFile, "env-file", "", "Explicit path to .env file")
	watchCmd.Flags().BoolVar(&flagWatchNoDotenv, "no-dotenv", false, "Ignore .env files and read host environment variables only")
	watchCmd.Flags().StringSliceVar(&flagWatchProviders, "provider", nil, "Filter to specific provider IDs or aliases (comma-separated)")
	watchCmd.Flags().StringSliceVar(&flagWatchTags, "tag", nil, "Filter named checks by tag (comma-separated, e.g. --tag prod)")
	watchCmd.Flags().StringVar(&flagWatchFailOn, "fail-on", "", "With --once, CI exit severity policy: critical or warn")
}
