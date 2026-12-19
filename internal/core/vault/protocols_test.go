package vault

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCustomProtocolsCRUD(t *testing.T) {
	dataDir := t.TempDir()

	initial := LoadProtocols(dataDir)
	if len(initial) != 2 || initial[0].ID != "game-qa" || initial[1].ID != "basic" {
		t.Fatalf("unexpected built-in protocols: %+v", initial)
	}

	// Built-in protocols cannot be overwritten or deleted.
	if _, err := SaveCustomProtocol(dataDir, Protocol{ID: "game-qa", Name: "Hack"}); !errors.Is(err, ErrBuiltinProtocol) {
		t.Fatalf("expected ErrBuiltinProtocol on save, got %v", err)
	}
	if _, err := DeleteCustomProtocol(dataDir, "basic"); !errors.Is(err, ErrBuiltinProtocol) {
		t.Fatalf("expected ErrBuiltinProtocol on delete, got %v", err)
	}

	// Create a custom protocol.
	saved, err := SaveCustomProtocol(dataDir, Protocol{
		Name:                "Web API QA",
		Description:         "Light API testing flow",
		AskSources:          true,
		RequireZeroOpenBugs: false,
		Standards: []StandardItem{
			{ID: "schema", Title: "OpenAPI schema validated", Subtasks: []StandardSubtask{}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 3 || saved[2].ID != "web-api-qa" {
		t.Fatalf("unexpected saved protocols: %+v", saved)
	}

	// Non-ASCII names generate unique IDs instead of colliding.
	if _, err := SaveCustomProtocol(dataDir, Protocol{Name: "تست ۱"}); err != nil {
		t.Fatal(err)
	}
	afterTwo, err := SaveCustomProtocol(dataDir, Protocol{Name: "تست ۲"})
	if err != nil {
		t.Fatal(err)
	}
	if len(afterTwo) != 5 || afterTwo[3].ID == afterTwo[4].ID {
		t.Fatalf("expected unique IDs for non-ASCII names, got %+v", afterTwo[3:])
	}

	// FindProtocol finds custom entry.
	if _, ok := FindProtocol(dataDir, "web-api-qa"); !ok {
		t.Fatal("expected FindProtocol to locate web-api-qa")
	}

	// Delete custom protocol.
	after, err := DeleteCustomProtocol(dataDir, "web-api-qa")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 4 {
		t.Fatalf("expected 4 protocols remaining, got %d", len(after))
	}
	if _, err := DeleteCustomProtocol(dataDir, "does-not-exist"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting missing protocol, got %v", err)
	}
}

func TestSaveCustomProtocolRefusesCorruptFileAndEmptyStandardsPersist(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, protocolsFileName), []byte("{corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveCustomProtocol(dataDir, Protocol{Name: "New"}); err == nil {
		t.Fatal("expected error when protocols.json is corrupt")
	}

	// Intentionally empty standards list must stay empty when reloaded.
	entry, err := CreateVault(t.TempDir(), "EmptyStd", "blank")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveStandards(entry.Path, []StandardItem{}); err != nil {
		t.Fatal(err)
	}
	if got := ReadStandards(entry.Path); len(got) != 0 {
		t.Fatalf("expected empty standards list to persist, got %d items", len(got))
	}
	if err := ApplyProtocolMeta(entry.Path, "custom", false); err != nil {
		t.Fatal(err)
	}
	ready, err := EvaluateReadiness(entry.Path)
	if err != nil {
		t.Fatal(err)
	}
	if ready.RequireZeroOpenBugs || !ready.Ready {
		t.Fatalf("expected requireZeroOpenBugs=false and ready=true, got %+v", ready)
	}
}
