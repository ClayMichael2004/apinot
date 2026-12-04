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

var (
	flagExplainList bool
	flagExplainAll  bool
)

var explainCmd = &cobra.Command{
	Use:   "explain [error string]",
	Short: "Translate cryptic API errors into plain-English fixes",
	Long: `Diagnoses error codes from M-Pesa Daraja, Africa's Talking, Paystack,
Twilio, Wasiliana, OpenAI, Gemini, Resend, and Gmail SMTP. Reads from arguments or piped stdin.`,
	Example: `  apinot explain "ResultCode: 1037"
  apinot explain "401.002.01"
  apinot explain "550 5.7.26"
  apinot explain --list
  apinot explain --list twilio
  cat app.log | apinot explain`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if flagExplainList {
			return runExplainList(args)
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
			summary, total := translator.CatalogSummary()
			fmt.Println("Usage: apinot explain \"<error code or string>\"")
			fmt.Printf("\nEmbedded catalog covers %d rules across:\n", total)
			for _, item := range summary {
				noun := "rules"
				if item.Count == 1 {
					noun = "rule"
				}
				fmt.Printf("  • %-40s (%d %s)\n", item.Provider, item.Count, noun)
			}
			fmt.Println("\nRun 'apinot explain --list [provider]' or 'apinot explain --list --all' to print rules.")
			return nil
		}

		matches := translator.ExplainAll(cleanInput)
		if len(matches) == 0 {
			fmt.Printf("❓ No matching diagnostic rule found for: %q\n", cleanInput)
			fmt.Println("Tip: Pass the raw code or JSON snippet, e.g. 'ResultCode: 1037', '550 5.7.26', '21211', or 'insufficient_quota'.")
			return nil
		}

		for _, rule := range matches {
			ui.RenderExplanation(&rule, cleanInput)
		}

		return nil
	},
}

func normalizeExplainToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer("'", "", "-", "", "_", "", " ", "")
	return replacer.Replace(s)
}

func filterMatchesRule(filterLower, filterNorm string, r translator.Rule) bool {
	haystack := strings.ToLower(r.Provider + " " + r.ID + " " + r.Title)
	if strings.Contains(haystack, filterLower) {
		return true
	}
	if filterNorm == "" {
		return false
	}
	return strings.Contains(normalizeExplainToken(r.Provider+" "+r.ID+" "+r.Title), filterNorm)
}

func needsTwilioCatalogForFilter(filterLower, filterNorm string) bool {
	if flagExplainAll || strings.Contains(filterNorm, "twilio") {
		return true
	}
	for i := 0; i < len(filterLower); i++ {
		if filterLower[i] >= '0' && filterLower[i] <= '9' {
			return true
		}
	}
	return false
}

func runExplainList(args []string) error {
	filter := strings.ToLower(strings.TrimSpace(strings.Join(args, " ")))
	if filter != "" {
		filterNorm := normalizeExplainToken(filter)
		var filtered []translator.Rule
		for _, r := range translator.GetCoreRules() {
			if filterMatchesRule(filter, filterNorm, r) {
				filtered = append(filtered, r)
			}
		}
		if needsTwilioCatalogForFilter(filter, filterNorm) || len(filtered) == 0 {
			for _, r := range translator.GetTwilioRules() {
				if filterMatchesRule(filter, filterNorm, r) {
					filtered = append(filtered, r)
				}
			}
		}
		noun := "rules"
		if len(filtered) == 1 {
			noun = "rule"
		}
		fmt.Printf("Matching diagnostic %s for %q (%d found):\n\n", noun, filter, len(filtered))
		for _, r := range filtered {
			fmt.Printf("  • %-64s [%s]\n", r.Title, r.Provider)
		}
		return nil
	}

	if flagExplainAll {
		rules := translator.GetAllRules()
		fmt.Printf("All embedded diagnostic rules (%d total):\n\n", len(rules))
		for _, r := range rules {
			fmt.Printf("  • %-64s [%s]\n", r.Title, r.Provider)
		}
		return nil
	}

	core := translator.GetCoreRules()
	twilioCount := translator.TwilioRuleCount()
	fmt.Printf("Core curated diagnostic rules (%d shown):\n\n", len(core))
	for _, r := range core {
		fmt.Printf("  • %-64s [%s]\n", r.Title, r.Provider)
	}
	fmt.Printf("\nPlus %d official Twilio Error & Warning Dictionary codes.\n", twilioCount)
	fmt.Println("Run 'apinot explain --list twilio' or 'apinot explain --list --all' to view them.")
	return nil
}

func init() {
	explainCmd.Flags().BoolVarP(&flagExplainList, "list", "l", false, "List built-in diagnostic rules (optionally filter by provider/keyword)")
	explainCmd.Flags().BoolVar(&flagExplainAll, "all", false, "With --list, include all 3,000+ official Twilio error codes")
}
