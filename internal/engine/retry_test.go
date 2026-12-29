package engine

import (
	"net/http"
	"testing"
	"time"
)

func TestRetryDelayFromHeaderHTTPDate(t *testing.T) {
	fallback := 250 * time.Millisecond

	// RFC 9110 allows Retry-After as an HTTP-date, not only delay-seconds.
	future := time.Now().Add(3 * time.Second).UTC().Format(http.TimeFormat)
	resp := &http.Response{Header: http.Header{"Retry-After": []string{future}}}
	if got := retryDelayFromHeader(resp, fallback); got <= time.Second || got > 3*time.Second {
		t.Fatalf("expected HTTP-date Retry-After delay in (1s, 3s], got %s", got)
	}

	// A far-future date is capped like a large delay-seconds value.
	far := time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)
	resp = &http.Response{Header: http.Header{"Retry-After": []string{far}}}
	if got := retryDelayFromHeader(resp, fallback); got != 5*time.Second {
		t.Fatalf("expected far-future HTTP-date capped at 5s, got %s", got)
	}

	// A past date does not shorten the normal fallback backoff.
	past := time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)
	resp = &http.Response{Header: http.Header{"Retry-After": []string{past}}}
	if got := retryDelayFromHeader(resp, fallback); got != fallback {
		t.Fatalf("expected past HTTP-date to keep fallback %s, got %s", fallback, got)
	}

	// An absurd delay-seconds value must cap, not overflow time.Duration.
	resp = &http.Response{Header: http.Header{"Retry-After": []string{"999999999999"}}}
	if got := retryDelayFromHeader(resp, fallback); got != 5*time.Second {
		t.Fatalf("expected huge delay-seconds capped at 5s, got %s", got)
	}
}
