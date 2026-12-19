package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRotateLog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bugvault.log")

	// Under the limit: untouched.
	if err := os.WriteFile(path, []byte("small"), 0o644); err != nil {
		t.Fatal(err)
	}
	rotateLog(path)
	if _, err := os.Stat(path); err != nil {
		t.Fatal("small log must not be rotated")
	}

	// Over the limit: moved to .1.
	if err := os.WriteFile(path, make([]byte, maxLogBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	rotateLog(path)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("large log must be moved away")
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatal("expected bugvault.log.1")
	}
}
