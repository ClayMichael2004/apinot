package providers

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateErrorSnippet(t *testing.T) {
	longASCII := strings.Repeat("a", 300)
	longEuro := strings.Repeat("€", 300)

	tests := []struct {
		name     string
		body     []byte
		maxRunes int
		want     string
	}{
		{
			name:     "nil body",
			body:     nil,
			maxRunes: 280,
			want:     "",
		},
		{
			name:     "under the limit is unchanged",
			body:     []byte("HTTP 500: internal error"),
			maxRunes: 280,
			want:     "HTTP 500: internal error",
		},
		{
			name:     "exactly at the limit is unchanged",
			body:     []byte(strings.Repeat("x", 280)),
			maxRunes: 280,
			want:     strings.Repeat("x", 280),
		},
		{
			name:     "over the limit keeps 280 runes and a marker",
			body:     []byte(longASCII),
			maxRunes: 280,
			want:     strings.Repeat("a", 280) + "...",
		},
		{
			name:     "multibyte input is cut on rune boundaries",
			body:     []byte(longEuro),
			maxRunes: 280,
			want:     strings.Repeat("€", 280) + "...",
		},
		{
			name:     "whitespace is collapsed to single spaces",
			body:     []byte("a\nb\tc   d \r\n"),
			maxRunes: 280,
			want:     "a b c d",
		},
		{
			name:     "collapsed body under the limit keeps no trailing space",
			body:     []byte(strings.Repeat("a ", 100)),
			maxRunes: 280,
			want:     strings.TrimRight(strings.Repeat("a ", 100), " "),
		},
		{
			name:     "zero max falls back to 280",
			body:     []byte(longASCII),
			maxRunes: 0,
			want:     strings.Repeat("a", 280) + "...",
		},
		{
			name:     "custom max is honored",
			body:     []byte("0123456789abc"),
			maxRunes: 10,
			want:     "0123456789...",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := TruncateErrorSnippet(tt.body, tt.maxRunes)
			if got != tt.want {
				t.Fatalf("TruncateErrorSnippet(%q, %d) = %q, want %q", tt.body, tt.maxRunes, got, tt.want)
			}
			if !utf8.ValidString(got) {
				t.Fatalf("TruncateErrorSnippet returned invalid UTF-8: %q", got)
			}
		})
	}
}
