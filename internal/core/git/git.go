package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultCommandTimeout = 30 * time.Second

var (
	// ErrGitUnavailable indicates the git binary could not be found on PATH.
	ErrGitUnavailable = errors.New("git is not installed or not on PATH")
	// ErrNotARepo indicates the directory is not inside a Git repository.
	ErrNotARepo = errors.New("not inside a git repository")
	// ErrInvalidInput indicates invalid arguments such as empty commit message or remote URL.
	ErrInvalidInput = errors.New("invalid git input")
)

// Change describes a single modified, added, deleted, or untracked file.
type Change struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	InVault   bool   `json:"inVault"`
	VaultPath string `json:"vaultPath"`
}

// Status is the full Git snapshot for a vault and its enclosing repository.
type Status struct {
	Available        bool     `json:"available"`
	IsRepo           bool     `json:"isRepo"`
	VaultPath        string   `json:"vaultPath"`
	ParentDir        string   `json:"parentDir"`
	RepoRoot         string   `json:"repoRoot"`
	RepoName         string   `json:"repoName"`
	VaultRelPath     string   `json:"vaultRelPath"`
	IsSharedRepo     bool     `json:"isSharedRepo"`
	Branch           string   `json:"branch"`
	RemoteName       string   `json:"remoteName"`
	RemoteURL        string   `json:"remoteUrl"`
	HasUpstream      bool     `json:"hasUpstream"`
	Ahead            int      `json:"ahead"`
	Behind           int      `json:"behind"`
	Changes          []Change `json:"changes"`
	VaultChangeCount int      `json:"vaultChangeCount"`
	RepoChangeCount  int      `json:"repoChangeCount"`
}

// SyncResult summarizes the actions performed by Sync.
type SyncResult struct {
	Committed bool   `json:"committed"`
	Pulled    bool   `json:"pulled"`
	Pushed    bool   `json:"pushed"`
	Summary   string `json:"summary"`
	Status    Status `json:"status"`
}

// DefaultGitignore is written by Init when no .gitignore exists yet.
const DefaultGitignore = `# OS & editor noise
.DS_Store
Thumbs.db
desktop.ini
*.swp
*.tmp
`

