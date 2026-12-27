// Package runner persists isolated test runs and their results per vault.
package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"bug-vault/internal/platform"
)

const (
	runsFileName       = "test-runs.json"
	legacyRunsFileName = "qase-runs.json"
)

type legacyRunSidecarEntry struct {
	RunMapJSON    string `json:"runMapJson,omitempty"`
	LinkedBugFile string `json:"linkedBugFile,omitempty"`
	HistoryJSON   string `json:"historyJson,omitempty"`
}

func loadLegacyRunState(vaultPath, key string) (legacyRunSidecarEntry, bool) {
	p := filepath.Join(filepath.Clean(vaultPath), ".bugvault", legacyRunsFileName)
	b, err := os.ReadFile(p)
	if err != nil {
		return legacyRunSidecarEntry{}, false
	}
	var store map[string]legacyRunSidecarEntry
	if err := json.Unmarshal(b, &store); err != nil {
		return legacyRunSidecarEntry{}, false
	}
	entry, ok := store[key]
	return entry, ok
}

// ErrInvalidRelPath is returned when a vault-relative file key is empty or escapes the vault.
var ErrInvalidRelPath = errors.New("invalid relative path")

var runsStoreMu sync.Mutex

// ExternalRef holds remote sync metadata attached to a run by any plugin
// (keyed by plugin ID, e.g. "qase").
type ExternalRef struct {
	RunID    int    `json:"runId,omitempty"`
	URL      string `json:"url,omitempty"`
	PushedAt string `json:"pushedAt,omitempty"`
}

// RunRecord is a single isolated, switchable test run for a *.cases.json file.
// Runs never share or overwrite each other's results.
type RunRecord struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	CreatedAt    string                 `json:"createdAt"`
	ScopeCaseIDs []int                  `json:"scopeCaseIds,omitempty"`
	ResultsJSON  string                 `json:"resultsJson,omitempty"`
	ExternalRefs map[string]ExternalRef `json:"externalRefs,omitempty"`
}

// FileRunsState holds all isolated runs and optional linked .bugs.md path
// for one *.cases.json file inside <vaultPath>/.bugvault/test-runs.json.
type FileRunsState struct {
	ActiveRunID   string      `json:"activeRunId,omitempty"`
	LinkedBugFile string      `json:"linkedBugFile,omitempty"`
	Runs          []RunRecord `json:"runs,omitempty"`
}

func normalizeRelKey(relPath string) (string, error) {
	cleaned := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	if cleaned == "" || strings.ContainsRune(cleaned, 0) {
		return "", ErrInvalidRelPath
	}
	norm := path.Clean(cleaned)
	if norm == "." || norm == ".." || strings.HasPrefix(norm, "../") {
		return "", ErrInvalidRelPath
	}
	return norm, nil
}

func runsStorePath(vaultPath string) string {
	return filepath.Join(filepath.Clean(vaultPath), ".bugvault", runsFileName)
}

func loadRunsStore(vaultPath string) (map[string]FileRunsState, error) {
	out := map[string]FileRunsState{}
	b, err := os.ReadFile(runsStorePath(vaultPath))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return out, nil
		}
		return nil, err
	}
	var parsed map[string]FileRunsState
	if err := json.Unmarshal(b, &parsed); err != nil {
		return nil, err
	}
	if parsed == nil {
		return out, nil
	}
	return parsed, nil
}

func saveRunsStore(vaultPath string, store map[string]FileRunsState) error {
	b, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return platform.WriteFileAtomic(runsStorePath(vaultPath), b, 0o600)
}

// LoadFileRuns returns the isolated runs state for relPath.
// If relPath is not yet in test-runs.json, it transparently checks legacy
// .bugvault/qase-runs.json and returns a migrated view without mutating disk.
// Corrupted or unreadable test-runs.json errors are returned rather than masked.
func LoadFileRuns(vaultPath, relPath string) (FileRunsState, bool, error) {
	runsStoreMu.Lock()
	defer runsStoreMu.Unlock()
	key, err := normalizeRelKey(relPath)
	if err != nil {
		return FileRunsState{}, false, err
	}
	store, err := loadRunsStore(vaultPath)
	if err != nil {
		return FileRunsState{}, false, fmt.Errorf("read %s: %w", runsFileName, err)
	}
	if entry, ok := store[key]; ok {
		return entry, true, nil
	}
	// Seamless one-time read fallback from legacy qase-runs.json.
	legacy, ok := loadLegacyRunState(vaultPath, key)
	if !ok {
		return FileRunsState{}, false, nil
	}
	return migrateLegacy(legacy), true, nil
}

