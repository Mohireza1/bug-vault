package services

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/tests"
	"bug-vault/internal/core/vault"
)

// DirPicker prompts the user to choose a directory and returns "" if cancelled.
type DirPicker func(title, startDir string) (string, error)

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

// VaultService exposes vault switching, creation, and in-app file tree actions.
type VaultService struct {
	mu       sync.Mutex
	dataDir  string
	pickDir  DirPicker
	pickFile DirPicker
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
	if _, err := vault.Rename(active, oldRel, newName); err != nil {
		return nil, mapVaultError(err)
	}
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
