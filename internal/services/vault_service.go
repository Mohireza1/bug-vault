package services

import (
	"encoding/base64"
	"errors"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/tests"
	"bug-vault/internal/core/vault"
	"bug-vault/internal/platform"
)

// DirPicker prompts the user to choose a directory and returns "" if cancelled.
type DirPicker func(title, startDir string) (string, error)

// SaveFilePicker prompts the user to choose a destination file path and returns "" if cancelled.
type SaveFilePicker func(title, startDir, defaultName string) (string, error)

// VaultState is the snapshot returned to the UI whenever vaults change.
type VaultState struct {
	ActivePath    string             `json:"activePath"`
	DefaultParent string             `json:"defaultParent"`
	Vaults        []vault.Entry      `json:"vaults"`
	Templates     []vault.Template   `json:"templates"`
	Protocols     []vault.Protocol   `json:"protocols"`
	Tree          []vault.Node       `json:"tree"`
	Sources       []vault.SourceNode `json:"sources"`
}

// FileChangedEvent is emitted asynchronously when a watched open file is
// modified or deleted externally.
type FileChangedEvent struct {
	RelPath string `json:"relPath"`
	Deleted bool   `json:"deleted"`
}

// VaultService exposes vault switching, creation, and in-app file tree actions.
type VaultService struct {
	mu             sync.Mutex
	watchMu        sync.Mutex
	watchSeq       uint64
	treeSyncSeq    uint64
	dataDir        string
	pickDir        DirPicker
	pickFile       DirPicker
	saveFile       SaveFilePicker
	watcher        *vault.FileWatcher
	onEntryRenamed func(vaultPath, oldRel, newRel string)
}

// SetOnEntryRenamed registers a callback invoked after a vault file or folder
// is renamed or moved inside the active vault. Kept as a package-level helper
// so Wails does not expose it as an RPC method.
func SetOnEntryRenamed(s *VaultService, fn func(vaultPath, oldRel, newRel string)) {
	s.mu.Lock()
	s.onEntryRenamed = fn
	s.mu.Unlock()
}

func (s *VaultService) notifyEntryRenamed(active, oldRel, newRel string) {
	if s.onEntryRenamed != nil && oldRel != newRel {
		s.onEntryRenamed(active, oldRel, newRel)
	}
}

// TreeSnapshot is the lightweight payload returned when refreshing only the
// active vault file tree and linked sources (skipping protocols & templates).
type TreeSnapshot struct {
	ActivePath string             `json:"activePath"`
	Tree       []vault.Node       `json:"tree"`
	Sources    []vault.SourceNode `json:"sources"`
}

// AttachFileWatcher begins monitoring open files and the active vault/source
// directories using fsnotify, emitting "vault:file-changed" and
// "vault:tree-changed" events via emit. It returns a stop function to call on
// shutdown. Kept as a package-level function so Wails does not expose it as an
// RPC method.
func AttachFileWatcher(s *VaultService, emit func(name string, data any)) (func(), error) {
	w, err := vault.NewFileWatcher(
		func(relPath string, deleted bool) {
			if emit != nil {
				emit("vault:file-changed", FileChangedEvent{RelPath: relPath, Deleted: deleted})
			}
		},
		func() {
			if emit != nil {
				emit("vault:tree-changed", nil)
			}
		},
	)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	old := s.watcher
	s.watcher = w
	active := vault.LoadRegistry(s.dataDir).ActivePath
	s.mu.Unlock()
	if old != nil {
		old.Stop()
	}

	w.SetTreeRoots(treeWatchRoots(active))

	return func() {
		s.mu.Lock()
		cur := s.watcher
		if cur == w {
			s.watcher = nil
		}
		s.mu.Unlock()
		w.Stop()
	}, nil
}

func treeWatchRoots(activePath string) []string {
	if activePath == "" {
		return nil
	}
	roots := []string{activePath}
	for _, src := range vault.ReadSources(activePath) {
		if src.Path == "" {
			continue
		}
		if info, err := os.Stat(src.Path); err == nil && info.IsDir() {
			roots = append(roots, src.Path)
		}
	}
	return roots
}

