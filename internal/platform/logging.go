package platform

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

const (
	maxLogBytes = 5 << 20 // rotate when the log exceeds 5 MB
	keepLogs    = 3       // bugvault.log.1 .. bugvault.log.3
)

// NewLogger returns a JSON slog logger writing to <dataDir>/logs/bugvault.log
// (and to stderr). The returned closer closes the log file. If the file cannot
// be opened it falls back to stderr only, so logging never blocks startup.
func NewLogger(dataDir string, level slog.Level) (*slog.Logger, io.Closer) {
	opts := &slog.HandlerOptions{Level: level}

	f, err := openLogFile(filepath.Join(dataDir, "logs", "bugvault.log"))
	if err != nil {
		l := slog.New(slog.NewTextHandler(os.Stderr, opts))
		l.Warn("file logging disabled", "err", err)
		return l, nopCloser{}
	}
	return slog.New(slog.NewJSONHandler(io.MultiWriter(os.Stderr, f), opts)), f
}

func openLogFile(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	rotateLog(path)
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

// rotateLog shifts path -> path.1 -> path.2 ... when path is over the size
// limit. It runs once at startup, which is enough for a desktop app.
func rotateLog(path string) {
	st, err := os.Stat(path)
	if err != nil || st.Size() < maxLogBytes {
		return
	}
	_ = os.Remove(fmt.Sprintf("%s.%d", path, keepLogs))
	for i := keepLogs - 1; i >= 1; i-- {
		_ = os.Rename(fmt.Sprintf("%s.%d", path, i), fmt.Sprintf("%s.%d", path, i+1))
	}
	_ = os.Rename(path, path+".1")
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }
