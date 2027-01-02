package translator

import (
	"regexp"
	"regexp/syntax"
	"strings"
	"sync"
)

var (
	coreOnce            sync.Once
	compiledCoreRules   []Rule
	coreRulesByProvider map[string][]Rule
	digitHints          = make(map[*regexp.Regexp][]string)
)

var explainProviderSlugs = []string{
	"daraja",
	"africastalking",
	"paystack",
	"twilio",
	"wasiliana",
	"openai",
	"gemini",
	"resend",
	"gmail",
	"flutterwave",
	"termii",
	"brevo",
	"mobilesasa",
}

// ExplainProviderSlugs returns the canonical provider slugs accepted by explain --provider.
func ExplainProviderSlugs() []string {
	return append([]string(nil), explainProviderSlugs...)
}

func normalizeExplainProviderToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer("'", "", "-", "", "_", "", " ", "")
	return replacer.Replace(s)
}

// NormalizeExplainProvider maps a provider slug or common alias to its canonical explain slug.
func NormalizeExplainProvider(raw string) (string, bool) {
	switch normalizeExplainProviderToken(raw) {
	case "daraja", "mpesa":
		return "daraja", true
	case "at", "africas", "africastalking":
		return "africastalking", true
	case "paystack", "ps":
		return "paystack", true
	case "twilio", "tw":
		return "twilio", true
	case "wasiliana", "was":
		return "wasiliana", true
	case "openai", "gpt", "chatgpt":
		return "openai", true
	case "gemini", "google", "googlegemini":
		return "gemini", true
	case "resend":
		return "resend", true
	case "gmail", "gmailsmtp", "smtp":
		return "gmail", true
	case "flutterwave", "flw":
		return "flutterwave", true
	case "termii":
		return "termii", true
	case "brevo", "sib", "sendinblue":
		return "brevo", true
	case "mobilesasa", "mbs":
		return "mobilesasa", true
	default:
		return "", false
	}
}

func ruleExplainProviderSlugs(r Rule) []string {
	norm := normalizeExplainProviderToken(r.Provider)
	var slugs []string
	for _, slug := range explainProviderSlugs {
		if strings.Contains(norm, slug) {
			slugs = append(slugs, slug)
		}
	}
	return slugs
}

func asciiLowerSafe(s string) (string, bool) {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			return "", false
		}
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	return string(b), true
}

// deriveLiteralHints computes a provably necessary disjunction of lowercase ASCII substrings from a regex AST.
// If non-empty, at least one hint MUST exist in strings.ToLower(input) for the regex to possibly match.
func deriveLiteralHints(patternRaw string, digitsOnly bool) []string {
	parsed, err := syntax.Parse(patternRaw, syntax.Perl)
	if err != nil {
		return nil
	}
	hints := extractASTHints(parsed.Simplify(), digitsOnly)
	if len(hints) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(hints))
	out := make([]string, 0, len(hints))
	for _, h := range hints {
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out
}

func extractASTHints(node *syntax.Regexp, digitsOnly bool) []string {
	if node == nil {
		return nil
	}
	switch node.Op {
	case syntax.OpLiteral:
		s, ok := asciiLowerSafe(string(node.Rune))
		if digitsOnly {
			// Digits are unaffected by Unicode case folding. Even a two-digit
			// prefix can rule out a full-buffer regexp search.
			if len(s) < 2 || strings.Trim(s, "0123456789") != "" {
				return nil
			}
		} else if !ok || len(s) < 3 {
			return nil
		}
		return []string{s}
	case syntax.OpCapture, syntax.OpPlus:
		return extractASTHints(node.Sub[0], digitsOnly)
	case syntax.OpRepeat:
		if node.Min >= 1 {
			return extractASTHints(node.Sub[0], digitsOnly)
		}
		return nil
	case syntax.OpConcat:
		// Pick the single strongest (longest-min-hint) mandatory child disjunction.
		var best []string
		bestScore := 0
		for _, sub := range node.Sub {
			subHints := extractASTHints(sub, digitsOnly)
			if len(subHints) == 0 {
				continue
			}
			minLen := len(subHints[0])
			for _, h := range subHints[1:] {
				if len(h) < minLen {
					minLen = len(h)
				}
			}
			if minLen > bestScore || (minLen == bestScore && len(best) == 0) {
				best = subHints
				bestScore = minLen
			}
		}
		return best
	case syntax.OpAlternate:
		// Disjunction is only necessary if EVERY branch produces at least one hint.
		var all []string
		for _, sub := range node.Sub {
			subHints := extractASTHints(sub, digitsOnly)
			if len(subHints) == 0 {
				return nil
			}
			all = append(all, subHints...)
			if len(all) > 8 {
				return nil
			}
		}
		return all
	default:
		return nil
	}
}

