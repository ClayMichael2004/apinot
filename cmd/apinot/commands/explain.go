package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/translator"
	"github.com/ClayMichael2004/apinot/internal/ui"
	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

const maxExplainStdinBytes = 2 * 1024 * 1024 // 2 MiB safety cap

var (
	flagExplainList     bool
	flagExplainAll      bool
	flagExplainJSON     bool
	flagExplainProvider string
)

var explainCmd = &cobra.Command{
	Use:   "explain [error string]",
	Short: "Translate cryptic API errors into plain-English fixes",
	Long: `Diagnoses error codes from M-Pesa Daraja, Africa's Talking, Paystack,
Twilio, Wasiliana, OpenAI, Gemini, Resend, Gmail SMTP, Flutterwave,
Termii, Brevo, and Mobile Sasa. Reads from arguments or piped stdin.

With --provider (-p), only rules for that provider are matched or listed, which
makes short numeric codes unambiguous. With --json it prints one JSON object
instead of terminal text. The exit status is 0 whether or not a rule matches;
read "matched" from the JSON output.`,
	Example: `  apinot explain "ResultCode: 1037"
  apinot explain "401.002.01"
  apinot explain "550 5.7.26"
  apinot explain --provider daraja 1037
  apinot explain -p twilio 21211
  apinot explain --json "ResultCode: 1037"
  apinot explain --list
  apinot explain --list --provider africastalking
  apinot explain --list twilio
  apinot explain --list --json
  cat app.log | apinot explain --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		providerSlug := ""
		if flagExplainProvider != "" {
			slug, err := validateExplainProvider(flagExplainProvider)
			if err != nil {
				return err
			}
			providerSlug = slug
		}

		if flagExplainList {
			return runExplainList(cmd, args)
		}

		var input string

		if len(args) > 0 {
			input = strings.Join(args, " ")
		} else {
			// Check if stdin is piped
			if stat, err := os.Stdin.Stat(); err == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
				rawBytes, err := readExplainStdin(os.Stdin, cmd.ErrOrStderr())
				if err != nil {
					return fmt.Errorf("failed to read from stdin: %w", err)
				}
				input = string(rawBytes)
			}
		}

		cleanInput := strings.TrimSpace(input)
		if cleanInput == "" {
			summary, total := translator.CatalogSummary()
			if flagExplainJSON {
				payload := explainSummaryJSON{Command: "summary", TotalRules: total, Providers: make([]explainProviderCountJSON, 0, len(summary))}
				for _, item := range summary {
					payload.Providers = append(payload.Providers, explainProviderCountJSON{Provider: item.Provider, Count: item.Count})
				}
				return writeExplainJSON(cmd, payload)
			}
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

		var matches []translator.Rule
		if providerSlug != "" {
			matches = translator.ExplainAllForProvider(cleanInput, providerSlug)
		} else {
			matches = translator.ExplainAll(cleanInput)
		}
		// The input can be a log line, a header or a webhook URL holding a live
		// credential, so every path that echoes it prints the scrubbed form: the
		// JSON document, the unmatched message and its tips, and the rendered
		// explanation.
		echoInput := scrubExplainInput(cleanInput, ".")
		if flagExplainJSON {
			payload := explainLookupJSON{Input: echoInput, Matched: len(matches) > 0, Results: make([]explainResultJSON, 0, len(matches))}
			for _, rule := range matches {
				payload.Results = append(payload.Results, explainResultJSON{
					ID:          rule.ID,
					Provider:    rule.Provider,
					Pattern:     rule.PatternRaw,
					Title:       rule.Title,
					Explanation: rule.Explanation,
					Action:      rule.Action,
				})
			}
			return writeExplainJSON(cmd, payload)
		}
		if len(matches) == 0 {
			if providerSlug != "" {
				fmt.Printf("❓ No matching diagnostic rule found for: %q in provider %q\n", echoInput, providerSlug)
				fmt.Printf("Tip: Run 'apinot explain --list --provider %s' to see the rules supported for that provider.\n", providerSlug)
				return nil
			}
			fmt.Printf("❓ No matching diagnostic rule found for: %q\n", echoInput)
			if isShortNumericCode(cleanInput) {
				fmt.Println("Tip: Short numbers need provider or field context to avoid false matches in logs.")
				fmt.Println("Try one of:")
				fmt.Printf("  apinot explain \"statusCode: %s\"      # Africa's Talking\n", echoInput)
				fmt.Printf("  apinot explain \"Paystack %s\"        # Paystack HTTP error\n", echoInput)
				fmt.Printf("  apinot explain \"deliveryStatus: %s\"  # Wasiliana webhook\n", echoInput)
				fmt.Printf("  apinot explain \"ResultCode: %s\"      # M-Pesa Daraja\n", echoInput)
				fmt.Println("Or browse by provider: apinot explain --list at")
			} else {
				fmt.Println("Tip: Pass the raw code or JSON snippet, e.g. 'ResultCode: 1037', '550 5.7.26', '21211', or 'insufficient_quota'.")
			}
			return nil
		}

		for _, rule := range matches {
			ui.RenderExplanation(&rule, echoInput)
		}

		return nil
	},
}

// readExplainStdin reads piped stdin up to the maxExplainStdinBytes safety
// cap. It reads one byte past the cap so overflow is detected instead of
// silently truncated: over-cap input is cut back to the cap and a warning is
// written to warn (stderr in the CLI, never stdout, so piped output stays
// clean). The warning names no input content, so it cannot echo secrets.
func readExplainStdin(r io.Reader, warn io.Writer) ([]byte, error) {
	rawBytes, err := io.ReadAll(io.LimitReader(r, maxExplainStdinBytes+1))
	if err != nil {
		return nil, err
	}
	if len(rawBytes) > maxExplainStdinBytes {
		rawBytes = rawBytes[:maxExplainStdinBytes]
		fmt.Fprintf(warn, "warning: apinot explain: stdin exceeded the 2 MiB limit and was truncated; only the first 2 MiB was searched — pipe the relevant snippet instead (e.g. tail -c 1048576 app.log | apinot explain)\n")
	}
	return rawBytes, nil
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

func normalizeExplainToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer("'", "", "-", "", "_", "", " ", "")
	return replacer.Replace(s)
}

func validateExplainProvider(raw string) (string, error) {
	slug, ok := translator.NormalizeExplainProvider(raw)
	if !ok {
		return "", fmt.Errorf("unknown provider %q for apinot explain (supported providers: %s)", raw, strings.Join(translator.ExplainProviderSlugs(), ", "))
	}
	return slug, nil
}

func resolveExplainProviderAlias(filterNorm string) (string, bool) {
	return translator.NormalizeExplainProvider(filterNorm)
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

func runExplainList(cmd *cobra.Command, args []string) error {
	filter := strings.ToLower(strings.TrimSpace(strings.Join(args, " ")))
	if flagExplainProvider != "" {
		slug, err := validateExplainProvider(flagExplainProvider)
		if err != nil {
			return err
		}
		rules, ok := translator.RulesForProvider(slug)
		if !ok {
			return fmt.Errorf("unknown provider %q for apinot explain (supported providers: %s)", flagExplainProvider, strings.Join(translator.ExplainProviderSlugs(), ", "))
		}
		if filter != "" {
			filterNorm := normalizeExplainToken(filter)
			filtered := make([]translator.Rule, 0, len(rules))
			for _, r := range rules {
				if filterMatchesRule(filter, filterNorm, r) {
					filtered = append(filtered, r)
				}
			}
			rules = filtered
		}
		if flagExplainJSON {
			return writeExplainJSON(cmd, explainListJSON{Command: "list", Provider: slug, Filter: filter, Count: len(rules), Rules: nonNilRules(rules)})
		}
		noun := "rules"
		if len(rules) == 1 {
			noun = "rule"
		}
		if filter != "" {
			fmt.Printf("Matching diagnostic %s for provider %q and filter %q (%d found):\n\n", noun, slug, filter, len(rules))
		} else {
			fmt.Printf("Diagnostic %s for provider %q (%d total):\n\n", noun, slug, len(rules))
		}
		for _, r := range rules {
			fmt.Printf("  • %-64s [%s]\n", r.Title, r.Provider)
		}
		return nil
	}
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
		if flagExplainJSON {
			return writeExplainJSON(cmd, explainListJSON{Command: "list", Filter: filter, Count: len(filtered), Rules: nonNilRules(filtered)})
		}
		noun := "rules"
		if len(filtered) == 1 {
			noun = "rule"
		}
		fmt.Printf("Matching diagnostic %s for %q (%d found):\n\n", noun, filter, len(filtered))
		if len(filtered) == 0 {
			fmt.Println("Try one of the supported providers:")
			fmt.Println("  daraja (mpesa), africas (at), paystack, twilio, wasiliana, openai, gemini, resend, gmail (smtp), flutterwave (flw), termii, brevo (sib), mobilesasa (mbs)")
			return nil
		}
		for _, r := range filtered {
			fmt.Printf("  • %-64s [%s]\n", r.Title, r.Provider)
		}
		return nil
	}

	if flagExplainAll {
		rules := translator.GetAllRules()
		if flagExplainJSON {
			return writeExplainJSON(cmd, explainListJSON{Command: "list", Scope: "all", Count: len(rules), Rules: nonNilRules(rules)})
		}
		fmt.Printf("All embedded diagnostic rules (%d total):\n\n", len(rules))
		for _, r := range rules {
			fmt.Printf("  • %-64s [%s]\n", r.Title, r.Provider)
		}
		return nil
	}

	core := translator.GetCoreRules()
	twilioCount := translator.TwilioRuleCount()
	if flagExplainJSON {
		return writeExplainJSON(cmd, explainListJSON{Command: "list", Scope: "core", Count: len(core), TwilioCount: twilioCount, Rules: nonNilRules(core)})
	}
	fmt.Printf("Core curated diagnostic rules (%d shown):\n\n", len(core))
	for _, r := range core {
		fmt.Printf("  • %-64s [%s]\n", r.Title, r.Provider)
	}
	fmt.Printf("\nPlus %d official Twilio Error & Warning Dictionary codes.\n", twilioCount)
	fmt.Println("Run 'apinot explain --list twilio' or 'apinot explain --list --all' to view them.")
	return nil
}

type explainResultJSON struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	Pattern     string `json:"pattern"`
	Title       string `json:"title"`
	Explanation string `json:"explanation"`
	Action      string `json:"action"`
}

type explainLookupJSON struct {
	Input   string              `json:"input"`
	Matched bool                `json:"matched"`
	Results []explainResultJSON `json:"results"`
}

type explainListJSON struct {
	Command     string            `json:"command"`
	Scope       string            `json:"scope,omitempty"`
	Provider    string            `json:"provider,omitempty"`
	Filter      string            `json:"filter,omitempty"`
	Count       int               `json:"count"`
	TwilioCount int               `json:"twilio_count,omitempty"`
	Rules       []translator.Rule `json:"rules"`
}

type explainProviderCountJSON struct {
	Provider string `json:"provider"`
	Count    int    `json:"count"`
}

type explainSummaryJSON struct {
	Command    string                     `json:"command"`
	TotalRules int                        `json:"total_rules"`
	Providers  []explainProviderCountJSON `json:"providers"`
}

func nonNilRules(rules []translator.Rule) []translator.Rule {
	if rules == nil {
		return []translator.Rule{}
	}
	return rules
}

// explainSecretNameRe matches environment variable names that typically hold credentials,
// so their values can be scrubbed from echoed input before it is echoed in CLI or JSON output.
var explainSecretNameRe = regexp.MustCompile(`(?i)(^|_)(api_?key|key|token|secret|password|webhook_?url|account_?sid|sid)(_|$)`)

// inlineAuthHeaderRe and inlineWebhookURLRe catch credentials carried by the text
// itself. A developer pipes logs from another environment, where the value is not in
// their own .env or host environment, so the collected values alone cannot mask it.
var (
	inlineAuthHeaderRe = regexp.MustCompile(`(?i)\b((?:authorization\s*:\s*)?bearer\s+|authorization\s*:\s*basic\s+)([^\s"'<>]+)`)
	inlineWebhookURLRe = regexp.MustCompile(`(?i)(https?://(?:[a-z0-9-]+\.)?(?:discord(?:app)?\.com/api/webhooks|hooks\.slack\.com/services)/)([^\s"'<>]+)`)
	// inlineSecretAssignmentRe catches credential assignments in the forms
	// logs actually carry them: provider headers ("apiKey: ...",
	// "x-api-key: ...", "api-key: ...") and JSON snippets
	// (`"api_key": "..."`). SanitizeError only recognises the query-string
	// form ("api_key=..."), so without this the value was echoed back.
	inlineSecretAssignmentRe = regexp.MustCompile(`(?i)\b((?:x-)?api[-_]?key|access[-_]?token|auth[-_]?token|token|secret|password|authorization)(\s*"?\s*[:=]\s*"?)([^\s"'<>&]+)`)
)

// scrubExplainInput returns the form of an explain input that may be echoed. A
// developer pipes log lines, headers and URLs into explain, so the input can hold
// a live credential; this removes the values of the credential environment
// variables around the command, whatever the sanitizer recognises as a secret in
// the text, and the credentials an inline auth header or webhook URL carries.
func scrubExplainInput(raw, dir string) string {
	scrubbed := config.ScrubSecrets(raw, collectExplainSecrets(dir))
	scrubbed = config.SanitizeError(errors.New(scrubbed))
	scrubbed = inlineAuthHeaderRe.ReplaceAllString(scrubbed, "${1}[REDACTED]")
	scrubbed = inlineSecretAssignmentRe.ReplaceAllStringFunc(scrubbed, func(match string) string {
		parts := inlineSecretAssignmentRe.FindStringSubmatch(match)
		if parts[3] == "***" || parts[3] == "[REDACTED]" || strings.EqualFold(parts[3], "bearer") || strings.EqualFold(parts[3], "basic") {
			return match // already masked by an earlier pass
		}
		return parts[1] + parts[2] + "[REDACTED]"
	})
	return inlineWebhookURLRe.ReplaceAllString(scrubbed, "${1}[REDACTED]")
}

func collectExplainSecrets(dir string) []string {
	resolver := config.NewSecretResolver(dir)
	var secrets []string
	seen := make(map[string]bool)
	record := func(name string) {
		if seen[name] || !explainSecretNameRe.MatchString(name) {
			return
		}
		seen[name] = true
		if v := resolver.Get(name); v != "" {
			secrets = append(secrets, v)
		}
	}
	for _, kv := range os.Environ() {
		if i := strings.IndexByte(kv, '='); i > 0 {
			record(kv[:i])
		}
	}
	if env, err := godotenv.Read(filepath.Join(dir, ".env")); err == nil {
		for name := range env {
			record(name)
		}
	}
	return secrets
}

func writeExplainJSON(cmd *cobra.Command, v any) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func init() {
	explainCmd.Flags().BoolVarP(&flagExplainList, "list", "l", false, "List built-in diagnostic rules (optionally filter by provider/keyword)")
	explainCmd.Flags().BoolVar(&flagExplainAll, "all", false, "With --list, include all 3,000+ official Twilio error codes")
	explainCmd.Flags().BoolVarP(&flagExplainJSON, "json", "j", false, "Print machine-readable JSON instead of terminal text (exit status stays 0 for matched and unmatched input)")
	explainCmd.Flags().StringVarP(&flagExplainProvider, "provider", "p", "", "Only match diagnostic rules for this provider (daraja, africastalking, paystack, twilio, wasiliana, openai, gemini, resend, gmail, flutterwave, termii, brevo, mobilesasa)")
}