// SaveFileRuns persists the isolated runs state for relPath atomically inside
// <vaultPath>/.bugvault/test-runs.json. Refuses to overwrite a corrupted file.
func SaveFileRuns(vaultPath, relPath string, state FileRunsState) error {
	runsStoreMu.Lock()
	defer runsStoreMu.Unlock()
	key, err := normalizeRelKey(relPath)
	if err != nil {
		return err
	}
	store, err := loadRunsStore(vaultPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", runsFileName, err)
	}
	if len(state.Runs) == 0 && state.LinkedBugFile == "" {
		// If a legacy entry exists, keep an empty tombstone so deleted runs never resurrect.
		if _, hasLegacy := loadLegacyRunState(vaultPath, key); hasLegacy {
			store[key] = FileRunsState{}
		} else {
			delete(store, key)
		}
	} else {
		store[key] = state
	}
	return saveRunsStore(vaultPath, store)
}

// RenameRunKeys remaps any test-runs.json keys and LinkedBugFile references
// matching oldRel (or nested under oldRel+"/") to newRel. It is a no-op when
// test-runs.json does not exist yet.
func RenameRunKeys(vaultPath, oldRel, newRel string) error {
	runsStoreMu.Lock()
	defer runsStoreMu.Unlock()

	oldKey, err := normalizeRelKey(oldRel)
	if err != nil {
		return err
	}
	newKey, err := normalizeRelKey(newRel)
	if err != nil {
		return err
	}
	if oldKey == newKey {
		return nil
	}
	if _, statErr := os.Stat(runsStorePath(vaultPath)); os.IsNotExist(statErr) {
		return nil
	}
	store, err := loadRunsStore(vaultPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", runsFileName, err)
	}
	changed := false
	next := make(map[string]FileRunsState, len(store))
	for k, state := range store {
		targetKey := k
		if k == oldKey {
			targetKey = newKey
			changed = true
		} else if strings.HasPrefix(k, oldKey+"/") {
			targetKey = newKey + k[len(oldKey):]
			changed = true
		}
		if strings.TrimSpace(state.LinkedBugFile) != "" {
			if linkedKey, normErr := normalizeRelKey(state.LinkedBugFile); normErr == nil {
				if linkedKey == oldKey {
					state.LinkedBugFile = newKey
					changed = true
				} else if strings.HasPrefix(linkedKey, oldKey+"/") {
					state.LinkedBugFile = newKey + linkedKey[len(oldKey):]
					changed = true
				}
			}
		}
		next[targetKey] = state
	}
	if !changed {
		return nil
	}
	return saveRunsStore(vaultPath, next)
}

// FindLinkedCaseFiles returns all normalized *.cases.json paths inside test-runs.json
// whose LinkedBugFile matches bugRelPath.
func FindLinkedCaseFiles(vaultPath, bugRelPath string) ([]string, error) {
	runsStoreMu.Lock()
	defer runsStoreMu.Unlock()
	bugKey, err := normalizeRelKey(bugRelPath)
	if err != nil {
		return nil, err
	}
	store, err := loadRunsStore(vaultPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", runsFileName, err)
	}
	var out []string
	for casePath, state := range store {
		if strings.TrimSpace(state.LinkedBugFile) == "" {
			continue
		}
		linkedKey, normErr := normalizeRelKey(state.LinkedBugFile)
		if normErr == nil && linkedKey == bugKey {
			out = append(out, casePath)
		}
	}
	sort.Strings(out)
	return out, nil
}

var validRunStatuses = map[string]bool{
	"untested": true,
	"passed":   true,
	"failed":   true,
	"blocked":  true,
	"skipped":  true,
	"invalid":  true,
}

