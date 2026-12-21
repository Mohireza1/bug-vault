package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteJSONAtomic(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "nested", "sample.json")
	payload := map[string]string{"hello": "world"}

	if err := WriteJSONAtomic(target, payload, 0o600); err != nil {
		t.Fatalf("WriteJSONAtomic: %v", err)
	}
	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(b) == 0 {
		t.Fatal("expected non-empty JSON file")
	}
}
