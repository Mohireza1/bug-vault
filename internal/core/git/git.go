package git

import (
	"bytes"
	"context"
	"encoding/base64"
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

// DiscoveredVault is a vault folder found inside a cloned Git repository.
type DiscoveredVault struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// CloneResult is returned by CloneAndDiscover after cloning an existing backup.
type CloneResult struct {
	RepoRoot string            `json:"repoRoot"`
	RepoName string            `json:"repoName"`
	Vaults   []DiscoveredVault `json:"vaults"`
}

// CommitInfo describes a recent commit in the enclosing repository.
type CommitInfo struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	When    string `json:"when"`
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

func authArgs(token string) []string {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return nil
	}
	encoded := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + tok))
	return []string{"-c", "http.extraheader=AUTHORIZATION: basic " + encoded}
}

func runGitWithAuth(ctx context.Context, dir, token string, args ...string) (string, string, error) {
	prefix := authArgs(token)
	if len(prefix) == 0 {
		return runGit(ctx, dir, args...)
	}
	full := make([]string, 0, len(prefix)+len(args))
	full = append(full, prefix...)
	full = append(full, args...)
	return runGit(ctx, dir, full...)
}

func gitErr(action, stderr string, err error) error {
	if errors.Is(err, ErrGitUnavailable) {
		return err
	}
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		msg = err.Error()
	}
	if strings.Contains(msg, "could not read Username") || strings.Contains(msg, "Authentication failed") {
		return fmt.Errorf("%s: private HTTPS repo requires a GitHub Personal Access Token (or use the SSH URL git@github.com:...)", action)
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
				// Verify it is an actual Git repository (not an empty/corrupt .git dir).
				if _, headErr := os.Stat(filepath.Join(gitEntry, "HEAD")); headErr == nil {
					repoRoot = dir
				}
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

// repoNameFromURL extracts a clean folder name from a Git remote URL.
func repoNameFromURL(rawURL string) string {
	u := strings.TrimSpace(rawURL)
	u = strings.TrimRight(u, `/\`)
	if idx := strings.LastIndexAny(u, "/:\\"); idx >= 0 {
		u = u[idx+1:]
	}
	u = strings.TrimSuffix(u, ".git")
	u = strings.TrimSpace(u)
	if u == "" || u == "." || u == ".." {
		return "bug-vault-backup"
	}
	return u
}

// Clone clones an existing remote repository into targetDir (which must not
// already exist or must be empty).
func Clone(ctx context.Context, repoURL, targetDir string) error {
	_, err := CloneAndDiscover(ctx, repoURL, targetDir, "")
	return err
}

// CloneAndDiscover clones repoURL into targetDir (automatically creating a
// repo-named subfolder if targetDir already has files) and discovers vault
// folders inside the cloned repo so the user can open one in a single click.
func CloneAndDiscover(ctx context.Context, repoURL, targetDir, token string) (CloneResult, error) {
	url := strings.TrimSpace(repoURL)
	if url == "" {
		return CloneResult{}, fmt.Errorf("%w: repository URL is required", ErrInvalidInput)
	}
	if strings.HasPrefix(url, "-") {
		return CloneResult{}, fmt.Errorf("%w: invalid repository URL", ErrInvalidInput)
	}
	cleanTarget := filepath.Clean(strings.TrimSpace(targetDir))
	if cleanTarget == "" || cleanTarget == "." {
		return CloneResult{}, fmt.Errorf("%w: destination folder is required", ErrInvalidInput)
	}

	dest := cleanTarget
	if entries, err := os.ReadDir(cleanTarget); err == nil && len(entries) > 0 {
		// User picked an existing non-empty folder (e.g. ~/Documents): clone into a named subfolder.
		dest = filepath.Join(cleanTarget, repoNameFromURL(url))
		if subEntries, subErr := os.ReadDir(dest); subErr == nil && len(subEntries) > 0 {
			return CloneResult{}, fmt.Errorf("%w: folder %q already exists and is not empty", ErrInvalidInput, filepath.Base(dest))
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return CloneResult{}, fmt.Errorf("create parent dir: %w", err)
	}
	cloneCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if _, stderr, err := runGitWithAuth(cloneCtx, filepath.Dir(dest), token, "clone", "--", url, dest); err != nil {
		return CloneResult{}, gitErr("git clone failed", stderr, err)
	}

	return CloneResult{
		RepoRoot: dest,
		RepoName: filepath.Base(dest),
		Vaults:   discoverVaults(dest),
	}, nil
}

func discoverVaults(repoRoot string) []DiscoveredVault {
	entries, err := os.ReadDir(repoRoot)
	if err != nil {
		return []DiscoveredVault{{Name: filepath.Base(repoRoot), Path: repoRoot}}
	}
	rootHasVaultFiles := false
	subdirs := make([]DiscoveredVault, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		lower := strings.ToLower(name)
		if name == ".bugvault" {
			rootHasVaultFiles = true
			continue
		}
		if strings.HasPrefix(name, ".") || name == "node_modules" {
			continue
		}
		if e.IsDir() {
			subdirs = append(subdirs, DiscoveredVault{
				Name: name,
				Path: filepath.Join(repoRoot, name),
			})
		} else if strings.HasSuffix(lower, ".bugs.md") || strings.HasSuffix(lower, ".cases.json") {
			rootHasVaultFiles = true
		}
	}

	out := make([]DiscoveredVault, 0, len(subdirs)+1)
	if rootHasVaultFiles || len(subdirs) == 0 {
		out = append(out, DiscoveredVault{Name: filepath.Base(repoRoot), Path: repoRoot})
	}
	out = append(out, subdirs...)
	return out
}

// Connect initializes targetDir (if needed) and optionally configures remoteURL
// in one step, fetching remote refs if the remote already has commits.
func Connect(ctx context.Context, targetDir, remoteName, remoteURL, token string, createGitignore bool) error {
	clean := filepath.Clean(strings.TrimSpace(targetDir))
	if clean == "" || clean == "." {
		return fmt.Errorf("%w: target directory is required", ErrInvalidInput)
	}
	if _, _, _, isRepo := FindRepoRoot(ctx, clean); !isRepo {
		if err := Init(ctx, clean, createGitignore); err != nil {
			return err
		}
	}
	repoRoot, _, _, ok := FindRepoRoot(ctx, clean)
	if !ok {
		return ErrNotARepo
	}
	trimmedURL := strings.TrimSpace(remoteURL)
	if trimmedURL == "" {
		return nil
	}
	remote := strings.TrimSpace(remoteName)
	if remote == "" {
		remote = defaultRemoteName
	}
	if err := SetRemote(ctx, repoRoot, remote, trimmedURL); err != nil {
		return err
	}
	// Best-effort fetch so an existing non-empty remote is known before first sync.
	_, _, _ = runGitWithAuth(ctx, repoRoot, token, "fetch", "--", remote)
	return nil
}

// RecentCommits returns up to limit recent commits from repoRoot (empty on unborn HEAD).
func RecentCommits(ctx context.Context, repoRoot string, limit int) []CommitInfo {
	if limit <= 0 {
		limit = 5
	}
	out, _, err := runGit(ctx, repoRoot, "log", "-n", strconv.Itoa(limit), "--pretty=format:%h%x1f%s%x1f%ar")
	if err != nil {
		return []CommitInfo{}
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	commits := make([]CommitInfo, 0, len(lines))
	for _, line := range lines {
		parts := strings.SplitN(line, "\x1f", 3)
		if len(parts) != 3 {
			continue
		}
		commits = append(commits, CommitInfo{
			Hash:    parts[0],
			Subject: parts[1],
			When:    parts[2],
		})
	}
	return commits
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
func Pull(ctx context.Context, repoRoot, token string) error {
	if _, stderr, err := runGitWithAuth(ctx, repoRoot, token, "pull", "--rebase", "--autostash"); err != nil {
		return gitErr("git pull failed", stderr, err)
	}
	return nil
}

// Push pushes the current branch to its upstream (or sets upstream on remoteName).
func Push(ctx context.Context, repoRoot, remoteName, token string) error {
	if _, _, err := runGit(ctx, repoRoot, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
		return pushKnown(ctx, repoRoot, remoteName, "", token, true)
	}
	brOut, stderr, err := runGit(ctx, repoRoot, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return gitErr("cannot determine current branch", stderr, err)
	}
	return pushKnown(ctx, repoRoot, remoteName, strings.TrimSpace(brOut), token, false)
}

func pushKnown(ctx context.Context, repoRoot, remoteName, branch, token string, hasUpstream bool) error {
	if hasUpstream {
		if _, stderr, pErr := runGitWithAuth(ctx, repoRoot, token, "push"); pErr != nil {
			return gitErr("git push failed", stderr, pErr)
		}
		return nil
	}
	remote := strings.TrimSpace(remoteName)
	if remote == "" {
		remote = defaultRemoteName
	}
	if _, stderr, pErr := runGitWithAuth(ctx, repoRoot, token, "push", "-u", "--", remote, branch); pErr != nil {
		return gitErr("git push failed", stderr, pErr)
	}
	return nil
}

// Sync performs a safe commit (if changes exist in scope) → pull --rebase → push
// cycle, skipping pull/push gracefully when no remote is configured.
func Sync(ctx context.Context, vaultPath, scope, preferredRemote, token, message string) (SyncResult, error) {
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
		if err := Pull(ctx, st.RepoRoot, token); err != nil {
			res.Status = DetectRepo(ctx, vaultPath, preferredRemote)
			return res, err
		}
		res.Pulled = true
		parts = append(parts, "pulled")
	} else if st.RemoteName != "" && st.Branch != "" {
		// If connecting to an existing non-empty remote (e.g. GitHub repo with README),
		// fetch and integrate its matching branch before pushing.
		_, _, _ = runGitWithAuth(ctx, st.RepoRoot, token, "fetch", "--", st.RemoteName)
		remoteRef := "refs/remotes/" + st.RemoteName + "/" + st.Branch
		if _, _, refErr := runGit(ctx, st.RepoRoot, "show-ref", "--verify", "--quiet", remoteRef); refErr == nil {
			if _, stderr, pErr := runGitWithAuth(ctx, st.RepoRoot, token, "pull", "--rebase", "--autostash", "--allow-unrelated-histories", "--", st.RemoteName, st.Branch); pErr != nil {
				res.Status = DetectRepo(ctx, vaultPath, preferredRemote)
				return res, gitErr("git pull failed", stderr, pErr)
			}
			res.Pulled = true
			parts = append(parts, "pulled")
		}
	}

	if st.RemoteName != "" && st.Branch != "" && (!st.HasUpstream || res.Committed || st.Ahead > 0) {
		if err := pushKnown(ctx, st.RepoRoot, st.RemoteName, st.Branch, token, st.HasUpstream); err != nil {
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