// UpdateCaseStatusForLinkedBug updates caseID's status in the active run of every
// *.cases.json file linked to bugRelPath. Returns the number of files updated.
func UpdateCaseStatusForLinkedBug(vaultPath, bugRelPath string, caseID int, status string) (int, error) {
	if caseID <= 0 {
		return 0, fmt.Errorf("invalid case id: %d", caseID)
	}
	if !validRunStatuses[status] {
		return 0, fmt.Errorf("invalid run status: %q", status)
	}
	runsStoreMu.Lock()
	defer runsStoreMu.Unlock()
	bugKey, err := normalizeRelKey(bugRelPath)
	if err != nil {
		return 0, err
	}
	store, err := loadRunsStore(vaultPath)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", runsFileName, err)
	}
	updated := 0
	now := time.Now().UTC().Format(time.RFC3339)

	for casePath, state := range store {
		if strings.TrimSpace(state.LinkedBugFile) == "" {
			continue
		}
		linkedKey, normErr := normalizeRelKey(state.LinkedBugFile)
		if normErr != nil || linkedKey != bugKey || len(state.Runs) == 0 {
			continue
		}
		idx := -1
		for i := range state.Runs {
			if state.Runs[i].ID == state.ActiveRunID {
				idx = i
				break
			}
		}
		if idx == -1 {
			idx = 0
		}
		run := state.Runs[idx]
		// Respect scoped runs: only update if unscoped or caseID is in scope.
		if len(run.ScopeCaseIDs) > 0 {
			inScope := false
			for _, id := range run.ScopeCaseIDs {
				if id == caseID {
					inScope = true
					break
				}
			}
			if !inScope {
				continue
			}
		}
		var results map[string]map[string]any
		if run.ResultsJSON != "" && run.ResultsJSON != "{}" {
			if err := json.Unmarshal([]byte(run.ResultsJSON), &results); err != nil {
				return 0, fmt.Errorf("parse results for %s: %w", casePath, err)
			}
		}
		if results == nil {
			results = map[string]map[string]any{}
		}
		key := fmt.Sprintf("%d", caseID)
		entry := results[key]
		if entry == nil {
			entry = map[string]any{"steps": map[string]any{}}
		}
		if entry["status"] == status {
			continue
		}
		entry["status"] = status
		entry["updatedAt"] = now
		// Clear stale failed/blocked step statuses when auto-passing a case from closed bugs.
		if status == "passed" {
			if steps, ok := entry["steps"].(map[string]any); ok {
				for sk, sv := range steps {
					if sv == "failed" || sv == "blocked" {
						steps[sk] = "passed"
					}
				}
			}
		}
		results[key] = entry
		b, err := json.Marshal(results)
		if err != nil {
			continue
		}
		run.ResultsJSON = string(b)
		if run.ExternalRefs != nil {
			for pluginID, ref := range run.ExternalRefs {
				if ref.PushedAt != "" {
					ref.PushedAt = ""
					run.ExternalRefs[pluginID] = ref
				}
			}
		}
		state.Runs[idx] = run
		store[casePath] = state
		updated++
	}
	if updated == 0 {
		return 0, nil
	}
	if err := saveRunsStore(vaultPath, store); err != nil {
		return 0, err
	}
	return updated, nil
}

type legacyArchivedRun struct {
	ID        string          `json:"id"`
	Label     string          `json:"label"`
	CreatedAt string          `json:"createdAt"`
	Results   json.RawMessage `json:"results"`
}

func uniqueRunID(base string, seen map[string]bool) string {
	id := base
	if !seen[id] {
		seen[id] = true
		return id
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		if !seen[candidate] {
			seen[candidate] = true
			return candidate
		}
	}
}

func migrateLegacy(legacy legacyRunSidecarEntry) FileRunsState {
	out := FileRunsState{
		LinkedBugFile: legacy.LinkedBugFile,
	}
	seen := map[string]bool{}
	hasActive := legacy.RunMapJSON != "" && legacy.RunMapJSON != "{}"
	if hasActive {
		id := uniqueRunID("migrated-active", seen)
		out.Runs = append(out.Runs, RunRecord{
			ID:          id,
			Name:        "Current run",
			CreatedAt:   "",
			ResultsJSON: legacy.RunMapJSON,
		})
		out.ActiveRunID = id
	}
	if legacy.HistoryJSON != "" && legacy.HistoryJSON != "[]" {
		var archived []legacyArchivedRun
		if err := json.Unmarshal([]byte(legacy.HistoryJSON), &archived); err == nil {
			for _, a := range archived {
				resJSON := ""
				if len(a.Results) > 0 && string(a.Results) != "{}" && string(a.Results) != "null" {
					resJSON = string(a.Results)
				}
				name := a.Label
				if name == "" {
					name = "Archived run"
				}
				baseID := a.ID
				if baseID == "" {
					baseID = "migrated-" + name
				}
				out.Runs = append(out.Runs, RunRecord{
					ID:          uniqueRunID(baseID, seen),
					Name:        name,
					CreatedAt:   a.CreatedAt,
					ResultsJSON: resJSON,
				})
			}
		}
	}
	if out.ActiveRunID == "" && len(out.Runs) > 0 {
		out.ActiveRunID = out.Runs[0].ID
	}
	return out
}
