package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/ClayMichael2004/apinot/web/templates"
)

func main() {
	defaultPort := 8080
	if envPort := strings.TrimSpace(os.Getenv("PORT")); envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil && p >= 1 && p <= 65535 {
			defaultPort = p
		}
	}

	port := flag.Int("port", defaultPort, "Port to run the Web UI server on")
	host := flag.String("host", "127.0.0.1", "Host interface to bind to")
	flag.Parse()

	if *port < 1 || *port > 65535 {
		log.Fatalf("Invalid port %d (expected 1-65535)", *port)
	}
	cleanHost := strings.TrimSpace(*host)
	if cleanHost == "" {
		cleanHost = "127.0.0.1"
	}

	addr := net.JoinHostPort(cleanHost, strconv.Itoa(*port))
	displayHost := cleanHost
	if cleanHost == "127.0.0.1" {
		displayHost = "localhost"
	}

	fmt.Printf("⚡ apinot Web UI running at http://%s:%d\n", displayHost, *port)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := templates.ServeUntilCanceled(ctx, addr); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