func ensureCoreLoaded() {
	coreOnce.Do(func() {
		total := len(darajaRules) + len(openaiRules) + len(resendRules) +
			len(paystackRules) + len(africasTalkingRules) + len(wasilianaRules) +
			len(flutterwaveRules) + len(termiiRules) + len(brevoRules) + len(mobileSasaRules) +
			len(sharedFallbackRules)

		// Order: Daraja -> OpenAI -> Resend -> Paystack -> Africa's Talking -> Wasiliana ->
		// Flutterwave -> Termii -> Brevo -> Mobile Sasa -> shared fallbacks
		// so provider-specific errors (like Resend statusCode 403) take priority over generic AT statusCode rules.
		all := make([]Rule, 0, total)
		all = append(all, darajaRules...)
		all = append(all, openaiRules...)
		all = append(all, resendRules...)
		all = append(all, paystackRules...)
		all = append(all, africasTalkingRules...)
		all = append(all, wasilianaRules...)
		all = append(all, flutterwaveRules...)
		all = append(all, termiiRules...)
		all = append(all, brevoRules...)
		all = append(all, mobileSasaRules...)
		all = append(all, sharedFallbackRules...)

		compiledCoreRules = make([]Rule, 0, len(all))
		for _, r := range all {
			re, err := regexp.Compile(r.PatternRaw)
			if err == nil {
				r.Pattern = re
				r.Hints = deriveLiteralHints(r.PatternRaw, false)
				// Keep mandatory digits separate from line hints: a rule without
				// line hints can span lines or be anchored to the entire input.
				if digits := deriveLiteralHints(r.PatternRaw, true); len(digits) != 0 {
					digitHints[re] = digits
				}
				compiledCoreRules = append(compiledCoreRules, r)
			}
		}
		coreRulesByProvider = make(map[string][]Rule, len(explainProviderSlugs))
		for _, r := range compiledCoreRules {
			for _, slug := range ruleExplainProviderSlugs(r) {
				coreRulesByProvider[slug] = append(coreRulesByProvider[slug], r)
			}
		}
	})
}

func hintsMatch(lower string, hints []string) bool {
	if len(hints) == 0 {
		return true
	}
	for _, h := range hints {
		if strings.Contains(lower, h) {
			return true
		}
	}
	return false
}

func lineBoundsAt(s string, pos int) (int, int) {
	start := 0
	if pos > 0 {
		if nl := strings.LastIndexByte(s[:pos], '\n'); nl >= 0 {
			start = nl + 1
		}
	}
	end := len(s)
	if nl := strings.IndexByte(s[pos:], '\n'); nl >= 0 {
		end = pos + nl
	}
	return start, end
}

// A missing adjacent byte pair rules out a hint anywhere in the log.
// Present pairs are only a prefilter: still locate the exact substring.
type hintCache struct {
	pairs [256][4]uint64
	first map[string]int
}

