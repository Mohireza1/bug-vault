package vault

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const registryFileName = "vaults.json"

// Entry describes a known project vault in the recent list.
type Entry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Template   string `json:"template"`
	LastOpened string `json:"lastOpened"`
}

// Registry persists known vaults, the active vault, and the last used parent
// folder for quick vault creation.
type Registry struct {
	ActivePath    string  `json:"activePath"`
	DefaultParent string  `json:"defaultParent"`
	Vaults        []Entry `json:"vaults"`
}

// LoadRegistry reads <dataDir>/vaults.json. Missing or corrupt files return an
// empty registry so startup is never blocked.
func LoadRegistry(dataDir string) Registry {
	b, err := os.ReadFile(filepath.Join(dataDir, registryFileName))
	if err != nil {
		return Registry{Vaults: []Entry{}}
	}
	var r Registry
	if err := json.Unmarshal(b, &r); err != nil {
		return Registry{Vaults: []Entry{}}
	}
	if r.Vaults == nil {
		r.Vaults = []Entry{}
	}
	return r
}

// SaveRegistry writes <dataDir>/vaults.json atomically.
func SaveRegistry(dataDir string, r Registry) error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("create registry dir: %w", err)
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal registry: %w", err)
	}
	final := filepath.Join(dataDir, registryFileName)
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return fmt.Errorf("write temp registry: %w", err)
	}
	if err := os.Rename(tmp, final); err != nil {
		return fmt.Errorf("commit registry: %w", err)
	}
	return nil
}

// Upsert moves entry to the front of the list (deduplicated by path) and sets
// it as the active vault.
func (r *Registry) Upsert(entry Entry) {
	cleaned := cleanPathKey(entry.Path)
	entry.Path = filepath.Clean(entry.Path)
	if entry.LastOpened == "" {
		entry.LastOpened = time.Now().UTC().Format(time.RFC3339)
	}

	next := make([]Entry, 0, len(r.Vaults)+1)
	next = append(next, entry)
	for _, existing := range r.Vaults {
		if cleanPathKey(existing.Path) == cleaned {
			continue
		}
		next = append(next, existing)
	}
	r.Vaults = next
	r.ActivePath = entry.Path
}

// Remove deletes a vault from the recent list (never from disk). If it was the
// active vault, ActivePath moves to the next vault or becomes empty.
func (r *Registry) Remove(path string) {
	target := cleanPathKey(path)
	next := make([]Entry, 0, len(r.Vaults))
	for _, existing := range r.Vaults {
		if cleanPathKey(existing.Path) == target {
			continue
		}
		next = append(next, existing)
	}
	r.Vaults = next
	if cleanPathKey(r.ActivePath) == target {
		if len(r.Vaults) > 0 {
			r.ActivePath = r.Vaults[0].Path
		} else {
			r.ActivePath = ""
		}
	}
}

func cleanPathKey(p string) string {
	return strings.ToLower(filepath.Clean(p))
}
