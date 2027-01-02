package main

import (
	"errors"
	"fmt"
	"os"

	// Register all provider adapters
	_ "github.com/ClayMichael2004/apinot/internal/providers/africastalking"
	_ "github.com/ClayMichael2004/apinot/internal/providers/brevo"
	_ "github.com/ClayMichael2004/apinot/internal/providers/daraja"
	_ "github.com/ClayMichael2004/apinot/internal/providers/flutterwave"
	_ "github.com/ClayMichael2004/apinot/internal/providers/gemini"
	_ "github.com/ClayMichael2004/apinot/internal/providers/mobilesasa"
	_ "github.com/ClayMichael2004/apinot/internal/providers/openai"
	_ "github.com/ClayMichael2004/apinot/internal/providers/paystack"
	_ "github.com/ClayMichael2004/apinot/internal/providers/resend"
	_ "github.com/ClayMichael2004/apinot/internal/providers/termii"
	_ "github.com/ClayMichael2004/apinot/internal/providers/twilio"
	_ "github.com/ClayMichael2004/apinot/internal/providers/wasiliana"

	"github.com/ClayMichael2004/apinot/cmd/apinot/commands"
)

var version = "0.1.0-dev"

type exitCoder interface {
	ExitCode() int
}

func main() {
	if err := commands.Execute(version); err != nil {
		var ec exitCoder
		if errors.As(err, &ec) {
			if err.Error() != "" {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			}
			os.Exit(ec.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
