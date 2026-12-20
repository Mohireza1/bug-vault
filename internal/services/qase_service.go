package services

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/plugins"
	"bug-vault/internal/core/qase"
	"bug-vault/internal/core/vault"
)

// QaseService exposes optional Qase REST API integration (pulling suites/cases
// into *.cases.json and pushing run results from the local Runner wizard).
// Credentials are stored outside any vault in <dataDir>/qase.json.
type QaseService struct {
	mu      sync.Mutex
	dataDir string
}

// NewQaseService constructs a QaseService bound to app dataDir.
func NewQaseService(dataDir string) *QaseService {
	return &QaseService{dataDir: dataDir}
}

// GetConfig returns the safe UI config view without exposing the raw API token.
func (s *QaseService) GetConfig() qase.ConfigView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return qase.LoadConfig(s.dataDir).View()
}

// SaveConfig stores the Qase API token, default project code, and optional base URL.
// Passing an empty token preserves any previously saved token.
func (s *QaseService) SaveConfig(token, defaultProject, baseURL string) (qase.ConfigView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cur := qase.LoadConfig(s.dataDir)
	trimmedToken := strings.TrimSpace(token)
	if trimmedToken != "" {
		cur.Token = trimmedToken
	}
	cur.DefaultProject = strings.ToUpper(strings.TrimSpace(defaultProject))
	cur.BaseURL = strings.TrimSpace(baseURL)

	if err := qase.SaveConfig(s.dataDir, cur); err != nil {
		return qase.ConfigView{}, apperr.New(apperr.KindIO, err.Error())
	}
	return cur.View(), nil
}

// ClearConfig removes the saved Qase API configuration.
func (s *QaseService) ClearConfig() (qase.ConfigView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := qase.ClearConfig(s.dataDir); err != nil {
		return qase.ConfigView{}, apperr.New(apperr.KindIO, err.Error())
	}
	return qase.LoadConfig(s.dataDir).View(), nil
}

// ListProjects verifies the API token and returns accessible Qase projects.
func (s *QaseService) ListProjects() ([]qase.Project, error) {
	client, err := s.newClient()
	if err != nil {
		return nil, err
	}
	list, err := client.ListProjects(context.Background())
	if err != nil {
		return nil, mapQaseError(err)
	}
	return list, nil
}

// ListSuites returns all test suites for a Qase project code.
func (s *QaseService) ListSuites(projectCode string) ([]qase.SuiteSummary, error) {
	client, err := s.newClient()
	if err != nil {
		return nil, err
	}
	list, err := client.ListSuites(context.Background(), projectCode)
	if err != nil {
		return nil, mapQaseError(err)
	}
	return list, nil
}

// PullCases fetches suites and cases from Qase and writes them as formatted
// *.cases.json into the active vault's targetRelPath.
func (s *QaseService) PullCases(projectCode string, rootSuiteID int64, targetRelPath string) (string, error) {
	if strings.TrimSpace(projectCode) == "" {
		return "", apperr.New(apperr.KindInvalid, "Qase project code is required")
	}
	lowerPath := strings.ToLower(strings.TrimSpace(targetRelPath))
	if !strings.HasSuffix(lowerPath, ".cases.json") && !strings.HasSuffix(lowerPath, ".json") {
		return "", apperr.New(apperr.KindInvalid, "target file must be a .cases.json or .json file")
	}
	if err := rejectSourceVirtualPath(targetRelPath); err != nil {
		return "", err
	}
	s.mu.Lock()
	active := vault.LoadRegistry(s.dataDir).ActivePath
	s.mu.Unlock()
	if active == "" {
		return "", apperr.New(apperr.KindNotFound, "no active vault")
	}
	client, err := s.newClient()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	doc, err := client.PullDocument(ctx, projectCode, rootSuiteID)
	if err != nil {
		slog.Error("qase pull failed", "project", projectCode, "suiteId", rootSuiteID, "err", err)
		return "", mapQaseError(err)
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", apperr.New(apperr.KindIO, err.Error())
	}
	text := string(b) + "\n"
	if err := vault.WriteFile(active, targetRelPath, text); err != nil {
		return "", mapVaultError(err)
	}
	// Save content-hash baseline in .bugvault/qase-sync.json so future edits diff cleanly.
	if err := qase.SaveSyncBaseline(active, targetRelPath, qase.BuildBaseline(projectCode, rootSuiteID, doc)); err != nil {
		slog.Warn("save qase sync baseline failed", "path", targetRelPath, "err", err)
	}
	return text, nil
}

