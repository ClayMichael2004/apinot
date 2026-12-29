package alert

import (
	"path/filepath"
	"testing"
)

func TestDefaultStatePathRelativeXDGStateHomeIsIgnored(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_STATE_HOME", "relative/state")
	want := filepath.Join(home, ".local", "state", "apinot", "state.json")
	if got := DefaultStatePath(); got != want {
		t.Errorf("DefaultStatePath() = %q, want %q", got, want)
	}

	abs := filepath.Join(home, "xdg-state")
	t.Setenv("XDG_STATE_HOME", abs)
	want = filepath.Join(abs, "apinot", "state.json")
	if got := DefaultStatePath(); got != want {
		t.Errorf("DefaultStatePath() = %q, want %q", got, want)
	}
}
