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
	"sync"
	"time"
)

const defaultCommandTimeout = 30 * time.Second

var (
	gitPathOnce sync.Once
	cachedGit   string
	gitPathErr  error
)

func resolveGitPath() (string, error) {
	gitPathOnce.Do(func() {
		cachedGit, gitPathErr = exec.LookPath("git")
	})
	return cachedGit, gitPathErr
}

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
	_, err := resolveGitPath()
	return err == nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, string, error) {
	gitBin, err := resolveGitPath()
	if err != nil {
		return "", "", ErrGitUnavailable
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultCommandTimeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, gitBin, args...)
	hideWindow(cmd)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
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

// FindRepoRoot locates the enclosing Git repository root for vaultPath without
// spawning git.exe in the standard `.git/` directory case. It returns
// (repoRoot, vaultRelPath, isSharedRepo, ok).
func FindRepoRoot(ctx context.Context, vaultPath string) (string, string, bool, bool) {
	cleanVault := filepath.Clean(vaultPath)
	if cleanVault == "" {
		return "", "", false, false
	}

	dir := cleanVault
	var repoRoot string
	for {
		gitEntry := filepath.Join(dir, ".git")
		if info, err := os.Stat(gitEntry); err == nil {
			if info.IsDir() {
				repoRoot = dir
			} else {
				// Worktree or submodule (.git is a file): ask git once.
				out, _, rErr := runGit(ctx, cleanVault, "rev-parse", "--show-toplevel")
				if rErr == nil {
					repoRoot = filepath.Clean(strings.TrimSpace(out))
				}
			}
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if repoRoot == "" {
		return "", "", false, false
	}

	var vaultRel string
	var shared bool
	if rel, relErr := filepath.Rel(repoRoot, cleanVault); relErr == nil {
		slash := filepath.ToSlash(filepath.Clean(rel))
		if slash != "." && slash != "" && !strings.HasPrefix(slash, "..") {
			vaultRel = slash
			shared = true
		}
	}
	return repoRoot, vaultRel, shared, true
}

func readRemoteFromConfig(repoRoot, preferredRemote string) (string, string, bool) {
	cfgPath := filepath.Join(repoRoot, ".git", "config")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return "", "", false
	}
	remotes := map[string]string{}
	order := make([]string, 0, 2)
	current := ""
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section := strings.TrimSpace(line[1 : len(line)-1])
			current = ""
			if strings.HasPrefix(section, `remote "`) && strings.HasSuffix(section, `"`) {
				name := strings.TrimSuffix(strings.TrimPrefix(section, `remote "`), `"`)
				if name != "" {
					current = name
					order = append(order, name)
				}
			}
			continue
		}
		if current != "" {
			if eq := strings.IndexByte(line, '='); eq > 0 {
				key := strings.TrimSpace(strings.ToLower(line[:eq]))
				val := strings.TrimSpace(line[eq+1:])
				if key == "url" && val != "" {
					if _, exists := remotes[current]; !exists {
						remotes[current] = val
					}
				}
			}
		}
	}
	if preferredRemote != "" {
		if u, ok := remotes[preferredRemote]; ok {
			return preferredRemote, u, true
		}
	}
	for _, name := range order {
		if u, ok := remotes[name]; ok {
			return name, u, true
		}
	}
	return "", "", true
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

	repoRoot, vaultRel, shared, ok := FindRepoRoot(ctx, cleanVault)
	if !ok {
		return st
	}
	st.IsRepo = true
	st.RepoRoot = repoRoot
	st.RepoName = filepath.Base(repoRoot)
	st.VaultRelPath = vaultRel
	st.IsSharedRepo = shared

	// Single read-only git call for branch, upstream, ahead/behind counts, and all file changes.
	if statusOut, _, sErr := runGit(ctx, repoRoot, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "-uall"); sErr == nil {
		parsePorcelainV2Status(statusOut, &st)
	}

	// Read remote directly from .git/config to avoid extra subprocesses.
	remote := strings.TrimSpace(preferredRemote)
	if remote == "" {
		remote = defaultRemoteName
	}
	if name, url, readOK := readRemoteFromConfig(repoRoot, remote); readOK {
		st.RemoteName = name
		st.RemoteURL = url
	} else if url, _, uErr := runGit(ctx, repoRoot, "remote", "get-url", "--", remote); uErr == nil {
		st.RemoteName = remote
		st.RemoteURL = strings.TrimSpace(url)
	}

	return st
}

func makeChange(code, pathPart, prefix, vaultRelPath string) Change {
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
	return Change{
		Path:      pathPart,
		Status:    code,
		InVault:   inVault,
		VaultPath: vaultLocal,
	}
}

