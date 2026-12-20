package runner

import (
	"os"
	"path/filepath"
	"testing"

	"bug-vault/internal/core/qase"
)

func TestFileRunsSaveLoadDeleteAndCorruptionGuard(t *testing.T) {
	dir := t.TempDir()
	rel := "cases/auth.cases.json"

	if _, ok, err := LoadFileRuns(dir, rel); err != nil || ok {
		t.Fatalf("expected missing entry initially, got ok=%v err=%v", ok, err)
	}

	if _, _, err := LoadFileRuns(dir, "../escape.cases.json"); err == nil {
		t.Fatal("expected traversal path error")
	}
	if _, _, err := LoadFileRuns(dir, "   "); err == nil {
		t.Fatal("expected empty path error")
	}

	state := FileRunsState{
		ActiveRunID:   "r2",
		LinkedBugFile: "bugs/auth.bugs.md",
		Runs: []RunRecord{
			{
				ID:          "r1",
				Name:        "Run #1",
				CreatedAt:   "2026-12-20T00:00:00Z",
				ResultsJSON: `{"101":{"status":"failed","steps":{}}}`,
				ExternalRefs: map[string]ExternalRef{
					"qase": {RunID: 42, PushedAt: "2026-12-20T01:00:00Z"},
				},
			},
			{
				ID:           "r2",
				Name:         "Retest #2",
				CreatedAt:    "2026-12-20T02:00:00Z",
				ScopeCaseIDs: []int{101},
				ResultsJSON:  `{"101":{"status":"passed","steps":{}}}`,
			},
		},
	}
	if err := SaveFileRuns(dir, "cases\\auth.cases.json", state); err != nil {
		t.Fatalf("SaveFileRuns: %v", err)
	}

	got, ok, err := LoadFileRuns(dir, rel)
	if err != nil || !ok {
		t.Fatalf("expected saved state to exist, ok=%v err=%v", ok, err)
	}
	if got.ActiveRunID != "r2" || len(got.Runs) != 2 || got.Runs[0].ExternalRefs["qase"].RunID != 42 {
		t.Fatalf("unexpected state: %+v", got)
	}
	if len(got.Runs[1].ScopeCaseIDs) != 1 || got.Runs[1].ScopeCaseIDs[0] != 101 {
		t.Fatalf("expected scopeCaseIds preserved: %+v", got.Runs[1])
	}

	// Corrupted file must error and must not be overwritten.
	p := filepath.Join(dir, ".bugvault", runsFileName)
	corrupt := []byte("{corrupt")
	if err := os.WriteFile(p, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadFileRuns(dir, rel); err == nil {
		t.Fatal("expected error reading corrupted file")
	}
	if err := SaveFileRuns(dir, rel, state); err == nil {
		t.Fatal("expected error saving over corrupted file")
	}
	after, _ := os.ReadFile(p)
	if string(after) != string(corrupt) {
		t.Fatalf("corrupted file was modified: %q", string(after))
	}
}

func TestFileRunsMigratesLegacyQaseSidecar(t *testing.T) {
	dir := t.TempDir()
	rel := "cases/legacy.cases.json"
	if err := qase.SaveRunState(dir, rel, qase.RunSidecarEntry{
		RunMapJSON:    `{"10":{"status":"passed","steps":{}}}`,
		LinkedBugFile: "bugs/legacy.bugs.md",
		HistoryJSON:   `[{"id":"old-1","label":"Run #1","createdAt":"2026-12-19T12:00:00Z","results":{"10":{"status":"failed","steps":{}}}}]`,
	}); err != nil {
		t.Fatal(err)
	}

	got, ok, err := LoadFileRuns(dir, rel)
	if err != nil || !ok {
		t.Fatalf("expected migrated state from legacy qase-runs.json, ok=%v err=%v", ok, err)
	}
	if got.LinkedBugFile != "bugs/legacy.bugs.md" {
		t.Fatalf("expected linked bug file preserved, got %q", got.LinkedBugFile)
	}
	if len(got.Runs) != 2 || got.ActiveRunID != got.Runs[0].ID {
		t.Fatalf("expected 2 migrated runs (active + history), got %+v", got)
	}
	if got.Runs[1].Name != "Run #1" {
		t.Fatalf("expected archived label preserved, got %q", got.Runs[1].Name)
	}

	// Saving empty state writes a tombstone so legacy data does not resurrect.
	if err := SaveFileRuns(dir, rel, FileRunsState{}); err != nil {
		t.Fatal(err)
	}
	afterDelete, ok, err := LoadFileRuns(dir, rel)
	if err != nil || !ok {
		t.Fatalf("expected tombstone entry, ok=%v err=%v", ok, err)
	}
	if len(afterDelete.Runs) != 0 || afterDelete.LinkedBugFile != "" {
		t.Fatalf("expected legacy runs not to resurrect, got %+v", afterDelete)
	}
}
