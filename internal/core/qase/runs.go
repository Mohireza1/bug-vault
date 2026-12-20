package qase

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const runsFileName = "qase-runs.json"

var runsStoreMu sync.Mutex

// RunSidecarEntry holds portable per-file runner progress and optional linked
// .bugs.md path stored in <vaultPath>/.bugvault/qase-runs.json so *.cases.json
// stays pure Qase JSON.
type RunSidecarEntry struct {
	RunMapJSON    string `json:"runMapJson,omitempty"`
	LinkedBugFile string `json:"linkedBugFile,omitempty"`
}

// LoadRunState returns the saved runner state and bug link for relPath inside vaultPath.
func LoadRunState(vaultPath, relPath string) (RunSidecarEntry, bool) {
	runsStoreMu.Lock()
	defer runsStoreMu.Unlock()
	store := loadRunsStore(vaultPath)
	entry, ok := store[normalizeRelKey(relPath)]
	return entry, ok
}

// SaveRunState persists the runner state and bug link for relPath atomically
// inside <vaultPath>/.bugvault/qase-runs.json. Empty entries are removed.
func SaveRunState(vaultPath, relPath string, entry RunSidecarEntry) error {
	runsStoreMu.Lock()
	defer runsStoreMu.Unlock()
	store := loadRunsStore(vaultPath)
	key := normalizeRelKey(relPath)
	if (entry.RunMapJSON == "" || entry.RunMapJSON == "{}") && entry.LinkedBugFile == "" {
		delete(store, key)
	} else {
		store[key] = entry
	}
	return saveRunsStore(vaultPath, store)
}

func runsStorePath(vaultPath string) string {
	return filepath.Join(filepath.Clean(vaultPath), ".bugvault", runsFileName)
}

func loadRunsStore(vaultPath string) map[string]RunSidecarEntry {
	out := map[string]RunSidecarEntry{}
	b, err := os.ReadFile(runsStorePath(vaultPath))
	if err != nil {
		return out
	}
	var parsed map[string]RunSidecarEntry
	if err := json.Unmarshal(b, &parsed); err != nil || parsed == nil {
		return out
	}
	return parsed
}

func saveRunsStore(vaultPath string, store map[string]RunSidecarEntry) error {
	p := runsStorePath(vaultPath)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
