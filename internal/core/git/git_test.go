package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}
}

func configureTestIdentity(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{
		{"config", "user.name", "Bug Vault Test"},
		{"config", "user.email", "test@example.com"},
		{"config", "commit.gpgsign", "false"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v: %s", args, err, out)
		}
	}
}

func TestConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	def := LoadConfig(dir)
	if def.DefaultScope != ScopeVault || def.RemoteName != "origin" {
		t.Fatalf("unexpected default config: %+v", def)
	}

	if err := SaveConfig(dir, Config{DefaultScope: ScopeRepo, RemoteName: "upstream"}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	got := LoadConfig(dir)
	if got.DefaultScope != ScopeRepo || got.RemoteName != "upstream" {
		t.Fatalf("unexpected loaded config: %+v", got)
	}

	if err := ClearConfig(dir); err != nil {
		t.Fatalf("ClearConfig: %v", err)
	}
	if after := LoadConfig(dir); after.DefaultScope != ScopeVault {
		t.Fatalf("expected defaults after clear, got %+v", after)
	}
}

func TestSharedParentRepoScopedCommitAndSync(t *testing.T) {
	requireGit(t)
	ctx := context.Background()

	bareDir := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v: %s", err, out)
	}

	parent := filepath.Join(t.TempDir(), "qa-vaults")
	vaultA := filepath.Join(parent, "project-a")
	vaultB := filepath.Join(parent, "project-b")
	if err := os.MkdirAll(vaultA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(vaultB, 0o755); err != nil {
		t.Fatal(err)
	}

	// Not a repo initially.
	st0 := DetectRepo(ctx, vaultA, "origin")
	if st0.IsRepo {
		t.Fatalf("expected IsRepo=false before init")
	}

	// Init in parent directory (shared repo for multiple vaults).
	if err := Init(ctx, parent, true); err != nil {
		t.Fatalf("Init parent: %v", err)
	}
	configureTestIdentity(t, parent)
	if err := SetRemote(ctx, parent, "origin", bareDir); err != nil {
		t.Fatalf("SetRemote: %v", err)
	}
	if _, err := os.Stat(filepath.Join(parent, ".gitignore")); err != nil {
		t.Fatalf("expected .gitignore created: %v", err)
	}

	// Write files in both vaults.
	if err := os.WriteFile(filepath.Join(vaultA, "a.bugs.md"), []byte("- [ ] bug A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vaultB, "b.bugs.md"), []byte("- [ ] bug B\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	st := DetectRepo(ctx, vaultA, "origin")
	if !st.IsRepo || !st.IsSharedRepo {
		t.Fatalf("expected shared repo detected, got %+v", st)
	}
	if st.VaultRelPath != "project-a" {
		t.Fatalf("expected vaultRelPath=project-a, got %q", st.VaultRelPath)
	}
	if st.VaultChangeCount != 1 {
		t.Fatalf("expected 1 change in vaultA, got %d (%+v)", st.VaultChangeCount, st.Changes)
	}
	if st.RepoChangeCount < 2 {
		t.Fatalf("expected at least 2 repo changes, got %d", st.RepoChangeCount)
	}

	// Sync scoped to vaultA should commit only project-a and push to bare remote.
	res, err := Sync(ctx, vaultA, ScopeVault, "origin", "", "Sync project-a")
	if err != nil {
		t.Fatalf("Sync vaultA: %v", err)
	}
	if !res.Committed || !res.Pushed {
		t.Fatalf("expected committed & pushed, got %+v", res)
	}
	if res.Status.VaultChangeCount != 0 {
		t.Fatalf("expected 0 remaining vaultA changes, got %d", res.Status.VaultChangeCount)
	}
	if res.Status.RepoChangeCount == 0 {
		t.Fatalf("expected project-b changes to remain uncommitted")
	}

	// Existing .gitignore must not be overwritten.
	customIgnore := "# custom\n"
	if err := os.WriteFile(filepath.Join(parent, ".gitignore"), []byte(customIgnore), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Init(ctx, parent, true); err != nil {
		t.Fatalf("re-Init: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(parent, ".gitignore"))
	if err != nil || string(b) != customIgnore {
		t.Fatalf(".gitignore was overwritten: %q (err=%v)", string(b), err)
	}
}

func TestPerVaultRepo(t *testing.T) {
	requireGit(t)
	ctx := context.Background()

	vaultDir := filepath.Join(t.TempDir(), "solo-vault")
	if err := os.MkdirAll(vaultDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Init(ctx, vaultDir, true); err != nil {
		t.Fatalf("Init: %v", err)
	}
	configureTestIdentity(t, vaultDir)

	st := DetectRepo(ctx, vaultDir, "origin")
	if !st.IsRepo || st.IsSharedRepo {
		t.Fatalf("expected non-shared repo, got %+v", st)
	}
	if st.VaultRelPath != "" {
		t.Fatalf("expected empty vaultRelPath, got %q", st.VaultRelPath)
	}
}

func TestCloneRepo(t *testing.T) {
	requireGit(t)
	ctx := context.Background()

	bareDir := filepath.Join(t.TempDir(), "backup.git")
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v: %s", err, out)
	}

	// Cloning into a non-empty parent directory automatically creates a repo-named subfolder.
	nonEmptyParent := t.TempDir()
	if err := os.WriteFile(filepath.Join(nonEmptyParent, "existing.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := CloneAndDiscover(ctx, bareDir, nonEmptyParent, "")
	if err != nil {
		t.Fatalf("CloneAndDiscover: %v", err)
	}
	if res.RepoName != "backup" || len(res.Vaults) == 0 {
		t.Fatalf("unexpected CloneResult: %+v", res)
	}
	st := DetectRepo(ctx, res.RepoRoot, "origin")
	if !st.IsRepo {
		t.Fatalf("expected cloned dir to be a git repo, got %+v", st)
	}
	// Refusing to nest a clone inside an existing Git repo prevents duplicate copies.
	if _, err := CloneAndDiscover(ctx, bareDir, res.RepoRoot, ""); err == nil {
		t.Fatal("expected error when cloning inside an existing git repo")
	}
}

func TestConnectOneStep(t *testing.T) {
	requireGit(t)
	ctx := context.Background()

	bareDir := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v: %s", err, out)
	}
	vaultDir := filepath.Join(t.TempDir(), "my-vault")
	if err := os.MkdirAll(vaultDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Connect(ctx, vaultDir, "origin", bareDir, "", true); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	st := DetectRepo(ctx, vaultDir, "origin")
	if !st.IsRepo || filepath.Clean(st.RemoteURL) != filepath.Clean(bareDir) {
		t.Fatalf("expected connected repo with remote %q, got %+v", bareDir, st)
	}
}