func (s *VaultService) syncTreeRootsLocked(activePath string) {
	w := s.watcher
	if w == nil {
		return
	}
	s.watchSeq++
	s.treeSyncSeq++
	seq := s.treeSyncSeq
	// Run disk walk + fsnotify registration asynchronously outside s.mu so
	// other VaultService RPCs are never blocked.
	go func() {
		roots := treeWatchRoots(activePath)
		s.watchMu.Lock()
		defer s.watchMu.Unlock()
		s.mu.Lock()
		stale := seq != s.treeSyncSeq || s.watcher != w
		s.mu.Unlock()
		if stale {
			return
		}
		w.SetTargets(nil)
		w.SetTreeRoots(roots)
	}()
}

// TreeAndSources returns only the active vault file tree and linked sources.
func (s *VaultService) TreeAndSources() (TreeSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	reg := vault.LoadRegistry(s.dataDir)
	if reg.ActivePath == "" {
		return TreeSnapshot{
			ActivePath: "",
			Tree:       []vault.Node{},
			Sources:    []vault.SourceNode{},
		}, nil
	}
	tree, err := vault.BuildTree(reg.ActivePath)
	if err != nil {
		return TreeSnapshot{}, mapVaultError(err)
	}
	sources := vault.BuildSourceTrees(vault.ReadSources(reg.ActivePath))
	return TreeSnapshot{
		ActivePath: reg.ActivePath,
		Tree:       tree,
		Sources:    sources,
	}, nil
}

// WatchFiles updates the set of currently open files monitored for external changes.
func (s *VaultService) WatchFiles(relPaths []string) error {
	s.mu.Lock()
	w := s.watcher
	if w == nil {
		s.mu.Unlock()
		return nil
	}
	s.watchSeq++
	seq := s.watchSeq
	reg := vault.LoadRegistry(s.dataDir)
	active := reg.ActivePath
	s.mu.Unlock()

	var targets []vault.FileWatchTarget
	if active != "" && len(relPaths) > 0 {
		targets = make([]vault.FileWatchTarget, 0, len(relPaths))
		for _, rel := range relPaths {
			if rel == "" {
				continue
			}
			base, inner, err := vault.ResolveTarget(active, rel)
			if err != nil {
				continue
			}
			full, err := vault.ResolveFilePath(base, inner)
			if err != nil {
				continue
			}
			targets = append(targets, vault.FileWatchTarget{RelPath: rel, FullPath: full})
		}
	}

	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	s.mu.Lock()
	stale := seq != s.watchSeq || s.watcher != w
	s.mu.Unlock()
	if stale {
		return nil
	}
	if len(targets) == 0 {
		w.Clear()
	} else {
		w.SetTargets(targets)
	}
	return nil
}

// NewVaultService creates a VaultService persisting its registry in dataDir.
func NewVaultService(dataDir string, pickDir DirPicker) *VaultService {
	return &VaultService{
		dataDir: dataDir,
		pickDir: pickDir,
	}
}

// NewVaultServiceWithPickers creates a VaultService with both folder and file pickers.
func NewVaultServiceWithPickers(dataDir string, pickDir, pickFile DirPicker) *VaultService {
	return &VaultService{
		dataDir:  dataDir,
		pickDir:  pickDir,
		pickFile: pickFile,
	}
}

// State returns the recent vaults, templates, active vault, and its file tree.
func (s *VaultService) State() (VaultState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot(vault.LoadRegistry(s.dataDir)), nil
}

// PickFolder opens a native folder picker for selecting a parent directory or
// an existing vault folder. Returns "" if the user cancelled.
func (s *VaultService) PickFolder(title, startDir string) (string, error) {
	if s.pickDir == nil {
		return "", apperr.New(apperr.KindInternal, "folder picker is not configured")
	}
	dir, err := s.pickDir(title, startDir)
	if err != nil {
		return "", apperr.Wrap(err)
	}
	return dir, nil
}

