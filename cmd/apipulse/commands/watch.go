package commands

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ClayMichael2004/apipulse/internal/alert"
	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/engine"
	"github.com/ClayMichael2004/apipulse/internal/model"
	"github.com/ClayMichael2004/apipulse/internal/ui"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var (
	flagWatchInterval string
	flagWatchNotify   bool
	flagWatchWebhook  string
	flagWatchCooldown string
	flagWatchOnce     bool
	flagWatchTest     bool
	flagWatchSave     bool
	flagWatchDir      string
)

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Run background watchdog with desktop & webhook alerts",
	Long: `Periodically checks all configured API balances and dispatches instant alerts
(desktop notifications and Slack/Discord/generic webhooks) when any balance drops below threshold.`,
	Example: `  apipulse watch
  apipulse watch --interval 10m
  apipulse watch --webhook https://hooks.slack.com/services/...
  apipulse watch --once # Runs once and alerts (ideal for cron jobs)`,
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := flagWatchDir
		if dir == "" {
			dir = "."
		}

		interval, err := time.ParseDuration(flagWatchInterval)
		if err != nil {
			return fmt.Errorf("invalid interval %q: %w", flagWatchInterval, err)
		}

		cooldown, err := time.ParseDuration(flagWatchCooldown)
		if err != nil {
			return fmt.Errorf("invalid cooldown %q: %w", flagWatchCooldown, err)
		}

		cfg, err := config.LoadConfig(dir)
		if err != nil {
			return fmt.Errorf("config error: %w", err)
		}

		resolver := config.NewSecretResolver(dir)
		eng := engine.NewEngine(cfg, resolver)

		webhookURL, webhookSource := config.ResolveWebhook(flagWatchWebhook, cfg, resolver)

		if flagWatchSave && flagWatchWebhook != "" {
			if err := config.SaveGlobalWebhook(flagWatchWebhook); err != nil {
				fmt.Printf("⚠️  Failed to save global webhook: %v\n", err)
			} else {
				fmt.Println("💾 Webhook saved globally to ~/.config/apipulse/config.yaml!")
			}
		}

		if flagWatchTest {
			fmt.Println("🚀 Sending test alert...")
			testRes := model.ProviderResult{
				ID:        "test_connection",
				Name:      "APIPulse Watchdog",
				Category:  "Channel Verification",
				Status:    model.StatusOK,
				Value:     "Webhook Connected Successfully",
				Details:   "Test alert confirming your notification channel is receiving APIPulse alerts.",
				Timestamp: time.Now(),
			}

			if webhookURL != "" {
				if err := alert.SendWebhook(cmd.Context(), nil, webhookURL, testRes); err != nil {
					return fmt.Errorf("webhook test failed: %w", err)
				}
				fmt.Println("✅ Webhook test alert sent successfully!")
			} else {
				fmt.Println("⚠️  No webhook URL provided. Use --webhook <url> or set APIPULSE_WEBHOOK_URL.")
			}

			if flagWatchNotify {
				_ = alert.SendDesktopNotification("APIPulse Test", "Desktop notifications are working!")
				fmt.Println("✅ Desktop test notification sent!")
			}
			return nil
		}

		alertMgr := alert.NewManager(alert.Options{
			EnableDesktop: flagWatchNotify,
			WebhookURL:    webhookURL,
			Cooldown:      cooldown,
		})

		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()

		bannerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#10B981"))
		metaStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7280"))

		fmt.Println()
		fmt.Println(bannerStyle.Render("⚡ APIPulse Background Watchdog Started"))
		fmt.Printf("   Interval: %s | Cooldown: %s\n", interval, cooldown)
		fmt.Printf("   Desktop Notifications: %v\n", flagWatchNotify)
		if webhookURL != "" {
			fmt.Printf("   Webhook Alerts: %s (from %s)\n", config.Redact(webhookURL), webhookSource)
		} else {
			fmt.Println(metaStyle.Render("   Webhook Alerts: (disabled - set --webhook or APIPULSE_WEBHOOK_URL)"))
		}
		fmt.Println(metaStyle.Render("   Press Ctrl+C to stop."))
		fmt.Println()

		runCheck := func(t time.Time) {
			opts := engine.CheckOptions{
				Timeout:   6000 * time.Millisecond,
				Directory: dir,
				All:       false,
			}

			res, err := eng.Run(ctx, opts)
			if err != nil {
				fmt.Printf("[%s] ❌ Engine run error: %v\n", t.Format("15:04:05"), err)
				return
			}

			// Render standard table
			ui.RenderTable(res)

			// Process and dispatch alerts
			alertErrors := alertMgr.Process(ctx, res.Results)
			for _, aErr := range alertErrors {
				fmt.Printf("[%s] ⚠️ Alert error: %v\n", t.Format("15:04:05"), aErr)
			}
		}

		// Initial check immediately on startup
		runCheck(time.Now())

		if flagWatchOnce {
			fmt.Println("Completed single watch cycle (--once). Exiting.")
			return nil
		}

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				fmt.Println("\n🛑 Stopping APIPulse watchdog...")
				return nil
			case t := <-ticker.C:
				runCheck(t)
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
	watchCmd.Flags().BoolVarP(&flagWatchSave, "save", "s", false, "Save webhook URL globally to ~/.config/apipulse/config.yaml")
	watchCmd.Flags().StringVarP(&flagWatchDir, "dir", "d", ".", "Target directory containing .env or .apipulse.yaml")
}
