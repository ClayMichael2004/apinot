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
		var scriptSrc string
		for _, directive := range strings.Split(csp, ";") {
			d := strings.TrimSpace(directive)
			if strings.HasPrefix(d, "script-src ") || d == "script-src" {
				scriptSrc = d
				break
			}
		}
		if scriptSrc != "script-src 'self'" {
			t.Fatalf("GET %s CSP script-src = %q, want \"script-src 'self'\"", route, scriptSrc)
		}
		if strings.Contains(scriptSrc, "'unsafe-inline'") {
			t.Fatalf("GET %s CSP script-src must not allow 'unsafe-inline': %s", route, scriptSrc)
		}
		if strings.Contains(csp, "cdn.tailwindcss.com") || strings.Contains(csp, "fonts.googleapis.com") {
			t.Fatalf("GET %s CSP must not reference third-party CDNs: %s", route, csp)
		}

		body := rec.Body.String()
		if strings.Contains(body, "cdn.tailwindcss.com") || strings.Contains(body, "fonts.googleapis.com") {
			t.Fatalf("GET %s rendered HTML still references external CDNs", route)
		}
		if !strings.Contains(body, `/assets/styles.css?v=`) {
			t.Fatalf("GET %s rendered HTML missing cache-busted /assets/styles.css?v= link", route)
		}
		wantScriptTag := `<script src="` + templates.AppJSURL() + `" defer></script>`
		if !strings.Contains(body, wantScriptTag) {
			t.Fatalf("GET %s rendered HTML missing cache-busted script tag %s", route, wantScriptTag)
		}
		if strings.Contains(body, "<script>") || strings.Count(body, "<script") != 1 {
			t.Fatalf("GET %s rendered HTML must not contain inline <script> blocks (found %d <script occurrences)", route, strings.Count(body, "<script"))
		}
	}

	appJSURL := templates.AppJSURL()
	if !strings.HasPrefix(appJSURL, "/assets/app.js?v=") {
		t.Fatalf("AppJSURL() = %q, want /assets/app.js?v=<hash>", appJSURL)
	}
	jsReq := httptest.NewRequest(http.MethodGet, appJSURL, nil)
	jsRec := httptest.NewRecorder()
	h.ServeHTTP(jsRec, jsReq)
	if jsRec.Code != http.StatusOK {
		t.Fatalf("GET %s returned status %d, want 200", appJSURL, jsRec.Code)
	}
	if ct := jsRec.Header().Get("Content-Type"); !strings.Contains(ct, "application/javascript") {
		t.Fatalf("GET %s Content-Type = %q, want application/javascript", appJSURL, ct)
	}
	if cc := jsRec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("GET %s Cache-Control = %q, want immutable", appJSURL, cc)
	}
	jsBody := jsRec.Body.String()
	for _, hook := range []string{"toggle-docs-menu", "dismiss-privacy", "copy-cmd", "toggle-theme"} {
		if !strings.Contains(jsBody, hook) {
			t.Fatalf("GET %s missing expected UI hook %q", appJSURL, hook)
		}
	}

	cssURL := templates.StylesCSSURL()
	if !strings.HasPrefix(cssURL, "/assets/styles.css?v=") {
		t.Fatalf("StylesCSSURL() = %q, want /assets/styles.css?v=<hash>", cssURL)
	}
	cssReq := httptest.NewRequest(http.MethodGet, cssURL, nil)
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
		logoURL := templates.LogoURL(file)
		if !strings.HasPrefix(logoURL, "/assets/logos/"+file+"?v=") {
			t.Fatalf("LogoURL(%q) = %q, want cache-busted ?v=<hash>", file, logoURL)
		}
		if !strings.Contains(homeBody, logoURL) {
			t.Fatalf("GET / HTML missing cache-busted official logo reference %s", logoURL)
		}

		req := httptest.NewRequest(http.MethodGet, logoURL, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned status %d, want 200", logoURL, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "image/webp" {
			t.Fatalf("GET %s Content-Type = %q, want image/webp", logoURL, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
			t.Fatalf("GET %s Cache-Control = %q, want immutable", logoURL, cc)
		}
		if rec.Body.Len() < 100 || !strings.HasPrefix(rec.Body.String(), "RIFF") {
			t.Fatalf("GET %s did not return valid WebP bytes (len=%d)", logoURL, rec.Body.Len())
		}
	}

	missingReq := httptest.NewRequest(http.MethodGet, "/assets/logos/missing.webp", nil)
	missingRec := httptest.NewRecorder()
	h.ServeHTTP(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("GET /assets/logos/missing.webp returned %d, want 404", missingRec.Code)
	}

	rnReq := httptest.NewRequest(http.MethodGet, "/docs/release-notes", nil)
	rnRec := httptest.NewRecorder()
	h.ServeHTTP(rnRec, rnReq)
	rnBody := rnRec.Body.String()
	versions := []string{"v0.1.3", "v0.1.2", "v0.1.1", "v0.1.0"}
	prevIdx := -1
	for _, ver := range versions {
		idx := strings.Index(rnBody, ver)
		if idx == -1 {
			t.Fatalf("GET /docs/release-notes missing release %s", ver)
		}
		if idx <= prevIdx {
			t.Fatalf("GET /docs/release-notes release %s is out of reverse-chronological order", ver)
		}
		prevIdx = idx
	}

	if !strings.Contains(homeBody, `href="https://discord.gg/Ex7RMN2pC"`) {
		t.Fatalf("GET / missing Discord Community link")
	}
	if strings.Contains(homeBody, `>Community<`) && strings.Contains(homeBody, `href="https://github.com/ClayMichael2004/apinot"`) {
		for _, bad := range []string{
			`href="https://github.com/ClayMichael2004/apinot"`,
		} {
			if strings.Contains(homeBody, bad) {
				// GitHub link may appear elsewhere only if explicitly linked, never as Community nav link
				if strings.Contains(homeBody, bad+` target="_blank" rel="noopener noreferrer"`) {
					t.Fatalf("GET / Community nav link still points to GitHub")
				}
			}
		}
	}
	for _, snippet := range []string{
		`bg-[#1f2229]`,
		`sm:grid-cols-2`,
		`Complete CLI flags, config, and supported variables`,
		`Learn what's new in each apinot release`,
		`Practical patterns for CI gates, cron, and debugging`,
	} {
		if !strings.Contains(homeBody, snippet) {
			t.Fatalf("GET / missing Docs dropdown snippet %q", snippet)
		}
	}

	learnReq := httptest.NewRequest(http.MethodGet, "/learn", nil)
	learnRec := httptest.NewRecorder()
	h.ServeHTTP(learnRec, learnReq)
	learnBody := learnRec.Body.String()
	for _, snippet := range []string{
		`3,200+ verified error codes`,
		`7. Four Everyday Commands to Get Started`,
		`apinot init`,
		`apinot check`,
		`apinot watch`,
		`apinot explain`,
	} {
		if !strings.Contains(learnBody, snippet) {
			t.Fatalf("GET /learn missing expected content %q", snippet)
		}
	}

	manualReq := httptest.NewRequest(http.MethodGet, "/docs/user-manual", nil)
	manualRec := httptest.NewRecorder()
	h.ServeHTTP(manualRec, manualReq)
	manualBody := manualRec.Body.String()
	for _, snippet := range []string{
		`apinot completion &lt;bash|zsh|fish|powershell&gt;`,
		`source &lt;(apinot completion bash)`,
		`apinot completion bash &gt; /etc/bash_completion.d/apinot`,
		`apinot completion bash &gt; $(brew --prefix)/etc/bash_completion.d/apinot`,
		`source &lt;(apinot completion zsh)`,
		`apinot completion zsh &gt; &#34;${fpath[1]}/_apinot&#34;`,
		`apinot completion zsh &gt; $(brew --prefix)/share/zsh/site-functions/_apinot`,
		`apinot completion fish | source`,
		`apinot completion fish &gt; ~/.config/fish/completions/apinot.fish`,
		`apinot completion powershell | Out-String | Invoke-Expression`,
		`--no-descriptions`,
	} {
		if !strings.Contains(manualBody, snippet) {
			t.Fatalf("GET /docs/user-manual missing expected shell completion content %q", snippet)
		}
	}
}
