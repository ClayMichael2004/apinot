package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/ClayMichael2004/apipulse/web/templates"
	"github.com/a-h/templ"
)

func main() {
	port := ":8080"
	http.Handle("/", templ.Handler(templates.Page()))

	fmt.Printf("⚡ APIPulse Web UI running at http://localhost%s\n", port)
	if err := http.ListenAndServe(port, nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
