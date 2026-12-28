// Package services contains the thin, UI-facing layer bound to Wails.
//
// Methods here only validate input, call internal/core and return errors as
// *apperr.Error. They contain no business logic.
package services

import (
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core"
	"bug-vault/internal/platform"
	"bug-vault/internal/version"
)

// AppInfo describes the running application.
type AppInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	OS      string `json:"os"`
}

// LogSnapshot holds the active log file path and trailing lines.
type LogSnapshot struct {
	Path  string   `json:"path"`
	Lines []string `json:"lines"`
}

// AppService exposes general application information and log access to the UI.
type AppService struct {
	dataDir       string
	restoreCursor func() bool
}

// SetCursorRestorer registers the UI-thread callback used by EnsureCursorVisible.
// Kept as a package-level helper so Wails does not expose it as an RPC method.
func SetCursorRestorer(s *AppService, fn func() bool) {
	s.restoreCursor = fn
}

// EnsureCursorVisible restores the OS mouse cursor if Windows/WebView2 left it
// stuck invisible after typing. Returns true if the cursor was hidden and had
// to be restored.
func (s *AppService) EnsureCursorVisible() bool {
	if s.restoreCursor != nil {
		return s.restoreCursor()
	}
	return platform.EnsureCursorVisible()
}

// NewAppService creates an AppService.
func NewAppService() *AppService { return &AppService{} }

// NewAppServiceWithDataDir creates an AppService wired to app dataDir for logs.
func NewAppServiceWithDataDir(dataDir string) *AppService {
	return &AppService{dataDir: dataDir}
}

// Info returns the application name, version and host OS. It exists in the
// foundation to prove the typed Go -> UI bridge end to end.
func (s *AppService) Info() (AppInfo, error) {
	return AppInfo{
		Name:    core.AppName(),
		Version: version.Version,
		OS:      runtime.GOOS,
	}, nil
}

// GetLogs returns the trailing lines from <dataDir>/logs/bugvault.log.
func (s *AppService) GetLogs(maxLines int) (LogSnapshot, error) {
	if s.dataDir == "" {
		return LogSnapshot{Lines: []string{}}, nil
	}
	path, lines, err := platform.ReadTailLines(s.dataDir, maxLines)
	if err != nil {
		return LogSnapshot{}, apperr.New(apperr.KindIO, err.Error())
	}
	return LogSnapshot{Path: path, Lines: lines}, nil
}

// ClearLogs truncates <dataDir>/logs/bugvault.log.
func (s *AppService) ClearLogs() error {
	if s.dataDir == "" {
		return nil
	}
	if err := platform.ClearLog(s.dataDir); err != nil {
		return apperr.New(apperr.KindIO, err.Error())
	}
	slog.Info("logs cleared by user")
	return nil
}

// OpenLogsFolder opens <dataDir>/logs in the OS file manager.
func (s *AppService) OpenLogsFolder() error {
	if s.dataDir == "" {
		return apperr.New(apperr.KindNotFound, "logs folder unavailable")
	}
	dir := platform.LogsDir(s.dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return apperr.New(apperr.KindIO, err.Error())
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		return apperr.New(apperr.KindIO, err.Error())
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// LogClientEvent writes a frontend diagnostic message into the rotated log file.
func (s *AppService) LogClientEvent(level, source, message string) {
	const maxSrc = 80
	const maxMsg = 2048
	if len(source) > maxSrc {
		source = source[:maxSrc]
	}
	if len(message) > maxMsg {
		message = message[:maxMsg] + "…"
	}
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "error":
		slog.Error(message, "src", source)
	case "warn":
		slog.Warn(message, "src", source)
	default:
		slog.Info(message, "src", source)
	}
}
