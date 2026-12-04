//go:build webui

package commands

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/ClayMichael2004/apinot/web/templates"
	"github.com/spf13/cobra"
)

var (
	flagUIPort int
	flagUIHost string
)

var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Start the local web UI and documentation dashboard",
	Long:  `Serves the clean apinot website and documentation locally (default 127.0.0.1:8080).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if flagUIPort < 1 || flagUIPort > 65535 {
			return fmt.Errorf("--port must be between 1 and 65535 (got %d)", flagUIPort)
		}
		host := strings.TrimSpace(flagUIHost)
		if host == "" {
			host = "127.0.0.1"
		}
		addr := net.JoinHostPort(host, strconv.Itoa(flagUIPort))
		displayHost := host
		if host == "127.0.0.1" {
			displayHost = "localhost"
		}

		fmt.Println()
		fmt.Printf("⚡ apinot Web UI started at http://%s:%d\n", displayHost, flagUIPort)
		fmt.Println("   Press Ctrl+C to stop.")
		fmt.Println()

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		return templates.ServeUntilCanceled(ctx, addr)
	},
}

func init() {
	uiCmd.Flags().IntVarP(&flagUIPort, "port", "p", 8080, "Port to run the Web UI on")
	uiCmd.Flags().StringVar(&flagUIHost, "host", "127.0.0.1", "Host interface to bind the Web UI server to")
}
