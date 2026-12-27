package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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
	legacyDir := filepath.Join(dir, ".bugvault")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyBytes, err := json.Marshal(map[string]legacyRunSidecarEntry{
		rel: {
			RunMapJSON:    `{"10":{"status":"passed","steps":{}}}`,
			LinkedBugFile: "bugs/legacy.bugs.md",
			HistoryJSON:   `[{"id":"old-1","label":"Run #1","createdAt":"2026-12-19T12:00:00Z","results":{"10":{"status":"failed","steps":{}}}}]`,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, legacyRunsFileName), legacyBytes, 0o644); err != nil {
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

func TestFindLinkedCaseFilesAndUpdateCaseStatus(t *testing.T) {
	dir := t.TempDir()
	casePath := "cases/auth.cases.json"
	bugPath := "bugs/auth.bugs.md"

	if err := SaveFileRuns(dir, casePath, FileRunsState{
		ActiveRunID:   "r1",
		LinkedBugFile: bugPath,
		Runs: []RunRecord{
			{
				ID:          "r1",
				Name:        "Run #1",
				ResultsJSON: `{"101":{"status":"failed","steps":{"0":"failed","1":"passed"}}}`,
				ExternalRefs: map[string]ExternalRef{
					"qase": {RunID: 7, PushedAt: "2026-12-20T00:00:00Z"},
				},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := UpdateCaseStatusForLinkedBug(dir, bugPath, 0, "passed"); err == nil {
		t.Fatal("expected error for invalid caseID")
	}
	if _, err := UpdateCaseStatusForLinkedBug(dir, bugPath, 101, "bogus"); err == nil {
		t.Fatal("expected error for invalid status")
	}

	files, err := FindLinkedCaseFiles(dir, "bugs\\auth.bugs.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != casePath {
		t.Fatalf("expected [%s], got %v", casePath, files)
	}

	updated, err := UpdateCaseStatusForLinkedBug(dir, bugPath, 101, "passed")
	if err != nil {
		t.Fatal(err)
	}
	if updated != 1 {
		t.Fatalf("expected 1 updated file, got %d", updated)
	}

	got, ok, err := LoadFileRuns(dir, casePath)
	if err != nil || !ok {
		t.Fatalf("LoadFileRuns: ok=%v err=%v", ok, err)
	}
	if got.Runs[0].ExternalRefs["qase"].PushedAt != "" {
		t.Fatalf("expected pushedAt cleared after status update, got %+v", got.Runs[0].ExternalRefs["qase"])
	}
	var res map[string]struct {
		Status    string            `json:"status"`
		UpdatedAt string            `json:"updatedAt"`
		Steps     map[string]string `json:"steps"`
	}
	if err := json.Unmarshal([]byte(got.Runs[0].ResultsJSON), &res); err != nil {
		t.Fatalf("unmarshal results: %v", err)
	}
	if res["101"].Status != "passed" || res["101"].UpdatedAt == "" {
		t.Fatalf("expected case 101 passed with updatedAt, got %+v", res["101"])
	}
	if res["101"].Steps["0"] != "passed" || res["101"].Steps["1"] != "passed" {
		t.Fatalf("expected failed step 0 updated to passed, got %+v", res["101"].Steps)
	}
}

func TestRenameRunKeys(t *testing.T) {
	dir := t.TempDir()
	state := FileRunsState{
		ActiveRunID:   "r1",
		LinkedBugFile: "qa/auth/auth.bugs.md",
		Runs: []RunRecord{
			{ID: "r1", Name: "Run #1", ResultsJSON: `{"1":{"status":"passed","steps":{}}}`},
		},
	}
	if err := SaveFileRuns(dir, "qa/auth/auth.cases.json", state); err != nil {
		t.Fatalf("SaveFileRuns: %v", err)
	}

	// Rename parent folder — should remap both key and LinkedBugFile.
	if err := RenameRunKeys(dir, "qa/auth", "qa/login"); err != nil {
		t.Fatalf("RenameRunKeys folder: %v", err)
	}
	if _, ok, err := LoadFileRuns(dir, "qa/auth/auth.cases.json"); err != nil || ok {
		t.Fatalf("old key should be gone, got ok=%v err=%v", ok, err)
	}
	got, ok, err := LoadFileRuns(dir, "qa/login/auth.cases.json")
	if err != nil || !ok {
		t.Fatalf("new key missing: ok=%v err=%v", ok, err)
	}
	if got.LinkedBugFile != "qa/login/auth.bugs.md" {
		t.Fatalf("expected LinkedBugFile remapped, got %q", got.LinkedBugFile)
	}

	// Rename file directly.
	if err := RenameRunKeys(dir, "qa/login/auth.cases.json", "qa/login/signin.cases.json"); err != nil {
		t.Fatalf("RenameRunKeys file: %v", err)
	}
	got2, ok, err := LoadFileRuns(dir, "qa/login/signin.cases.json")
	if err != nil || !ok || len(got2.Runs) != 1 {
		t.Fatalf("renamed file key missing: ok=%v err=%v got=%+v", ok, err, got2)
	}
}
