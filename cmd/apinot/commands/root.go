package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

// ExitError carries an explicit process exit code while allowing deferred cleanups to run.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return ""
}

func (e *ExitError) Unwrap() error {
	return e.Err
}

func (e *ExitError) ExitCode() int {
	return e.Code
}

var (
	appVersion = "0.1.0-dev"
	rootCmd    = &cobra.Command{
		Use:           "apinot",
		Short:         "⚡ apinot: Unified API Quota Monitor & Plain-English Error Translator",
		SilenceErrors: true,
		SilenceUsage:  true,
		Long: `apinot is a local-first developer watchdog that checks live API balances,
health probes, and translates cryptic provider errors across Africa's Talking,
Mobile Sasa, Paystack, Flutterwave, Termii, Twilio, Brevo, M-Pesa Daraja,
Wasiliana, and OpenAI.`,
	}
)

// Execute runs the Cobra CLI.
func Execute(version string) error {
	appVersion = version
	rootCmd.Version = version
	return rootCmd.Execute()
}

func init() {
	rootCmd.Version = appVersion
	rootCmd.AddCommand(checkCmd)
	rootCmd.AddCommand(watchCmd)
	rootCmd.AddCommand(explainCmd)
	rootCmd.AddCommand(initCmd)
	rootCmd.AddCommand(configCmd)
	rootCmd.AddCommand(uiCmd)
	rootCmd.AddCommand(versionCmd)
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print apinot CLI version",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("apinot CLI v%s\n", appVersion)
	},
}
