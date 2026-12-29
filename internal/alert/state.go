package alert

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ClayMichael2004/apinot/internal/model"
)

// ProviderAlertState stores persistent cooldown and recovery status for one provider.
type ProviderAlertState struct {
	LastStatus    model.StatusLevel `json:"last_status"`
	LastAlertTime time.Time         `json:"last_alert_time,omitempty"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// PersistedState holds the watchdog state across `--once` / cron runs.
type PersistedState struct {
	Version   int                           `json:"version"`
	Providers map[string]ProviderAlertState `json:"providers"`
}

// DefaultStatePath returns $XDG_STATE_HOME/apinot/state.json or ~/.local/state/apinot/state.json.
// A relative XDG_STATE_HOME is ignored, as the XDG base directory
// specification requires: it would otherwise put the state file under
// whatever directory apinot happens to be run from.
func DefaultStatePath() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "apinot", "state.json")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "state", "apinot", "state.json")
}

// LoadState reads a persisted state file. If missing, an empty initialized state is returned.
func LoadState(path string) (*PersistedState, error) {
	st := &PersistedState{
		Version:   1,
		Providers: make(map[string]ProviderAlertState),
	}
	if strings.TrimSpace(path) == "" {
		return st, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return nil, fmt.Errorf("failed to read state file %s: %w", path, err)
	}

	if len(strings.TrimSpace(string(data))) == 0 {
		return st, nil
	}

	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("failed to parse state file %s: %w", path, err)
	}
	if st.Providers == nil {
		st.Providers = make(map[string]ProviderAlertState)
	}
	if st.Version == 0 {
		st.Version = 1
	}
	return st, nil
}

// SaveState writes watchdog state atomically (0700 dir, 0600 temp write -> fsync -> rename).
func SaveState(path string, st *PersistedState) error {
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" || st == nil {
		return nil
	}

	dir := filepath.Dir(cleanPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create state directory %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal alert state: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp state file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		if tmpName != "" {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return fmt.Errorf("failed to set temp state file permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("failed to write temp state file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("failed to sync temp state file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close temp state file: %w", err)
	}
	if err := os.Rename(tmpName, cleanPath); err != nil {
		return fmt.Errorf("failed to commit alert state file: %w", err)
	}
	tmpName = ""
	return nil
}
