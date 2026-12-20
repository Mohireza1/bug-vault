package vault

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileWatcherDetectsExternalEditAtomicRenameAndDelete(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(path, []byte("initial"), 0o600); err != nil {
		t.Fatal(err)
	}

	type evt struct {
		rel     string
		deleted bool
	}
	ch := make(chan evt, 8)
	w, err := NewFileWatcher(func(relPath string, deleted bool) {
		ch <- evt{rel: relPath, deleted: deleted}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Stop()

	w.SetTargets([]FileWatchTarget{{RelPath: "notes.md", FullPath: path}})

	// Direct external modification.
	if err := os.WriteFile(path, []byte("updated externally"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-ch:
		if got.rel != "notes.md" || got.deleted {
			t.Fatalf("expected modify event for notes.md, got %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for modify event")
	}

	// Self-write suppression via MarkWrittenContent (no disk re-read).
	const selfContent = "saved in app"
	if err := os.WriteFile(path, []byte(selfContent), 0o600); err != nil {
		t.Fatal(err)
	}
	w.MarkWrittenContent("notes.md", selfContent)
	select {
	case got := <-ch:
		t.Fatalf("unexpected event after MarkWrittenContent: %+v", got)
	case <-time.After(150 * time.Millisecond):
	}

	// Atomic temp-file rename replacement.
	tmp := filepath.Join(dir, "notes.md.tmp")
	if err := os.WriteFile(tmp, []byte("atomic replace"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-ch:
		if got.rel != "notes.md" || got.deleted {
			t.Fatalf("expected atomic modify event for notes.md, got %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for atomic rename modify event")
	}

	// External deletion.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-ch:
		if got.rel != "notes.md" || !got.deleted {
			t.Fatalf("expected delete event for notes.md, got %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for delete event")
	}
}

func TestFileWatcherTreeEventsAndIgnoredDirs(t *testing.T) {
	root := t.TempDir()
	treeCh := make(chan struct{}, 8)

	w, err := NewFileWatcher(nil, func() {
		treeCh <- struct{}{}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Stop()

	w.SetTreeRoots([]string{root})

	// Creating an ignored directory should not trigger a tree refresh.
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	select {
	case <-treeCh:
		t.Fatal("unexpected tree event for ignored .git directory")
	case <-time.After(250 * time.Millisecond):
	}

	// Creating a normal file should trigger a tree refresh.
	filePath := filepath.Join(root, "bug.bugs.md")
	if err := os.WriteFile(filePath, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-treeCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for tree event on file create")
	}

	// Plain content write inside an existing file should NOT trigger a tree refresh.
	if err := os.WriteFile(filePath, []byte("updated content"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-treeCh:
		t.Fatal("unexpected tree event for content-only file write")
	case <-time.After(250 * time.Millisecond):
	}

	// Creating a new subdirectory and then a file inside it should trigger tree refresh.
	sub := filepath.Join(root, "nested")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	select {
	case <-treeCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for tree event on subdir create")
	}

	if err := os.WriteFile(filepath.Join(sub, "deep.md"), []byte("deep"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-treeCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for tree event on nested file create")
	}

	// Removing and recreating the same subdirectory must re-register its watch.
	if err := os.RemoveAll(sub); err != nil {
		t.Fatal(err)
	}
	select {
	case <-treeCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for tree event on subdir remove")
	}
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	select {
	case <-treeCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for tree event on subdir recreate")
	}
	if err := os.WriteFile(filepath.Join(sub, "recreated.md"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-treeCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for tree event inside recreated subdir")
	}
}
