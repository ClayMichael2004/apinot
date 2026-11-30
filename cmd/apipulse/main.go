package main

import (
	"fmt"
	"os"

	// Register all provider adapters
	_ "github.com/ClayMichael2004/apipulse/internal/providers/africastalking"
	_ "github.com/ClayMichael2004/apipulse/internal/providers/brevo"
	_ "github.com/ClayMichael2004/apipulse/internal/providers/daraja"
	_ "github.com/ClayMichael2004/apipulse/internal/providers/flutterwave"
	_ "github.com/ClayMichael2004/apipulse/internal/providers/mobilesasa"
	_ "github.com/ClayMichael2004/apipulse/internal/providers/openai"
	_ "github.com/ClayMichael2004/apipulse/internal/providers/paystack"
	_ "github.com/ClayMichael2004/apipulse/internal/providers/termii"
	_ "github.com/ClayMichael2004/apipulse/internal/providers/twilio"
	_ "github.com/ClayMichael2004/apipulse/internal/providers/wasiliana"

	"github.com/ClayMichael2004/apipulse/cmd/apipulse/commands"
)

var version = "0.1.0-dev"

func main() {
	if err := commands.Execute(version); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
