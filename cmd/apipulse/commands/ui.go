package commands

import (
	"fmt"
	"net/http"

	"github.com/ClayMichael2004/apipulse/web/templates"
	"github.com/a-h/templ"
	"github.com/spf13/cobra"
)

var flagUIPort int

var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Start the local web UI and documentation dashboard",
	Long:  `Serves the clean APIPulse website and documentation on http://localhost:8080.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		addr := fmt.Sprintf(":%d", flagUIPort)
		mux := http.NewServeMux()
		mux.Handle("/", templ.Handler(templates.Page()))

		fmt.Println()
		fmt.Printf("⚡ APIPulse Web UI started at http://localhost:%d\n", flagUIPort)
		fmt.Println("   Press Ctrl+C to stop.")
		fmt.Println()

		server := &http.Server{
			Addr:    addr,
			Handler: mux,
		}
		return server.ListenAndServe()
	},
}

func init() {
	uiCmd.Flags().IntVarP(&flagUIPort, "port", "p", 8080, "Port to run the Web UI on")
}
