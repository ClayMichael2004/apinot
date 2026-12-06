package commands

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
)

// DefaultUIURL is the hosted apinot web UI and documentation site.
const DefaultUIURL = "https://apinot-kdpo.onrender.com/"

var (
	flagUILocal  bool
	flagUINoOpen bool
	flagUIPort   int
	flagUIHost   string

	openBrowserFn = openURLInBrowser
)

func resolveUIURL() string {
	if raw := strings.TrimSpace(os.Getenv("APINOT_UI_URL")); raw != "" {
		if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
			return raw
		}
	}
	return DefaultUIURL
}

func openURLInBrowser(rawURL string) error {
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") {
		return fmt.Errorf("unsupported URL scheme: %q", rawURL)
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	case "darwin":
		cmd = exec.Command("open", rawURL)
	default:
		cmd = exec.Command("xdg-open", rawURL)
	}
	return cmd.Start()
}

var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Open the apinot web UI and documentation",
	Long:  `Opens the hosted apinot web UI and documentation (https://apinot-kdpo.onrender.com/). Pass --local to run the embedded offline server locally.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if flagUILocal {
			return serveLocalUI(cmd, flagUIHost, flagUIPort)
		}

		uiURL := resolveUIURL()
		out := cmd.OutOrStdout()

		fmt.Fprintln(out)
		fmt.Fprintf(out, "⚡ apinot Web UI: %s\n", uiURL)
		if !flagUINoOpen {
			if err := openBrowserFn(uiURL); err != nil {
				fmt.Fprintln(out, "   Could not open your browser automatically — visit the link above.")
			} else {
				fmt.Fprintln(out, "   Opened in your default browser.")
			}
		}
		fmt.Fprintln(out)
		return nil
	},
}

func init() {
	uiCmd.Flags().BoolVar(&flagUILocal, "local", false, "Start the embedded offline web UI server on localhost instead of opening the hosted site")
	uiCmd.Flags().BoolVar(&flagUINoOpen, "no-open", false, "Print the hosted web UI URL without opening a browser")
	uiCmd.Flags().IntVarP(&flagUIPort, "port", "p", 8080, "Port to run the local Web UI on (with --local)")
	uiCmd.Flags().StringVar(&flagUIHost, "host", "127.0.0.1", "Host interface to bind the local Web UI server to (with --local)")
}
