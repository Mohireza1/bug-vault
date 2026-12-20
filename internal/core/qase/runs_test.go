package qase

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunSidecarSaveLoadAndDelete(t *testing.T) {
	dir := t.TempDir()

	if _, ok := LoadRunState(dir, "cases/auth.cases.json"); ok {
		t.Fatal("expected missing entry initially")
	}

	entry := RunSidecarEntry{
		RunMapJSON:    `{"101":{"status":"failed","steps":{"0":"failed"},"note":"timeout"}}`,
		LinkedBugFile: "bugs/auth.bugs.md",
		HistoryJSON:   `[{"id":"r1","label":"Run #1","createdAt":"2026-12-20T00:00:00Z","kind":"full","results":{"101":{"status":"failed","steps":{}}}}]`,
	}
	if err := SaveRunState(dir, "cases\\auth.cases.json", entry); err != nil {
		t.Fatalf("SaveRunState: %v", err)
	}

	got, ok := LoadRunState(dir, "cases/auth.cases.json")
	if !ok {
		t.Fatal("expected saved entry to exist")
	}
	if got.RunMapJSON != entry.RunMapJSON || got.LinkedBugFile != entry.LinkedBugFile || got.HistoryJSON != entry.HistoryJSON {
		t.Fatalf("unexpected entry: %+v", got)
	}

	// Keeping only history must not delete the entry.
	if err := SaveRunState(dir, "cases/auth.cases.json", RunSidecarEntry{HistoryJSON: entry.HistoryJSON}); err != nil {
		t.Fatalf("SaveRunState history-only: %v", err)
	}
	if got, ok := LoadRunState(dir, "cases/auth.cases.json"); !ok || got.HistoryJSON != entry.HistoryJSON {
		t.Fatalf("expected history-only entry to persist, got ok=%v entry=%+v", ok, got)
	}

	// Saving an empty entry deletes it cleanly.
	if err := SaveRunState(dir, "cases/auth.cases.json", RunSidecarEntry{RunMapJSON: "{}", HistoryJSON: "[]"}); err != nil {
		t.Fatalf("SaveRunState delete: %v", err)
	}
	if _, ok := LoadRunState(dir, "cases/auth.cases.json"); ok {
		t.Fatal("expected empty entry to be deleted")
	}
}

func TestRunSidecarCorruptedFileRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".bugvault", "qase-runs.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	corrupt := []byte("{not valid json")
	if err := os.WriteFile(p, corrupt, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if err := SaveRunState(dir, "cases/a.cases.json", RunSidecarEntry{RunMapJSON: `{"1":{"status":"passed","steps":{}}}`}); err == nil {
		t.Fatal("expected SaveRunState to fail on corrupted sidecar JSON")
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != string(corrupt) {
		t.Fatalf("expected corrupted sidecar to remain untouched, got %q", string(got))
	}
}
