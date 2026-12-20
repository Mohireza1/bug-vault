package vault

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestVaultSourcesLifecycle(t *testing.T) {
	parent := t.TempDir()
	srcA := filepath.Join(t.TempDir(), "web-app")
	srcB := filepath.Join(t.TempDir(), "api-tests")
	if err := os.MkdirAll(filepath.Join(srcA, "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcA, "specs", "login.spec.ts"), []byte("test('ok', () => {})"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(srcB, 0o755); err != nil {
		t.Fatal(err)
	}

	entry, err := CreateVault(parent, "Unified", "qa-standard", Source{Path: srcA})
	if err != nil {
		t.Fatal(err)
	}

	sources := ReadSources(entry.Path)
	if len(sources) != 1 || sources[0].Name != "web-app" || sources[0].ID != "web-app" {
		t.Fatalf("unexpected initial sources: %+v", sources)
	}

	// Add a second source with a custom display name.
	sources, err = AddSource(entry.Path, srcB, "API E2E")
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 2 || sources[1].Name != "API E2E" {
		t.Fatalf("unexpected sources after add: %+v", sources)
	}

	// BuildSourceTrees mounts children with @src/<id>/... paths.
	trees := BuildSourceTrees(sources)
	if len(trees) != 2 || trees[0].Missing || len(trees[0].Children) != 1 {
		t.Fatalf("unexpected source trees: %+v", trees)
	}
	specNode := trees[0].Children[0].Children[0]
	if specNode.RelPath != "@src/web-app/specs/login.spec.ts" {
		t.Fatalf("unexpected virtual relPath: %q", specNode.RelPath)
	}

	// ResolveTarget routes @src/<id>/... safely to the external folder.
	base, inner, err := ResolveTarget(entry.Path, specNode.RelPath)
	if err != nil || base != srcA || inner != "specs/login.spec.ts" {
		t.Fatalf("ResolveTarget got (%q, %q, %v)", base, inner, err)
	}

	// Remove source without deleting files on disk.
	sources, err = RemoveSource(entry.Path, "web-app")
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 {
		t.Fatalf("expected 1 source remaining, got %d", len(sources))
	}
	if _, err := os.Stat(srcA); err != nil {
		t.Fatalf("removing source must not delete folder: %v", err)
	}
}

func TestBuildSourceTreesMarksMissing(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	trees := BuildSourceTrees([]Source{{ID: "gone", Name: "Gone", Path: missing}})
	if len(trees) != 1 || !trees[0].Missing {
		t.Fatalf("expected missing flag true, got %+v", trees)
	}
}

func TestVaultFileSource(t *testing.T) {
	parent := t.TempDir()
	singleFile := filepath.Join(t.TempDir(), "smoke.spec.ts")
	if err := os.WriteFile(singleFile, []byte("test('ok', () => {})"), 0o644); err != nil {
		t.Fatal(err)
	}

	entry, err := CreateVault(parent, "FileSrc", "blank")
	if err != nil {
		t.Fatal(err)
	}
	sources, err := AddSource(entry.Path, singleFile, "")
	if err != nil {
		t.Fatalf("AddSource should allow files: %v", err)
	}
	trees := BuildSourceTrees(sources)
	if len(trees) != 1 || trees[0].Missing || trees[0].IsDir {
		t.Fatalf("expected single file SourceNode, got %+v", trees)
	}
	wantTarget := singleFile
	if resolved, evalErr := filepath.EvalSymlinks(singleFile); evalErr == nil {
		wantTarget = resolved
	}
	wantBase := filepath.Dir(wantTarget)
	base, inner, err := ResolveTarget(entry.Path, SourcePrefix+sources[0].ID)
	if err != nil || base != wantBase || inner != "smoke.spec.ts" {
		t.Fatalf("ResolveTarget file got (%q, %q, %v), want (%q, %q, <nil>)", base, inner, err, wantBase, "smoke.spec.ts")
	}
	// Subpath on a single-file source is rejected.
	if _, _, err := ResolveTarget(entry.Path, SourcePrefix+sources[0].ID+"/extra"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName for subpath on file source, got %v", err)
	}
	// Deleted single-file source returns ErrNotFound.
	if err := os.Remove(singleFile); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveTarget(entry.Path, SourcePrefix+sources[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for deleted file source, got %v", err)
	}
}
