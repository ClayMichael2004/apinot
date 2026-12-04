package translator

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"sync"
)

//go:embed data/twilio_codes.json.gz
var twilioCodesGZ []byte

type twilioEntry struct {
	Code        int    `json:"c"`
	Product     string `json:"p"`
	Message     string `json:"m"`
	Description string `json:"d"`
	Solutions   string `json:"s"`
}

var (
	twilioOnce    sync.Once
	twilioEntries []twilioEntry
	twilioIdx     map[int]int // code -> index in twilioEntries

	twilioLongTokenRe  = regexp.MustCompile(`\b([1-9]\d{4,5})\b`)
	twilioShortTokenRe = regexp.MustCompile(`\b([1-9]\d{2,3})\b`)
	twilioMentionRe    = regexp.MustCompile(`(?i)\btwilio\b`)
)

func loadTwilioCatalog() {
	twilioOnce.Do(func() {
		gz, err := gzip.NewReader(bytes.NewReader(twilioCodesGZ))
		if err != nil {
			twilioIdx = map[int]int{}
			return
		}
		defer gz.Close()

		var entries []twilioEntry
		if err := json.NewDecoder(gz).Decode(&entries); err != nil {
			twilioIdx = map[int]int{}
			return
		}

		sort.Slice(entries, func(i, j int) bool {
			return entries[i].Code < entries[j].Code
		})

		twilioEntries = entries
		twilioIdx = make(map[int]int, len(entries))
		for i, e := range entries {
			if _, exists := twilioIdx[e.Code]; !exists {
				twilioIdx[e.Code] = i
			}
		}
	})
}

func twilioEntryToRule(e twilioEntry) Rule {
	title := fmt.Sprintf("%d: %s", e.Code, e.Message)
	if e.Product != "" {
		title = fmt.Sprintf("%d: %s (%s)", e.Code, e.Message, e.Product)
	}
	return Rule{
		ID:          fmt.Sprintf("twilio_%d", e.Code),
		Provider:    "Twilio",
		PatternRaw:  fmt.Sprintf(`\b%d\b`, e.Code),
		Title:       title,
		Explanation: e.Description,
		Action:      e.Solutions,
	}
}

func hasAdjacentDot(s string, start, end int) bool {
	if start > 0 && s[start-1] == '.' {
		return true
	}
	if end < len(s) && s[end] == '.' {
		return true
	}
	return false
}

func collectCandidateCodes(clean string, re *regexp.Regexp) []int {
	locs := re.FindAllStringSubmatchIndex(clean, -1)
	if len(locs) == 0 {
		return nil
	}
	var out []int
	for _, loc := range locs {
		gStart, gEnd := loc[2], loc[3]
		if hasAdjacentDot(clean, gStart, gEnd) {
			continue
		}
		code, err := strconv.Atoi(clean[gStart:gEnd])
		if err != nil {
			continue
		}
		out = append(out, code)
	}
	return out
}

func matchTwilioCodes(clean string) []Rule {
	// Fast exit: avoid decompressing the embedded gzip catalog unless a candidate
	// 5-6 digit code (not part of a dotted code) or explicit "twilio" keyword appears.
	longCandidates := collectCandidateCodes(clean, twilioLongTokenRe)
	var shortCandidates []int
	if twilioMentionRe.MatchString(clean) {
		shortCandidates = collectCandidateCodes(clean, twilioShortTokenRe)
	}
	if len(longCandidates) == 0 && len(shortCandidates) == 0 {
		return nil
	}

	loadTwilioCatalog()
	if len(twilioIdx) == 0 {
		return nil
	}

	var matches []Rule
	seen := make(map[int]bool, len(longCandidates)+len(shortCandidates))

	for _, code := range longCandidates {
		if seen[code] {
			continue
		}
		if idx, ok := twilioIdx[code]; ok {
			seen[code] = true
			matches = append(matches, twilioEntryToRule(twilioEntries[idx]))
		}
	}
	for _, code := range shortCandidates {
		if seen[code] {
			continue
		}
		if idx, ok := twilioIdx[code]; ok {
			seen[code] = true
			matches = append(matches, twilioEntryToRule(twilioEntries[idx]))
		}
	}

	return matches
}

// TwilioRuleCount returns the number of loaded official Twilio diagnostic codes.
func TwilioRuleCount() int {
	loadTwilioCatalog()
	return len(twilioEntries)
}

// GetTwilioRules returns all loaded official Twilio rules sorted ascending by error code.
func GetTwilioRules() []Rule {
	loadTwilioCatalog()
	out := make([]Rule, 0, len(twilioEntries))
	for _, e := range twilioEntries {
		out = append(out, twilioEntryToRule(e))
	}
	return out
}
