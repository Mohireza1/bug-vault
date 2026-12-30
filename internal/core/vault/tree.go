package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	Name                string   `json:"name"`
	Template            string   `json:"template"`
	ProtocolID          string   `json:"protocolId,omitempty"`
	RequireZeroOpenBugs *bool    `json:"requireZeroOpenBugs,omitempty"`
	CreatedAt           string   `json:"createdAt"`
	Sources             []Source `json:"sources,omitempty"`
	FinishedAt          string   `json:"finishedAt,omitempty"`
}

// Node represents a file or folder in the in-app file tree.
type Node struct {
	Name      string `json:"name"`
	RelPath   string `json:"relPath"`
	IsDir     bool   `json:"isDir"`
	OpenCount int    `json:"openCount,omitempty"`
	Children  []Node `json:"children"`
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
	if err := os.Mkdir(vaultPath, 0o755); err != nil {
		if os.IsExist(err) {
			return Entry{}, fmt.Errorf("vault folder %q: %w", trimmedName, ErrExists)
		}
		return Entry{}, fmt.Errorf("create vault dir: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(vaultPath)
		}
	}()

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
	cleanup = false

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
		} else if !e.IsDir() {
			lowerName := strings.ToLower(name)
			if strings.HasSuffix(lowerName, ".bugs.md") || strings.HasSuffix(lowerName, ".tasks.md") {
				filePath := filepath.Join(absDir, name)
				if data, readErr := os.ReadFile(filePath); readErr == nil {
					if strings.HasSuffix(lowerName, ".bugs.md") {
						open, _ := countBugLines(string(data))
						n.OpenCount = open
					} else {
						n.OpenCount = countTopLevelOpenTasks(string(data))
					}
				}
			}
		}
		nodes = append(nodes, n)
	}

	type sortKey struct {
		node  Node
		lower string
	}
	keys := make([]sortKey, len(nodes))
	for i, n := range nodes {
		keys[i] = sortKey{node: n, lower: strings.ToLower(n.Name)}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].node.IsDir != keys[j].node.IsDir {
			return keys[i].node.IsDir
		}
		return keys[i].lower < keys[j].lower
	})
	for i, k := range keys {
		nodes[i] = k.node
	}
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
	srcInfo, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("%q: %w", oldRel, ErrNotFound)
		}
		return "", fmt.Errorf("stat %q: %w", oldRel, err)
	}
	trimmed := strings.TrimSpace(newName)
	if err := validateEntryName(trimmed); err != nil {
		return "", fmt.Errorf("new name: %w", err)
	}

	normalizedOld := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(oldRel), "\\", "/"), "/")
	parentRel := filepath.ToSlash(filepath.Dir(filepath.FromSlash(normalizedOld)))
	newRel := trimmed
	if parentRel != "." && parentRel != "" {
		newRel = parentRel + "/" + trimmed
	}
	dst, err := resolveInside(root, newRel)
	if err != nil {
		return "", err
	}
	if src == dst {
		return newRel, nil
	}
	if dstInfo, err := os.Stat(dst); err == nil {
		if !os.SameFile(srcInfo, dstInfo) {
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

// Copy copies a file or folder inside root into destDirRel (empty string means
// the vault root). On name conflict, it appends " copy", " copy 2", etc. and
// returns the new vault-relative slash path.
func Copy(root, srcRel, destDirRel string) (string, error) {
	src, err := resolveInside(root, srcRel)
	if err != nil {
		return "", err
	}
	srcInfo, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("%q: %w", srcRel, ErrNotFound)
		}
		return "", fmt.Errorf("stat %q: %w", srcRel, err)
	}

	destDir, destDirNorm, err := resolveDestDir(root, destDirRel)
	if err != nil {
		return "", err
	}
	srcNorm := normalizeRel(srcRel)
	if srcInfo.IsDir() && (destDirNorm == srcNorm || strings.HasPrefix(destDirNorm, srcNorm+"/")) {
		return "", fmt.Errorf("cannot copy %q into itself", srcRel)
	}

	baseName := filepath.Base(src)
	newName := uniqueCopyName(destDir, baseName, srcInfo.IsDir())
	newRel := newName
	if destDirNorm != "" {
		newRel = destDirNorm + "/" + newName
	}
	dst, err := resolveInside(root, newRel)
	if err != nil {
		return "", err
	}

	if srcInfo.IsDir() {
		if err := copyDirRecursive(src, dst); err != nil {
			return "", fmt.Errorf("copy folder %q -> %q: %w", srcRel, newRel, err)
		}
	} else {
		if err := copyFile(src, dst, srcInfo.Mode().Perm()); err != nil {
			return "", fmt.Errorf("copy file %q -> %q: %w", srcRel, newRel, err)
		}
	}
	return newRel, nil
}

// Move moves a file or folder inside root into destDirRel (empty string means
// the vault root) and returns the new vault-relative slash path.
func Move(root, srcRel, destDirRel string) (string, error) {
	src, err := resolveInside(root, srcRel)
	if err != nil {
		return "", err
	}
	srcInfo, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("%q: %w", srcRel, ErrNotFound)
		}
		return "", fmt.Errorf("stat %q: %w", srcRel, err)
	}

	_, destDirNorm, err := resolveDestDir(root, destDirRel)
	if err != nil {
		return "", err
	}
	srcNorm := normalizeRel(srcRel)
	if srcInfo.IsDir() && (destDirNorm == srcNorm || strings.HasPrefix(destDirNorm, srcNorm+"/")) {
		return "", fmt.Errorf("cannot move %q into itself", srcRel)
	}

	baseName := filepath.Base(src)
	newRel := baseName
	if destDirNorm != "" {
		newRel = destDirNorm + "/" + baseName
	}
	dst, err := resolveInside(root, newRel)
	if err != nil {
		return "", err
	}
	if src == dst {
		return newRel, nil
	}
	if dstInfo, err := os.Stat(dst); err == nil {
		if !os.SameFile(srcInfo, dstInfo) {
			return "", fmt.Errorf("%q: %w", newRel, ErrExists)
		}
	}
	if err := os.Rename(src, dst); err != nil {
		return "", fmt.Errorf("move %q -> %q: %w", srcRel, newRel, err)
	}
	return newRel, nil
}

