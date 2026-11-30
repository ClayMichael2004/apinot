package commands

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/engine"
	"github.com/ClayMichael2004/apipulse/internal/ui"
	"github.com/spf13/cobra"
)

var (
	flagJSON    bool
	flagStrict  bool
	flagAll     bool
	flagTimeout int
	flagDir     string
)

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Check live balances and health of all configured APIs",
	Long: `Queries all detected or configured third-party APIs concurrently.
Use --json for automated scripts/extensions, or --strict for CI/CD deploy gates.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := flagDir
		if dir == "" {
			dir = "."
		}

		cfg, err := config.LoadConfig(dir)
		if err != nil {
			return fmt.Errorf("config error: %w", err)
		}

		resolver := config.NewSecretResolver(dir)
		eng := engine.NewEngine(cfg, resolver)

		opts := engine.CheckOptions{
			Timeout:   time.Duration(flagTimeout) * time.Millisecond,
			Directory: dir,
			All:       flagAll,
		}

		ctx := context.Background()
		result, err := eng.Run(ctx, opts)
		if err != nil {
			return fmt.Errorf("check failed: %w", err)
		}

		if flagJSON {
			if err := ui.RenderJSON(result); err != nil {
				return err
			}
		} else {
			ui.RenderTable(result)
		}

		if flagStrict && result.HasFailures() {
			os.Exit(1)
		}

		return nil
	},
}

func init() {
	checkCmd.Flags().BoolVarP(&flagJSON, "json", "j", false, "Output results as JSON")
	checkCmd.Flags().BoolVarP(&flagStrict, "strict", "s", false, "Exit with non-zero code if any API fails or is low")
	checkCmd.Flags().BoolVarP(&flagAll, "all", "a", false, "Check all providers even if credentials are not in .env")
	checkCmd.Flags().IntVarP(&flagTimeout, "timeout", "t", 6000, "Global timeout in milliseconds")
	checkCmd.Flags().StringVarP(&flagDir, "dir", "d", ".", "Directory to search for .env or .apipulse.yaml")
}
