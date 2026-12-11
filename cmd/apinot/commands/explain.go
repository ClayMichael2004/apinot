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
				stdinInput, truncated, err := readExplainStdin(os.Stdin)
				if err != nil {
					return fmt.Errorf("failed to read from stdin: %w", err)
				}
				if truncated {
					fmt.Fprintln(os.Stderr, "apinot: warning: piped input exceeded the 2 MiB limit and was truncated; pipe tail or pass the relevant snippet directly")					}
			}
				input = stdinInput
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
			if isShortNumericCode(cleanInput) {
				fmt.Println("Tip: Short numbers need provider or field context to avoid false matches in logs.")
				fmt.Println("Try one of:")
				fmt.Printf("  apinot explain \"statusCode: %s\"      # Africa's Talking\n", cleanInput)
				fmt.Printf("  apinot explain \"Paystack %s\"        # Paystack HTTP error\n", cleanInput)
				fmt.Printf("  apinot explain \"deliveryStatus: %s\"  # Wasiliana webhook\n", cleanInput)
				fmt.Printf("  apinot explain \"ResultCode: %s\"      # M-Pesa Daraja\n", cleanInput)
				fmt.Println("Or browse by provider: apinot explain --list at")
			} else {
				fmt.Println("Tip: Pass the raw code or JSON snippet, e.g. 'ResultCode: 1037', '550 5.7.26', '21211', or 'insufficient_quota'.")
			}
			return nil
		}

		for _, rule := range matches {
			ui.RenderExplanation(&rule, cleanInput)
		}

		return nil
	},
}

func isShortNumericCode(s string) bool {
	if len(s) == 0 || len(s) > 4 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func readExplainStdin(r io.Reader) (string, bool, error) {
	rawBytes, err := io.ReadAll(io.LimitReader(r, maxExplainStdinBytes+1))
	if err != nil {
		return "", false, err
	}
	if len(rawBytes) > maxExplainStdinBytes {
		return string(rawBytes[:maxExplainStdinBytes]), true, nil
	}
	return string(rawBytes), false, nil
}
func normalizeExplainToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer("'", "", "-", "", "_", "", " ", "")
	return replacer.Replace(s)
}

func resolveExplainProviderAlias(filterNorm string) (string, bool) {
	switch filterNorm {
	case "at", "africas", "africastalking":
		return "africastalking", true
	case "mpesa", "daraja":
		return "daraja", true
	case "twilio", "tw":
		return "twilio", true
	case "paystack", "ps":
		return "paystack", true
	case "wasiliana", "was":
		return "wasiliana", true
	case "openai", "gpt", "chatgpt":
		return "openai", true
	case "gemini", "google":
		return "gemini", true
	case "resend":
		return "resend", true
	case "gmail", "smtp":
		return "gmailsmtp", true
	default:
		return "", false
	}
}

func filterMatchesRule(filterLower, filterNorm string, r translator.Rule) bool {
	if providerMatch, isAlias := resolveExplainProviderAlias(filterNorm); isAlias {
		return strings.Contains(normalizeExplainToken(r.Provider), providerMatch)
	}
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
	if flagExplainAll {
		return true
	}
	if providerMatch, isAlias := resolveExplainProviderAlias(filterNorm); isAlias {
		return providerMatch == "twilio"
	}
	if strings.Contains(filterNorm, "twilio") {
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
		_, isProviderAlias := resolveExplainProviderAlias(filterNorm)
		var filtered []translator.Rule
		for _, r := range translator.GetCoreRules() {
			if filterMatchesRule(filter, filterNorm, r) {
				filtered = append(filtered, r)
			}
		}
		if needsTwilioCatalogForFilter(filter, filterNorm) || (!isProviderAlias && len(filtered) == 0) {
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
		if len(filtered) == 0 {
			fmt.Println("Try one of the supported providers:")
			fmt.Println("  daraja (mpesa), africas (at), paystack, twilio, wasiliana, openai, gemini, resend, gmail (smtp)")
			return nil
		}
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