func parsePorcelainV2Status(out string, st *Status) {
	prefix := ""
	if st.VaultRelPath != "" {
		prefix = strings.TrimSuffix(st.VaultRelPath, "/") + "/"
	}
	var shortOID string
	lines := strings.Split(out, "\n")
	st.Changes = make([]Change, 0, len(lines))
	st.RepoChangeCount = 0
	st.VaultChangeCount = 0

	for _, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "# ") {
			switch {
			case strings.HasPrefix(line, "# branch.oid "):
				oid := strings.TrimSpace(strings.TrimPrefix(line, "# branch.oid "))
				if oid != "" && oid != "(initial)" && len(oid) >= 7 {
					shortOID = oid[:7]
				}
			case strings.HasPrefix(line, "# branch.head "):
				head := strings.TrimSpace(strings.TrimPrefix(line, "# branch.head "))
				if head != "" && head != "(detached)" {
					st.Branch = head
				}
			case strings.HasPrefix(line, "# branch.upstream "):
				if strings.TrimSpace(strings.TrimPrefix(line, "# branch.upstream ")) != "" {
					st.HasUpstream = true
				}
			case strings.HasPrefix(line, "# branch.ab "):
				parts := strings.Fields(strings.TrimPrefix(line, "# branch.ab "))
				if len(parts) == 2 {
					st.Ahead, _ = strconv.Atoi(strings.TrimPrefix(parts[0], "+"))
					st.Behind, _ = strconv.Atoi(strings.TrimPrefix(parts[1], "-"))
				}
			}
			continue
		}

		var ch Change
		var ok bool
		switch line[0] {
		case '1':
			fields := strings.SplitN(line, " ", 9)
			if len(fields) == 9 {
				code := strings.Trim(fields[1], ".")
				if code == "" {
					code = "M"
				}
				ch = makeChange(code, fields[8], prefix, st.VaultRelPath)
				ok = true
			}
		case '2':
			fields := strings.SplitN(line, " ", 10)
			if len(fields) == 10 {
				code := strings.Trim(fields[1], ".")
				if code == "" {
					code = "R"
				}
				newPath := strings.SplitN(fields[9], "\t", 2)[0]
				ch = makeChange(code, newPath, prefix, st.VaultRelPath)
				ok = true
			}
		case 'u':
			fields := strings.SplitN(line, " ", 11)
			if len(fields) == 11 {
				ch = makeChange(strings.Trim(fields[1], "."), fields[10], prefix, st.VaultRelPath)
				ok = true
			}
		case '?':
			if len(line) > 2 {
				ch = makeChange("??", line[2:], prefix, st.VaultRelPath)
				ok = true
			}
		}
		if ok {
			st.Changes = append(st.Changes, ch)
			st.RepoChangeCount++
			if ch.InVault {
				st.VaultChangeCount++
			}
		}
	}
	if st.Branch == "" && shortOID != "" {
		st.Branch = shortOID
	}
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

	commitArgs := []string{"commit", "-m", msg}
	if cleanScope != "" && cleanScope != "." {
		commitArgs = append(commitArgs, "--", cleanScope)
	}
	stdout, stderr, err := runGit(ctx, repoRoot, commitArgs...)
	if err != nil {
		combined := strings.ToLower(stdout + "\n" + stderr)
		if strings.Contains(combined, "nothing to commit") ||
			strings.Contains(combined, "nothing added to commit") ||
			strings.Contains(combined, "no changes added to commit") {
			return false, nil
		}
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
		return pushKnown(ctx, repoRoot, remoteName, "", true)
	}
	brOut, stderr, err := runGit(ctx, repoRoot, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return gitErr("cannot determine current branch", stderr, err)
	}
	return pushKnown(ctx, repoRoot, remoteName, strings.TrimSpace(brOut), false)
}

func pushKnown(ctx context.Context, repoRoot, remoteName, branch string, hasUpstream bool) error {
	if hasUpstream {
		if _, stderr, pErr := runGit(ctx, repoRoot, "push"); pErr != nil {
			return gitErr("git push failed", stderr, pErr)
		}
		return nil
	}
	remote := strings.TrimSpace(remoteName)
	if remote == "" {
		remote = defaultRemoteName
	}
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

	if st.RemoteName != "" && st.Branch != "" && (!st.HasUpstream || res.Committed || st.Ahead > 0) {
		if err := pushKnown(ctx, st.RepoRoot, st.RemoteName, st.Branch, st.HasUpstream); err != nil {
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
