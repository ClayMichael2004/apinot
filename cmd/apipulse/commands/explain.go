package commands

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ClayMichael2004/apipulse/internal/translator"
	"github.com/ClayMichael2004/apipulse/internal/ui"
	"github.com/spf13/cobra"
)

const maxExplainStdinBytes = 2 * 1024 * 1024 // 2 MiB safety cap

var explainCmd = &cobra.Command{
	Use:   "explain [error string]",
	Short: "Translate cryptic API errors into plain-English fixes",
	Long: `Diagnoses error codes from M-Pesa Daraja, Africa's Talking, Paystack,
Twilio, Wasiliana, and OpenAI. Reads from arguments or piped stdin.`,
	Example: `  apipulse explain "ResultCode: 1037"
  apipulse explain "UserInBlacklist"
  cat app.log | apipulse explain`,
	RunE: func(cmd *cobra.Command, args []string) error {
		var input string

		if len(args) > 0 {
			input = strings.Join(args, " ")
		} else {
			// Check if stdin is piped
			if stat, err := os.Stdin.Stat(); err == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
				rawBytes, err := io.ReadAll(io.LimitReader(os.Stdin, maxExplainStdinBytes))
				if err != nil {
					return fmt.Errorf("failed to read from stdin: %w", err)
				}
				input = string(rawBytes)
			}
		}

		cleanInput := strings.TrimSpace(input)
		if cleanInput == "" {
			fmt.Println("Usage: apipulse explain \"<error code or string>\"")
			fmt.Println("\nAvailable diagnostic rules:")
			for _, r := range translator.GetAllRules() {
				fmt.Printf("  • %-30s [%s]\n", r.Title, r.Provider)
			}
			return nil
		}

		matches := translator.ExplainAll(cleanInput)
		if len(matches) == 0 {
			fmt.Printf("❓ No matching diagnostic rule found for: %q\n", cleanInput)
			fmt.Println("Tip: Pass the raw error code, e.g. '1037', 'UserInBlacklist', or 'insufficient_quota'.")
			return nil
		}

		for _, rule := range matches {
			ui.RenderExplanation(&rule, cleanInput)
		}

		return nil
	},
}
