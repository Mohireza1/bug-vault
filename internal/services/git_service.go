package services

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/git"
	"bug-vault/internal/core/plugins"
	"bug-vault/internal/core/vault"
)

// GitService exposes optional Git version-control integration for the active
// vault, supporting both single-vault repositories and a shared parent
// repository containing multiple vaults.
type GitService struct {
	mu      sync.Mutex
	dataDir string
}

// NewGitService constructs a GitService bound to app dataDir.
func NewGitService(dataDir string) *GitService {
	return &GitService{dataDir: dataDir}
}

// GetConfig returns the safe UI view of persisted Git plugin preferences
// (never exposing the raw HTTPS token).
func (s *GitService) GetConfig() git.ConfigView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return git.LoadConfig(s.dataDir).View()
}

// SaveConfig persists default commit scope ("vault" or "repo"), remote name,
// and an optional HTTPS Personal Access Token (leaving token empty preserves
// any previously saved token).
func (s *GitService) SaveConfig(defaultScope, remoteName, token string) (git.ConfigView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := git.LoadConfig(s.dataDir)
	cur.DefaultScope = strings.TrimSpace(defaultScope)
	cur.RemoteName = strings.TrimSpace(remoteName)
	if trimmed := strings.TrimSpace(token); trimmed != "" {
		cur.Token = trimmed
	}
	if err := git.SaveConfig(s.dataDir, cur); err != nil {
		return git.ConfigView{}, apperr.New(apperr.KindIO, err.Error())
	}
	return git.LoadConfig(s.dataDir).View(), nil
}

// ClearToken removes any saved HTTPS Personal Access Token while preserving
// other Git preferences.
func (s *GitService) ClearToken() (git.ConfigView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := git.LoadConfig(s.dataDir)
	cur.Token = ""
	if err := git.SaveConfig(s.dataDir, cur); err != nil {
		return git.ConfigView{}, apperr.New(apperr.KindIO, err.Error())
	}
	return git.LoadConfig(s.dataDir).View(), nil
}

// Status returns the Git repository status for the active vault.
func (s *GitService) Status() (git.Status, error) {
	active, cfg, err := s.requireEnabledAndVault()
	if err != nil {
		return git.Status{}, err
	}
	return git.DetectRepo(context.Background(), active, cfg.RemoteName), nil
}

// Clone clones an existing remote repository into targetDir (works even when
// no vault is open yet, e.g. from the Welcome screen on a new computer) and
// returns discovered vault folders inside it. If token is non-empty, it is
// saved to <dataDir>/git.json (0600) so future syncs work without re-entering it.
func (s *GitService) Clone(url, targetDir, token string) (git.CloneResult, error) {
	s.mu.Lock()
	enabled := plugins.IsEnabled(s.dataDir, plugins.IDGit)
	cfg := git.LoadConfig(s.dataDir)
	s.mu.Unlock()
	if !enabled {
		return git.CloneResult{}, apperr.New(apperr.KindInvalid, "Git plugin is disabled (enable it in Settings → Plugins)")
	}
	trimmed := strings.TrimSpace(token)
	effectiveToken := cfg.Token
	if trimmed != "" {
		effectiveToken = trimmed
	}
	res, err := git.CloneAndDiscover(context.Background(), url, targetDir, effectiveToken)
	if err != nil {
		return git.CloneResult{}, mapGitError(err)
	}
	if trimmed != "" {
		s.mu.Lock()
		latest := git.LoadConfig(s.dataDir)
		latest.Token = trimmed
		_ = git.SaveConfig(s.dataDir, latest)
		s.mu.Unlock()
	}
	return res, nil
}

// Connect initializes a Git repo in the active vault ("vault") or its parent
// folder ("parent"), optionally sets the remote URL (and saves token if given
// once Connect succeeds), and fetches remote refs.
func (s *GitService) Connect(target, remoteURL, token string, createGitignore bool) (git.Status, error) {
	active, cfg, err := s.requireEnabledAndVault()
	if err != nil {
		return git.Status{}, err
	}
	trimmed := strings.TrimSpace(token)
	effectiveToken := cfg.Token
	if trimmed != "" {
		effectiveToken = trimmed
	}
	dir := active
	if target == "parent" {
		dir = filepath.Dir(active)
	}
	if err := git.Connect(context.Background(), dir, cfg.RemoteName, remoteURL, effectiveToken, createGitignore); err != nil {
		return git.DetectRepo(context.Background(), active, cfg.RemoteName), mapGitError(err)
	}
	if trimmed != "" {
		s.mu.Lock()
		latest := git.LoadConfig(s.dataDir)
		latest.Token = trimmed
		_ = git.SaveConfig(s.dataDir, latest)
		s.mu.Unlock()
	}
	return git.DetectRepo(context.Background(), active, cfg.RemoteName), nil
}

// RecentCommits returns up to limit recent commits for the active vault's repo.
func (s *GitService) RecentCommits(limit int) ([]git.CommitInfo, error) {
	active, _, err := s.requireEnabledAndVault()
	if err != nil {
		return nil, err
	}
	repoRoot, _, _, ok := git.FindRepoRoot(context.Background(), active)
	if !ok {
		return []git.CommitInfo{}, nil
	}
	return git.RecentCommits(context.Background(), repoRoot, limit), nil
}

