package commands

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

// captureStdout runs fn with os.Stdout redirected to a pipe and returns what it
// wrote. The terminal path of explain prints with fmt.Printf, so the command's
// own output writer does not see it.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()

	fn()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// terminalExplain runs explain without --json and returns what it printed.
func terminalExplain(t *testing.T, input string) string {
	t.Helper()
	return captureStdout(t, func() {
		if _, err := runExplain(t, "", input); err != nil {
			t.Fatalf("explain: %v", err)
		}
	})
}

// A developer pipes log lines, headers and URLs into explain, so the input can
// hold a live credential that is in neither their .env nor their environment. The
// terminal output of an unmatched input must not echo it back.
func TestExplainNonJSONUnmatchedScrubsInlineCredentials(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		leak  string
	}{
		{"bearer header", "zzz-no-such-rule Authorization: Bearer sk_live_9d2c7b41", "sk_live_9d2c7b41"},
		{"bare bearer", "zzz-no-such-rule bearer sk_live_9d2c7b41", "sk_live_9d2c7b41"},
		{"basic header", "zzz-no-such-rule Authorization: Basic dXNlcjpzeW50aGV0aWM=", "dXNlcjpzeW50aGV0aWM="},
		{"discord webhook", "zzz-no-such-rule https://discord.com/api/webhooks/123456/synthetic-webhook-token", "synthetic-webhook-token"},
		{"slack webhook", "zzz-no-such-rule https://hooks.slack.com/services/T00SYNTH/B00SYNTH/synthetic-token", "synthetic-token"},
		{"apikey header", "zzz-no-such-rule apiKey: synthetic-at-secret", "synthetic-at-secret"},
		{"x-api-key header", "zzz-no-such-rule x-api-key: synthetic-openai-secret", "synthetic-openai-secret"},
		{"api-key header", "zzz-no-such-rule api-key: synthetic-brevo-secret", "synthetic-brevo-secret"},
		{"json api_key", `zzz-no-such-rule {"api_key": "synthetic-json-secret"}`, "synthetic-json-secret"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := terminalExplain(t, tc.input)
			if !strings.Contains(out, "No matching diagnostic rule") {
				t.Fatalf("the input matched a rule, so this test checks nothing: %q", out)
			}
			if strings.Contains(out, tc.leak) {
				t.Fatalf("terminal output echoed %q: %q", tc.leak, out)
			}
			if !strings.Contains(out, "[REDACTED]") {
				t.Fatalf("terminal output did not mark the redaction: %q", out)
			}
		})
	}
}

// A credential the developer does have in their environment is scrubbed by value,
// which is what covers the SID that names the Twilio account.
func TestExplainScrubsEnvironmentSecretInTerminalAndJSON(t *testing.T) {
	const sid = "ACsynthetic00000000000000000000000"
	t.Setenv("TWILIO_ACCOUNT_SID", sid)
	input := "zzz-no-such-rule for account " + sid

	terminal := terminalExplain(t, input)
	if !strings.Contains(terminal, "No matching diagnostic rule") {
		t.Fatalf("the input matched a rule, so this test checks nothing: %q", terminal)
	}
	if strings.Contains(terminal, sid) {
		t.Fatalf("terminal output echoed the account sid: %q", terminal)
	}

	out, err := runExplain(t, "", "--json", input)
	if err != nil {
		t.Fatalf("explain --json: %v", err)
	}
	var doc explainJSONDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if strings.Contains(doc.Input, sid) {
		t.Fatalf("JSON input echoed the account sid: %q", doc.Input)
	}
}

func TestExplainSecretNameReMatchesSidNames(t *testing.T) {
	for _, name := range []string{"TWILIO_ACCOUNT_SID", "TWILIO_SID", "PAYSTACK_SECRET_KEY", "OPENAI_API_KEY", "WEBHOOK_URL"} {
		if !explainSecretNameRe.MatchString(name) {
			t.Errorf("%s should be collected for scrubbing", name)
		}
	}
	for _, name := range []string{"SESSION_ID", "PATH", "HOME"} {
		if explainSecretNameRe.MatchString(name) {
			t.Errorf("%s should not be collected for scrubbing", name)
		}
	}
}
