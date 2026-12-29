package alert

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ClayMichael2004/apinot/internal/buildinfo"
	"github.com/ClayMichael2004/apinot/internal/model"
)

func TestWebhookPayloadFormatters(t *testing.T) {
	res := model.ProviderResult{
		ID:         "paystack",
		Name:       "Paystack",
		Category:   "Payouts / Merchant",
		Status:     model.StatusCritical,
		Value:      "KES 0.00",
		Details:    "Zero balance",
		Suggestion: "Top up Paystack settlement balance",
	}

	slackRaw, err := formatSlackPayload(res)
	if err != nil {
		t.Fatalf("formatSlackPayload error: %v", err)
	}
	var slackObj map[string]interface{}
	if err := json.Unmarshal(slackRaw, &slackObj); err != nil {
		t.Fatalf("invalid slack JSON: %v", err)
	}
	if _, ok := slackObj["attachments"]; !ok {
		t.Fatalf("expected Slack payload to include attachments, got: %s", string(slackRaw))
	}
	if !strings.Contains(string(slackRaw), "Top up Paystack") {
		t.Fatalf("expected Slack payload to include Suggestion fix, got: %s", string(slackRaw))
	}

	discordRaw, err := formatDiscordPayload(res)
	if err != nil {
		t.Fatalf("formatDiscordPayload error: %v", err)
	}
	var discordObj map[string]interface{}
	if err := json.Unmarshal(discordRaw, &discordObj); err != nil {
		t.Fatalf("invalid discord JSON: %v", err)
	}
	if _, ok := discordObj["embeds"]; !ok {
		t.Fatalf("expected Discord payload to include embeds, got: %s", string(discordRaw))
	}
	if !strings.Contains(string(discordRaw), "Top up Paystack") {
		t.Fatalf("expected Discord payload to include Suggestion fix, got: %s", string(discordRaw))
	}

	genericRaw, err := formatGenericPayload(res)
	if err != nil {
		t.Fatalf("formatGenericPayload error: %v", err)
	}
	if !strings.Contains(string(genericRaw), `"event":"apinot.alert"`) || !strings.Contains(string(genericRaw), `"action":"Top up Paystack`) {
		t.Fatalf("expected generic payload event and action fields, got: %s", string(genericRaw))
	}
}

func TestIsHeadlessDetection(t *testing.T) {
	t.Setenv("APINOT_HEADLESS", "1")
	if !IsHeadless() {
		t.Fatalf("expected IsHeadless=true when APINOT_HEADLESS=1")
	}
}

