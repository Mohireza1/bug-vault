package qase

import (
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
	}
	if err := SaveRunState(dir, "cases\\auth.cases.json", entry); err != nil {
		t.Fatalf("SaveRunState: %v", err)
	}

	got, ok := LoadRunState(dir, "cases/auth.cases.json")
	if !ok {
		t.Fatal("expected saved entry to exist")
	}
	if got.RunMapJSON != entry.RunMapJSON || got.LinkedBugFile != entry.LinkedBugFile {
		t.Fatalf("unexpected entry: %+v", got)
	}

	// Saving an empty entry deletes it cleanly.
	if err := SaveRunState(dir, "cases/auth.cases.json", RunSidecarEntry{RunMapJSON: "{}"}); err != nil {
		t.Fatalf("SaveRunState delete: %v", err)
	}
	if _, ok := LoadRunState(dir, "cases/auth.cases.json"); ok {
		t.Fatal("expected empty entry to be deleted")
	}
}
