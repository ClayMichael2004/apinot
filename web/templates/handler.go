package templates

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/a-h/templ"
)

//go:embed assets/styles.css
var embeddedStylesCSS []byte

//go:embed assets/logos/*.webp
var embeddedLogosFS embed.FS

// NewWebHandler builds the shared HTTP mux with security headers for both `apinot ui` and `apinot-web`.
func NewWebHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templ.Handler(Page()))
	mux.Handle("GET /learn", templ.Handler(LearnPage()))
	mux.Handle("GET /docs/user-manual", templ.Handler(DocsUserManualPage()))
	mux.Handle("GET /docs/release-notes", templ.Handler(DocsReleaseNotesPage()))
	mux.Handle("GET /docs/tips", templ.Handler(DocsTipsPage()))
	mux.HandleFunc("GET /assets/styles.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(embeddedStylesCSS)
	})
	logosSubFS, _ := fs.Sub(embeddedLogosFS, "assets/logos")
	mux.HandleFunc("GET /assets/logos/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := path.Clean(r.PathValue("file"))
		if !strings.HasSuffix(name, ".webp") || strings.Contains(name, "/") {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(logosSubFS, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; base-uri 'self'; form-action 'self'; frame-ancestors 'none';")
		mux.ServeHTTP(w, r)
	})
}

// ServeUntilCanceled starts an HTTP server on addr and gracefully shuts down when ctx is canceled.
func ServeUntilCanceled(ctx context.Context, addr string) error {
	server := &http.Server{
		Addr:              addr,
		Handler:           NewWebHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		} else {
			errCh <- nil
		}
	}()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(shutCtx)
		return <-errCh
	case err := <-errCh:
		return err
	}
}
