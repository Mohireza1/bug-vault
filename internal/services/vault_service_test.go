package services

import (
	"testing"
)

func TestVaultServiceLifecycle(t *testing.T) {
	dataDir := t.TempDir()
	parentDir := t.TempDir()

	svc := NewVaultService(dataDir, func(_, _ string) (string, error) {
		return parentDir, nil
	})

	state, err := svc.State()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Templates) < 3 {
		t.Fatalf("expected templates in initial state, got %d", len(state.Templates))
	}

	picked, err := svc.PickFolder("Pick", "")
	if err != nil || picked != parentDir {
		t.Fatalf("PickFolder got (%q, %v), want %q", picked, err, parentDir)
	}

	created, err := svc.CreateVault(parentDir, "ShopApp", "playwright-ts", "game-qa", nil)
	if err != nil {
		t.Fatal(err)
	}
	if created.ActivePath == "" || created.DefaultParent != parentDir || len(created.Vaults) != 1 {
		t.Fatalf("unexpected created state: %+v", created)
	}
	if len(created.Tree) == 0 {
		t.Fatal("expected template files in tree")
	}

	// File CRUD inside active vault.
	tree, err := svc.CreateFile("bugs/login.md")
	if err != nil || len(tree) == 0 {
		t.Fatalf("CreateFile failed: %v", err)
	}
	if _, err := svc.RenameEntry("bugs/login.md", "auth.md"); err != nil {
		t.Fatalf("RenameEntry failed: %v", err)
	}
	if _, err := svc.DeleteEntry("bugs/auth.md"); err != nil {
		t.Fatalf("DeleteEntry failed: %v", err)
	}

	// Duplicate creation fails with an error.
	if _, err := svc.CreateVault(parentDir, "ShopApp", "blank", "basic", nil); err == nil {
		t.Fatal("expected error for duplicate vault")
	}

	// Remove from recent list.
	removed, err := svc.RemoveVault(created.ActivePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed.Vaults) != 0 || removed.ActivePath != "" {
		t.Fatalf("expected empty list after remove: %+v", removed)
	}
}
