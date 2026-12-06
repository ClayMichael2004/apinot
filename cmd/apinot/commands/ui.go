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

func serveLocalUI(cmd *cobra.Command, rawHost string, port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("--port must be between 1 and 65535 (got %d)", port)
	}
	host := strings.TrimSpace(rawHost)
	if host == "" {
		host = "127.0.0.1"
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	displayHost := host
	if host == "127.0.0.1" {
		displayHost = "localhost"
	}

	out := cmd.OutOrStdout()
	fmt.Fprintln(out)
	fmt.Fprintf(out, "⚡ apinot Local Web UI started at http://%s:%d\n", displayHost, port)
	fmt.Fprintln(out, "   Press Ctrl+C to stop.")
	fmt.Fprintln(out)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return templates.ServeUntilCanceled(ctx, addr)
}