// SetSaveFilePicker configures the native save-file dialog used by ExportMarkdownFile.
// Package-level function so Wails does not try to bind the Go callback type.
func SetSaveFilePicker(s *VaultService, fn SaveFilePicker) {
	s.mu.Lock()
	s.saveFile = fn
	s.mu.Unlock()
}

// ExportMarkdownFile prompts the user to pick a destination and writes content as a .md file.
// Returns "" with nil error if the user cancels the dialog.
func (s *VaultService) ExportMarkdownFile(suggestedName, content string) (string, error) {
	s.mu.Lock()
	picker := s.saveFile
	s.mu.Unlock()
	if picker == nil {
		return "", apperr.New(apperr.KindInternal, "save file dialog is not configured")
	}
	base := filepath.Base(strings.TrimSpace(suggestedName))
	if base == "" || base == "." || base == string(filepath.Separator) {
		base = "open-bugs.md"
	}
	if !strings.HasSuffix(strings.ToLower(base), ".md") {
		base += ".md"
	}
	startDir := vault.LoadRegistry(s.dataDir).ActivePath
	target, err := picker("Export open bugs to Markdown", startDir, base)
	if err != nil {
		return "", apperr.New(apperr.KindInternal, "open save dialog: "+err.Error())
	}
	if strings.TrimSpace(target) == "" {
		return "", nil
	}
	if filepath.Ext(target) == "" {
		target += ".md"
	}
	if activePath := startDir; activePath != "" {
		content = embedBugAttachments(activePath, content)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", apperr.Wrap(err)
	}
	if err := platform.WriteFileAtomic(target, []byte(content), 0o644); err != nil {
		return "", apperr.Wrap(err)
	}
	return target, nil
}

const maxEmbeddedAttachmentBytes = 20 << 20 // 20 MB per attachment

var bugAttachmentsTagRe = regexp.MustCompile(`\s*\[attachments::\s*([^\]]*)\]`)

func decodeAttachmentPath(p string) string {
	p = strings.ReplaceAll(p, "%5D", "]")
	p = strings.ReplaceAll(p, "%2C", ",")
	p = strings.ReplaceAll(p, "%25", "%")
	return p
}

// embedBugAttachments rewrites `[attachments:: ...]` tags inside Markdown bug lines
// into indented self-contained Base64 image embeds (`![name](data:image/...;base64,...)`).
// Non-image, oversized, missing, or out-of-vault paths are kept as fallback tags.
func embedBugAttachments(vaultPath, content string) string {
	if !strings.Contains(content, "[attachments::") {
		return content
	}
	cleanVault := filepath.Clean(vaultPath)
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))

	for _, line := range lines {
		match := bugAttachmentsTagRe.FindStringSubmatchIndex(line)
		if match == nil {
			out = append(out, line)
			continue
		}
		rawList := line[match[2]:match[3]]
		parts := strings.Split(rawList, ",")
		var embeds []string
		var fallback []string

		for _, raw := range parts {
			encoded := strings.TrimSpace(raw)
			if encoded == "" {
				continue
			}
			rel := decodeAttachmentPath(encoded)
			dataURI, ok := encodeVaultImageAsDataURI(cleanVault, rel)
			if !ok {
				fallback = append(fallback, encoded)
				continue
			}
			alt := strings.NewReplacer("[", "(", "]", ")").Replace(filepath.Base(rel))
			embeds = append(embeds, "  !["+alt+"]("+dataURI+")")
		}

		cleaned := line[:match[0]] + line[match[1]:]
		if len(fallback) > 0 {
			cleaned += " [attachments:: " + strings.Join(fallback, ", ") + "]"
		}
		out = append(out, cleaned)
		out = append(out, embeds...)
	}

	return strings.Join(out, "\n")
}

