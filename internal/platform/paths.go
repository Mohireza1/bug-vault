// Package platform holds OS-level plumbing: app data paths, logging and
// window-state persistence. It does not import Wails.
package platform

import (
	"fmt"
	"os"
	"path/filepath"
)

const appDirName = "BugVault"

// DataDir returns (and creates) the per-user application data directory:
// %APPDATA%\BugVault on Windows, ~/.config/BugVault on Linux.
func DataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	dir := filepath.Join(base, appDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create data dir: %w", err)
	}
	return dir, nil
}
