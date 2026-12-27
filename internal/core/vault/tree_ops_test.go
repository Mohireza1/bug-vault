package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyFileAndConflictNames(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "notes.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := Copy(root, "notes.md", "")
	if err != nil {
		t.Fatalf("Copy same dir: %v", err)
	}
	if got != "notes copy.md" {
		t.Fatalf("expected 'notes copy.md', got %q", got)
	}
	got2, err := Copy(root, "notes.md", "")
	if err != nil {
		t.Fatalf("Copy second time: %v", err)
	}
	if got2 != "notes copy 2.md" {
		t.Fatalf("expected 'notes copy 2.md', got %q", got2)
	}
	got3, err := Copy(root, "notes.md", "sub")
	if err != nil {
		t.Fatalf("Copy into sub: %v", err)
	}
	if got3 != "sub/notes.md" {
		t.Fatalf("expected 'sub/notes.md', got %q", got3)
	}
	data, err := os.ReadFile(filepath.Join(root, "sub", "notes.md"))
	if err != nil || string(data) != "hello" {
		t.Fatalf("copied content mismatch: %q err=%v", data, err)
	}
}

func TestCopyDirRecursiveAndRejectSelf(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "dir")
	if err := os.MkdirAll(filepath.Join(srcDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "nested", "a.txt"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Copy(root, "dir", "dir"); err == nil {
		t.Fatal("expected error copying dir into itself")
	}
	if _, err := Copy(root, "dir", "dir/nested"); err == nil {
		t.Fatal("expected error copying dir into descendant")
	}

	got, err := Copy(root, "dir", "")
	if err != nil {
		t.Fatalf("Copy dir: %v", err)
	}
	if got != "dir copy" {
		t.Fatalf("expected 'dir copy', got %q", got)
	}
	data, err := os.ReadFile(filepath.Join(root, "dir copy", "nested", "a.txt"))
	if err != nil || string(data) != "abc" {
		t.Fatalf("copied dir file mismatch: %q err=%v", data, err)
	}
}

func TestMoveFileAndDir(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "dest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "b", "item.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Move(root, "a", "a/b"); err == nil {
		t.Fatal("expected error moving dir into descendant")
	}

	got, err := Move(root, "a/b/item.md", "dest")
	if err != nil {
		t.Fatalf("Move file: %v", err)
	}
	if got != "dest/item.md" {
		t.Fatalf("expected 'dest/item.md', got %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "a", "b", "item.md")); !os.IsNotExist(err) {
		t.Fatal("source file should no longer exist")
	}

	// Same location is a no-op.
	same, err := Move(root, "dest/item.md", "dest")
	if err != nil || same != "dest/item.md" {
		t.Fatalf("expected no-op move, got %q err=%v", same, err)
	}
}

func TestAddToGitignore(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "secret.md"), []byte("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "cache"), 0o755); err != nil {
		t.Fatal(err)
	}

	added, err := AddToGitignore(root, "secret.md")
	if err != nil || !added {
		t.Fatalf("expected first add true, got %v err=%v", added, err)
	}
	added, err = AddToGitignore(root, "secret.md")
	if err != nil || added {
		t.Fatalf("expected duplicate add false, got %v err=%v", added, err)
	}
	added, err = AddToGitignore(root, "cache")
	if err != nil || !added {
		t.Fatalf("expected dir add true, got %v err=%v", added, err)
	}

	raw, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.ReplaceAll(string(raw), "\r\n", "\n")
	want := "secret.md\ncache/\n"
	if got != want {
		t.Fatalf("gitignore mismatch:\ngot:  %q\nwant: %q", got, want)
	}
}