func encodeVaultImageAsDataURI(cleanVault, rel string) (string, bool) {
	if rel == "" || filepath.IsAbs(rel) {
		return "", false
	}
	abs, err := vault.ResolveFilePath(cleanVault, rel)
	if err != nil {
		return "", false
	}
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxEmbeddedAttachmentBytes {
		return "", false
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", false
	}
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(abs)))
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	if semi := strings.IndexByte(mimeType, ';'); semi >= 0 {
		mimeType = strings.TrimSpace(mimeType[:semi])
	}
	if !strings.HasPrefix(mimeType, "image/") {
		return "", false
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), true
}

// PickFile opens a native file picker for linking a single source file.
// Returns "" if the user cancelled.
func (s *VaultService) PickFile(title, startDir string) (string, error) {
	if s.pickFile == nil {
		return "", apperr.New(apperr.KindInternal, "file picker is not configured")
	}
	file, err := s.pickFile(title, startDir)
	if err != nil {
		return "", apperr.Wrap(err)
	}
	return file, nil
}

// CreateVault creates a new project vault from a template and protocol (with
// optional linked source directories), remembers its parent directory for next
// time, activates it, and returns the updated state.
func (s *VaultService) CreateVault(parentDir, name, templateID, protocolID string, sources []vault.Source) (VaultState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var selectedProto *vault.Protocol
	if protocolID != "" {
		proto, ok := vault.FindProtocol(s.dataDir, protocolID)
		if !ok {
			return VaultState{}, apperr.New(apperr.KindNotFound, "protocol not found: "+protocolID)
		}
		selectedProto = &proto
	}

	entry, err := vault.CreateVault(parentDir, name, templateID, sources...)
	if err != nil {
		return VaultState{}, mapVaultError(err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(entry.Path)
		}
	}()

	if selectedProto != nil {
		if err := vault.ApplyProtocolMeta(entry.Path, selectedProto.ID, selectedProto.RequireZeroOpenBugs); err != nil {
			return VaultState{}, mapVaultError(err)
		}
		if _, err := vault.SaveStandards(entry.Path, selectedProto.Standards); err != nil {
			return VaultState{}, mapVaultError(err)
		}
	} else {
		if _, err := vault.SaveStandards(entry.Path, []vault.StandardItem{}); err != nil {
			return VaultState{}, mapVaultError(err)
		}
	}

	reg := vault.LoadRegistry(s.dataDir)
	reg.DefaultParent = filepath.Clean(parentDir)
	reg.Upsert(entry)
	if err := vault.SaveRegistry(s.dataDir, reg); err != nil {
		return VaultState{}, apperr.New(apperr.KindIO, err.Error())
	}
	cleanup = false
	s.syncTreeRootsLocked(reg.ActivePath)
	return s.snapshot(reg), nil
}

// SaveProtocol creates or updates a custom user protocol.
func (s *VaultService) SaveProtocol(p vault.Protocol) ([]vault.Protocol, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	list, err := vault.SaveCustomProtocol(s.dataDir, p)
	if err != nil {
		return nil, mapVaultError(err)
	}
	return list, nil
}

// DeleteProtocol deletes a custom user protocol by ID.
func (s *VaultService) DeleteProtocol(id string) ([]vault.Protocol, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	list, err := vault.DeleteCustomProtocol(s.dataDir, id)
	if err != nil {
		return nil, mapVaultError(err)
	}
	return list, nil
}

// AddSource links an external source directory into the active vault.
func (s *VaultService) AddSource(dirPath, displayName string) (VaultState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return VaultState{}, err
	}
	if _, err := vault.AddSource(active, dirPath, displayName); err != nil {
		return VaultState{}, mapVaultError(err)
	}
	s.syncTreeRootsLocked(active)
	return s.snapshot(vault.LoadRegistry(s.dataDir)), nil
}

// RemoveSource unlinks a source directory from the active vault without
// deleting any files on disk.
func (s *VaultService) RemoveSource(id string) (VaultState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return VaultState{}, err
	}
	if _, err := vault.RemoveSource(active, id); err != nil {
		return VaultState{}, mapVaultError(err)
	}
	s.syncTreeRootsLocked(active)
	return s.snapshot(vault.LoadRegistry(s.dataDir)), nil
}

