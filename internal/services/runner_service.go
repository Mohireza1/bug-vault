package services

import (
	"strings"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/plugins"
	"bug-vault/internal/core/runner"
	"bug-vault/internal/core/vault"
)

// RunnerService exposes isolated, plugin-agnostic test run persistence
// stored in <vaultPath>/.bugvault/test-runs.json.
type RunnerService struct {
	dataDir string
}

// NewRunnerService creates a RunnerService backed by dataDir.
func NewRunnerService(dataDir string) *RunnerService {
	return &RunnerService{dataDir: dataDir}
}

func (s *RunnerService) requireEnabled() error {
	if !plugins.IsEnabled(s.dataDir, plugins.IDTestRunner) {
		return apperr.New(apperr.KindInvalid, "Test Runner plugin is disabled (enable it in Settings → Plugins)")
	}
	return nil
}

func (s *RunnerService) requireActiveVault() (string, error) {
	reg := vault.LoadRegistry(s.dataDir)
	if strings.TrimSpace(reg.ActivePath) == "" {
		return "", apperr.New(apperr.KindInvalid, "no vault is open")
	}
	return reg.ActivePath, nil
}

// GetRunsState returns all isolated runs and optional bug file link for relPath.
// Falls back to migrating legacy .bugvault/qase-runs.json on read.
func (s *RunnerService) GetRunsState(relPath string) (runner.FileRunsState, error) {
	if err := s.requireEnabled(); err != nil {
		return runner.FileRunsState{}, err
	}
	active, err := s.requireActiveVault()
	if err != nil {
		return runner.FileRunsState{}, err
	}
	state, _, err := runner.LoadFileRuns(active, relPath)
	if err != nil {
		return runner.FileRunsState{}, apperr.Wrap(err)
	}
	return state, nil
}

// SaveRunsState persists the isolated runs state for relPath atomically inside
// <vaultPath>/.bugvault/test-runs.json.
func (s *RunnerService) SaveRunsState(relPath string, state runner.FileRunsState) error {
	if err := s.requireEnabled(); err != nil {
		return err
	}
	active, err := s.requireActiveVault()
	if err != nil {
		return err
	}
	if err := runner.SaveFileRuns(active, relPath, state); err != nil {
		return apperr.Wrap(err)
	}
	return nil
}