func newHintCache(clean, lower string) *hintCache {
	if len(clean) <= 4096 || len(clean) != len(lower) {
		return nil
	}
	c := &hintCache{first: make(map[string]int, 64)}
	for i := 1; i < len(lower); i++ {
		b := lower[i]
		c.pairs[lower[i-1]][b/64] |= 1 << (b % 64)
	}
	return c
}

func (c *hintCache) index(lower, hint string) int {
	for i := 1; i < len(hint); i++ {
		b := hint[i]
		if c.pairs[hint[i-1]][b/64]&(1<<(b%64)) == 0 {
			return -1
		}
	}
	if pos, ok := c.first[hint]; ok {
		return pos
	}
	pos := strings.Index(lower, hint)
	c.first[hint] = pos
	return pos
}

func matchRuleWithHints(rule Rule, clean, lower string, cache *hintCache) bool {
	if rule.Pattern == nil {
		return false
	}
	if cache == nil || len(rule.Hints) == 0 {
		return hintsMatch(lower, rule.Hints) && hintsMatch(lower, digitHints[rule.Pattern]) && rule.Pattern.MatchString(clean)
	}
	for _, h := range rule.Hints {
		firstPos := cache.index(lower, h)
		if firstPos < 0 {
			continue
		}
		offset := firstPos
		for offset < len(lower) {
			if offset != firstPos {
				rel := strings.Index(lower[offset:], h)
				if rel < 0 {
					break
				}
				offset += rel
			}
			lineStart, lineEnd := lineBoundsAt(clean, offset)
			if rule.Pattern.MatchString(clean[lineStart:lineEnd]) {
				return true
			}
			offset = lineEnd + 1
		}
	}
	return false
}

func isResendJSONError(lower string) bool {
	if strings.Contains(lower, "smsmessagedata") || !strings.Contains(lower, `"name"`) {
		return false
	}
	return strings.Contains(lower, "validation_error") ||
		strings.Contains(lower, "rate_limit_exceeded") ||
		strings.Contains(lower, "missing_api_key") ||
		strings.Contains(lower, "restricted_api_key") ||
		strings.Contains(lower, "application_error") ||
		strings.Contains(lower, "not_found")
}

// Explain finds the best matching diagnostic rule for a given error string.
func Explain(raw string) (*Rule, bool) {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil, false
	}

	// 1. Gmail SMTP (4xx/5xx + X.Y.Z signature)
	if matches := matchGmailSMTP(clean); len(matches) > 0 {
		match := matches[0]
		return &match, true
	}

	// 2. Core provider rules (with SIMD lowercase hint pre-filtering)
	ensureCoreLoaded()
	lower := strings.ToLower(clean)
	cache := newHintCache(clean, lower)
	resendJSON := isResendJSONError(lower)
	for _, rule := range compiledCoreRules {
		if resendJSON && rule.Provider == "Africa's Talking (SMS)" && strings.Contains(rule.PatternRaw, "statusCode") {
			continue
		}
		if matchRuleWithHints(rule, clean, lower, cache) {
			match := rule
			return &match, true
		}
	}

	// 3. Google Gemini gRPC codes (after provider-specific rules so "[INTERNAL] OpenAI insufficient_quota" stays OpenAI)
	if matches := matchGeminiCodes(clean); len(matches) > 0 {
		match := matches[0]
		return &match, true
	}

	// 4. Twilio 3,047-code Error & Warning Dictionary (lazy gzip decompression)
	if matches := matchTwilioCodes(clean, lower); len(matches) > 0 {
		match := matches[0]
		return &match, true
	}
	return nil, false
}

