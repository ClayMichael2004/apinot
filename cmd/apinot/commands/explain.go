package commands

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ClayMichael2004/apinot/internal/translator"
	"github.com/ClayMichael2004/apinot/internal/ui"
	"github.com/spf13/cobra"
)

const maxExplainStdinBytes = 2 * 1024 * 1024 // 2 MiB safety cap

var flagExplainList bool

var explainCmd = &cobra.Command{
	Use:   "explain [error string]",
	Short: "Translate cryptic API errors into plain-English fixes",
	Long: `Diagnoses error codes from M-Pesa Daraja, Africa's Talking, Paystack,
Twilio, Wasiliana, OpenAI, Gemini, Resend, and Gmail SMTP. Reads from arguments or piped stdin.`,
	Example: `  apinot explain "ResultCode: 1037"
  apinot explain "401.002.01"
  apinot explain --list
  cat app.log | apinot explain`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if flagExplainList {
			fmt.Printf("Supported diagnostic rules (%d total):\n\n", len(translator.GetAllRules()))
			for _, r := range translator.GetAllRules() {
				fmt.Printf("  • %-52s [%s]\n", r.Title, r.Provider)
			}
			return nil
		}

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
			rules := translator.GetAllRules()
			counts := make(map[string]int)
			var providersOrder []string
			for _, r := range rules {
				if _, seen := counts[r.Provider]; !seen {
					providersOrder = append(providersOrder, r.Provider)
				}
				counts[r.Provider]++
			}
			fmt.Println("Usage: apinot explain \"<error code or string>\"")
			fmt.Printf("\nEmbedded catalog covers %d rules across:\n", len(rules))
			for _, prov := range providersOrder {
				noun := "rules"
				if counts[prov] == 1 {
					noun = "rule"
				}
				fmt.Printf("  • %-40s (%d %s)\n", prov, counts[prov], noun)
			}
			fmt.Println("\nRun 'apinot explain --list' to print every rule.")
			return nil
		}

		matches := translator.ExplainAll(cleanInput)
		if len(matches) == 0 {
			fmt.Printf("❓ No matching diagnostic rule found for: %q\n", cleanInput)
			fmt.Println("Tip: Pass the raw code or JSON snippet, e.g. 'ResultCode: 1037', '401.002.01', or 'insufficient_quota'.")
			return nil
		}

		for _, rule := range matches {
			ui.RenderExplanation(&rule, cleanInput)
		}

		return nil
	},
}

func init() {
	explainCmd.Flags().BoolVarP(&flagExplainList, "list", "l", false, "List all built-in diagnostic rules")
}
