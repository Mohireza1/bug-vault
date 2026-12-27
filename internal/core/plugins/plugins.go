// Package plugins manages first-party plugin metadata and per-vault/global enablement state.
package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"bug-vault/internal/platform"
)

var (
	stateMu    sync.Mutex
	stateCache = map[string]stateFile{}
)

const (
	// IDQase is the identifier of the first-party Qase sync plugin.
	IDQase = "qase"
	// IDTestRunner is the identifier of the first-party isolated test runner plugin.
	IDTestRunner = "test-runner"
	// IDGit is the identifier of the first-party Git sync plugin.
	IDGit = "git"
	// IDStats is the identifier of the first-party QA gamification stats plugin.
	IDStats = "qa-stats"
	// IDBossFight is the identifier of the first-party bug boss fight plugin.
	IDBossFight = "boss-fight"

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
			Description:    "Run *.cases.json step by step with isolated switchable runs, retest-failed scopes, run history, and one-click bug logging.",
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
			Description:  "Pull suites and cases from Qase, diff-sync only changed items, and push test run results with uploaded screenshots.",
			Version:      "1.0.0",
			Author:       "Bug Vault",
			Category:     "test-management",
			Capabilities: []string{"pull-cases", "diff-sync", "push-runs"},
			BuiltIn:      true,
			Configurable: true,
		},
		{
			ID:           IDGit,
			Name:         "Git",
			Description:  "Back up and sync a single vault or a shared folder of vaults, clone backups on a new machine, and authenticate via SSH or HTTPS token.",
			Version:      "1.0.0",
			Author:       "Bug Vault",
			Category:     "version-control",
			Capabilities: []string{"status", "commit", "pull", "push", "sync", "clone", "shared-repo"},
			BuiltIn:      true,
			Configurable: true,
		},
		{
			ID:           IDStats,
			Name:         "QA Stats & Badges",
			Description:  "Local-only QA progression with 25 ranks, 69 pixel-art badges, a 12-chapter Story Campaign, Daily Quests, Release Wrapped cards, and ship celebrations.",
			Version:      "1.0.0",
			Author:       "Bug Vault",
			Category:     "gamification",
			Capabilities: []string{"streaks", "xp-levels", "badges", "story-quests", "daily-quests", "wrapped", "ship-celebration"},
			BuiltIn:      true,
			Configurable: false,
		},
		{
			ID:             IDBossFight,
			Name:           "Bug Boss Fight",
			Description:    "Turn each *.bugs.md file into an animated pixel-art boss fight with integer HP, damage and heal animations, and floating numbers.",
			Version:        "1.0.0",
			Author:         "Bug Vault",
			Category:       "gamification",
			Capabilities:   []string{"boss-sprites", "hp-bar", "combat-fx"},
			BuiltIn:        true,
			Configurable:   false,
			DefaultEnabled: true,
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
	reg := Registry()
	stateMu.Lock()
	st := loadState(dataDir)
	out := make([]Plugin, 0, len(reg))
	for _, d := range reg {
		out = append(out, Plugin{
			Descriptor: d,
			Enabled:    isEnabledFromState(st, d),
		})
	}
	stateMu.Unlock()
	return out
}

// IsEnabled reports whether the given plugin ID is currently enabled.
func IsEnabled(dataDir, id string) bool {
	stateMu.Lock()
	defer stateMu.Unlock()
	st := loadState(dataDir)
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
	cur := loadState(dataDir)
	nextEnabled := make(map[string]bool, len(cur.Enabled)+1)
	for k, v := range cur.Enabled {
		nextEnabled[k] = v
	}
	nextEnabled[id] = enabled
	st := stateFile{Enabled: nextEnabled}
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
	key := filepath.Clean(dataDir)
	if cached, ok := stateCache[key]; ok {
		return cached
	}
	path := filepath.Join(key, stateFileName)
	b, err := os.ReadFile(path)
	if err != nil {
		st := stateFile{Enabled: map[string]bool{}}
		if errors.Is(err, os.ErrNotExist) {
			// Auto-enable Qase only when plugins.json is absent and legacy qase.json exists.
			if _, qErr := os.Stat(filepath.Join(key, "qase.json")); qErr == nil {
				st.Enabled[IDQase] = true
			}
			stateCache[key] = st
		}
		// Do not cache transient read errors (e.g. AV/backup lock) so subsequent calls retry.
		return st
	}
	var st stateFile
	if err := json.Unmarshal(b, &st); err != nil || st.Enabled == nil {
		return stateFile{Enabled: map[string]bool{}}
	}
	stateCache[key] = st
	return st
}

func saveState(dataDir string, st stateFile) error {
	key := filepath.Clean(dataDir)
	if err := platform.WriteJSONAtomic(filepath.Join(key, stateFileName), st, 0o644); err != nil {
		return fmt.Errorf("save plugins state: %w", err)
	}
	stateCache[key] = st
	return nil
}

// ClearCache drops any cached plugin state (useful for tests modifying plugins.json directly).
func ClearCache() {
	stateMu.Lock()
	defer stateMu.Unlock()
	clear(stateCache)
}