// ListRuns returns existing test runs for a Qase project code.
func (s *QaseService) ListRuns(projectCode string) ([]qase.RunSummary, error) {
	client, err := s.newClient()
	if err != nil {
		return nil, err
	}
	list, err := client.ListRuns(context.Background(), projectCode)
	if err != nil {
		return nil, mapQaseError(err)
	}
	return list, nil
}

// PushRun pushes runner results to an existing run (if runID > 0) or creates a
// new Qase test run titled runTitle first.
func (s *QaseService) PushRun(projectCode, runTitle string, runID int64, results []qase.ResultInput) (qase.PushRunSummary, error) {
	if strings.TrimSpace(projectCode) == "" {
		return qase.PushRunSummary{}, apperr.New(apperr.KindInvalid, "Qase project code is required")
	}
	client, err := s.newClient()
	if err != nil {
		return qase.PushRunSummary{}, err
	}
	if len(results) == 0 {
		return qase.PushRunSummary{}, apperr.New(apperr.KindInvalid, "no executed test results to push")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	created := false
	targetRunID := runID
	if targetRunID <= 0 {
		title := strings.TrimSpace(runTitle)
		if title == "" {
			return qase.PushRunSummary{}, apperr.New(apperr.KindInvalid, "run title is required")
		}
		seen := make(map[int64]bool, len(results))
		caseIDs := make([]int64, 0, len(results))
		for _, r := range results {
			if r.CaseID > 0 && !seen[r.CaseID] {
				seen[r.CaseID] = true
				caseIDs = append(caseIDs, r.CaseID)
			}
		}
		if len(caseIDs) == 0 {
			return qase.PushRunSummary{}, apperr.New(apperr.KindInvalid, "results contain no valid Qase case IDs")
		}
		id, err := client.CreateRun(ctx, projectCode, title, caseIDs)
		if err != nil {
			return qase.PushRunSummary{}, mapQaseError(err)
		}
		targetRunID = id
		created = true
	}
	pushed, err := client.PushResultsBulk(ctx, projectCode, targetRunID, results)
	summary := qase.PushRunSummary{RunID: targetRunID, Pushed: pushed, Created: created}
	if err != nil {
		slog.Error("qase push failed", "project", projectCode, "runId", targetRunID, "pushed", pushed, "err", err)
		return summary, mapQaseError(err)
	}
	slog.Info("qase push completed", "project", projectCode, "runId", targetRunID, "pushed", pushed, "created", created)
	return summary, nil
}

func (s *QaseService) newClient() (*qase.Client, error) {
	s.mu.Lock()
	enabled := plugins.IsEnabled(s.dataDir, plugins.IDQase)
	cfg := qase.LoadConfig(s.dataDir)
	s.mu.Unlock()
	if !enabled {
		return nil, apperr.New(apperr.KindInvalid, "Qase plugin is disabled (enable it in Settings → Plugins)")
	}
	client, err := qase.NewClient(cfg)
	if err != nil {
		return nil, mapQaseError(err)
	}
	return client, nil
}

func mapQaseError(err error) *apperr.Error {
	switch {
	case errors.Is(err, qase.ErrMissingToken), errors.Is(err, qase.ErrUnauthorized):
		return apperr.New(apperr.KindInvalid, err.Error())
	case errors.Is(err, qase.ErrNotFound):
		return apperr.New(apperr.KindNotFound, err.Error())
	case errors.Is(err, qase.ErrRateLimited):
		return apperr.New(apperr.KindIO, err.Error())
	default:
		return apperr.New(apperr.KindIO, err.Error())
	}
}