// OpenVault opens an existing folder as a vault, adds/moves it to the top of
// the recent list, and returns the updated state.
func (s *VaultService) OpenVault(path string) (VaultState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, err := vault.OpenVault(path)
	if err != nil {
		return VaultState{}, mapVaultError(err)
	}

	reg := vault.LoadRegistry(s.dataDir)
	reg.Upsert(entry)
	if err := vault.SaveRegistry(s.dataDir, reg); err != nil {
		return VaultState{}, apperr.New(apperr.KindIO, err.Error())
	}
	s.syncTreeRootsLocked(reg.ActivePath)
	return s.snapshot(reg), nil
}

// RemoveVault removes a vault from the recent list (files on disk are kept).
func (s *VaultService) RemoveVault(path string) (VaultState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	reg := vault.LoadRegistry(s.dataDir)
	reg.Remove(path)
	if err := vault.SaveRegistry(s.dataDir, reg); err != nil {
		return VaultState{}, apperr.New(apperr.KindIO, err.Error())
	}
	s.syncTreeRootsLocked(reg.ActivePath)
	return s.snapshot(reg), nil
}

// RefreshTree rescans the currently active vault and returns its file tree.
func (s *VaultService) RefreshTree() ([]vault.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	reg := vault.LoadRegistry(s.dataDir)
	if reg.ActivePath == "" {
		return []vault.Node{}, nil
	}
	tree, err := vault.BuildTree(reg.ActivePath)
	if err != nil {
		return nil, mapVaultError(err)
	}
	return tree, nil
}

func rejectSourceVirtualPath(relPath string) error {
	norm := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	if strings.HasPrefix(norm, vault.SourcePrefix) {
		return apperr.New(apperr.KindInvalid, "cannot modify linked source structure from vault tree")
	}
	return nil
}

// CreateFile creates an empty file inside the active vault and returns the new tree.
func (s *VaultService) CreateFile(relPath string) ([]vault.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := rejectSourceVirtualPath(relPath); err != nil {
		return nil, err
	}
	active, err := s.requireActive()
	if err != nil {
		return nil, err
	}
	if err := vault.CreateFile(active, relPath); err != nil {
		return nil, mapVaultError(err)
	}
	tree, err := vault.BuildTree(active)
	if err != nil {
		return nil, mapVaultError(err)
	}
	return tree, nil
}

// CreateFolder creates a directory inside the active vault and returns the new tree.
func (s *VaultService) CreateFolder(relPath string) ([]vault.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := rejectSourceVirtualPath(relPath); err != nil {
		return nil, err
	}
	active, err := s.requireActive()
	if err != nil {
		return nil, err
	}
	if err := vault.CreateDir(active, relPath); err != nil {
		return nil, mapVaultError(err)
	}
	tree, err := vault.BuildTree(active)
	if err != nil {
		return nil, mapVaultError(err)
	}
	return tree, nil
}

// RenameEntry renames a file or folder inside the active vault and returns the new tree.
func (s *VaultService) RenameEntry(oldRel, newName string) ([]vault.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := rejectSourceVirtualPath(oldRel); err != nil {
		return nil, err
	}
	active, err := s.requireActive()
	if err != nil {
		return nil, err
	}
	newRel, err := vault.Rename(active, oldRel, newName)
	if err != nil {
		return nil, mapVaultError(err)
	}
	s.notifyEntryRenamed(active, oldRel, newRel)
	tree, err := vault.BuildTree(active)
	if err != nil {
		return nil, mapVaultError(err)
	}
	return tree, nil
}

// DeleteEntry deletes a file or folder inside the active vault and returns the new tree.
func (s *VaultService) DeleteEntry(relPath string) ([]vault.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := rejectSourceVirtualPath(relPath); err != nil {
		return nil, err
	}
	active, err := s.requireActive()
	if err != nil {
		return nil, err
	}
	if err := vault.Delete(active, relPath); err != nil {
		return nil, mapVaultError(err)
	}
	tree, err := vault.BuildTree(active)
	if err != nil {
		return nil, mapVaultError(err)
	}
	return tree, nil
}

