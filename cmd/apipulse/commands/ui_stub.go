//go:build !webui

package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

var flagUIPort int

var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Web documentation server (excluded from minimal CLI build)",
	Long: `The standalone core apipulse binary excludes embedded web UI assets to keep
the secret-handling CLI minimal and auditable.
Run the dedicated apipulse-web binary or rebuild with '-tags webui' to serve the local docs UI.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return fmt.Errorf("web UI is not compiled into the minimal core binary; run 'apipulse-web' or build with 'go build -tags webui ./cmd/apipulse'")
	},
}

func init() {
	uiCmd.Flags().IntVarP(&flagUIPort, "port", "p", 8080, "Port to run the Web UI on")
}
