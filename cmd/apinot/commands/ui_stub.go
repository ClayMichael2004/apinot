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
	Long: `This minimal from-source build omits embedded web UI assets.
Official release binaries include the offline web UI out of the box, or you can
build from source with 'go build -tags webui ./cmd/apinot' (or run 'go run ./cmd/web').`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return fmt.Errorf("web UI is not compiled into this minimal source build; run 'go build -tags webui ./cmd/apinot' or 'go run ./cmd/web'")
	},
}

func init() {
	uiCmd.Flags().IntVarP(&flagUIPort, "port", "p", 8080, "Port to run the Web UI on")
}