// AddToGitignore appends relPath (with a trailing "/" for directories) to the
// vault's root .gitignore if it is not already listed. It returns true if a
// new entry was added, or false if it was already present.
func AddToGitignore(root, relPath string) (bool, error) {
	target, err := resolveInside(root, relPath)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return false, fmt.Errorf("%q: %w", relPath, ErrNotFound)
		}
		return false, fmt.Errorf("stat %q: %w", relPath, err)
	}
	entry := normalizeRel(relPath)
	if info.IsDir() {
		entry += "/"
	}

	gitignorePath := filepath.Join(filepath.Clean(root), ".gitignore")
	existing, err := os.ReadFile(gitignorePath)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("read .gitignore: %w", err)
	}

	text := strings.ReplaceAll(string(existing), "\r\n", "\n")
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == entry || trimmed == "/"+entry {
			return false, nil
		}
	}

	var b strings.Builder
	b.Write(existing)
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		b.WriteByte('\n')
	}
	b.WriteString(entry)
	b.WriteByte('\n')

	if err := writeFileAtomic(gitignorePath, []byte(b.String()), 0o644); err != nil {
		return false, fmt.Errorf("write .gitignore: %w", err)
	}
	return true, nil
}

func normalizeRel(relPath string) string {
	return strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
}

func resolveDestDir(root, destDirRel string) (string, string, error) {
	norm := normalizeRel(destDirRel)
	if norm == "" || norm == "." {
		return filepath.Clean(root), "", nil
	}
	full, err := resolveInside(root, norm)
	if err != nil {
		return "", "", err
	}
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", fmt.Errorf("%q: %w", destDirRel, ErrNotFound)
		}
		return "", "", fmt.Errorf("stat %q: %w", destDirRel, err)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("%q is not a folder", destDirRel)
	}
	return full, norm, nil
}

func uniqueCopyName(destDir, baseName string, isDir bool) string {
	if _, err := os.Stat(filepath.Join(destDir, baseName)); os.IsNotExist(err) {
		return baseName
	}
	stem := baseName
	ext := ""
	if !isDir {
		if dot := strings.LastIndexByte(baseName, '.'); dot > 0 {
			stem = baseName[:dot]
			ext = baseName[dot:]
		}
	}
	candidate := stem + " copy" + ext
	if _, err := os.Stat(filepath.Join(destDir, candidate)); os.IsNotExist(err) {
		return candidate
	}
	for i := 2; i < 10000; i++ {
		candidate = fmt.Sprintf("%s copy %d%s", stem, i, ext)
		if _, err := os.Stat(filepath.Join(destDir, candidate)); os.IsNotExist(err) {
			return candidate
		}
	}
	return fmt.Sprintf("%s copy %d%s", stem, time.Now().UnixNano(), ext)
}

func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	if perm == 0 {
		perm = 0o644
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

func copyDirRecursive(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if entry.IsDir() {
			if err := copyDirRecursive(srcPath, dstPath); err != nil {
				return err
			}
			continue
		}
		fi, err := entry.Info()
		if err != nil {
			return err
		}
		if err := copyFile(srcPath, dstPath, fi.Mode().Perm()); err != nil {
			return err
		}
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
	segments := strings.Split(trimmed, "/")
	if strings.EqualFold(segments[0], metaDirName) {
		return "", fmt.Errorf("%q: %w", relPath, ErrOutsideVault)
	}
	for _, seg := range segments {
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

	// Verify symlinks do not escape root by resolving the deepest existing ancestor.
	realRoot, rootErr := filepath.EvalSymlinks(cleanedRoot)
	if rootErr != nil {
		return full, nil
	}
	if err := checkSymlinkContainment(realRoot, full, relPath); err != nil {
		return "", err
	}
	return full, nil
}

func checkSymlinkContainment(realRoot, target, rawRel string) error {
	probe := target
	for {
		resolved, err := filepath.EvalSymlinks(probe)
		if err == nil {
			rel, relErr := filepath.Rel(realRoot, resolved)
			if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return fmt.Errorf("%q: %w", rawRel, ErrOutsideVault)
			}
			return nil
		}
		if !os.IsNotExist(err) {
			return fmt.Errorf("%q: %w", rawRel, ErrOutsideVault)
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return nil
		}
		probe = parent
	}
}

var reservedWinNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func validateEntryName(name string) error {
	if name == "" || name == "." || name == ".." {
		return ErrInvalidName
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return ErrInvalidName
	}
	for _, r := range name {
		if r < 0x20 {
			return ErrInvalidName
		}
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return ErrInvalidName
	}
	stem := name
	if dot := strings.IndexByte(stem, '.'); dot > 0 {
		stem = stem[:dot]
	}
	if reservedWinNames[strings.ToUpper(stem)] {
		return ErrInvalidName
	}
	return nil
}

func writeMeta(vaultPath string, m Meta) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal metadata: %w", err)
	}
	return writeFileAtomic(filepath.Join(vaultPath, metaDirName, metaFileName), b, 0o644)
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
