package commands

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/engine"
	"github.com/ClayMichael2004/apinot/internal/ui"
	"github.com/spf13/cobra"
)

var (
	flagJSON       bool
	flagStrict     bool
	flagAll        bool
	flagQuiet      bool
	flagTimeout    int
	flagDir        string
	flagThresholds []string
	flagConfigPath string
	flagEnvFile    string
	flagNoDotenv   bool
	flagProviders  []string
	flagTags       []string
	flagDryRun     bool
	flagFailOn     string
)

func validateFailOn(failOn string) error {
	clean := strings.ToLower(strings.TrimSpace(failOn))
	if clean == "" || clean == "critical" || clean == "warn" {
		return nil
	}
	return fmt.Errorf("invalid --fail-on value %q (supported: critical, warn)", failOn)
}

// evaluateCIExitCode enforces non-zero exits for strict/CI gates:
//   - 0: OK (or soft WARN when --fail-on=critical)
//   - 1: Zero providers evaluated under gate mode, or CRITICAL failure
//   - 2: WARN / UNKNOWN under --strict / --fail-on=warn
func evaluateCIExitCode(res *engine.EngineResult, strict bool, failOn string) int {
	cleanFailOn := strings.ToLower(strings.TrimSpace(failOn))
	if !strict && cleanFailOn == "" {
		return 0
	}
	if res == nil || len(res.Results) == 0 {
		return 1
	}
	if res.CritCount > 0 {
		return 1
	}
	if res.WarnCount > 0 || res.UnknownCount > 0 {
		if cleanFailOn == "critical" {
			return 0
		}
		return 2
	}
	return 0
}

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Check live balances and key health for your APIs",
	Long: `Checks all detected or configured APIs in parallel and prints their current status.
Use --json for scripts, or --strict / --fail-on to block broken deploys in CI.`,
	Example: `  apinot check
  apinot check --threshold at=2000 --threshold twilio=10
  apinot check --strict --no-dotenv --fail-on=critical
  apinot check --provider paystack,daraja --dry-run`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if flagTimeout <= 0 {
			return fmt.Errorf("--timeout must be greater than 0 ms (got %d)", flagTimeout)
		}
		if err := validateFailOn(flagFailOn); err != nil {
			return err
		}

		dir := flagDir
		if dir == "" {
			dir = "."
		}

		cfg, err := config.LoadConfigFromPath(dir, flagConfigPath)
		if err != nil {
			return fmt.Errorf("config error: %w", err)
		}

		for _, spec := range flagThresholds {
			if _, err := config.ParseThresholdArg(cfg, spec); err != nil {
				return err
			}
		}

		resolver, err := config.NewSecretResolverWithOptions(dir, flagEnvFile, flagNoDotenv)
		if err != nil {
			return err
		}
		eng := engine.NewEngine(cfg, resolver)
		defer eng.CloseIdleConnections()

		opts := engine.CheckOptions{
			Timeout:   time.Duration(flagTimeout) * time.Millisecond,
			Directory: dir,
			All:       flagAll,
			Providers: flagProviders,
			Tags:      flagTags,
			DryRun:    flagDryRun,
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		result, err := eng.Run(ctx, opts)
		if err != nil {
			return fmt.Errorf("check failed: %w", err)
		}
		if ctx.Err() != nil {
			return &ExitError{Code: 130, Err: fmt.Errorf("check interrupted")}
		}

		exitCode := evaluateCIExitCode(result, flagStrict, flagFailOn)
		if flagJSON {
			if err := ui.RenderJSON(result); err != nil {
				return err
			}
		} else if !flagQuiet || exitCode != 0 || result.HasFailures() {
			ui.RenderTable(result)
		}

		if exitCode != 0 {
			return &ExitError{Code: exitCode}
		}

		return nil
	},
}

func init() {
	checkCmd.Flags().BoolVarP(&flagJSON, "json", "j", false, "Print results as JSON")
	checkCmd.Flags().BoolVarP(&flagStrict, "strict", "s", false, "Exit non-zero if any API fails, warns, or matches nothing")
	checkCmd.Flags().BoolVarP(&flagAll, "all", "a", false, "Check all supported APIs even if keys are missing from .env")
	checkCmd.Flags().BoolVarP(&flagQuiet, "quiet", "q", false, "Hide the table when all checks pass")
	checkCmd.Flags().IntVarP(&flagTimeout, "timeout", "t", 6000, "Max wait time per check in milliseconds")
	checkCmd.Flags().StringVarP(&flagDir, "dir", "d", ".", "Project folder containing .env or .apinot.yaml")
	checkCmd.Flags().StringArrayVar(&flagThresholds, "threshold", nil, "Override low-balance warning level (e.g. --threshold at=2000)")
	checkCmd.Flags().StringVarP(&flagConfigPath, "config", "c", "", "Path to a specific .apinot.yaml file")
	checkCmd.Flags().StringVar(&flagEnvFile, "env-file", "", "Path to a specific .env file")
	checkCmd.Flags().BoolVar(&flagNoDotenv, "no-dotenv", false, "Ignore .env files and read system environment variables only")
	checkCmd.Flags().StringSliceVar(&flagProviders, "provider", nil, "Only check specific providers or aliases (comma-separated, e.g. at,mpesa)")
	checkCmd.Flags().StringSliceVar(&flagTags, "tag", nil, "Filter configured accounts by tag (comma-separated, e.g. --tag prod)")
	checkCmd.Flags().BoolVar(&flagDryRun, "dry-run", false, "Check local config and API keys without calling the network")
	checkCmd.Flags().StringVar(&flagFailOn, "fail-on", "", "Fail CI/scripts on: critical (exit 1 on errors only) or warn (exit 2 on low balance, 1 on errors)")

	applyGroupedFlagHelp(checkCmd, []flagGroup{
		{
			Title: "Everyday Flags",
			Names: []string{"provider", "dry-run", "threshold", "all", "dir"},
		},
		{
			Title: "CI & Output Flags",
			Names: []string{"json", "quiet", "strict", "fail-on", "timeout"},
		},
		{
			Title: "Config & Environment Flags",
			Names: []string{"tag", "config", "env-file", "no-dotenv"},
		},
	})
}
