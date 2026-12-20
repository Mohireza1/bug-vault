// Package plugins manages first-party plugin metadata and per-vault/global enablement state.
package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

var stateMu sync.Mutex

const (
	// IDQase is the identifier of the first-party Qase sync plugin.
	IDQase = "qase"
	// IDTestRunner is the identifier of the first-party isolated test runner plugin.
	IDTestRunner = "test-runner"

	stateFileName = "plugins.json"
)

// ErrUnknownPlugin is returned when toggling an unregistered plugin ID.
var ErrUnknownPlugin = errors.New("plugin not found")

// Descriptor describes a plugin registered with Bug Vault.
type Descriptor struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Version        string   `json:"version"`
	Author         string   `json:"author"`
	Category       string   `json:"category"`
	Capabilities   []string `json:"capabilities"`
	BuiltIn        bool     `json:"builtIn"`
	Configurable   bool     `json:"configurable"`
	DefaultEnabled bool     `json:"defaultEnabled"`
}

// Plugin is a Descriptor combined with the user's persisted enabled state.
type Plugin struct {
	Descriptor
	Enabled bool `json:"enabled"`
}

type stateFile struct {
	Enabled map[string]bool `json:"enabled"`
}

// Registry returns all plugins currently registered with Bug Vault.
// Add future first-party plugins here alongside their backend service & UI panel.
func Registry() []Descriptor {
	return []Descriptor{
		{
			ID:             IDTestRunner,
			Name:           "Test Runner",
			Description:    "Isolated switchable test runs, retest scopes, cloning, and provider-agnostic sync refs for *.cases.json.",
			Version:        "1.0.0",
			Author:         "Bug Vault",
			Category:       "test-execution",
			Capabilities:   []string{"isolated-runs", "retest-scopes", "clone-runs", "external-run-refs"},
			BuiltIn:        true,
			Configurable:   false,
			DefaultEnabled: true,
		},
		{
			ID:           IDQase,
			Name:         "Qase",
			Description:  "Pull suites & test cases from Qase into *.cases.json and push runner results to Qase Test Runs.",
			Version:      "1.0.0",
			Author:       "Bug Vault",
			Category:     "test-management",
			Capabilities: []string{"pull-cases", "push-runs"},
			BuiltIn:      true,
			Configurable: true,
		},
	}
}

func isEnabledFromState(st stateFile, d Descriptor) bool {
	if val, ok := st.Enabled[d.ID]; ok {
		return val
	}
	return d.DefaultEnabled
}

// List returns every registered plugin merged with persisted state from <dataDir>/plugins.json.
func List(dataDir string) []Plugin {
	stateMu.Lock()
	st := loadState(dataDir)
	stateMu.Unlock()
	reg := Registry()
	out := make([]Plugin, 0, len(reg))
	for _, d := range reg {
		out = append(out, Plugin{
			Descriptor: d,
			Enabled:    isEnabledFromState(st, d),
		})
	}
	return out
}

// IsEnabled reports whether the given plugin ID is currently enabled.
func IsEnabled(dataDir, id string) bool {
	stateMu.Lock()
	st := loadState(dataDir)
	stateMu.Unlock()
	for _, d := range Registry() {
		if d.ID == id {
			return isEnabledFromState(st, d)
		}
	}
	return false
}

// SetEnabled toggles a registered plugin on or off, persists state atomically,
// and returns the updated plugin list.
func SetEnabled(dataDir, id string, enabled bool) ([]Plugin, error) {
	found := false
	for _, d := range Registry() {
		if d.ID == id {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("%q: %w", id, ErrUnknownPlugin)
	}

	stateMu.Lock()
	defer stateMu.Unlock()
	st := loadState(dataDir)
	if st.Enabled == nil {
		st.Enabled = map[string]bool{}
	}
	st.Enabled[id] = enabled
	if err := saveState(dataDir, st); err != nil {
		return nil, err
	}
	reg := Registry()
	out := make([]Plugin, 0, len(reg))
	for _, d := range reg {
		out = append(out, Plugin{
			Descriptor: d,
			Enabled:    isEnabledFromState(st, d),
		})
	}
	return out, nil
}

func loadState(dataDir string) stateFile {
	path := filepath.Join(dataDir, stateFileName)
	b, err := os.ReadFile(path)
	if err != nil {
		st := stateFile{Enabled: map[string]bool{}}
		if errors.Is(err, os.ErrNotExist) {
			// Auto-enable Qase only when plugins.json is absent and legacy qase.json exists.
			if _, qErr := os.Stat(filepath.Join(dataDir, "qase.json")); qErr == nil {
				st.Enabled[IDQase] = true
			}
		}
		return st
	}
	var st stateFile
	if err := json.Unmarshal(b, &st); err != nil || st.Enabled == nil {
		return stateFile{Enabled: map[string]bool{}}
	}
	return st
}

func saveState(dataDir string, st stateFile) error {
	dir := filepath.Clean(dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal plugins state: %w", err)
	}
	target := filepath.Join(dir, stateFileName)
	tmp, err := os.CreateTemp(dir, "plugins-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp plugins state: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write plugins state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close plugins state: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return fmt.Errorf("commit plugins state: %w", err)
	}
	cleanup = false
	return nil
}
