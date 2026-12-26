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
	Short: "Watch APIs continuously and send desktop or webhook alerts",
	Long: `Checks your configured APIs on a schedule and alerts you immediately
via desktop notifications or Slack/Discord/HTTP webhooks when balances run low or keys break.`,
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


		fmt.Print(renderWatchBanner(lipgloss.DefaultRenderer(), flagWatchQuiet, ui.ShouldUseColor(), interval, cooldown, desktopEnabled, headlessSkipped, flagWatchStateFile, resolvedWebhooks))

	sharedTransport := engine.NewHTTPTransport()
		defer sharedTransport.CloseIdleConnections()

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

			eng := engine.NewEngineWithTransport(cycleCfg, cycleResolver, sharedTransport)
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

// renderWatchBanner renders the watch startup banner. When useColor is
// false (NO_COLOR set or stdout is not a TTY, matching ui.ShouldUseColor)
// the banner is plain text with no ANSI escape sequences; otherwise the
// Lipgloss styling is unchanged. A quiet watch renders no banner at all.
func renderWatchBanner(renderer *lipgloss.Renderer, quiet, useColor bool, interval, cooldown time.Duration, desktopEnabled, headlessSkipped bool, stateFile string, webhooks []config.ResolvedWebhook) string {
	if quiet {
		return ""
	}

	bannerStyle := renderer.NewStyle().Bold(true).Foreground(lipgloss.Color("#10B981"))
	metaStyle := renderer.NewStyle().Foreground(lipgloss.Color("#6B7280"))
	styled := func(style lipgloss.Style, text string) string {
		if !useColor {
			return text
		}
		return style.Render(text)
	}

	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(styled(bannerStyle, "⚡ apinot Background Watchdog Started") + "\n")
	fmt.Fprintf(&b, "   Interval: %s | Cooldown: %s\n", interval, cooldown)
	if headlessSkipped {
		b.WriteString("   Desktop Notifications: auto-disabled (headless environment)\n")
	} else {
		fmt.Fprintf(&b, "   Desktop Notifications: %v\n", desktopEnabled)
	}
	if strings.TrimSpace(stateFile) != "" {
		fmt.Fprintf(&b, "   State File: %s\n", stateFile)
	}
	if len(webhooks) > 0 {
		b.WriteString("   Active Webhooks:\n")
		for _, rw := range webhooks {
			fmt.Fprintf(&b, "     • %-10s : %s (%s)\n", rw.Name, config.Redact(rw.URL), rw.Source)
		}
	} else {
		b.WriteString(styled(metaStyle, "   Webhook Alerts: (disabled - set --webhook or `apinot config set webhook <url>`)") + "\n")
	}
	b.WriteString(styled(metaStyle, "   Press Ctrl+C to stop.") + "\n")
	b.WriteString("\n")
	return b.String()
}

func init() {
	watchCmd.Flags().StringVarP(&flagWatchInterval, "interval", "i", "15m", "How often to check balances (e.g. 15m, 1h, 30s)")
	watchCmd.Flags().BoolVarP(&flagWatchNotify, "notify", "n", true, "Show native OS desktop notifications")
	watchCmd.Flags().StringVarP(&flagWatchWebhook, "webhook", "w", "", "Slack, Discord, or custom webhook URL")
	watchCmd.Flags().StringVar(&flagWatchCooldown, "cooldown", "4h", "Wait time before repeating the same unchanged alert")
	watchCmd.Flags().BoolVar(&flagWatchOnce, "once", false, "Check once, send any alerts, and exit (ideal for cron jobs)")
	watchCmd.Flags().BoolVar(&flagWatchTest, "test", false, "Send a test desktop/webhook alert right now and exit")
	watchCmd.Flags().BoolVar(&flagWatchSave, "save", false, "Save the --webhook URL to ~/.config/apinot/config.yaml for future runs")
	watchCmd.Flags().BoolVarP(&flagWatchStrict, "strict", "s", false, "With --once, exit non-zero if any provider fails, warns, or matches nothing")
	watchCmd.Flags().BoolVarP(&flagWatchQuiet, "quiet", "q", false, "Hide banners and tables when everything is healthy")
	watchCmd.Flags().IntVarP(&flagWatchTimeout, "timeout", "t", 6000, "Max wait time per cycle in milliseconds")
	watchCmd.Flags().StringVarP(&flagWatchDir, "dir", "d", ".", "Project folder containing .env or .apinot.yaml")
	watchCmd.Flags().StringArrayVar(&flagWatchThresholds, "threshold", nil, "Override low-balance warning level (e.g. --threshold at=2000)")
	watchCmd.Flags().StringVar(&flagWatchStateFile, "state-file", alert.DefaultStatePath(), "File storing alert history across --once runs (empty disables)")
	watchCmd.Flags().StringVarP(&flagWatchConfig, "config", "c", "", "Path to a specific .apinot.yaml file")
	watchCmd.Flags().StringVar(&flagWatchEnvFile, "env-file", "", "Path to a specific .env file")
	watchCmd.Flags().BoolVar(&flagWatchNoDotenv, "no-dotenv", false, "Ignore .env files and read system environment variables only")
	watchCmd.Flags().StringSliceVar(&flagWatchProviders, "provider", nil, "Only check specific providers or aliases (comma-separated, e.g. at,mpesa)")
	watchCmd.Flags().StringSliceVar(&flagWatchTags, "tag", nil, "Filter configured accounts by tag (comma-separated, e.g. --tag prod)")
	watchCmd.Flags().StringVar(&flagWatchFailOn, "fail-on", "", "With --once, fail CI on: critical (exit 1) or warn (exit 2)")

	applyGroupedFlagHelp(watchCmd, []flagGroup{
		{
			Title: "Everyday Flags",
			Names: []string{"interval", "webhook", "notify", "save", "test", "provider", "threshold", "dir"},
		},
		{
			Title: "Cron & CI Flags",
			Names: []string{"once", "cooldown", "state-file", "quiet", "strict", "fail-on", "timeout"},
		},
		{
			Title: "Config & Environment Flags",
			Names: []string{"tag", "config", "env-file", "no-dotenv"},
		},
	})
}
