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
	if len(initial) != 1 || initial[0].ID != "example" {
		t.Fatalf("unexpected built-in protocols: %+v", initial)
	}

	// Built-in example template cannot be overwritten or deleted.
	if _, err := SaveCustomProtocol(dataDir, Protocol{ID: "example", Name: "Hack"}); !errors.Is(err, ErrBuiltinProtocol) {
		t.Fatalf("expected ErrBuiltinProtocol on save, got %v", err)
	}
	if _, err := DeleteCustomProtocol(dataDir, "example"); !errors.Is(err, ErrBuiltinProtocol) {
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
	if len(saved) != 2 || saved[1].ID != "web-api-qa" {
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
	if len(afterTwo) != 4 || afterTwo[2].ID == afterTwo[3].ID {
		t.Fatalf("expected unique IDs for non-ASCII names, got %+v", afterTwo[2:])
	}

	// FindProtocol finds custom entry.
	if _, ok := FindProtocol(dataDir, "web-api-qa"); !ok {
		t.Fatal("expected FindProtocol to locate web-api-qa")
	}

	// Updating an existing custom protocol replaces it in place.
	updated, err := SaveCustomProtocol(dataDir, Protocol{
		ID:          "web-api-qa",
		Name:        "Web API QA v2",
		Description: "Updated flow",
		AskSources:  false,
		Standards:   []StandardItem{{ID: "s1", Title: "Contract tested"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated) != 4 || updated[1].Name != "Web API QA v2" || len(updated[1].Standards) != 1 {
		t.Fatalf("expected in-place update for web-api-qa, got %+v", updated)
	}

	// Delete custom protocol.
	after, err := DeleteCustomProtocol(dataDir, "web-api-qa")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 3 {
		t.Fatalf("expected 3 protocols remaining, got %d", len(after))
	}
	if _, err := DeleteCustomProtocol(dataDir, "does-not-exist"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting missing protocol, got %v", err)
	}
}

func TestLoadProtocolsFiltersBlankDuplicateAndShadowingIDs(t *testing.T) {
	dataDir := t.TempDir()
	raw := `[
		{"id": "", "name": "Blank"},
		{"id": "example", "name": "Shadow"},
		{"id": "custom-1", "name": "First"},
		{"id": "custom-1", "name": "Duplicate"}
	]`
	if err := os.WriteFile(filepath.Join(dataDir, protocolsFileName), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	got := LoadProtocols(dataDir)
	if len(got) != 2 {
		t.Fatalf("expected 2 protocols (example + custom-1), got %+v", got)
	}
	if got[0].ID != "example" || !got[0].BuiltIn || got[0].Name != "Example" {
		t.Fatalf("expected built-in example untouched, got %+v", got[0])
	}
	if got[1].ID != "custom-1" || got[1].Name != "First" {
		t.Fatalf("expected first custom-1 kept, got %+v", got[1])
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
