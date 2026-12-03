//go:build webui

package commands

import (
	"fmt"
	"net/http"
	"time"

	"github.com/ClayMichael2004/apipulse/web/templates"
	"github.com/a-h/templ"
	"github.com/spf13/cobra"
)

var flagUIPort int

func newUIHandler() http.Handler {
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

var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Start the local web UI and documentation dashboard",
	Long:  `Serves the clean APIPulse website and documentation on http://localhost:8080.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		addr := fmt.Sprintf(":%d", flagUIPort)

		fmt.Println()
		fmt.Printf("⚡ APIPulse Web UI started at http://localhost:%d\n", flagUIPort)
		fmt.Println("   Press Ctrl+C to stop.")
		fmt.Println()

		server := &http.Server{
			Addr:              addr,
			Handler:           newUIHandler(),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		return server.ListenAndServe()
	},
}

func init() {
	uiCmd.Flags().IntVarP(&flagUIPort, "port", "p", 8080, "Port to run the Web UI on")
}