// TreeMutationResult is returned by copy and move RPCs with the resulting
// vault-relative path and the refreshed tree.
type TreeMutationResult struct {
	RelPath string       `json:"relPath"`
	Tree    []vault.Node `json:"tree"`
}

// CopyEntry copies a file or folder inside the active vault into destDirRel
// (empty string for the vault root) and returns the new path and tree.
func (s *VaultService) CopyEntry(srcRel, destDirRel string) (TreeMutationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := rejectSourceVirtualPath(srcRel); err != nil {
		return TreeMutationResult{}, err
	}
	if destDirRel != "" {
		if err := rejectSourceVirtualPath(destDirRel); err != nil {
			return TreeMutationResult{}, err
		}
	}
	active, err := s.requireActive()
	if err != nil {
		return TreeMutationResult{}, err
	}
	newRel, err := vault.Copy(active, srcRel, destDirRel)
	if err != nil {
		return TreeMutationResult{}, mapVaultError(err)
	}
	tree, err := vault.BuildTree(active)
	if err != nil {
		return TreeMutationResult{}, mapVaultError(err)
	}
	return TreeMutationResult{RelPath: newRel, Tree: tree}, nil
}

// MoveEntry moves a file or folder inside the active vault into destDirRel
// (empty string for the vault root) and returns the new path and tree.
func (s *VaultService) MoveEntry(srcRel, destDirRel string) (TreeMutationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := rejectSourceVirtualPath(srcRel); err != nil {
		return TreeMutationResult{}, err
	}
	if destDirRel != "" {
		if err := rejectSourceVirtualPath(destDirRel); err != nil {
			return TreeMutationResult{}, err
		}
	}
	active, err := s.requireActive()
	if err != nil {
		return TreeMutationResult{}, err
	}
	newRel, err := vault.Move(active, srcRel, destDirRel)
	if err != nil {
		return TreeMutationResult{}, mapVaultError(err)
	}
	s.notifyEntryRenamed(active, srcRel, newRel)
	tree, err := vault.BuildTree(active)
	if err != nil {
		return TreeMutationResult{}, mapVaultError(err)
	}
	return TreeMutationResult{RelPath: newRel, Tree: tree}, nil
}

// AddToGitignore appends relPath (with trailing "/" for directories) to the
// active vault's .gitignore file if it is not already present.
func (s *VaultService) AddToGitignore(relPath string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := rejectSourceVirtualPath(relPath); err != nil {
		return false, err
	}
	active, err := s.requireActive()
	if err != nil {
		return false, err
	}
	added, err := vault.AddToGitignore(active, relPath)
	if err != nil {
		return false, mapVaultError(err)
	}
	return added, nil
}

// ReadFile reads a file from the active vault (or a linked source) with its detected FileKind.
func (s *VaultService) ReadFile(relPath string) (vault.FileContent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return vault.FileContent{}, err
	}
	base, inner, err := vault.ResolveTarget(active, relPath)
	if err != nil {
		return vault.FileContent{}, mapVaultError(err)
	}
	fc, err := vault.ReadFile(base, inner)
	if err != nil {
		return vault.FileContent{}, mapVaultError(err)
	}
	fc.RelPath = relPath
	return fc, nil
}

// WriteFile saves text content atomically to a file inside the active vault (or a linked source).
func (s *VaultService) WriteFile(relPath, content string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return err
	}
	base, inner, err := vault.ResolveTarget(active, relPath)
	if err != nil {
		return mapVaultError(err)
	}
	if err := vault.WriteFile(base, inner, content); err != nil {
		return mapVaultError(err)
	}
	if s.watcher != nil {
		s.watcher.MarkWrittenContent(relPath, content)
	}
	return nil
}

