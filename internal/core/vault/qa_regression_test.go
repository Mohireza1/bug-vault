package vault

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestBugVaultMetadataDirProtected(t *testing.T) {
	entry, err := CreateVault(t.TempDir(), "Protected", "qa-standard")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".bugvault/vault.json", ".BUGVAULT/standards.json", ".bugvault"} {
		if _, err := ReadFile(entry.Path, rel); !errors.Is(err, ErrOutsideVault) {
			t.Errorf("ReadFile(%q) expected ErrOutsideVault, got %v", rel, err)
		}
		if err := WriteFile(entry.Path, rel, "hacked"); !errors.Is(err, ErrOutsideVault) {
			t.Errorf("WriteFile(%q) expected ErrOutsideVault, got %v", rel, err)
		}
		if err := Delete(entry.Path, rel); !errors.Is(err, ErrOutsideVault) {
			t.Errorf("Delete(%q) expected ErrOutsideVault, got %v", rel, err)
		}
	}
}

func TestValidateEntryNameRejectsReservedAndControlChars(t *testing.T) {
	for _, bad := range []string{"CON", "nul.txt", "COM1", "bad\nname.md", "tab\there.md"} {
		if err := validateEntryName(bad); !errors.Is(err, ErrInvalidName) {
			t.Errorf("validateEntryName(%q) expected ErrInvalidName, got %v", bad, err)
		}
	}
}

func TestSaveAttachmentAllowlistsExtensions(t *testing.T) {
	entry, err := CreateVault(t.TempDir(), "Attach", "blank")
	if err != nil {
		t.Fatal(err)
	}
	payload := base64.StdEncoding.EncodeToString([]byte("img"))
	rel, err := SaveAttachment(entry.Path, "evil.exe", payload)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(rel, ".png") {
		t.Fatalf("expected non-image ext coerced to .png, got %q", rel)
	}
}

func TestCountBugLinesHandlesBulletsAndFences(t *testing.T) {
	md := "# Bugs\n\n* [ ] star open\n+ [ ] plus open\n- [ ] dash open\n- [x] done\n\n```md\n- [ ] example inside fence\n```\n"
	open, done := countBugLines(md)
	if open != 3 || done != 1 {
		t.Fatalf("got open=%d done=%d, want open=3 done=1", open, done)
	}
}

func TestNormalizeSourcesPreservesExistingIDs(t *testing.T) {
	out := NormalizeSources([]Source{
		{ID: "tests-2", Name: "tests", Path: "/tmp/second"},
	})
	if len(out) != 1 || out[0].ID != "tests-2" {
		t.Fatalf("expected ID tests-2 preserved, got %+v", out)
	}
}
