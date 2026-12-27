package vault

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxTextBytes  = 5 << 20  // 5 MB limit for opening text/markdown in the editor
	maxImageBytes = 20 << 20 // 20 MB limit for inline image preview
)

// FileKind tells the frontend which viewer or editor to open for a file.
type FileKind string

// Supported file kinds in a vault.
const (
	KindMarkdown FileKind = "markdown"
	KindBugs     FileKind = "bugs"
	KindTasks    FileKind = "tasks"
	KindCases    FileKind = "cases"
	KindHTML     FileKind = "html"
	KindText     FileKind = "text"
	KindImage    FileKind = "image"
	KindTest     FileKind = "test"
	KindBinary   FileKind = "binary"
)

// ErrTooLarge is returned when a file exceeds the safe in-app viewing limit.
var ErrTooLarge = errors.New("file is too large to open")

// FileContent holds the payload needed to display or edit a vault file.
type FileContent struct {
	RelPath  string   `json:"relPath"`
	Name     string   `json:"name"`
	Kind     FileKind `json:"kind"`
	Size     int64    `json:"size"`
	Text     string   `json:"text"`
	DataURL  string   `json:"dataUrl"`
	MimeType string   `json:"mimeType"`
}

// ClassifyFile returns the FileKind for a file name based on extension and
// naming conventions (e.g. Playwright *.spec.ts or test_*.py).
func ClassifyFile(name string) FileKind {
	lower := strings.ToLower(name)
	ext := filepath.Ext(lower)

	if strings.HasSuffix(lower, ".bugs.md") {
		return KindBugs
	}
	if strings.HasSuffix(lower, ".tasks.md") {
		return KindTasks
	}
	if strings.HasSuffix(lower, ".cases.json") {
		return KindCases
	}

	switch ext {
	case ".md", ".markdown", ".mdx":
		return KindMarkdown
	case ".html", ".htm":
		return KindHTML
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico":
		return KindImage
	}

	if isPlaywrightTestName(lower) || ext == ".jmx" {
		return KindTest
	}

	switch ext {
	case ".txt", ".json", ".yaml", ".yml", ".toml", ".ini", ".cfg",
		".csv", ".tsv", ".jtl", ".log", ".xml", ".css",
		".env", ".sh", ".ps1", ".bat", ".sql", ".ts", ".mts", ".js", ".mjs", ".cjs", ".py":
		return KindText
	}

	if strings.HasPrefix(lower, ".git") || lower == ".editorconfig" || lower == ".prettierrc" || lower == "license" {
		return KindText
	}

	return KindBinary
}

func isQaseJSON(data []byte) bool {
	if !bytes.Contains(data, []byte(`"suites"`)) || !bytes.Contains(data, []byte(`"cases"`)) {
		return false
	}
	var probe struct {
		Suites []struct {
			Cases []struct {
				Title    string `json:"title"`
				Steps    []any  `json:"steps"`
				Priority string `json:"priority"`
				Severity string `json:"severity"`
			} `json:"cases"`
		} `json:"suites"`
	}
	if err := json.Unmarshal(data, &probe); err != nil || len(probe.Suites) == 0 {
		return false
	}
	for _, s := range probe.Suites {
		if s.Cases == nil {
			continue
		}
		if len(s.Cases) == 0 {
			return true
		}
		c := s.Cases[0]
		if c.Steps != nil || c.Priority != "" || c.Severity != "" {
			return true
		}
	}
	return false
}

func isPlaywrightTestName(lower string) bool {
	if strings.HasSuffix(lower, ".spec.ts") || strings.HasSuffix(lower, ".test.ts") ||
		strings.HasSuffix(lower, ".spec.js") || strings.HasSuffix(lower, ".test.js") ||
		strings.HasSuffix(lower, ".spec.mts") || strings.HasSuffix(lower, ".test.mts") ||
		strings.HasSuffix(lower, ".spec.mjs") || strings.HasSuffix(lower, ".test.mjs") ||
		strings.HasSuffix(lower, ".spec.cjs") || strings.HasSuffix(lower, ".test.cjs") {
		return true
	}
	if strings.HasSuffix(lower, ".py") && (strings.HasPrefix(lower, "test_") || strings.HasSuffix(lower, "_test.py")) {
		return true
	}
	return false
}