// ReadRawText returns the raw UTF-8 text of a file inside the active vault (or a linked source),
// used when switching a structured test dashboard into Source edit mode.
func (s *VaultService) ReadRawText(relPath string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return "", err
	}
	base, inner, err := vault.ResolveTarget(active, relPath)
	if err != nil {
		return "", mapVaultError(err)
	}
	raw, err := vault.ReadRawText(base, inner)
	if err != nil {
		return "", mapVaultError(err)
	}
	return raw, nil
}

// OpenInBrowser opens a vault HTML file in the system default web browser.
func (s *VaultService) OpenInBrowser(relPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return err
	}
	base, inner, err := vault.ResolveTarget(active, relPath)
	if err != nil {
		return mapVaultError(err)
	}
	full, err := vault.ResolveFilePath(base, inner)
	if err != nil {
		return mapVaultError(err)
	}
	ext := strings.ToLower(filepath.Ext(full))
	if ext != ".html" && ext != ".htm" {
		return apperr.New(apperr.KindInvalid, "only HTML files can be opened in browser")
	}
	abs, err := filepath.Abs(full)
	if err != nil {
		return apperr.New(apperr.KindIO, err.Error())
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", abs)
	case "darwin":
		cmd = exec.Command("open", "--", abs)
	default:
		cmd = exec.Command("xdg-open", abs)
	}
	if err := cmd.Start(); err != nil {
		return apperr.New(apperr.KindIO, err.Error())
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// OpenInExplorer reveals a vault or linked-source file or folder in the OS file manager.
func (s *VaultService) OpenInExplorer(relPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return err
	}
	var target string
	if strings.TrimSpace(relPath) == "" || strings.TrimSpace(relPath) == "." {
		target = active
	} else {
		base, inner, err := vault.ResolveTarget(active, relPath)
		if err != nil {
			return mapVaultError(err)
		}
		if inner == "" || inner == "." {
			target = base
		} else {
			full, err := vault.ResolveEntryPath(base, inner)
			if err != nil {
				return mapVaultError(err)
			}
			target = full
		}
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return apperr.New(apperr.KindIO, err.Error())
	}
	info, err := os.Stat(abs)
	if err != nil {
		return mapVaultError(err)
	}
	cmd := openExplorerCmd(abs, info.IsDir())
	if err := cmd.Start(); err != nil {
		return apperr.New(apperr.KindIO, err.Error())
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// PreviewRoutePrefix is the local HTTP prefix used by HtmlViewer iframes to
// load relative CSS, JS, image, and font assets from the active vault or a
// linked source.
const PreviewRoutePrefix = "/__preview__/"

// PreviewHandler wraps next to serve files from the active vault or linked
// sources under PreviewRoutePrefix. It is a package-level function so Wails
// does not expose it in TypeScript IPC bindings.
func PreviewHandler(s *VaultService, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, PreviewRoutePrefix) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		relPath := strings.TrimPrefix(r.URL.Path, PreviewRoutePrefix)
		if relPath == "" || strings.ContainsRune(relPath, 0) {
			http.Error(w, "invalid path", http.StatusBadRequest)
			return
		}

		s.mu.Lock()
		active, err := s.requireActive()
		s.mu.Unlock()
		if err != nil {
			http.Error(w, "no active vault", http.StatusNotFound)
			return
		}
		base, inner, err := vault.ResolveTarget(active, relPath)
		if err != nil || inner == "" || inner == "." {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		full, err := vault.ResolveFilePath(base, inner)
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		f, err := os.Open(full)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		defer f.Close() //nolint:errcheck // read-only preview stream
		info, err := f.Stat()
		if err != nil || info.IsDir() {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		// Allow sandboxed opaque-origin previews to load ES modules, fonts, and fetch local assets.
		// Use http.ServeContent (not http.ServeFile) so /index.html is never 301-redirected to ./.
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
	})
}

// ParseTestFile parses a Playwright TypeScript/JavaScript, Python, or JMeter test file
// into structured suites, descriptions, tags, steps, and static states.
func (s *VaultService) ParseTestFile(relPath string) (tests.FileReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return tests.FileReport{}, err
	}
	base, inner, err := vault.ResolveTarget(active, relPath)
	if err != nil {
		return tests.FileReport{}, mapVaultError(err)
	}
	raw, err := vault.ReadRawText(base, inner)
	if err != nil {
		return tests.FileReport{}, mapVaultError(err)
	}
	report := tests.Parse(inner, raw)
	report.RelPath = relPath
	return report, nil
}

