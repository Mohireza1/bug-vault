package vault

import (
	"errors"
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

	// Delete custom protocol.
	after, err := DeleteCustomProtocol(dataDir, "web-api-qa")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 2 {
		t.Fatalf("expected 2 built-in protocols remaining, got %d", len(after))
	}
}
