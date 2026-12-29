package commands

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadExplainStdinUnderCapNoWarning(t *testing.T) {
	var warn bytes.Buffer
	got, err := readExplainStdin(strings.NewReader("ResultCode: 1037"), &warn)
	if err != nil {
		t.Fatalf("readExplainStdin: %v", err)
	}
	if string(got) != "ResultCode: 1037" {
		t.Fatalf("got %q", got)
	}
	if warn.Len() != 0 {
		t.Fatalf("unexpected warning: %q", warn.String())
	}
}

func TestReadExplainStdinExactlyAtCapNoWarning(t *testing.T) {
	var warn bytes.Buffer
	got, err := readExplainStdin(bytes.NewReader(bytes.Repeat([]byte("a"), maxExplainStdinBytes)), &warn)
	if err != nil {
		t.Fatalf("readExplainStdin: %v", err)
	}
	if len(got) != maxExplainStdinBytes {
		t.Fatalf("len = %d, want %d", len(got), maxExplainStdinBytes)
	}
	if warn.Len() != 0 {
		t.Fatalf("unexpected warning at exactly the cap: %q", warn.String())
	}
}

func TestReadExplainStdinOverCapWarnsAndTruncates(t *testing.T) {
	var warn bytes.Buffer
	got, err := readExplainStdin(bytes.NewReader(bytes.Repeat([]byte("a"), maxExplainStdinBytes+1)), &warn)
	if err != nil {
		t.Fatalf("readExplainStdin: %v", err)
	}
	if len(got) != maxExplainStdinBytes {
		t.Fatalf("len = %d, want truncated to %d", len(got), maxExplainStdinBytes)
	}
	if !strings.Contains(warn.String(), "2 MiB") || !strings.Contains(warn.String(), "truncated") {
		t.Fatalf("warning missing cap/truncation note: %q", warn.String())
	}
}
