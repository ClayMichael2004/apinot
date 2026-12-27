package buildinfo

import (
	"strings"
	"sync"
	"testing"
)

func TestVersionDefaultsAndNormalization(t *testing.T) {
	t.Cleanup(func() { SetVersion(DefaultVersion) })

	SetVersion("")
	if got := Version(); got != DefaultVersion {
		t.Fatalf("empty SetVersion: got %q, want %q", got, DefaultVersion)
	}
	if got := CLIUserAgent(); got != "apinot-CLI/"+DefaultVersion {
		t.Fatalf("default CLIUserAgent: got %q", got)
	}
	if got := AlertUserAgent(); got != "apinot-AlertEngine/"+DefaultVersion {
		t.Fatalf("default AlertUserAgent: got %q", got)
	}

	cases := []struct {
		in   string
		want string
	}{
		{"0.1.4", "0.1.4"},
		{"v0.1.4", "0.1.4"},
		{"  v1.2.3  ", "1.2.3"},
		{"v", DefaultVersion},
		{"   ", DefaultVersion},
	}
	for _, tc := range cases {
		SetVersion(tc.in)
		if got := Version(); got != tc.want {
			t.Errorf("SetVersion(%q): Version() = %q, want %q", tc.in, got, tc.want)
		}
		if got := CLIUserAgent(); got != "apinot-CLI/"+tc.want {
			t.Errorf("SetVersion(%q): CLIUserAgent() = %q", tc.in, got)
		}
		if got := AlertUserAgent(); got != "apinot-AlertEngine/"+tc.want {
			t.Errorf("SetVersion(%q): AlertUserAgent() = %q", tc.in, got)
		}
	}
}

func TestVersionConcurrentAccess(t *testing.T) {
	t.Cleanup(func() { SetVersion(DefaultVersion) })

	var wg sync.WaitGroup
	versions := []string{"0.1.4", "v0.2.0", "1.0.0", ""}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				SetVersion(versions[(id+j)%len(versions)])
				ua := CLIUserAgent()
				if !strings.HasPrefix(ua, "apinot-CLI/") {
					t.Errorf("unexpected CLIUserAgent: %q", ua)
				}
				aua := AlertUserAgent()
				if !strings.HasPrefix(aua, "apinot-AlertEngine/") {
					t.Errorf("unexpected AlertUserAgent: %q", aua)
				}
			}
		}(i)
	}
	wg.Wait()
}