// ReadFile reads a file safely inside root and returns its typed FileContent.
func ReadFile(root, relPath string) (FileContent, error) {
	full, err := resolveInside(root, relPath)
	if err != nil {
		return FileContent{}, err
	}
	st, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return FileContent{}, fmt.Errorf("%q: %w", relPath, ErrNotFound)
		}
		return FileContent{}, fmt.Errorf("stat %q: %w", relPath, err)
	}
	if st.IsDir() {
		return FileContent{}, fmt.Errorf("%q is a directory: %w", relPath, ErrInvalidName)
	}

	name := filepath.Base(full)
	kind := ClassifyFile(name)
	fc := FileContent{
		RelPath: strings.ReplaceAll(strings.TrimPrefix(relPath, "/"), "\\", "/"),
		Name:    name,
		Kind:    kind,
		Size:    st.Size(),
	}

	switch kind {
	case KindTest:
		return fc, nil
	case KindImage:
		if st.Size() > maxImageBytes {
			return FileContent{}, fmt.Errorf("%q: %w", relPath, ErrTooLarge)
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return FileContent{}, fmt.Errorf("read image %q: %w", relPath, err)
		}
		mt := imageMimeType(filepath.Ext(strings.ToLower(name)))
		fc.MimeType = mt
		fc.DataURL = "data:" + mt + ";base64," + base64.StdEncoding.EncodeToString(data)
		return fc, nil
	case KindMarkdown, KindBugs, KindTasks, KindCases, KindHTML, KindText:
		if st.Size() > maxTextBytes {
			return FileContent{}, fmt.Errorf("%q: %w", relPath, ErrTooLarge)
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return FileContent{}, fmt.Errorf("read file %q: %w", relPath, err)
		}
		fc.Text = string(data)
		if kind == KindText && filepath.Ext(strings.ToLower(name)) == ".json" && isQaseJSON(data) {
			fc.Kind = KindCases
		}
		return fc, nil
	default:
		// Small unknown files without NUL bytes can still be edited as text.
		if st.Size() <= maxTextBytes {
			data, err := os.ReadFile(full)
			if err != nil {
				return FileContent{}, fmt.Errorf("read file %q: %w", relPath, err)
			}
			if !bytes.ContainsRune(data, 0) {
				fc.Kind = KindText
				fc.Text = string(data)
			}
		}
		return fc, nil
	}
}

// ResolveEntryPath validates relPath inside root and returns its absolute disk
// path for either a file or a directory.
func ResolveEntryPath(root, relPath string) (string, error) {
	full, err := resolveInside(root, relPath)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(full); err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("%q: %w", relPath, ErrNotFound)
		}
		return "", fmt.Errorf("stat %q: %w", relPath, err)
	}
	return full, nil
}

// ResolveFilePath validates relPath inside root and returns its absolute disk path.
func ResolveFilePath(root, relPath string) (string, error) {
	full, err := resolveInside(root, relPath)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("%q: %w", relPath, ErrNotFound)
		}
		return "", fmt.Errorf("stat %q: %w", relPath, err)
	}
	if st.IsDir() {
		return "", fmt.Errorf("%q is a directory: %w", relPath, ErrInvalidName)
	}
	return full, nil
}

// ReadRawText reads the raw UTF-8 text of a file safely inside root (used by
// internal parsers such as the Playwright test dashboard without exposing
// source code directly to the UI).
func ReadRawText(root, relPath string) (string, error) {
	full, err := resolveInside(root, relPath)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("%q: %w", relPath, ErrNotFound)
		}
		return "", fmt.Errorf("stat %q: %w", relPath, err)
	}
	if st.IsDir() {
		return "", fmt.Errorf("%q is a directory: %w", relPath, ErrInvalidName)
	}
	if st.Size() > maxTextBytes {
		return "", fmt.Errorf("%q: %w", relPath, ErrTooLarge)
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", fmt.Errorf("read %q: %w", relPath, err)
	}
	return string(data), nil
}

// WriteFile writes content atomically to relPath inside root.
func WriteFile(root, relPath, content string) error {
	full, err := resolveInside(root, relPath)
	if err != nil {
		return err
	}
	return writeFileAtomic(full, []byte(content), 0o644)
}

var allowedAttachmentExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".bmp": true,
}

// SaveAttachment decodes base64 image data and stores it in attachments/,
// returning the relative slash path (e.g. "attachments/paste-20261219-101500.png").
func SaveAttachment(root, fileName, dataBase64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(dataBase64)
	if err != nil {
		return "", fmt.Errorf("decode attachment: %w", ErrInvalidName)
	}
	if len(raw) > maxImageBytes {
		return "", fmt.Errorf("attachment: %w", ErrTooLarge)
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(fileName)))
	if !allowedAttachmentExts[ext] {
		ext = ".png"
	}
	base := strings.TrimSuffix(filepath.Base(strings.TrimSpace(fileName)), filepath.Ext(strings.TrimSpace(fileName)))
	base = sanitizeStem(base)
	if base == "" {
		base = "image-" + time.Now().Format("20060102-150405")
	}

	attachDir, err := resolveInside(root, "attachments")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(attachDir, 0o755); err != nil {
		return "", fmt.Errorf("create attachments dir: %w", err)
	}

	candidate := base + ext
	for i := 1; ; i++ {
		full := filepath.Join(attachDir, candidate)
		f, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if os.IsExist(err) {
			candidate = fmt.Sprintf("%s-%d%s", base, i, ext)
			continue
		}
		if err != nil {
			return "", fmt.Errorf("write attachment: %w", err)
		}
		_, writeErr := f.Write(raw)
		closeErr := f.Close()
		if writeErr != nil {
			_ = os.Remove(full)
			return "", fmt.Errorf("write attachment: %w", writeErr)
		}
		if closeErr != nil {
			_ = os.Remove(full)
			return "", fmt.Errorf("close attachment: %w", closeErr)
		}
		return "attachments/" + candidate, nil
	}
}

func imageMimeType(ext string) string {
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	default:
		if mt := mime.TypeByExtension(ext); mt != "" {
			return mt
		}
		return "application/octet-stream"
	}
}

func sanitizeStem(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-_")
}
