package qase

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DefaultBaseURL is the public Qase REST API v1 endpoint.
	DefaultBaseURL = "https://api.qase.io/v1"
	configFileName = "qase.json"
)

// Config holds the user's local Qase API credentials outside any vault so
// secrets are never committed to project repositories.
type Config struct {
	Token          string `json:"token"`
	DefaultProject string `json:"defaultProject"`
	BaseURL        string `json:"baseUrl"`
}

// ConfigView is the safe subset returned to the UI without exposing the raw token.
type ConfigView struct {
	HasToken       bool   `json:"hasToken"`
	MaskedToken    string `json:"maskedToken"`
	DefaultProject string `json:"defaultProject"`
	BaseURL        string `json:"baseUrl"`
}

// LoadConfig reads <dataDir>/qase.json, returning defaults if absent or unreadable.
func LoadConfig(dataDir string) Config {
	cfg := Config{BaseURL: DefaultBaseURL}
	b, err := os.ReadFile(filepath.Join(dataDir, configFileName))
	if err != nil {
		return cfg
	}
	var loaded Config
	if err := json.Unmarshal(b, &loaded); err != nil {
		return cfg
	}
	loaded.Token = strings.TrimSpace(loaded.Token)
	loaded.DefaultProject = strings.ToUpper(strings.TrimSpace(loaded.DefaultProject))
	loaded.BaseURL = normalizeBaseURL(loaded.BaseURL)
	return loaded
}

// SaveConfig persists qase.json atomically with owner-only permissions.
func SaveConfig(dataDir string, cfg Config) error {
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.DefaultProject = strings.ToUpper(strings.TrimSpace(cfg.DefaultProject))
	cfg.BaseURL = normalizeBaseURL(cfg.BaseURL)
	if _, err := ValidateBaseURL(cfg.BaseURL); err != nil {
		return err
	}

	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal qase config: %w", err)
	}
	dir := filepath.Clean(dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	target := filepath.Join(dir, configFileName)
	tmp, err := os.CreateTemp(dir, "qase-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp qase config: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write qase config: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		// Best-effort on platforms that ignore POSIX modes.
		_ = err
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close qase config: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return fmt.Errorf("commit qase config: %w", err)
	}
	cleanup = false
	return nil
}

// ClearConfig removes <dataDir>/qase.json if it exists.
func ClearConfig(dataDir string) error {
	err := os.Remove(filepath.Join(dataDir, configFileName))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove qase config: %w", err)
	}
	return nil
}

// View returns the UI-safe ConfigView without exposing the raw API token.
func (c Config) View() ConfigView {
	return ConfigView{
		HasToken:       c.Token != "",
		MaskedToken:    maskToken(c.Token),
		DefaultProject: c.DefaultProject,
		BaseURL:        normalizeBaseURL(c.BaseURL),
	}
}

// ValidateBaseURL normalizes and validates a Qase API base URL.
func ValidateBaseURL(raw string) (string, error) {
	u := normalizeBaseURL(raw)
	parsed, err := url.Parse(u)
	if err != nil {
		return "", fmt.Errorf("invalid Qase API URL: %w", err)
	}
	if parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("invalid Qase API URL: expected scheme and host without query or credentials")
	}
	switch parsed.Scheme {
	case "https":
		return u, nil
	case "http":
		host := strings.ToLower(parsed.Hostname())
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return u, nil
		}
		return "", errors.New("qase API URL must use https://")
	default:
		return "", errors.New("qase API URL must use https://")
	}
}

func maskToken(token string) string {
	t := strings.TrimSpace(token)
	if t == "" {
		return ""
	}
	runes := []rune(t)
	if len(runes) <= 10 {
		return "••••"
	}
	return string(runes[:3]) + "••••" + string(runes[len(runes)-3:])
}

func normalizeBaseURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if u == "" {
		return DefaultBaseURL
	}
	return u
}
