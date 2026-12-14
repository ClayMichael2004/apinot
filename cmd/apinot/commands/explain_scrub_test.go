package commands

import (
	"bytes"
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
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// A developer pipes log lines, headers and URLs into explain, so the input can
// hold a live credential. The terminal output of an unmatched input must not echo
// it back; the JSON document already scrubbed it.
func TestExplainNonJSONUnmatchedScrubsSecrets(t *testing.T) {
	const secret = "sk_test_synthetic_4f9a2b7c1d"
	t.Setenv("PAYSTACK_SECRET_KEY", secret)

	input := "zzz-no-such-rule Authorization: Bearer " + secret
	out := captureStdout(t, func() {
		if _, err := runExplain(t, "", input); err != nil {
			t.Fatalf("explain: %v", err)
		}
	})
	if !strings.Contains(out, "No matching diagnostic rule") {
		t.Fatalf("the input matched a rule, so this test checks nothing: %q", out)
	}
	if strings.Contains(out, secret) {
		t.Fatalf("terminal output echoed the secret: %q", out)
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("terminal output did not mark the redaction: %q", out)
	}
}

// Twilio account SIDs are credentials too, and their environment variable names
// end in account_sid or sid rather than key or token.
func TestExplainNonJSONUnmatchedScrubsTwilioSid(t *testing.T) {
	const sid = "ACsynthetic00000000000000000000000"
	t.Setenv("TWILIO_ACCOUNT_SID", sid)

	out := captureStdout(t, func() {
		if _, err := runExplain(t, "", "zzz-no-such-rule for account "+sid); err != nil {
			t.Fatalf("explain: %v", err)
		}
	})
	if !strings.Contains(out, "No matching diagnostic rule") {
		t.Fatalf("the input matched a rule, so this test checks nothing: %q", out)
	}
	if strings.Contains(out, sid) {
		t.Fatalf("terminal output echoed the account sid: %q", out)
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