// ExplainAll returns all rules that match the given text (useful for dense log dumps).
func ExplainAll(raw string) []Rule {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil
	}

	ensureCoreLoaded()
	lower := strings.ToLower(clean)
	cache := newHintCache(clean, lower)
	resendJSON := isResendJSONError(lower)

	var matches []Rule
	var seen map[string]bool
	matchedIDs := make(map[string]bool)
	hasResendMatch := false

	appendMatch := func(r Rule) {
		if seen != nil && seen[r.ID] {
			return
		}
		if seen == nil && len(matches) == 1 {
			seen = map[string]bool{matches[0].ID: true}
			if seen[r.ID] {
				return
			}
		}
		if seen != nil {
			seen[r.ID] = true
		}
		matchedIDs[r.ID] = true
		if r.Provider == "Resend" {
			hasResendMatch = true
		}
		matches = append(matches, r)
	}

	for _, rule := range compiledCoreRules {
		// Suppress generic fallback cards when a more specific OpenAI/Resend/Paystack rule already matched.
		if rule.ID == "rate_limit_exceeded_shared" && (matchedIDs["openai_rate_limit"] || matchedIDs["resend_rate_limit_exceeded"]) {
			continue
		}
		if rule.ID == "validation_error_shared" && (matchedIDs["paystack_validation_error"] || matchedIDs["paystack_missing_params"] || matchedIDs["resend_test_domain"] || matchedIDs["resend_unverified_domain"]) {
			continue
		}
		// When Resend error fields matched, suppress generic AT statusCode numeric collisions (401/403/404/500/502).
		if (hasResendMatch || resendJSON) && rule.Provider == "Africa's Talking (SMS)" && strings.Contains(rule.PatternRaw, "statusCode") {
			continue
		}
		if matchRuleWithHints(rule, clean, lower, cache) {
			appendMatch(rule)
		}
	}
	for _, rule := range matchGmailSMTP(clean) {
		appendMatch(rule)
	}
	for _, rule := range matchGeminiCodes(clean) {
		appendMatch(rule)
	}
	for _, rule := range matchTwilioCodes(clean, lower) {
		appendMatch(rule)
	}
	return matches
}

// ExplainForProvider finds the best matching diagnostic rule scoped strictly to provider.
// provider may be a canonical slug from ExplainProviderSlugs or a supported alias.
// Unknown providers return nil, false instead of falling back to all providers.
func ExplainForProvider(raw, provider string) (*Rule, bool) {
	slug, ok := NormalizeExplainProvider(provider)
	if !ok {
		return nil, false
	}
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil, false
	}
	lower := strings.ToLower(clean)

	switch slug {
	case "gmail":
		if matches := matchGmailSMTP(clean); len(matches) > 0 {
			match := matches[0]
			return &match, true
		}
		return nil, false
	case "gemini":
		if matches := matchGeminiCodes(clean); len(matches) > 0 {
			match := matches[0]
			return &match, true
		}
		return nil, false
	case "twilio":
		if matches := matchTwilioCodesScoped(clean, lower); len(matches) > 0 {
			match := matches[0]
			return &match, true
		}
		return nil, false
	}

	ensureCoreLoaded()
	cache := newHintCache(clean, lower)
	resendJSON := isResendJSONError(lower)
	for _, rule := range coreRulesByProvider[slug] {
		if slug != "africastalking" && resendJSON && rule.Provider == "Africa's Talking (SMS)" && strings.Contains(rule.PatternRaw, "statusCode") {
			continue
		}
		if matchRuleWithHints(rule, clean, lower, cache) {
			match := rule
			return &match, true
		}
	}
	return nil, false
}

