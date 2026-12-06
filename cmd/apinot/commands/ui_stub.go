//go:build !webui

package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

func serveLocalUI(cmd *cobra.Command, rawHost string, port int) error {
	return fmt.Errorf("offline local web UI is not compiled into this minimal source build; run 'apinot ui' to open %s, or build with 'go build -tags webui ./cmd/apinot'", resolveUIURL())
}