// Available reports whether the git CLI is available on PATH.
func Available() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, string, error) {
	if !Available() {
		return "", "", ErrGitUnavailable
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultCommandTimeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func gitErr(action, stderr string, err error) error {
	if errors.Is(err, ErrGitUnavailable) {
		return err
	}
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		msg = err.Error()
	}
	return fmt.Errorf("%s: %s", action, msg)
}

// DetectRepo returns the Git status for vaultPath, automatically finding an
// enclosing parent repository when vaults are grouped under a shared folder.
func DetectRepo(ctx context.Context, vaultPath, preferredRemote string) Status {
	cleanVault := filepath.Clean(vaultPath)
	st := Status{
		Available: Available(),
		VaultPath: cleanVault,
		ParentDir: filepath.Dir(cleanVault),
		Changes:   []Change{},
	}
	if !st.Available || cleanVault == "" {
		return st
	}

	out, _, err := runGit(ctx, cleanVault, "rev-parse", "--show-toplevel")
	if err != nil {
		return st
	}
	repoRoot := filepath.Clean(strings.TrimSpace(out))
	if repoRoot == "" {
		return st
	}
	st.IsRepo = true
	st.RepoRoot = repoRoot
	st.RepoName = filepath.Base(repoRoot)

	if rel, relErr := filepath.Rel(repoRoot, cleanVault); relErr == nil {
		slash := filepath.ToSlash(filepath.Clean(rel))
		if slash != "." && slash != "" && !strings.HasPrefix(slash, "..") {
			st.VaultRelPath = slash
			st.IsSharedRepo = true
		}
	}

	// Current branch (handles unborn HEAD cleanly).
	if br, _, brErr := runGit(ctx, repoRoot, "symbolic-ref", "--short", "HEAD"); brErr == nil {
		st.Branch = strings.TrimSpace(br)
	} else if br, _, brErr := runGit(ctx, repoRoot, "rev-parse", "--short", "HEAD"); brErr == nil {
		st.Branch = strings.TrimSpace(br)
	}

	// Remote detection.
	remote := strings.TrimSpace(preferredRemote)
	if remote == "" {
		remote = defaultRemoteName
	}
	if url, _, uErr := runGit(ctx, repoRoot, "remote", "get-url", "--", remote); uErr == nil {
		st.RemoteName = remote
		st.RemoteURL = strings.TrimSpace(url)
	} else if remotesOut, _, rErr := runGit(ctx, repoRoot, "remote"); rErr == nil {
		for _, line := range strings.Split(remotesOut, "\n") {
			name := strings.TrimSpace(line)
			if name == "" {
				continue
			}
			if url, _, gErr := runGit(ctx, repoRoot, "remote", "get-url", "--", name); gErr == nil {
				st.RemoteName = name
				st.RemoteURL = strings.TrimSpace(url)
				break
			}
		}
	}

	// Upstream & ahead/behind counts.
	if counts, _, cErr := runGit(ctx, repoRoot, "rev-list", "--left-right", "--count", "HEAD...@{upstream}"); cErr == nil {
		parts := strings.Fields(strings.TrimSpace(counts))
		if len(parts) == 2 {
			st.HasUpstream = true
			st.Ahead, _ = strconv.Atoi(parts[0])
			st.Behind, _ = strconv.Atoi(parts[1])
		}
	}

	// Status entries across the entire repo (so both vault and repo counts are accurate).
	if statusOut, _, sErr := runGit(ctx, repoRoot, "status", "--porcelain=v1", "-uall"); sErr == nil {
		st.Changes = parsePorcelainStatus(statusOut, st.VaultRelPath)
		st.RepoChangeCount = len(st.Changes)
		for _, ch := range st.Changes {
			if ch.InVault {
				st.VaultChangeCount++
			}
		}
	}

	return st
}

func parsePorcelainStatus(out, vaultRelPath string) []Change {
	lines := strings.Split(out, "\n")
	changes := make([]Change, 0, len(lines))
	prefix := ""
	if vaultRelPath != "" {
		prefix = strings.TrimSuffix(vaultRelPath, "/") + "/"
	}
	for _, raw := range lines {
		if len(raw) < 4 {
			continue
		}
		code := strings.TrimSpace(raw[:2])
		if code == "" {
			code = "M"
		}
		pathPart := strings.TrimSpace(raw[3:])
		// Handle renames formatted as "old -> new".
		if idx := strings.LastIndex(pathPart, " -> "); idx >= 0 {
			pathPart = strings.TrimSpace(pathPart[idx+4:])
		}
		pathPart = strings.Trim(pathPart, `"`)
		pathPart = filepath.ToSlash(pathPart)

		inVault := true
		vaultLocal := pathPart
		if prefix != "" {
			if strings.HasPrefix(pathPart, prefix) {
				vaultLocal = strings.TrimPrefix(pathPart, prefix)
			} else if pathPart == vaultRelPath {
				vaultLocal = "."
			} else {
				inVault = false
				vaultLocal = ""
			}
		}
		changes = append(changes, Change{
			Path:      pathPart,
			Status:    code,
			InVault:   inVault,
			VaultPath: vaultLocal,
		})
	}
	return changes
}

// Init initializes a Git repository in targetDir and optionally creates a
// default .gitignore if one does not already exist.
func Init(ctx context.Context, targetDir string, createGitignore bool) error {
	clean := filepath.Clean(targetDir)
	if clean == "" {
		return fmt.Errorf("%w: target directory is required", ErrInvalidInput)
	}
	if _, stderr, err := runGit(ctx, clean, "init"); err != nil {
		return gitErr("git init failed", stderr, err)
	}
	if createGitignore {
		ignorePath := filepath.Join(clean, ".gitignore")
		if _, err := os.Stat(ignorePath); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(ignorePath, []byte(DefaultGitignore), 0o644); err != nil {
				return fmt.Errorf("write .gitignore: %w", err)
			}
		}
	}
	return nil
}

// SetRemote configures or updates a named remote URL on repoRoot.
func SetRemote(ctx context.Context, repoRoot, name, url string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		name = defaultRemoteName
	}
	url = strings.TrimSpace(url)
	if url == "" {
		return fmt.Errorf("%w: remote URL is required", ErrInvalidInput)
	}
	if strings.HasPrefix(name, "-") || strings.HasPrefix(url, "-") {
		return fmt.Errorf("%w: invalid remote name or URL", ErrInvalidInput)
	}
	if _, _, err := runGit(ctx, repoRoot, "remote", "get-url", "--", name); err == nil {
		if _, stderr, setErr := runGit(ctx, repoRoot, "remote", "set-url", "--", name, url); setErr != nil {
			return gitErr("update remote failed", stderr, setErr)
		}
		return nil
	}
	if _, stderr, err := runGit(ctx, repoRoot, "remote", "add", "--", name, url); err != nil {
		return gitErr("add remote failed", stderr, err)
	}
	return nil
}

