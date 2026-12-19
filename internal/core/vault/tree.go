package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	metaDirName  = ".bugvault"
	metaFileName = "vault.json"
)

// ErrInvalidName is returned when a vault, file, or folder name is invalid.
var ErrInvalidName = errors.New("invalid name")

// ErrNotFound is returned when a vault or entry does not exist.
var ErrNotFound = errors.New("not found")

// ErrExists is returned when creating or renaming onto an existing path.
var ErrExists = errors.New("already exists")

// ErrOutsideVault is returned when a relative path escapes the vault root.
var ErrOutsideVault = errors.New("path escapes vault root")

// Meta is persisted inside each vault at .bugvault/vault.json.
type Meta struct {
	Name       string   `json:"name"`
	Template   string   `json:"template"`
	CreatedAt  string   `json:"createdAt"`
	Sources    []Source `json:"sources,omitempty"`
	FinishedAt string   `json:"finishedAt,omitempty"`
}

// Node represents a file or folder in the in-app file tree.
type Node struct {
	Name     string `json:"name"`
	RelPath  string `json:"relPath"`
	IsDir    bool   `json:"isDir"`
	Children []Node `json:"children"`
}

var ignoredDirNames = map[string]bool{
	".git":              true,
	".bugvault":         true,
	"node_modules":      true,
	"__pycache__":       true,
	".venv":             true,
	"test-results":      true,
	"playwright-report": true,
	"dist":              true,
	"build":             true,
	"target":            true,
}

// CreateVault creates a new project vault folder inside parentDir using the
// given templateID, writes .bugvault/vault.json (including any linked source
// directories), and returns its Entry.
func CreateVault(parentDir, name, templateID string, sources ...Source) (Entry, error) {
	trimmedName := strings.TrimSpace(name)
	if err := validateEntryName(trimmedName); err != nil {
		return Entry{}, fmt.Errorf("vault name: %w", err)
	}
	tpl, ok := findTemplate(templateID)
	if !ok {
		return Entry{}, fmt.Errorf("unknown template %q: %w", templateID, ErrInvalidName)
	}
	parent := strings.TrimSpace(parentDir)
	if parent == "" {
		return Entry{}, fmt.Errorf("parent directory required: %w", ErrInvalidName)
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Entry{}, fmt.Errorf("create parent dir: %w", err)
	}

	vaultPath := filepath.Join(filepath.Clean(parent), trimmedName)
	if _, err := os.Stat(vaultPath); err == nil {
		return Entry{}, fmt.Errorf("vault folder %q: %w", trimmedName, ErrExists)
	}
	if err := os.MkdirAll(vaultPath, 0o755); err != nil {
		return Entry{}, fmt.Errorf("create vault dir: %w", err)
	}

	if err := applyTemplate(vaultPath, trimmedName, tpl); err != nil {
		return Entry{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if err := writeMeta(vaultPath, Meta{
		Name:      trimmedName,
		Template:  tpl.ID,
		CreatedAt: now,
		Sources:   NormalizeSources(sources),
	}); err != nil {
		return Entry{}, err
	}

	return Entry{
		Name:       trimmedName,
		Path:       vaultPath,
		Template:   tpl.ID,
		LastOpened: now,
	}, nil
}

// OpenVault validates dir is an existing directory and returns its Entry.
// If .bugvault/vault.json is missing, the folder basename is used as the name.
func OpenVault(dir string) (Entry, error) {
	cleaned := filepath.Clean(strings.TrimSpace(dir))
	if cleaned == "" || cleaned == "." {
		return Entry{}, fmt.Errorf("vault path required: %w", ErrInvalidName)
	}
	st, err := os.Stat(cleaned)
	if err != nil {
		if os.IsNotExist(err) {
			return Entry{}, fmt.Errorf("vault %q: %w", cleaned, ErrNotFound)
		}
		return Entry{}, fmt.Errorf("stat vault: %w", err)
	}
	if !st.IsDir() {
		return Entry{}, fmt.Errorf("vault path is not a directory: %w", ErrInvalidName)
	}

	name := filepath.Base(cleaned)
	tpl := "existing"
	if m, err := readMeta(cleaned); err == nil {
		if m.Name != "" {
			name = m.Name
		}
		if m.Template != "" {
			tpl = m.Template
		}
	}

	return Entry{
		Name:       name,
		Path:       cleaned,
		Template:   tpl,
		LastOpened: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// BuildTree scans the vault directory and returns a sorted tree of Nodes.
// Folders appear before files, sorted case-insensitively.
func BuildTree(root string) ([]Node, error) {
	cleaned := filepath.Clean(root)
	st, err := os.Stat(cleaned)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("vault %q: %w", cleaned, ErrNotFound)
		}
		return nil, fmt.Errorf("stat vault: %w", err)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("vault path is not a directory: %w", ErrInvalidName)
	}
	return readDirNodes(cleaned, "")
}

func readDirNodes(root, relDir string) ([]Node, error) {
	return readDirNodesDepth(root, relDir, "", 0, -1)
}

func readDirNodesDepth(root, relDir, relPrefix string, depth, maxDepth int) ([]Node, error) {
	absDir := root
	if relDir != "" {
		absDir = filepath.Join(root, filepath.FromSlash(relDir))
	}
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, fmt.Errorf("read dir %q: %w", relDir, err)
	}

	nodes := make([]Node, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() && ignoredDirNames[name] {
			continue
		}
		rel := name
		if relDir != "" {
			rel = relDir + "/" + name
		}
		displayRel := rel
		if relPrefix != "" {
			displayRel = relPrefix + "/" + rel
		}
		n := Node{
			Name:     name,
			RelPath:  displayRel,
			IsDir:    e.IsDir(),
			Children: []Node{},
		}
		if e.IsDir() && (maxDepth < 0 || depth+1 < maxDepth) {
			children, err := readDirNodesDepth(root, rel, relPrefix, depth+1, maxDepth)
			if err != nil {
				return nil, err
			}
			n.Children = children
		}
		nodes = append(nodes, n)
	}

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].IsDir != nodes[j].IsDir {
			return nodes[i].IsDir
		}
		return strings.ToLower(nodes[i].Name) < strings.ToLower(nodes[j].Name)
	})
	return nodes, nil
}