// SaveAttachment stores a base64-encoded image inside attachments/ in the
// active vault and returns its relative path and updated file tree.
func (s *VaultService) SaveAttachment(fileName, dataBase64 string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return "", err
	}
	rel, err := vault.SaveAttachment(active, fileName, dataBase64)
	if err != nil {
		return "", mapVaultError(err)
	}
	return rel, nil
}

// GetStandards returns the active vault's project quality standards checklist.
func (s *VaultService) GetStandards() ([]vault.StandardItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return nil, err
	}
	return vault.ReadStandards(active), nil
}

// SaveStandards saves the active vault's standards checklist (enforcing parent
// completion rules) and returns the normalized checklist.
func (s *VaultService) SaveStandards(items []vault.StandardItem) ([]vault.StandardItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return nil, err
	}
	saved, err := vault.SaveStandards(active, items)
	if err != nil {
		return nil, mapVaultError(err)
	}
	return saved, nil
}

// ProjectReadiness evaluates all *.bugs.md files and standards/subtasks.
func (s *VaultService) ProjectReadiness() (vault.ProjectReadiness, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return vault.ProjectReadiness{}, err
	}
	status, err := vault.EvaluateReadiness(active)
	if err != nil {
		return vault.ProjectReadiness{}, mapVaultError(err)
	}
	return status, nil
}

// FinishProject enforces all readiness gates and marks the active vault finished.
func (s *VaultService) FinishProject() (vault.ProjectReadiness, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return vault.ProjectReadiness{}, err
	}
	status, err := vault.FinishProject(active)
	if err != nil {
		return vault.ProjectReadiness{}, mapVaultError(err)
	}
	return status, nil
}

// ReopenProject clears the finished mark on the active vault.
func (s *VaultService) ReopenProject() (vault.ProjectReadiness, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.requireActive()
	if err != nil {
		return vault.ProjectReadiness{}, err
	}
	status, err := vault.ReopenProject(active)
	if err != nil {
		return vault.ProjectReadiness{}, mapVaultError(err)
	}
	return status, nil
}

func (s *VaultService) requireActive() (string, error) {
	reg := vault.LoadRegistry(s.dataDir)
	if reg.ActivePath == "" {
		return "", apperr.New(apperr.KindNotFound, "no active vault")
	}
	return reg.ActivePath, nil
}

func (s *VaultService) snapshot(reg vault.Registry) VaultState {
	tree := []vault.Node{}
	sources := []vault.SourceNode{}
	if reg.ActivePath != "" {
		if t, err := vault.BuildTree(reg.ActivePath); err == nil {
			tree = t
		}
		sources = vault.BuildSourceTrees(vault.ReadSources(reg.ActivePath))
	}
	return VaultState{
		ActivePath:    reg.ActivePath,
		DefaultParent: reg.DefaultParent,
		Vaults:        reg.Vaults,
		Templates:     vault.Templates(),
		Protocols:     vault.LoadProtocols(s.dataDir),
		Tree:          tree,
		Sources:       sources,
	}
}

func mapVaultError(err error) *apperr.Error {
	switch {
	case errors.Is(err, vault.ErrInvalidName),
		errors.Is(err, vault.ErrOutsideVault),
		errors.Is(err, vault.ErrExists),
		errors.Is(err, vault.ErrTooLarge),
		errors.Is(err, vault.ErrProjectNotReady),
		errors.Is(err, vault.ErrBuiltinProtocol):
		return apperr.New(apperr.KindInvalid, err.Error())
	case errors.Is(err, vault.ErrNotFound):
		return apperr.New(apperr.KindNotFound, err.Error())
	default:
		return apperr.New(apperr.KindIO, err.Error())
	}
}
