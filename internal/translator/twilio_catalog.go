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
	"strings"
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
	twilioLineHintRe   = regexp.MustCompile(`(?i)\b(?:twilio|err(?:or)?|fail(?:ed|ure)?|warn(?:ing)?|exception|code|sms|whatsapp|verify|sip|callback|webhook|sid)\b`)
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

func collectCandidateCodes(segment string, re *regexp.Regexp) []int {
	locs := re.FindAllStringSubmatchIndex(segment, -1)
	if len(locs) == 0 {
		return nil
	}
	var out []int
	for _, loc := range locs {
		gStart, gEnd := loc[2], loc[3]
		if hasAdjacentDot(segment, gStart, gEnd) {
			continue
		}
		code, err := strconv.Atoi(segment[gStart:gEnd])
		if err != nil {
			continue
		}
		out = append(out, code)
	}
	return out
}

func extractTwilioCandidates(clean, lower string) ([]int, []int) {
	// For multi-line piped logs, scan ASCII digit runs in one linear pass and SIMD-search "twilio"
	// so healthy HTTP log lines never execute RE2 regexes.
	if strings.Contains(clean, "\n") {
		var longCands, shortCands []int

		for i := 0; i < len(clean); {
			b := clean[i]
			if b < '1' || b > '9' {
				i++
				continue
			}
			if i > 0 && (isASCIIWordByte(clean[i-1]) || clean[i-1] == '.') {
				for i < len(clean) && (isASCIIWordByte(clean[i]) || clean[i] == '.') {
					i++
				}
				continue
			}
			j := i + 1
			for j < len(clean) && clean[j] >= '0' && clean[j] <= '9' {
				j++
			}
			length := j - i
			if (length == 5 || length == 6) && (j == len(clean) || (!isASCIIWordByte(clean[j]) && clean[j] != '.')) {
				lineStart, lineEnd := lineBoundsAt(clean, i)
				if twilioLineHintRe.MatchString(clean[lineStart:lineEnd]) {
					if code, err := strconv.Atoi(clean[i:j]); err == nil {
						longCands = append(longCands, code)
					}
				}
			}
			i = j
		}

		if len(lower) == len(clean) {
			off := 0
			for off < len(lower) {
				rel := strings.Index(lower[off:], "twilio")
				if rel < 0 {
					break
				}
				pos := off + rel
				lineStart, lineEnd := lineBoundsAt(clean, pos)
				if twilioMentionRe.MatchString(clean[lineStart:lineEnd]) {
					if c := collectCandidateCodes(clean[lineStart:lineEnd], twilioShortTokenRe); len(c) > 0 {
						shortCands = append(shortCands, c...)
					}
				}
				off = lineEnd + 1
			}
		} else {
			for _, loc := range twilioMentionRe.FindAllStringIndex(clean, -1) {
				lineStart, lineEnd := lineBoundsAt(clean, loc[0])
				if c := collectCandidateCodes(clean[lineStart:lineEnd], twilioShortTokenRe); len(c) > 0 {
					shortCands = append(shortCands, c...)
				}
			}
		}
		return longCands, shortCands
	}

	longCands := collectCandidateCodes(clean, twilioLongTokenRe)
	var shortCands []int
	if twilioMentionRe.MatchString(clean) {
		shortCands = collectCandidateCodes(clean, twilioShortTokenRe)
	}
	return longCands, shortCands
}

func matchTwilioCodes(clean, lower string) []Rule {
	// Fast exit: avoid decompressing the embedded gzip catalog unless candidate tokens exist.
	longCandidates, shortCandidates := extractTwilioCandidates(clean, lower)
	if len(longCandidates) == 0 && len(shortCandidates) == 0 {
		return nil
	}
	return matchTwilioCandidates(longCandidates, shortCandidates)
}

// matchTwilioCodesScoped is the explicit --provider twilio lookup: a bare short
// code like 400 is unambiguous once the caller names Twilio, so it does not
// need the "twilio" mention the unscoped scanner requires.
func matchTwilioCodesScoped(clean, lower string) []Rule {
	longCandidates, shortCandidates := extractTwilioCandidates(clean, lower)
	if len(longCandidates) == 0 && len(shortCandidates) == 0 {
		shortCandidates = collectCandidateCodes(clean, twilioShortTokenRe)
	}
	if len(longCandidates) == 0 && len(shortCandidates) == 0 {
		return nil
	}
	return matchTwilioCandidates(longCandidates, shortCandidates)
}

func matchTwilioCandidates(longCandidates, shortCandidates []int) []Rule {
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
