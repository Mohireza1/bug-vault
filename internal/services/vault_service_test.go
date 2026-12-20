package services

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func TestEmbedBugAttachments(t *testing.T) {
	vaultDir := t.TempDir()
	attDir := filepath.Join(vaultDir, "attachments")
	if err := os.MkdirAll(attDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Minimal 1x1 PNG signature bytes.
	pngBytes := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	if err := os.WriteFile(filepath.Join(attDir, "shot,1].png"), pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	// File outside the vault must never be embedded.
	outside := filepath.Join(filepath.Dir(vaultDir), "secret.png")
	if err := os.WriteFile(outside, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	input := "# Open bugs\n\n- [ ] Login broken [severity:: high] [attachments:: attachments/shot%2C1%5D.png, ../secret.png, attachments/missing.png]\n"
	got := embedBugAttachments(vaultDir, input)

	if !strings.Contains(got, "  ![shot,1).png](data:image/png;base64,") {
		t.Fatalf("expected embedded base64 image, got:\n%s", got)
	}
	if strings.Contains(got, "secret.png](data:") {
		t.Fatalf("must not embed out-of-vault file:\n%s", got)
	}
	if !strings.Contains(got, "[attachments:: ../secret.png, attachments/missing.png]") {
		t.Fatalf("expected unresolved paths to stay as fallback tag, got:\n%s", got)
	}
}

func TestPreviewHandler(t *testing.T) {
	dataDir := t.TempDir()
	parentDir := t.TempDir()

	svc := NewVaultService(dataDir, func(_, _ string) (string, error) {
		return parentDir, nil
	})
	v, err := svc.CreateVault(parentDir, "HtmlVault", "blank", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(v.ActivePath, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.ActivePath, "demo", "style.css"), []byte("body { color: red; }"), 0o600); err != nil {
		t.Fatal(err)
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	handler := PreviewHandler(svc, next)

	// Non-preview routes fall through to next.
	req := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTeapot {
		t.Fatalf("expected fallthrough 418, got %d", rec.Code)
	}

	// Valid relative asset inside active vault is served with CORS header.
	req = httptest.NewRequest(http.MethodGet, "/__preview__/demo/style.css", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("expected CORS header for preview asset")
	}
	if !strings.Contains(rec.Body.String(), "color: red") {
		t.Fatalf("unexpected body: %q", rec.Body.String())
	}

	// Path traversal is rejected.
	req = httptest.NewRequest(http.MethodGet, "/__preview__/../secret.txt", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Fatalf("expected 403/404 for traversal, got %d", rec.Code)
	}
}
