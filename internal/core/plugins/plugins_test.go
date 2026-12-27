package plugins

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPluginRegistryAndPersistence(t *testing.T) {
	dir := t.TempDir()

	initial := List(dir)
	if len(initial) != 5 || initial[0].ID != IDTestRunner || initial[1].ID != IDQase || initial[2].ID != IDGit || initial[3].ID != IDStats || initial[4].ID != IDBossFight {
		t.Fatalf("expected Test Runner, Qase, Git, QA Stats, and Bug Boss Fight plugins registered, got %+v", initial)
	}
	if !initial[0].Enabled || !IsEnabled(dir, IDTestRunner) {
		t.Fatal("expected Test Runner enabled by default")
	}
	if initial[1].Enabled {
		t.Fatal("expected Qase disabled by default when no qase.json exists")
	}
	if initial[2].Enabled {
		t.Fatal("expected Git disabled by default")
	}
	if initial[3].Enabled {
		t.Fatal("expected QA Stats disabled by default")
	}
	if !initial[4].Enabled || !IsEnabled(dir, IDBossFight) {
		t.Fatal("expected Bug Boss Fight enabled by default")
	}

	// Enabling Qase persists across reloads.
	afterOn, err := SetEnabled(dir, IDQase, true)
	if err != nil {
		t.Fatal(err)
	}
	if !afterOn[1].Enabled || !IsEnabled(dir, IDQase) {
		t.Fatal("expected Qase enabled after SetEnabled(true)")
	}

	// Disabling persists.
	afterOff, err := SetEnabled(dir, IDQase, false)
	if err != nil {
		t.Fatal(err)
	}
	if afterOff[1].Enabled || IsEnabled(dir, IDQase) {
		t.Fatal("expected Qase disabled after SetEnabled(false)")
	}

	// Default-enabled plugin can still be explicitly disabled.
	if _, err := SetEnabled(dir, IDTestRunner, false); err != nil {
		t.Fatal(err)
	}
	if IsEnabled(dir, IDTestRunner) {
		t.Fatal("expected Test Runner disabled after SetEnabled(false)")
	}

	// Unknown plugin ID fails cleanly.
	if _, err := SetEnabled(dir, "does-not-exist", true); !errors.Is(err, ErrUnknownPlugin) {
		t.Fatalf("expected ErrUnknownPlugin, got %v", err)
	}
}

func TestAutoEnablesQaseWhenLegacyConfigExists(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "qase.json"), []byte(`{"token":"abc"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsEnabled(dir, IDQase) {
		t.Fatal("expected Qase auto-enabled when legacy qase.json exists without plugins.json")
	}
}

func TestDefaultEnabledWhenKeyMissingFromPluginsJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plugins.json"), []byte(`{"enabled":{"qase":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsEnabled(dir, IDTestRunner) {
		t.Fatal("expected Test Runner default-enabled when missing from plugins.json")
	}
	if !IsEnabled(dir, IDQase) {
		t.Fatal("expected Qase enabled from plugins.json")
	}
}
