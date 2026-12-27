package platform

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxLogBytes = 5 << 20 // rotate when the log exceeds 5 MB
	keepLogs    = 3       // bugvault.log.1 .. bugvault.log.3
)

// LogsDir returns <dataDir>/logs.
func LogsDir(dataDir string) string {
	return filepath.Join(dataDir, "logs")
}

// LogFilePath returns <dataDir>/logs/bugvault.log.
func LogFilePath(dataDir string) string {
	return filepath.Join(LogsDir(dataDir), "bugvault.log")
}

// ReadTailLines reads up to maxLines trailing non-empty lines from bugvault.log
// using a bounded backward chunked scan so huge log files never spike memory.
func ReadTailLines(dataDir string, maxLines int) (string, []string, error) {
	path := LogFilePath(dataDir)
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return path, []string{}, nil
		}
		return path, nil, err
	}
	defer f.Close() //nolint:errcheck

	if maxLines <= 0 {
		maxLines = 200
	}
	if maxLines > 2000 {
		maxLines = 2000
	}
	st, err := f.Stat()
	if err != nil {
		return path, nil, err
	}
	size := st.Size()
	if size == 0 {
		return path, []string{}, nil
	}

	const chunkSize int64 = 64 * 1024
	var chunks [][]byte
	newlineCount := 0
	offset := size
	for offset > 0 {
		readLen := chunkSize
		if offset < readLen {
			readLen = offset
		}
		offset -= readLen
		chunk := make([]byte, readLen)
		n, rErr := f.ReadAt(chunk, offset)
		if n > 0 {
			c := chunk[:n]
			chunks = append(chunks, c)
			newlineCount += bytes.Count(c, []byte{'\n'})
		}
		if rErr != nil && rErr != io.EOF {
			return path, nil, rErr
		}
		// Stop early once we have enough newline boundaries (plus headroom for blanks).
		if newlineCount > maxLines+32 {
			break
		}
	}

	var buf bytes.Buffer
	for i := len(chunks) - 1; i >= 0; i-- {
		buf.Write(chunks[i])
	}
	rawLines := strings.Split(strings.ReplaceAll(buf.String(), "\r\n", "\n"), "\n")
	// If we didn't read from offset 0, the first slice may be a partial line.
	if offset > 0 && len(rawLines) > 0 {
		rawLines = rawLines[1:]
	}
	lines := make([]string, 0, maxLines)
	for _, l := range rawLines {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return path, lines, nil
}

// ClearLog truncates bugvault.log if it exists.
func ClearLog(dataDir string) error {
	path := LogFilePath(dataDir)
	if err := os.Truncate(path, 0); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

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
