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

	expectedLogos := []string{
		"africas-talking.webp",
		"brevo.webp",
		"daraja.webp",
		"flutterwave.webp",
		"gemini.webp",
		"gmail.webp",
		"mobilesasa.webp",
		"openai.webp",
		"paystack.webp",
		"resend.webp",
		"termii.webp",
		"twilio.webp",
		"wasiliana.webp",
	}

	homeReq := httptest.NewRequest(http.MethodGet, "/", nil)
	homeRec := httptest.NewRecorder()
	h.ServeHTTP(homeRec, homeReq)
	homeBody := homeRec.Body.String()
	if strings.Contains(homeBody, `role="img"`) {
		t.Fatalf("GET / still contains placeholder inline SVG role=\"img\" logos")
	}

	for _, file := range expectedLogos {
		logoPath := "/assets/logos/" + file
		if !strings.Contains(homeBody, logoPath) {
			t.Fatalf("GET / HTML missing official logo reference %s", logoPath)
		}

		req := httptest.NewRequest(http.MethodGet, logoPath, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned status %d, want 200", logoPath, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "image/webp" {
			t.Fatalf("GET %s Content-Type = %q, want image/webp", logoPath, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
			t.Fatalf("GET %s Cache-Control = %q, want immutable", logoPath, cc)
		}
		if rec.Body.Len() < 100 || !strings.HasPrefix(rec.Body.String(), "RIFF") {
			t.Fatalf("GET %s did not return valid WebP bytes (len=%d)", logoPath, rec.Body.Len())
		}
	}

	missingReq := httptest.NewRequest(http.MethodGet, "/assets/logos/missing.webp", nil)
	missingRec := httptest.NewRecorder()
	h.ServeHTTP(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("GET /assets/logos/missing.webp returned %d, want 404", missingRec.Code)
	}
}
