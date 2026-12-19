package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SourcePrefix marks virtual RelPath entries belonging to a linked external
// source directory (format: "@src/<id>" or "@src/<id>/<subpath>").
const SourcePrefix = "@src/"

const maxSourceDepth = 5

// Source is an external directory or file linked into a project vault's file tree.
type Source struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// SourceNode pairs a Source with its scanned directory children (or marks a single linked file).
type SourceNode struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	IsDir    bool   `json:"isDir"`
	Missing  bool   `json:"missing"`
	Children []Node `json:"children"`
}

// ReadSources returns the linked sources stored in <vaultPath>/.bugvault/vault.json.
func ReadSources(vaultPath string) []Source {
	m, err := readMeta(vaultPath)
	if err != nil || m.Sources == nil {
		return []Source{}
	}
	return m.Sources
}

// NormalizeSources validates and assigns unique IDs and default names to sources.
func NormalizeSources(inputs []Source) []Source {
	out := make([]Source, 0, len(inputs))
	seenID := map[string]bool{}
	seenPath := map[string]bool{}

	for _, in := range inputs {
		cleaned := filepath.Clean(strings.TrimSpace(in.Path))
		if cleaned == "" || cleaned == "." {
			continue
		}
		key := cleanPathKey(cleaned)
		if seenPath[key] {
			continue
		}
		seenPath[key] = true

		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = filepath.Base(cleaned)
		}
		id := sanitizeStem(in.ID)
		if id == "" || seenID[id] {
			baseID := sanitizeStem(name)
			if baseID == "" {
				baseID = "source"
			}
			id = baseID
			for i := 2; seenID[id]; i++ {
				id = fmt.Sprintf("%s-%d", baseID, i)
			}
		}
		seenID[id] = true
		out = append(out, Source{ID: id, Name: name, Path: cleaned})
	}
	return out
}

// AddSource appends an external directory or file to the vault's .bugvault/vault.json.
func AddSource(vaultPath, targetPath, displayName string) ([]Source, error) {
	cleaned := filepath.Clean(strings.TrimSpace(targetPath))
	if cleaned == "" || cleaned == "." {
		return nil, fmt.Errorf("source path required: %w", ErrInvalidName)
	}
	st, err := os.Stat(cleaned)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("source %q: %w", cleaned, ErrNotFound)
		}
		return nil, fmt.Errorf("stat source: %w", err)
	}
	if !st.Mode().IsDir() && !st.Mode().IsRegular() {
		return nil, fmt.Errorf("source path must be a directory or regular file: %w", ErrInvalidName)
	}

	m, err := readMeta(vaultPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read vault metadata: %w", err)
		}
		m = Meta{Name: filepath.Base(vaultPath), Template: "existing"}
	}
	next := append(m.Sources, Source{Name: displayName, Path: cleaned})
	m.Sources = NormalizeSources(next)
	if err := writeMeta(vaultPath, m); err != nil {
		return nil, err
	}
	return m.Sources, nil
}

// RemoveSource removes a linked source by ID from .bugvault/vault.json without
// deleting any files on disk.
func RemoveSource(vaultPath, id string) ([]Source, error) {
	m, err := readMeta(vaultPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Source{}, nil
		}
		return nil, fmt.Errorf("read vault metadata: %w", err)
	}
	next := make([]Source, 0, len(m.Sources))
	for _, s := range m.Sources {
		if s.ID != id {
			next = append(next, s)
		}
	}
	m.Sources = next
	if err := writeMeta(vaultPath, m); err != nil {
		return nil, err
	}
	return m.Sources, nil
}

// BuildSourceTrees scans every linked source up to maxSourceDepth and marks
// any missing directories gracefully instead of failing the whole vault load.
func BuildSourceTrees(sources []Source) []SourceNode {
	out := make([]SourceNode, 0, len(sources))
	for _, s := range sources {
		sn := SourceNode{
			ID:       s.ID,
			Name:     s.Name,
			Path:     s.Path,
			Children: []Node{},
		}
		st, err := os.Stat(s.Path)
		if err != nil {
			sn.Missing = true
			out = append(out, sn)
			continue
		}
		if !st.Mode().IsDir() && !st.Mode().IsRegular() {
			sn.Missing = true
			out = append(out, sn)
			continue
		}
		if !st.IsDir() {
			sn.IsDir = false
			out = append(out, sn)
			continue
		}
		sn.IsDir = true
		children, err := readDirNodesDepth(s.Path, "", SourcePrefix+s.ID, 0, maxSourceDepth)
		if err != nil {
			sn.Missing = true
			out = append(out, sn)
			continue
		}
		sn.Children = children
		out = append(out, sn)
	}
	return out
}

// ResolveTarget maps a normal vault relPath OR a virtual source path
// ("@src/<id>/...") to its real root directory and relative path inside it.
func ResolveTarget(vaultRoot, relPath string) (baseDir, innerRel string, err error) {
	normalized := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	if !strings.HasPrefix(normalized, SourcePrefix) {
		return vaultRoot, normalized, nil
	}
	rest := strings.TrimPrefix(normalized, SourcePrefix)
	id, sub, hasSub := strings.Cut(rest, "/")
	if id == "" {
		return "", "", fmt.Errorf("missing source id: %w", ErrInvalidName)
	}
	for _, s := range ReadSources(vaultRoot) {
		if s.ID == id {
			st, err := os.Stat(s.Path)
			if err != nil {
				if os.IsNotExist(err) {
					return "", "", fmt.Errorf("source %q: %w", id, ErrNotFound)
				}
				return "", "", fmt.Errorf("stat source %q: %w", id, err)
			}
			if !st.IsDir() {
				if hasSub && sub != "" {
					return "", "", fmt.Errorf("subpath not allowed on file source %q: %w", id, ErrInvalidName)
				}
				target := s.Path
				if resolved, evalErr := filepath.EvalSymlinks(s.Path); evalErr == nil {
					target = resolved
				}
				return filepath.Dir(target), filepath.Base(target), nil
			}
			if !hasSub || sub == "" {
				return s.Path, "", nil
			}
			return s.Path, sub, nil
		}
	}
	return "", "", fmt.Errorf("source %q: %w", id, ErrNotFound)
}
