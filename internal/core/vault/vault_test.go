package vault

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTemplatesAvailable(t *testing.T) {
	tpls := Templates()
	if len(tpls) < 3 {
		t.Fatalf("expected at least 3 templates, got %d", len(tpls))
	}
	for _, tpl := range tpls {
		if tpl.ID == "" || tpl.Name == "" {
			t.Fatalf("invalid template: %+v", tpl)
		}
	}
}

func TestCreateAndOpenVault(t *testing.T) {
	parent := t.TempDir()
	entry, err := CreateVault(parent, "My Project", "playwright-ts")
	if err != nil {
		t.Fatalf("CreateVault failed: %v", err)
	}
	if entry.Name != "My Project" || entry.Template != "playwright-ts" {
		t.Fatalf("unexpected entry: %+v", entry)
	}

	// Verify template structure and hidden metadata exist.
	for _, rel := range []string{
		"README.md",
		".gitignore",
		"bugs/tracker.bugs.md",
		"bugs/TEMPLATE.md",
		"tests/example.spec.ts",
		"notes",
		".bugvault/vault.json",
	} {
		if _, err := os.Stat(filepath.Join(entry.Path, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s to exist: %v", rel, err)
		}
	}

	// Duplicate creation must fail with ErrExists.
	if _, err := CreateVault(parent, "My Project", "blank"); !errors.Is(err, ErrExists) {
		t.Fatalf("expected ErrExists, got %v", err)
	}

	// Reopening reads metadata.
	reopened, err := OpenVault(entry.Path)
	if err != nil {
		t.Fatalf("OpenVault failed: %v", err)
	}
	if reopened.Name != "My Project" || reopened.Template != "playwright-ts" {
		t.Fatalf("reopened mismatch: %+v", reopened)
	}
}

func TestOpenExistingPlainFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "legacy-app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry, err := OpenVault(dir)
	if err != nil {
		t.Fatalf("OpenVault failed: %v", err)
	}
	if entry.Name != "legacy-app" || entry.Template != "existing" {
		t.Fatalf("unexpected entry: %+v", entry)
	}
}

func TestRegistryLifecycle(t *testing.T) {
	dataDir := t.TempDir()
	r := LoadRegistry(dataDir)
	if len(r.Vaults) != 0 || r.ActivePath != "" {
		t.Fatalf("expected empty registry: %+v", r)
	}

	r.DefaultParent = "/projects"
	r.Upsert(Entry{Name: "A", Path: filepath.Join(dataDir, "a"), Template: "blank"})
	r.Upsert(Entry{Name: "B", Path: filepath.Join(dataDir, "b"), Template: "qa-standard"})
	r.Upsert(Entry{Name: "A", Path: filepath.Join(dataDir, "a"), Template: "blank"}) // moves A to front

	if len(r.Vaults) != 2 || r.Vaults[0].Name != "A" {
		t.Fatalf("expected [A, B], got %+v", r.Vaults)
	}

	if err := SaveRegistry(dataDir, r); err != nil {
		t.Fatal(err)
	}
	loaded := LoadRegistry(dataDir)
	if loaded.DefaultParent != "/projects" || loaded.ActivePath != r.ActivePath || len(loaded.Vaults) != 2 {
		t.Fatalf("loaded mismatch: %+v", loaded)
	}

	loaded.Remove(loaded.Vaults[0].Path)
	if len(loaded.Vaults) != 1 || loaded.Vaults[0].Name != "B" || loaded.ActivePath != loaded.Vaults[0].Path {
		t.Fatalf("after remove mismatch: %+v", loaded)
	}
}

func TestTreeAndCRUD(t *testing.T) {
	parent := t.TempDir()
	entry, err := CreateVault(parent, "Demo", "qa-standard")
	if err != nil {
		t.Fatal(err)
	}

	// Create nested file and folder.
	if err := CreateDir(entry.Path, "bugs/login"); err != nil {
		t.Fatal(err)
	}
	if err := CreateFile(entry.Path, "bugs/login/crash.md"); err != nil {
		t.Fatal(err)
	}

	// Rename file.
	newRel, err := Rename(entry.Path, "bugs/login/crash.md", "freeze.md")
	if err != nil {
		t.Fatal(err)
	}
	if newRel != "bugs/login/freeze.md" {
		t.Fatalf("unexpected newRel: %s", newRel)
	}

	// BuildTree sorts folders first and hides .bugvault.
	tree, err := BuildTree(entry.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range tree {
		if n.Name == ".bugvault" {
			t.Fatal(".bugvault must be hidden from tree")
		}
	}
	if len(tree) == 0 || !tree[0].IsDir {
		t.Fatalf("expected folders sorted before files, got %+v", tree)
	}

	// Delete file.
	if err := Delete(entry.Path, "bugs/login/freeze.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(entry.Path, "bugs/login/freeze.md")); !os.IsNotExist(err) {
		t.Fatal("deleted file still exists")
	}

	// Traversal must be rejected.
	if err := CreateFile(entry.Path, "../escape.md"); !errors.Is(err, ErrOutsideVault) {
		t.Fatalf("expected ErrOutsideVault, got %v", err)
	}
	if err := Delete(entry.Path, "../something"); !errors.Is(err, ErrOutsideVault) {
		t.Fatalf("expected ErrOutsideVault, got %v", err)
	}
}