// ExplainAllForProvider returns all rules matching raw that are supported for provider.
// Unknown providers return nil instead of falling back to all providers.
func ExplainAllForProvider(raw, provider string) []Rule {
	slug, ok := NormalizeExplainProvider(provider)
	if !ok {
		return nil
	}
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil
	}
	lower := strings.ToLower(clean)

	switch slug {
	case "gmail":
		return matchGmailSMTP(clean)
	case "gemini":
		return matchGeminiCodes(clean)
	case "twilio":
		return matchTwilioCodesScoped(clean, lower)
	}

	ensureCoreLoaded()
	cache := newHintCache(clean, lower)
	resendJSON := isResendJSONError(lower)

	var matches []Rule
	var seen map[string]bool
	matchedIDs := make(map[string]bool)
	hasResendMatch := false

	appendMatch := func(r Rule) {
		if seen != nil && seen[r.ID] {
			return
		}
		if seen == nil && len(matches) == 1 {
			seen = map[string]bool{matches[0].ID: true}
			if seen[r.ID] {
				return
			}
		}
		if seen != nil {
			seen[r.ID] = true
		}
		matchedIDs[r.ID] = true
		if r.Provider == "Resend" {
			hasResendMatch = true
		}
		matches = append(matches, r)
	}

	for _, rule := range coreRulesByProvider[slug] {
		if rule.ID == "rate_limit_exceeded_shared" && (matchedIDs["openai_rate_limit"] || matchedIDs["resend_rate_limit_exceeded"]) {
			continue
		}
		if rule.ID == "validation_error_shared" && (matchedIDs["paystack_validation_error"] || matchedIDs["paystack_missing_params"] || matchedIDs["resend_test_domain"] || matchedIDs["resend_unverified_domain"]) {
			continue
		}
		if slug != "africastalking" && (hasResendMatch || resendJSON) && rule.Provider == "Africa's Talking (SMS)" && strings.Contains(rule.PatternRaw, "statusCode") {
			continue
		}
		if matchRuleWithHints(rule, clean, lower, cache) {
			appendMatch(rule)
		}
	}
	return matches
}

// RulesForProvider returns all embedded rules supported for the given explain provider.
// It returns nil and false for an unknown provider.
func RulesForProvider(provider string) ([]Rule, bool) {
	slug, ok := NormalizeExplainProvider(provider)
	if !ok {
		return nil, false
	}
	switch slug {
	case "twilio":
		return GetTwilioRules(), true
	case "gmail":
		return append([]Rule(nil), gmailSMTPRules...), true
	case "gemini":
		return append([]Rule(nil), geminiRules...), true
	}
	ensureCoreLoaded()
	return append([]Rule(nil), coreRulesByProvider[slug]...), true
}

// ProviderCount represents the number of rules available for one provider group.
type ProviderCount struct {
	Provider string
	Count    int
}

// CatalogSummary returns provider counts in deterministic display order plus the grand total,
// without allocating formatted Rule structs for the 3,047-entry Twilio dictionary.
func CatalogSummary() ([]ProviderCount, int) {
	ensureCoreLoaded()

	counts := make(map[string]int, 16)
	var order []string
	record := func(provider string, n int) {
		if n == 0 {
			return
		}
		if _, seen := counts[provider]; !seen {
			order = append(order, provider)
		}
		counts[provider] += n
	}

	for _, r := range compiledCoreRules {
		record(r.Provider, 1)
	}
	for _, r := range gmailSMTPRules {
		record(r.Provider, 1)
	}
	for _, r := range geminiRules {
		record(r.Provider, 1)
	}
	record("Twilio", TwilioRuleCount())

	summary := make([]ProviderCount, 0, len(order))
	total := 0
	for _, prov := range order {
		c := counts[prov]
		summary = append(summary, ProviderCount{Provider: prov, Count: c})
		total += c
	}
	return summary, total
}

// GetCoreRules returns all curated provider rules (excluding the full 3,047-code Twilio dictionary).
func GetCoreRules() []Rule {
	ensureCoreLoaded()
	out := make([]Rule, 0, len(compiledCoreRules)+len(gmailSMTPRules)+len(geminiRules))
	out = append(out, compiledCoreRules...)
	out = append(out, gmailSMTPRules...)
	out = append(out, geminiRules...)
	return out
}

// GetAllRules returns the complete embedded rulebook including all official Twilio codes.
func GetAllRules() []Rule {
	core := GetCoreRules()
	twilio := GetTwilioRules()
	out := make([]Rule, 0, len(core)+len(twilio))
	out = append(out, core...)
	out = append(out, twilio...)
	return out
}
