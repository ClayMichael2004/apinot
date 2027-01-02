package commands

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// runExplain executes the explain command with an isolated stdin, stdout and flag state.
func runExplain(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	flagExplainList = false
	flagExplainAll = false
	flagExplainJSON = false
	flagExplainProvider = ""

	oldStdin := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(stdin); err != nil {
		t.Fatal(err)
	}
	w.Close()
	os.Stdin = r

	t.Cleanup(func() {
		flagExplainList = false
		flagExplainAll = false
		flagExplainJSON = false
		flagExplainProvider = ""
		r.Close()
		os.Stdin = oldStdin
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})

	buf := &bytes.Buffer{}
	rootCmd.SetOut(buf)
	rootCmd.SetErr(buf)
	rootCmd.SetArgs(append([]string{"explain"}, args...))
	err = rootCmd.Execute()
	return buf.String(), err
}

type explainJSONDoc struct {
	Input   string `json:"input"`
	Matched bool   `json:"matched"`
	Results []struct {
		ID          string `json:"id"`
		Provider    string `json:"provider"`
		Pattern     string `json:"pattern"`
		Title       string `json:"title"`
		Explanation string `json:"explanation"`
		Action      string `json:"action"`
	} `json:"results"`
}

func TestExplainJSONMatched(t *testing.T) {
	out, err := runExplain(t, "", "--json", "ResultCode: 1037")
	if err != nil {
		t.Fatalf("explain --json: %v", err)
	}
	var doc explainJSONDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if !doc.Matched {
		t.Fatalf("matched = false, want true\n%s", out)
	}
	if len(doc.Results) == 0 {
		t.Fatal("results is empty, want at least one rule")
	}
	first := doc.Results[0]
	if first.ID == "" || first.Provider == "" || first.Pattern == "" || first.Title == "" || first.Explanation == "" || first.Action == "" {
		t.Fatalf("result has empty fields: %+v", first)
	}
	if doc.Input != "ResultCode: 1037" {
		t.Fatalf("input = %q, want the original argument", doc.Input)
	}
}

func TestExplainJSONUnmatched(t *testing.T) {
	out, err := runExplain(t, "", "--json", "totally unknown glitch")
	if err != nil {
		t.Fatalf("explain --json: %v", err)
	}
	var doc explainJSONDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if doc.Matched {
		t.Fatalf("matched = true, want false\n%s", out)
	}
	if doc.Results == nil || len(doc.Results) != 0 {
		t.Fatalf("results = %v, want an empty array", doc.Results)
	}
}

func TestExplainJSONPipedStdin(t *testing.T) {
	out, err := runExplain(t, "ResultCode: 1037\n", "-j")
	if err != nil {
		t.Fatalf("explain -j: %v", err)
	}
	var doc explainJSONDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if !doc.Matched || len(doc.Results) == 0 {
		t.Fatalf("piped stdin did not match: %s", out)
	}
}

func TestExplainJSONScrubsSecrets(t *testing.T) {
	const secret = "sk-live-secret-abc123"
	t.Setenv("SYNTHETIC_API_KEY", secret)

	out, err := runExplain(t, "", "--json", "401 unauthorized key "+secret)
	if err != nil {
		t.Fatalf("explain --json: %v", err)
	}
	if strings.Contains(out, secret) {
		t.Fatalf("secret leaked into JSON output: %s", out)
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("secret was not redacted: %s", out)
	}
}

func TestExplainJSONSanitizesInlineQuerySecrets(t *testing.T) {
	const secret = "inlinesecretvalue9b7d"
	out, err := runExplain(t, "", "--json", "401 unauthorized https://api.example.com/v1/messages?api_key="+secret)
	if err != nil {
		t.Fatalf("explain --json: %v", err)
	}
	if strings.Contains(out, secret) {
		t.Fatalf("inline query secret leaked into JSON output: %s", out)
	}
	if !strings.Contains(out, "api_key=***") {
		t.Fatalf("inline query secret was not masked: %s", out)
	}
}

func TestExplainJSONSummary(t *testing.T) {
	out, err := runExplain(t, "", "--json")
	if err != nil {
		t.Fatalf("explain --json: %v", err)
	}
	var doc struct {
		Command    string `json:"command"`
		TotalRules int    `json:"total_rules"`
		Providers  []struct {
			Provider string `json:"provider"`
			Count    int    `json:"count"`
		} `json:"providers"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if doc.Command != "summary" {
		t.Fatalf("command = %q, want summary", doc.Command)
	}
	if doc.TotalRules == 0 || len(doc.Providers) == 0 {
		t.Fatalf("summary is empty: %+v", doc)
	}
	sum := 0
	for _, p := range doc.Providers {
		if p.Provider == "" || p.Count == 0 {
			t.Fatalf("provider entry is incomplete: %+v", p)
		}
		sum += p.Count
	}
	if sum != doc.TotalRules {
		t.Fatalf("provider counts sum to %d, total_rules = %d", sum, doc.TotalRules)
	}
}

type explainListDoc struct {
	Command     string `json:"command"`
	Scope       string `json:"scope"`
	Provider    string `json:"provider"`
	Filter      string `json:"filter"`
	Count       int    `json:"count"`
	TwilioCount int    `json:"twilio_count"`
	Rules       []struct {
		ID       string `json:"id"`
		Provider string `json:"provider"`
		Pattern  string `json:"pattern"`
		Title    string `json:"title"`
	} `json:"rules"`
}

func TestExplainJSONList(t *testing.T) {
	out, err := runExplain(t, "", "--list", "--json")
	if err != nil {
		t.Fatalf("explain --list --json: %v", err)
	}
	var core explainListDoc
	if err := json.Unmarshal([]byte(out), &core); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if core.Command != "list" || core.Scope != "core" {
		t.Fatalf("command/scope = %q/%q, want list/core", core.Command, core.Scope)
	}
	if core.Count != len(core.Rules) || core.Count == 0 {
		t.Fatalf("count = %d with %d rules, want matching non-zero", core.Count, len(core.Rules))
	}
	if core.TwilioCount == 0 {
		t.Fatal("twilio_count = 0, want the official Twilio catalog size")
	}

	out, err = runExplain(t, "", "--list", "--json", "--all")
	if err != nil {
		t.Fatalf("explain --list --json --all: %v", err)
	}
	var all explainListDoc
	if err := json.Unmarshal([]byte(out), &all); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if all.Scope != "all" || all.Count != len(all.Rules) || all.Count <= core.Count {
		t.Fatalf("all scope = %q with %d rules, want more rules than core (%d)", all.Scope, all.Count, core.Count)
	}
}

func TestExplainJSONListFilter(t *testing.T) {
	out, err := runExplain(t, "", "--list", "--json", "twilio")
	if err != nil {
		t.Fatalf("explain --list --json twilio: %v", err)
	}
	var doc explainListDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if doc.Filter != "twilio" || doc.Count == 0 || doc.Count != len(doc.Rules) {
		t.Fatalf("filter = %q, count = %d, rules = %d, want a non-empty twilio list", doc.Filter, doc.Count, len(doc.Rules))
	}
}
