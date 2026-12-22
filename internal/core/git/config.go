// Package git provides pure Git repository detection, status, commit, pull,
// push, and sync operations that work for both per-vault repositories and a
// shared parent repository containing multiple Bug Vault folders.
package git

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bug-vault/internal/platform"
)

const (
	// ScopeVault stages and commits only changes inside the active vault directory.
	ScopeVault = "vault"
	// ScopeRepo stages and commits all changes across the enclosing repository.
	ScopeRepo = "repo"

	configFileName    = "git.json"
	defaultRemoteName = "origin"
)

// Config holds user-level Git plugin preferences (and optional HTTPS token)
// stored outside any vault in <AppData>/BugVault/git.json (0600).
type Config struct {
	DefaultScope string `json:"defaultScope"`
	RemoteName   string `json:"remoteName"`
	Token        string `json:"token,omitempty"`
}

// ConfigView is the safe UI representation that never exposes the raw token.
type ConfigView struct {
	DefaultScope string `json:"defaultScope"`
	RemoteName   string `json:"remoteName"`
	HasToken     bool   `json:"hasToken"`
	MaskedToken  string `json:"maskedToken"`
}

// View returns a ConfigView with the token masked.
func (c Config) View() ConfigView {
	tok := strings.TrimSpace(c.Token)
	masked := ""
	if tok != "" {
		runes := []rune(tok)
		if len(runes) <= 12 {
			masked = "••••"
		} else {
			masked = string(runes[:4]) + "••••" + string(runes[len(runes)-4:])
		}
	}
	return ConfigView{
		DefaultScope: c.DefaultScope,
		RemoteName:   c.RemoteName,
		HasToken:     tok != "",
		MaskedToken:  masked,
	}
}

// DefaultConfig returns sensible defaults for the Git plugin.
func DefaultConfig() Config {
	return Config{
		DefaultScope: ScopeVault,
		RemoteName:   defaultRemoteName,
	}
}

func normalizeConfig(c Config) Config {
	if c.DefaultScope != ScopeRepo {
		c.DefaultScope = ScopeVault
	}
	c.RemoteName = strings.TrimSpace(c.RemoteName)
	if c.RemoteName == "" {
		c.RemoteName = defaultRemoteName
	}
	c.Token = strings.TrimSpace(c.Token)
	return c
}

// LoadConfig reads <dataDir>/git.json, returning defaults when absent or invalid.
func LoadConfig(dataDir string) Config {
	path := filepath.Join(dataDir, configFileName)
	b, err := os.ReadFile(path)
	if err != nil {
		return DefaultConfig()
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return DefaultConfig()
	}
	return normalizeConfig(c)
}

// SaveConfig atomically writes <dataDir>/git.json with 0600 permissions.
func SaveConfig(dataDir string, c Config) error {
	c = normalizeConfig(c)
	target := filepath.Join(filepath.Clean(dataDir), configFileName)
	if err := platform.WriteJSONAtomic(target, c, 0o600); err != nil {
		return fmt.Errorf("save git config: %w", err)
	}
	return nil
}

// ClearConfig removes <dataDir>/git.json if it exists.
func ClearConfig(dataDir string) error {
	err := os.Remove(filepath.Join(dataDir, configFileName))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove git config: %w", err)
	}
	return nil
}