// Init initializes a Git repository either inside the active vault ("vault")
// or in its parent directory ("parent") for sharing one repo across vaults.
func (s *GitService) Init(target string, createGitignore bool) (git.Status, error) {
	active, cfg, err := s.requireEnabledAndVault()
	if err != nil {
		return git.Status{}, err
	}
	dir := active
	if target == "parent" {
		dir = filepath.Dir(active)
	}
	if err := git.Init(context.Background(), dir, createGitignore); err != nil {
		return git.Status{}, mapGitError(err)
	}
	return git.DetectRepo(context.Background(), active, cfg.RemoteName), nil
}

// SetRemote adds or updates a named remote URL on the active vault's repo.
func (s *GitService) SetRemote(name, url string) (git.Status, error) {
	active, cfg, err := s.requireEnabledAndVault()
	if err != nil {
		return git.Status{}, err
	}
	repoRoot, _, _, ok := git.FindRepoRoot(context.Background(), active)
	if !ok {
		return git.Status{}, mapGitError(git.ErrNotARepo)
	}
	if strings.TrimSpace(name) == "" {
		name = cfg.RemoteName
	}
	if err := git.SetRemote(context.Background(), repoRoot, name, url); err != nil {
		return git.DetectRepo(context.Background(), active, cfg.RemoteName), mapGitError(err)
	}
	return git.DetectRepo(context.Background(), active, cfg.RemoteName), nil
}

// Commit stages and commits changes either for the active vault only ("vault")
// or across the entire enclosing repository ("repo").
func (s *GitService) Commit(scope, message string) (git.Status, error) {
	active, cfg, err := s.requireEnabledAndVault()
	if err != nil {
		return git.Status{}, err
	}
	repoRoot, vaultRel, shared, ok := git.FindRepoRoot(context.Background(), active)
	if !ok {
		return git.Status{}, mapGitError(git.ErrNotARepo)
	}
	scopeRel := ""
	if scope != git.ScopeRepo && shared {
		scopeRel = vaultRel
	}
	if _, err := git.Commit(context.Background(), repoRoot, scopeRel, message); err != nil {
		return git.DetectRepo(context.Background(), active, cfg.RemoteName), mapGitError(err)
	}
	return git.DetectRepo(context.Background(), active, cfg.RemoteName), nil
}

// Pull fetches and rebases the enclosing repository on top of its upstream.
func (s *GitService) Pull() (git.Status, error) {
	active, cfg, err := s.requireEnabledAndVault()
	if err != nil {
		return git.Status{}, err
	}
	repoRoot, _, _, ok := git.FindRepoRoot(context.Background(), active)
	if !ok {
		return git.Status{}, mapGitError(git.ErrNotARepo)
	}
	if err := git.PullWithRemote(context.Background(), repoRoot, cfg.RemoteName, cfg.Token); err != nil {
		return git.DetectRepo(context.Background(), active, cfg.RemoteName), mapGitError(err)
	}
	return git.DetectRepo(context.Background(), active, cfg.RemoteName), nil
}

// Push pushes the enclosing repository branch to its remote.
func (s *GitService) Push() (git.Status, error) {
	active, cfg, err := s.requireEnabledAndVault()
	if err != nil {
		return git.Status{}, err
	}
	repoRoot, _, _, ok := git.FindRepoRoot(context.Background(), active)
	if !ok {
		return git.Status{}, mapGitError(git.ErrNotARepo)
	}
	if err := git.Push(context.Background(), repoRoot, cfg.RemoteName, cfg.Token); err != nil {
		return git.DetectRepo(context.Background(), active, cfg.RemoteName), mapGitError(err)
	}
	return git.DetectRepo(context.Background(), active, cfg.RemoteName), nil
}

// Sync commits pending changes (scoped to vault or repo), pulls with rebase,
// and pushes to the configured remote.
func (s *GitService) Sync(scope, message string) (git.SyncResult, error) {
	active, cfg, err := s.requireEnabledAndVault()
	if err != nil {
		return git.SyncResult{}, err
	}
	res, err := git.Sync(context.Background(), active, scope, cfg.RemoteName, cfg.Token, message)
	if err != nil {
		return res, mapGitError(err)
	}
	return res, nil
}

func (s *GitService) requireEnabledAndVault() (string, git.Config, error) {
	s.mu.Lock()
	enabled := plugins.IsEnabled(s.dataDir, plugins.IDGit)
	active := vault.LoadRegistry(s.dataDir).ActivePath
	cfg := git.LoadConfig(s.dataDir)
	s.mu.Unlock()

	if !enabled {
		return "", git.Config{}, apperr.New(apperr.KindInvalid, "Git plugin is disabled (enable it in Settings → Plugins)")
	}
	if active == "" {
		return "", git.Config{}, apperr.New(apperr.KindNotFound, "no active vault")
	}
	return active, cfg, nil
}

func mapGitError(err error) *apperr.Error {
	switch {
	case errors.Is(err, git.ErrInvalidInput), errors.Is(err, git.ErrNotARepo), errors.Is(err, git.ErrGitUnavailable):
		return apperr.New(apperr.KindInvalid, err.Error())
	default:
		return apperr.New(apperr.KindIO, err.Error())
	}
}