// CreateFile creates an empty file at relPath inside root.
func CreateFile(root, relPath string) error {
	target, err := resolveInside(root, relPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("%q: %w", relPath, ErrExists)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create file %q: %w", relPath, err)
	}
	return f.Close()
}

// CreateDir creates a directory at relPath inside root.
func CreateDir(root, relPath string) error {
	target, err := resolveInside(root, relPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("%q: %w", relPath, ErrExists)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("create folder %q: %w", relPath, err)
	}
	return nil
}

// Rename renames an existing file or folder to newName within the same parent
// directory and returns the new relative slash path.
func Rename(root, oldRel, newName string) (string, error) {
	src, err := resolveInside(root, oldRel)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(src); err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("%q: %w", oldRel, ErrNotFound)
		}
		return "", fmt.Errorf("stat %q: %w", oldRel, err)
	}
	trimmed := strings.TrimSpace(newName)
	if err := validateEntryName(trimmed); err != nil {
		return "", fmt.Errorf("new name: %w", err)
	}

	parentRel := filepath.ToSlash(filepath.Dir(filepath.FromSlash(oldRel)))
	newRel := trimmed
	if parentRel != "." && parentRel != "" {
		newRel = parentRel + "/" + trimmed
	}
	dst, err := resolveInside(root, newRel)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(src, dst) && src == dst {
		return newRel, nil
	}
	if !strings.EqualFold(src, dst) {
		if _, err := os.Stat(dst); err == nil {
			return "", fmt.Errorf("%q: %w", newRel, ErrExists)
		}
	}
	if err := os.Rename(src, dst); err != nil {
		return "", fmt.Errorf("rename %q -> %q: %w", oldRel, newRel, err)
	}
	return newRel, nil
}

// Delete removes a file or folder inside root.
func Delete(root, relPath string) error {
	target, err := resolveInside(root, relPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(target); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%q: %w", relPath, ErrNotFound)
		}
		return fmt.Errorf("stat %q: %w", relPath, err)
	}
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("delete %q: %w", relPath, err)
	}
	return nil
}

func resolveInside(root, relPath string) (string, error) {
	cleanedRoot := filepath.Clean(root)
	trimmed := strings.TrimSpace(strings.ReplaceAll(relPath, "\\", "/"))
	trimmed = strings.TrimPrefix(trimmed, "/")
	if trimmed == "" || trimmed == "." {
		return "", fmt.Errorf("empty path: %w", ErrInvalidName)
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." {
			return "", fmt.Errorf("%q: %w", relPath, ErrOutsideVault)
		}
		if err := validateEntryName(seg); err != nil {
			return "", fmt.Errorf("segment %q: %w", seg, err)
		}
	}
	full := filepath.Join(cleanedRoot, filepath.FromSlash(trimmed))
	rel, err := filepath.Rel(cleanedRoot, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%q: %w", relPath, ErrOutsideVault)
	}
	return full, nil
}

func validateEntryName(name string) error {
	if name == "" || name == "." || name == ".." {
		return ErrInvalidName
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return ErrInvalidName
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return ErrInvalidName
	}
	return nil
}

func writeMeta(vaultPath string, m Meta) error {
	dir := filepath.Join(vaultPath, metaDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create metadata dir: %w", err)
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal metadata: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, metaFileName), b, 0o644); err != nil {
		return fmt.Errorf("write metadata: %w", err)
	}
	return nil
}

func readMeta(vaultPath string) (Meta, error) {
	b, err := os.ReadFile(filepath.Join(vaultPath, metaDirName, metaFileName))
	if err != nil {
		return Meta{}, err
	}
	var m Meta
	if err := json.Unmarshal(b, &m); err != nil {
		return Meta{}, err
	}
	return m, nil
}