// Commit stages changes in scopeRelPath (or the entire repo if empty) and
// creates a commit with message. Returns false if nothing was staged to commit.
func Commit(ctx context.Context, repoRoot, scopeRelPath, message string) (bool, error) {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return false, fmt.Errorf("%w: commit message is required", ErrInvalidInput)
	}
	stageArg := "."
	cleanScope := strings.Trim(filepath.ToSlash(strings.TrimSpace(scopeRelPath)), "/")
	if cleanScope != "" && cleanScope != "." {
		stageArg = cleanScope
	}
	if _, stderr, err := runGit(ctx, repoRoot, "add", "-A", "--", stageArg); err != nil {
		return false, gitErr("git add failed", stderr, err)
	}

	// Only commit if something is actually staged inside the chosen scope.
	diffArgs := []string{"diff", "--cached", "--quiet", "--", stageArg}
	if _, _, err := runGit(ctx, repoRoot, diffArgs...); err == nil {
		return false, nil
	}

	commitArgs := []string{"commit", "-m", msg}
	if cleanScope != "" && cleanScope != "." {
		commitArgs = append(commitArgs, "--", cleanScope)
	}
	if _, stderr, err := runGit(ctx, repoRoot, commitArgs...); err != nil {
		return false, gitErr("git commit failed", stderr, err)
	}
	return true, nil
}

// Pull fetches and rebases the current branch on top of its upstream.
func Pull(ctx context.Context, repoRoot string) error {
	if _, stderr, err := runGit(ctx, repoRoot, "pull", "--rebase", "--autostash"); err != nil {
		return gitErr("git pull failed", stderr, err)
	}
	return nil
}

// Push pushes the current branch to its upstream (or sets upstream on remoteName).
func Push(ctx context.Context, repoRoot, remoteName string) error {
	if _, _, err := runGit(ctx, repoRoot, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
		if _, stderr, pErr := runGit(ctx, repoRoot, "push"); pErr != nil {
			return gitErr("git push failed", stderr, pErr)
		}
		return nil
	}
	remote := strings.TrimSpace(remoteName)
	if remote == "" {
		remote = defaultRemoteName
	}
	brOut, stderr, err := runGit(ctx, repoRoot, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return gitErr("cannot determine current branch", stderr, err)
	}
	branch := strings.TrimSpace(brOut)
	if _, stderr, pErr := runGit(ctx, repoRoot, "push", "-u", "--", remote, branch); pErr != nil {
		return gitErr("git push failed", stderr, pErr)
	}
	return nil
}

// Sync performs a safe commit (if changes exist in scope) → pull --rebase → push
// cycle, skipping pull/push gracefully when no remote is configured.
func Sync(ctx context.Context, vaultPath, scope, preferredRemote, message string) (SyncResult, error) {
	st := DetectRepo(ctx, vaultPath, preferredRemote)
	if !st.Available {
		return SyncResult{Status: st}, ErrGitUnavailable
	}
	if !st.IsRepo {
		return SyncResult{Status: st}, ErrNotARepo
	}

	scopeRel := ""
	if scope != ScopeRepo && st.IsSharedRepo {
		scopeRel = st.VaultRelPath
	}

	hasChanges := st.RepoChangeCount > 0
	if scopeRel != "" {
		hasChanges = st.VaultChangeCount > 0
	}

	res := SyncResult{}
	parts := make([]string, 0, 3)

	if hasChanges {
		msg := strings.TrimSpace(message)
		if msg == "" {
			if scopeRel != "" {
				msg = "Sync " + filepath.Base(st.VaultPath)
			} else {
				msg = "Sync " + st.RepoName
			}
		}
		committed, err := Commit(ctx, st.RepoRoot, scopeRel, msg)
		if err != nil {
			res.Status = DetectRepo(ctx, vaultPath, preferredRemote)
			return res, err
		}
		res.Committed = committed
		if committed {
			parts = append(parts, "Committed")
		}
	}

	if st.HasUpstream {
		if err := Pull(ctx, st.RepoRoot); err != nil {
			res.Status = DetectRepo(ctx, vaultPath, preferredRemote)
			return res, err
		}
		res.Pulled = true
		parts = append(parts, "pulled")
	}

	if st.RemoteName != "" && st.Branch != "" {
		if err := Push(ctx, st.RepoRoot, st.RemoteName); err != nil {
			res.Status = DetectRepo(ctx, vaultPath, preferredRemote)
			return res, err
		}
		res.Pushed = true
		parts = append(parts, "pushed")
	}

	res.Status = DetectRepo(ctx, vaultPath, preferredRemote)
	if len(parts) == 0 {
		res.Summary = "Already up to date."
	} else {
		res.Summary = strings.Join(parts, ", ") + "."
	}
	return res, nil
}
