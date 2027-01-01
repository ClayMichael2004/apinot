package commands

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ClayMichael2004/apinot/internal/buildinfo"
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
		Short:         "⚡ apinot: Check API balances & translate errors into plain English",
		SilenceErrors: true,
		SilenceUsage:  true,
		Long: `apinot runs on your machine to check live API balances, verify API keys,
and translate cryptic error responses into plain English — across Africa's Talking,
Mobile Sasa, Paystack, Flutterwave, Termii, Twilio, Brevo, M-Pesa Daraja,
Wasiliana, OpenAI, Google Gemini, and Resend.`,
	}
)

// Execute runs the Cobra CLI.
func Execute(version string) error {
	buildinfo.SetVersion(version)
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
