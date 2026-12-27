package vault

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassifyFile(t *testing.T) {
	cases := map[string]FileKind{
		"bug.md":           KindMarkdown,
		"tracker.bugs.md":  KindBugs,
		"todo.tasks.md":    KindTasks,
		"notes.MARKDOWN":   KindMarkdown,
		"shot.png":         KindImage,
		"photo.jpeg":       KindImage,
		"logo.svg":         KindImage,
		"login.spec.ts":    KindTest,
		"cart.test.js":     KindTest,
		"test_auth.py":     KindTest,
		"checkout_test.py": KindTest,
		"load.jmx":         KindTest,
		"results.jtl":      KindText,
		"suite.cases.json": KindCases,
		"report.html":      KindHTML,
		"index.htm":        KindHTML,
		"notes.txt":        KindText,
		"config.json":      KindText,
		".gitignore":       KindText,
		"archive.zip":      KindBinary,
	}
	for name, want := range cases {
		if got := ClassifyFile(name); got != want {
			t.Errorf("ClassifyFile(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestReadWriteAndAttachments(t *testing.T) {
	parent := t.TempDir()
	entry, err := CreateVault(parent, "EditorTest", "playwright-ts")
	if err != nil {
		t.Fatal(err)
	}

	// Write and read markdown.
	if err := WriteFile(entry.Path, "bugs/login.md", "# Login Crash\n\nSteps..."); err != nil {
		t.Fatal(err)
	}
	fc, err := ReadFile(entry.Path, "bugs/login.md")
	if err != nil {
		t.Fatal(err)
	}
	if fc.Kind != KindMarkdown || !strings.Contains(fc.Text, "Login Crash") {
		t.Fatalf("unexpected FileContent: %+v", fc)
	}

	// Test file returns metadata only.
	tc, err := ReadFile(entry.Path, "tests/example.spec.ts")
	if err != nil {
		t.Fatal(err)
	}
	if tc.Kind != KindTest || tc.Text != "" {
		t.Fatalf("test file should not expose source text: %+v", tc)
	}

	// Save attachment and read it back as a data URL.
	pngStub := base64.StdEncoding.EncodeToString([]byte("fake-png-bytes"))
	rel1, err := SaveAttachment(entry.Path, "Screen Shot.png", pngStub)
	if err != nil {
		t.Fatal(err)
	}
	rel2, err := SaveAttachment(entry.Path, "Screen Shot.png", pngStub)
	if err != nil {
		t.Fatal(err)
	}
	if rel1 == rel2 || !strings.HasPrefix(rel1, "attachments/") {
		t.Fatalf("unexpected attachment paths: %q, %q", rel1, rel2)
	}
	ic, err := ReadFile(entry.Path, rel1)
	if err != nil {
		t.Fatal(err)
	}
	if ic.Kind != KindImage || !strings.HasPrefix(ic.DataURL, "data:image/png;base64,") {
		t.Fatalf("unexpected image content: %+v", ic)
	}

	// Path traversal blocked.
	if _, err := ReadFile(entry.Path, "../escape.md"); !errors.Is(err, ErrOutsideVault) {
		t.Fatalf("expected ErrOutsideVault, got %v", err)
	}
	if err := WriteFile(entry.Path, "../escape.md", "nope"); !errors.Is(err, ErrOutsideVault) {
		t.Fatalf("expected ErrOutsideVault, got %v", err)
	}

	// Unknown file without NUL bytes is treated as editable text.
	if err := os.WriteFile(filepath.Join(entry.Path, "notes.custom"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	cc, err := ReadFile(entry.Path, "notes.custom")
	if err != nil || cc.Kind != KindText || cc.Text != "hello" {
		t.Fatalf("unexpected custom text file: %+v err=%v", cc, err)
	}

	// Qase JSON sniffing: real Qase export detected, generic suites JSON stays text.
	qaseJSON := `{"suites":[{"id":1,"title":"Auth","cases":[{"id":1,"title":"Login","priority":"high","steps":[]}]}]}`
	if err := os.WriteFile(filepath.Join(entry.Path, "export.json"), []byte(qaseJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	qc, err := ReadFile(entry.Path, "export.json")
	if err != nil || qc.Kind != KindCases {
		t.Fatalf("expected Qase JSON export to classify as KindCases, got %+v err=%v", qc, err)
	}

	nonQaseJSON := `{"suites":[{"title":"Jest Suite","specs":[]}]}`
	if err := os.WriteFile(filepath.Join(entry.Path, "report.json"), []byte(nonQaseJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	rc, err := ReadFile(entry.Path, "report.json")
	if err != nil || rc.Kind != KindText {
		t.Fatalf("expected non-Qase suites JSON to stay KindText, got %+v err=%v", rc, err)
	}

	// ResolveFilePath validates containment and rejects directories.
	if _, err := ResolveFilePath(entry.Path, "../outside.html"); !errors.Is(err, ErrOutsideVault) {
		t.Fatalf("expected ErrOutsideVault, got %v", err)
	}
	if _, err := ResolveFilePath(entry.Path, "bugs"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName for directory, got %v", err)
	}
	if dirPath, err := ResolveEntryPath(entry.Path, "bugs"); err != nil || dirPath == "" {
		t.Fatalf("expected ResolveEntryPath to allow directory, got %q, %v", dirPath, err)
	}
}
