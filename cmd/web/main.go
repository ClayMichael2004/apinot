package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/ClayMichael2004/apipulse/web/templates"
	"github.com/a-h/templ"
)

func newWebHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templ.Handler(templates.Page()))
	mux.Handle("GET /learn", templ.Handler(templates.LearnPage()))
	mux.Handle("GET /docs/user-manual", templ.Handler(templates.DocsUserManualPage()))
	mux.Handle("GET /docs/release-notes", templ.Handler(templates.DocsReleaseNotesPage()))
	mux.Handle("GET /docs/tips", templ.Handler(templates.DocsTipsPage()))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

func main() {
	port := ":8080"
	server := &http.Server{
		Addr:              port,
		Handler:           newWebHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	fmt.Printf("⚡ APIPulse Web UI running at http://localhost%s\n", port)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