func TestWebhookRetriesTransientErrorsAndSkips400(t *testing.T) {
	orig := webhookBackoff
	webhookBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { webhookBackoff = orig }()

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		switch n {
		case 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		case 2:
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	res := model.ProviderResult{ID: "paystack", Name: "Paystack", Status: model.StatusCritical, Value: "KES 0.00"}
	if err := SendWebhook(context.Background(), srv.Client(), srv.URL, res); err != nil {
		t.Fatalf("expected SendWebhook to recover on 3rd attempt, got: %v", err)
	}
	if attempts.Load() != 3 {
		t.Fatalf("expected 3 attempts (503 -> 429 -> 200), got %d", attempts.Load())
	}

	// Non-retryable 400 Bad Request must stop after 1 attempt
	var badAttempts atomic.Int32
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		badAttempts.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer badSrv.Close()

	if err := SendWebhook(context.Background(), badSrv.Client(), badSrv.URL, res); err == nil {
		t.Fatalf("expected HTTP 400 to return an error")
	}
	if badAttempts.Load() != 1 {
		t.Fatalf("expected 400 Bad Request not to retry, got %d attempts", badAttempts.Load())
	}
}

func TestDiscordDescriptionTruncatedUnder4096AndRecoveryPayload(t *testing.T) {
	hugeErr := strings.Repeat("x", 6000)
	res := model.ProviderResult{
		ID:         "paystack",
		Name:       "Paystack",
		Category:   "Payouts",
		Status:     model.StatusOK,
		Value:      "KES 10,000.00",
		Error:      hugeErr,
		Suggestion: "All good",
	}

	discordRaw, err := formatDiscordPayloadEvent(res, true)
	if err != nil {
		t.Fatalf("formatDiscordPayloadEvent error: %v", err)
	}
	var payload struct {
		Embeds []struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"embeds"`
	}
	if err := json.Unmarshal(discordRaw, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Embeds) != 1 || !strings.Contains(payload.Embeds[0].Title, "RECOVERED") {
		t.Fatalf("expected RECOVERED title, got %+v", payload.Embeds)
	}
	if len([]rune(payload.Embeds[0].Description)) > 4096 {
		t.Fatalf("expected Discord embed description <= 4096, got %d", len([]rune(payload.Embeds[0].Description)))
	}

	genericRaw, _ := formatGenericPayloadEvent(res, true)
	if !strings.Contains(string(genericRaw), `"event":"apinot.recovery"`) {
		t.Fatalf("expected apinot.recovery event in generic payload, got %s", string(genericRaw))
	}
}

func TestSendWebhookUsesBuildVersionUserAgent(t *testing.T) {
	t.Cleanup(func() { buildinfo.SetVersion(buildinfo.DefaultVersion) })
	buildinfo.SetVersion("v0.1.4")

	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	res := model.ProviderResult{
		ID:       "paystack",
		Name:     "Paystack",
		Category: "Payouts",
		Status:   model.StatusCritical,
		Value:    "KES 0.00",
	}
	if err := SendWebhook(context.Background(), srv.Client(), srv.URL, res); err != nil {
		t.Fatalf("SendWebhook error: %v", err)
	}
	if gotUA != "apinot-AlertEngine/0.1.4" {
		t.Fatalf("User-Agent = %q, want %q", gotUA, "apinot-AlertEngine/0.1.4")
	}
}

type fakeWebhookResolver struct {
	answers []string
	err     error
	calls   int
}

func (r *fakeWebhookResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	r.calls++
	if r.err != nil {
		return nil, r.err
	}
	addrs := make([]net.IPAddr, 0, len(r.answers))
	for _, answer := range r.answers {
		addrs = append(addrs, net.IPAddr{IP: net.ParseIP(answer)})
	}
	return addrs, nil
}

type recordingWebhookDialer struct {
	addresses []string
}

func (d *recordingWebhookDialer) dial(_ context.Context, _ string, address string) (net.Conn, error) {
	d.addresses = append(d.addresses, address)
	client, server := net.Pipe()
	_ = server.Close()
	return client, nil
}

func dialWebhookWithFakes(resolver *fakeWebhookResolver, dialer *recordingWebhookDialer, address string) (net.Conn, error) {
	client := newWebhookClientWith(resolver, dialer.dial)
	transport := client.Transport.(*http.Transport)
	return transport.DialContext(context.Background(), "tcp", address)
}

func TestWebhookDialBlocksReboundAddresses(t *testing.T) {
	tests := []struct {
		name     string
		resolved string
	}{
		{name: "cloud metadata IPv4", resolved: "169.254.169.254"},
		{name: "link-local IPv4", resolved: "169.254.10.20"},
		{name: "link-local IPv6", resolved: "fe80::1"},
		{name: "cloud metadata IPv6", resolved: "fd00:ec2::254"},
		{name: "Alibaba metadata IPv4", resolved: "100.100.100.200"},
		{name: "unspecified IPv4", resolved: "0.0.0.0"},
		{name: "unspecified IPv6", resolved: "::"},
		{name: "multicast IPv4", resolved: "224.0.0.1"},
		{name: "multicast IPv6", resolved: "ff02::1"},
		{name: "loopback rebind IPv4", resolved: "127.0.0.1"},
		{name: "loopback rebind IPv6", resolved: "::1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resolver := &fakeWebhookResolver{answers: []string{tc.resolved}}
			dialer := &recordingWebhookDialer{}
			conn, err := dialWebhookWithFakes(resolver, dialer, "hooks.example.com:443")
			if err == nil {
				_ = conn.Close()
				t.Fatalf("expected dial to %s to be blocked", tc.resolved)
			}
			if len(dialer.addresses) != 0 {
				t.Fatalf("dialer called for blocked address: %v", dialer.addresses)
			}
		})
	}
}

func TestWebhookDialAllowsValidatedAddresses(t *testing.T) {
	tests := []struct {
		name     string
		address  string
		resolved []string
		wantDial string
	}{
		{name: "public IPv4", address: "hooks.example.com:443", resolved: []string{"93.184.216.34"}, wantDial: "93.184.216.34:443"},
		{name: "public IPv6", address: "hooks.example.com:443", resolved: []string{"2606:2800:220:1:248:1893:25c8:1946"}, wantDial: "[2606:2800:220:1:248:1893:25c8:1946]:443"},
		{name: "RFC1918 10", address: "hooks.example.com:8443", resolved: []string{"10.0.0.5"}, wantDial: "10.0.0.5:8443"},
		{name: "RFC1918 192.168", address: "hooks.example.com:8443", resolved: []string{"192.168.1.10"}, wantDial: "192.168.1.10:8443"},
		{name: "explicit loopback", address: "127.0.0.1:8080", wantDial: "127.0.0.1:8080"},
		{name: "explicit localhost", address: "localhost:8080", resolved: []string{"::1"}, wantDial: "[::1]:8080"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resolver := &fakeWebhookResolver{answers: tc.resolved}
			dialer := &recordingWebhookDialer{}
			conn, err := dialWebhookWithFakes(resolver, dialer, tc.address)
			if err != nil {
				t.Fatalf("dial error: %v", err)
			}
			_ = conn.Close()
			if len(dialer.addresses) != 1 || dialer.addresses[0] != tc.wantDial {
				t.Fatalf("dialed %v, want [%s]", dialer.addresses, tc.wantDial)
			}
			if tc.resolved == nil && resolver.calls != 0 {
				t.Fatalf("explicit IP should not use DNS, resolver calls = %d", resolver.calls)
			}
		})
	}
}

func TestWebhookDialFailsClosed(t *testing.T) {
	tests := []struct {
		name     string
		resolver *fakeWebhookResolver
	}{
		{name: "mixed public and metadata answers", resolver: &fakeWebhookResolver{answers: []string{"93.184.216.34", "169.254.169.254"}}},
		{name: "resolver error", resolver: &fakeWebhookResolver{err: errors.New("DNS unavailable")}},
		{name: "no answers", resolver: &fakeWebhookResolver{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dialer := &recordingWebhookDialer{}
			conn, err := dialWebhookWithFakes(tc.resolver, dialer, "hooks.example.com:443")
			if err == nil {
				_ = conn.Close()
				t.Fatal("expected dial to fail closed")
			}
			if len(dialer.addresses) != 0 {
				t.Fatalf("dialer called despite failed validation: %v", dialer.addresses)
			}
		})
	}
}

func TestWebhookClientsShareDialProtection(t *testing.T) {
	manager := NewManager(Options{})
	clients := map[string]*http.Client{
		"default": defaultWebhookClient,
		"manager": manager.client,
	}
	for name, client := range clients {
		if client.Timeout != 5*time.Second {
			t.Fatalf("%s client timeout = %v, want 5s", name, client.Timeout)
		}
		transport, ok := client.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("%s client transport = %T, want *http.Transport", name, client.Transport)
		}
		if transport.DialContext == nil {
			t.Fatalf("%s client has no validating DialContext", name)
		}
		if transport.TLSClientConfig == nil || transport.TLSClientConfig.MinVersion != tls.VersionTLS12 {
			t.Fatalf("%s client does not require TLS 1.2", name)
		}
		if client.CheckRedirect == nil || client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
			t.Fatalf("%s client follows redirects", name)
		}
	}
}

func TestWebhookBlockedDialDoesNotLeakSecret(t *testing.T) {
	orig := webhookBackoff
	webhookBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { webhookBackoff = orig }()

	client := newWebhookClient()
	client.Transport.(*http.Transport).Proxy = nil
	err := SendWebhook(context.Background(), client, "http://169.254.169.254/super-secret-value?token=super-secret-value", model.ProviderResult{ID: "x", Name: "X", Status: model.StatusCritical})
	if err == nil {
		t.Fatal("expected metadata webhook dial to be blocked")
	}
	if strings.Contains(err.Error(), "super-secret-value") {
		t.Fatalf("blocked webhook error leaked secret: %v", err)
	}
}

func TestWebhookRetryDelayHTTPDate(t *testing.T) {
	fallback := 250 * time.Millisecond

	// RFC 9110 allows Retry-After as an HTTP-date, not only delay-seconds.
	future := time.Now().Add(3 * time.Second).UTC().Format(http.TimeFormat)
	resp := &http.Response{Header: http.Header{"Retry-After": []string{future}}}
	if got := webhookRetryDelay(resp, fallback); got <= time.Second || got > 3*time.Second {
		t.Fatalf("expected HTTP-date Retry-After delay in (1s, 3s], got %s", got)
	}

	// A far-future date is capped like a large delay-seconds value.
	far := time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)
	resp = &http.Response{Header: http.Header{"Retry-After": []string{far}}}
	if got := webhookRetryDelay(resp, fallback); got != 5*time.Second {
		t.Fatalf("expected far-future HTTP-date capped at 5s, got %s", got)
	}

	// A past date does not shorten the normal fallback backoff.
	past := time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)
	resp = &http.Response{Header: http.Header{"Retry-After": []string{past}}}
	if got := webhookRetryDelay(resp, fallback); got != fallback {
		t.Fatalf("expected past HTTP-date to keep fallback %s, got %s", fallback, got)
	}

	// An absurd delay-seconds value must cap, not overflow time.Duration.
	resp = &http.Response{Header: http.Header{"Retry-After": []string{"999999999999"}}}
	if got := webhookRetryDelay(resp, fallback); got != 5*time.Second {
		t.Fatalf("expected huge delay-seconds capped at 5s, got %s", got)
	}
}
