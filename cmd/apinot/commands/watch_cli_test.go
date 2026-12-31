package commands

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/alert"
)

func resetWatchFlags() {
	flagWatchInterval = "15m"
	flagWatchNotify = true
	flagWatchWebhook = ""
	flagWatchCooldown = "4h"
	flagWatchOnce = false
	flagWatchTest = false
	flagWatchSave = false
	flagWatchStrict = false
	flagWatchQuiet = false
	flagWatchTimeout = 6000
	flagWatchDir = "."
	flagWatchThresholds = nil
	flagWatchStateFile = alert.DefaultStatePath()
	flagWatchConfig = ""
	flagWatchEnvFile = ""
	flagWatchNoDotenv = false
	flagWatchProviders = nil
	flagWatchTags = nil
	flagWatchFailOn = ""
	resetCommandFlagSet(watchCmd, []string{
		"interval", "notify", "webhook", "cooldown", "once", "test", "save",
		"strict", "quiet", "timeout", "dir", "threshold", "state-file",
		"config", "env-file", "no-dotenv", "provider", "tag", "fail-on",
	})
}

func runWatch(t *testing.T, args ...string) (string, error) {
	t.Helper()
	resetWatchFlags()
	t.Cleanup(resetWatchFlags)
	return executeRootCaptured(t, args...)
}

func TestWatchFlagValidation(t *testing.T) {
	isolateCommandEnv(t)
	dir := t.TempDir()

	cases := []struct {
		name    string
		args    []string
		wantErr string
		leak    string
	}{
		{
			name:    "zero timeout",
			args:    []string{"watch", "--timeout", "0", "--dir", dir},
			wantErr: "--timeout must be greater than 0",
		},
		{
			name:    "negative timeout",
			args:    []string{"watch", "--timeout=-5", "--dir", dir},
			wantErr: "--timeout must be greater than 0",
		},
		{
			name:    "invalid interval",
			args:    []string{"watch", "--interval", "not-a-duration", "--dir", dir},
			wantErr: "invalid interval",
		},
		{
			name:    "zero interval",
			args:    []string{"watch", "--interval", "0s", "--dir", dir},
			wantErr: "interval must be greater than 0",
		},
		{
			name:    "invalid cooldown",
			args:    []string{"watch", "--cooldown", "nope", "--dir", dir},
			wantErr: "invalid cooldown",
		},
		{
			name:    "zero cooldown",
			args:    []string{"watch", "--cooldown", "0s", "--dir", dir},
			wantErr: "cooldown must be greater than 0",
		},
		{
			name:    "invalid fail-on",
			args:    []string{"watch", "--fail-on", "danger", "--dir", dir},
			wantErr: "invalid --fail-on value",
		},
		{
			name:    "remote http webhook",
			args:    []string{"watch", "--webhook", "http://hooks.example.com/hook/fake_watch_secret_777777", "--dir", dir},
			wantErr: "non-localhost webhook URL must use https",
			leak:    "fake_watch_secret_777777",
		},
		{
			name:    "metadata webhook",
			args:    []string{"watch", "--webhook", "http://169.254.169.254/latest/meta-data/fake_watch_secret_888888", "--dir", dir},
			wantErr: "blocked",
			leak:    "fake_watch_secret_888888",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runWatch(t, tc.args...)
			if err == nil {
				t.Fatalf("expected error containing %q, got output:\n%s", tc.wantErr, out)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantErr)
			}
			if tc.leak != "" && (strings.Contains(err.Error(), tc.leak) || strings.Contains(out, tc.leak)) {
				t.Fatalf("error leaked webhook secret %q: err=%v out=%s", tc.leak, err, out)
			}
		})
	}
}

func TestWatchOnceEmptyAndExitCodes(t *testing.T) {
	isolateCommandEnv(t)
	dir := t.TempDir()

	out, err := runWatch(t, "watch", "--once", "--dir", dir, "--notify=false", "--state-file=")
	if err != nil {
		t.Fatalf("watch --once empty failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Completed single watch cycle (--once). Exiting.") {
		t.Fatalf("expected --once completion message, got:\n%s", out)
	}
	if !strings.Contains(out, "No active provider credentials detected") {
		t.Fatalf("expected empty-provider summary, got:\n%s", out)
	}

	_, err = runWatch(t, "watch", "--once", "--dir", dir, "--notify=false", "--state-file=", "--strict")
	assertExitCode(t, err, 1)

	_, err = runWatch(t, "watch", "--once", "--dir", dir, "--notify=false", "--state-file=", "--fail-on", "critical")
	assertExitCode(t, err, 1)

	_, err = runWatch(t, "watch", "--once", "--dir", dir, "--notify=false", "--state-file=", "--fail-on", "warn")
	assertExitCode(t, err, 1)
}

func TestWatchTestWebhookCycleAndFailure(t *testing.T) {
	isolateCommandEnv(t)
	dir := t.TempDir()

	var calls int32
	received := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		body, _ := io.ReadAll(r.Body)
		select {
		case received <- r.Method + " " + string(body):
		default:
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	out, err := runWatch(t, "watch", "--test", "--notify=false", "--dir", dir, "--state-file=", "--webhook", server.URL)
	if err != nil {
		t.Fatalf("watch --test with mocked webhook failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Sending test alert...") || !strings.Contains(out, "Test alert sent to cli") {
		t.Fatalf("expected test alert success output, got:\n%s", out)
	}
	if strings.Contains(out, server.URL) {
		t.Fatalf("watch --test echoed raw webhook URL:\n%s", out)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected 1 webhook request, got %d", got)
	}
	select {
	case req := <-received:
		if !strings.HasPrefix(req, http.MethodPost+" ") {
			t.Fatalf("expected POST request, got %q", req)
		}
		if !strings.Contains(req, `"test_connection"`) {
			t.Fatalf("expected test_connection payload, got %q", req)
		}
	default:
		t.Fatalf("expected webhook request payload to be received")
	}

	badServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer badServer.Close()

	_, err = runWatch(t, "watch", "--test", "--notify=false", "--dir", dir, "--state-file=", "--webhook", badServer.URL)
	if err == nil {
		t.Fatalf("expected test alert delivery failure for HTTP 400")
	}
	if !strings.Contains(err.Error(), "test alert delivery failed") || !strings.Contains(err.Error(), "HTTP 400") {
		t.Fatalf("unexpected delivery failure error: %v", err)
	}

	_, err = runWatch(t, "watch", "--test", "--notify=false", "--dir", dir, "--state-file=")
	if err == nil || !strings.Contains(err.Error(), "no notification channels succeeded or configured") {
		t.Fatalf("expected no-channel error, got %v", err)
	}
}
