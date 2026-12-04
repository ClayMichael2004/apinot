package translator

import (
	"regexp"
	"strings"
	"sync"
)

var (
	coreOnce          sync.Once
	compiledCoreRules []Rule
)

func ensureCoreLoaded() {
	coreOnce.Do(func() {
		total := len(darajaRules) + len(africasTalkingRules) + len(wasilianaRules) +
			len(paystackRules) + len(openaiRules) + len(resendRules) + len(sharedFallbackRules)

		all := make([]Rule, 0, total)
		all = append(all, darajaRules...)
		all = append(all, africasTalkingRules...)
		all = append(all, wasilianaRules...)
		all = append(all, paystackRules...)
		all = append(all, openaiRules...)
		all = append(all, resendRules...)
		all = append(all, sharedFallbackRules...)

		compiledCoreRules = make([]Rule, 0, len(all))
		for _, r := range all {
			re, err := regexp.Compile(r.PatternRaw)
			if err == nil {
				r.Pattern = re
				compiledCoreRules = append(compiledCoreRules, r)
			}
		}
	})
}

// Explain finds the best matching diagnostic rule for a given error string.
func Explain(raw string) (*Rule, bool) {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil, false
	}

	// Fast O(1) matchers first for Gmail SMTP and Gemini gRPC codes.
	if matches := matchGmailSMTP(clean); len(matches) > 0 {
		match := matches[0]
		return &match, true
	}
	if matches := matchGeminiCodes(clean); len(matches) > 0 {
		match := matches[0]
		return &match, true
	}

	ensureCoreLoaded()
	for _, rule := range compiledCoreRules {
		if rule.Pattern != nil && rule.Pattern.MatchString(clean) {
			match := rule
			return &match, true
		}
	}

	if matches := matchTwilioCodes(clean); len(matches) > 0 {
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
	var matches []Rule
	var seen map[string]bool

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
		matches = append(matches, r)
	}

	for _, rule := range compiledCoreRules {
		if rule.Pattern != nil && rule.Pattern.MatchString(clean) {
			appendMatch(rule)
		}
	}
	for _, rule := range matchGmailSMTP(clean) {
		appendMatch(rule)
	}
	for _, rule := range matchGeminiCodes(clean) {
		appendMatch(rule)
	}
	for _, rule := range matchTwilioCodes(clean) {
		appendMatch(rule)
	}
	return matches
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
