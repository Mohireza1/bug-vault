package services

import (
	"os"
	"path/filepath"
	"testing"

	"bug-vault/internal/core/vault"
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

	created, err := svc.CreateVault(parentDir, "ShopApp", "playwright-ts", "example", nil)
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
	if _, err := svc.CreateVault(parentDir, "ShopApp", "blank", "", nil); err == nil {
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

func TestCreateVaultProtocolModesAndRollback(t *testing.T) {
	dataDir := t.TempDir()
	parentDir := t.TempDir()
	svc := NewVaultService(dataDir, nil)

	// Invalid/removed protocol fails before creating any directory on disk.
	if _, err := svc.CreateVault(parentDir, "GhostVault", "blank", "game-qa", nil); err == nil {
		t.Fatal("expected error for removed protocol id")
	}
	if _, err := os.Stat(filepath.Join(parentDir, "GhostVault")); !os.IsNotExist(err) {
		t.Fatalf("expected no orphaned directory for invalid protocol, got stat err=%v", err)
	}

	// Empty protocolID ("None") starts with an empty standards.json list.
	noneVault, err := svc.CreateVault(parentDir, "NoneVault", "blank", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := vault.ReadStandards(noneVault.ActivePath); len(got) != 0 {
		t.Fatalf("expected 0 standards for None protocol, got %d", len(got))
	}

	// Custom protocol applies its standards and requireZeroOpenBugs setting.
	if _, err := svc.SaveProtocol(vault.Protocol{
		Name:                "API QA",
		RequireZeroOpenBugs: false,
		Standards: []vault.StandardItem{
			{ID: "openapi", Title: "OpenAPI valid"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	customVault, err := svc.CreateVault(parentDir, "ApiVault", "blank", "api-qa", nil)
	if err != nil {
		t.Fatal(err)
	}
	stds := vault.ReadStandards(customVault.ActivePath)
	if len(stds) != 1 || stds[0].Title != "OpenAPI valid" {
		t.Fatalf("expected custom protocol standards, got %+v", stds)
	}
	ready, err := vault.EvaluateReadiness(customVault.ActivePath)
	if err != nil {
		t.Fatal(err)
	}
	if ready.RequireZeroOpenBugs {
		t.Fatal("expected requireZeroOpenBugs=false from custom protocol")
	}
}
