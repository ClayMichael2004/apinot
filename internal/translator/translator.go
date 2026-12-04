package translator

import (
	"regexp"
	"strings"
	"sync"
)

var (
	once          sync.Once
	compiledRules []Rule
)

func init() {
	compileRules()
}

func compileRules() {
	once.Do(func() {
		all := make([]Rule, 0, len(darajaRules)+len(builtInRules))
		all = append(all, darajaRules...)
		all = append(all, builtInRules...)

		compiledRules = make([]Rule, 0, len(all))
		for _, r := range all {
			re, err := regexp.Compile(r.PatternRaw)
			if err == nil {
				r.Pattern = re
				compiledRules = append(compiledRules, r)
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

	for _, rule := range compiledRules {
		if rule.Pattern != nil && rule.Pattern.MatchString(clean) {
			match := rule
			return &match, true
		}
	}
	return nil, false
}

// ExplainAll returns all rules that match the given text (useful for dense log dumps).
func ExplainAll(raw string) []Rule {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil
	}

	var matches []Rule
	for _, rule := range compiledRules {
		if rule.Pattern != nil && rule.Pattern.MatchString(clean) {
			matches = append(matches, rule)
		}
	}
	return matches
}

// GetAllRules returns the full rulebook.
func GetAllRules() []Rule {
	return compiledRules
}
