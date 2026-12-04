package templates_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ClayMichael2004/apinot/web/templates"
)

func TestWebHandlerSecurityAndOfflineAssets(t *testing.T) {
	h := templates.NewWebHandler()

	routes := []string{
		"/",
		"/learn",
		"/docs/user-manual",
		"/docs/release-notes",
		"/docs/tips",
	}

	for _, route := range routes {
		req := httptest.NewRequest(http.MethodGet, route, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned status %d, want 200", route, rec.Code)
		}

		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Fatalf("GET %s X-Frame-Options = %q, want DENY", route, got)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("GET %s X-Content-Type-Options = %q, want nosniff", route, got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
			t.Fatalf("GET %s Referrer-Policy = %q, want no-referrer", route, got)
		}

		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Fatalf("GET %s CSP missing frame-ancestors 'none': %s", route, csp)
		}
		if strings.Contains(csp, "cdn.tailwindcss.com") || strings.Contains(csp, "fonts.googleapis.com") {
			t.Fatalf("GET %s CSP must not reference third-party CDNs: %s", route, csp)
		}

		body := rec.Body.String()
		if strings.Contains(body, "cdn.tailwindcss.com") || strings.Contains(body, "fonts.googleapis.com") {
			t.Fatalf("GET %s rendered HTML still references external CDNs", route)
		}
		if !strings.Contains(body, `/assets/styles.css`) {
			t.Fatalf("GET %s rendered HTML missing local /assets/styles.css link", route)
		}
	}

	cssReq := httptest.NewRequest(http.MethodGet, "/assets/styles.css", nil)
	cssRec := httptest.NewRecorder()
	h.ServeHTTP(cssRec, cssReq)
	if cssRec.Code != http.StatusOK {
		t.Fatalf("GET /assets/styles.css returned status %d, want 200", cssRec.Code)
	}
	if ct := cssRec.Header().Get("Content-Type"); !strings.Contains(ct, "text/css") {
		t.Fatalf("GET /assets/styles.css Content-Type = %q, want text/css", ct)
	}
	if cssRec.Body.Len() < 1024 {
		t.Fatalf("GET /assets/styles.css body unexpectedly small (%d bytes)", cssRec.Body.Len())
	}
}
