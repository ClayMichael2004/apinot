package commands

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadExplainStdinWithinCap(t *testing.T) {
	input := strings.Repeat("x", 1024)
	got, truncated, err := readExplainStdin(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
		}
	if truncated {
		t.Fatal("expected no truncation for input within the cap")
		}
	if got != input {
		t.Fatalf("expected input unchanged, got %d bytes", len(got))
		}
}

func TestReadExplainStdinTruncates(t *testing.T) {
	input := strings.Repeat("y", maxExplainStdinBytes+100)
	got, truncated, err := readExplainStdin(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
		}
	if !truncated {
		t.Fatal("expected truncation for input over the cap")
		}
	if len(got) != maxExplainStdinBytes {
		t.Fatalf("expected %d bytes after truncation, got %d", maxExplainStdinBytes, len(got))
		}
	if !bytes.Equal([]byte(got), []byte(input[:maxExplainStdinBytes])) {
		t.Fatal("truncated input does not match the first 2 MiB")
		}
}
