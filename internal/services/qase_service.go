package services

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/plugins"
	"bug-vault/internal/core/qase"
	"bug-vault/internal/core/vault"
)

const qaseCacheTTL = 5 * time.Minute

type qaseProjectsCacheEntry struct {
	key       string
	items     []qase.Project
	expiresAt time.Time
}

type qaseSuitesCacheEntry struct {
	key       string
	items     []qase.SuiteSummary
	expiresAt time.Time
}

// QaseService exposes optional Qase REST API integration (pulling suites/cases
// into *.cases.json and pushing run results from the local Runner wizard).
// Credentials are stored outside any vault in <dataDir>/qase.json.
type QaseService struct {
	mu            sync.Mutex
	dataDir       string
	cacheGen      uint64
	cachedClient  *qase.Client
	cachedKey     string
	projectsCache qaseProjectsCacheEntry
	suitesCache   map[string]qaseSuitesCacheEntry
}

// NewQaseService constructs a QaseService bound to app dataDir.
func NewQaseService(dataDir string) *QaseService {
	return &QaseService{
		dataDir:     dataDir,
		suitesCache: make(map[string]qaseSuitesCacheEntry),
	}
}

func qaseConfigCacheKey(cfg qase.Config) string {
	return strings.TrimSpace(cfg.BaseURL) + "\x00" + strings.TrimSpace(cfg.Token)
}

// InvalidateCache drops cached Qase project and suite lists so the next read
// fetches fresh data from the Qase API.
func (s *QaseService) InvalidateCache() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cacheGen++
	s.projectsCache = qaseProjectsCacheEntry{}
	clear(s.suitesCache)
}

func (s *QaseService) invalidateSuitesLocked(projectCode string) {
	s.cacheGen++
	delete(s.suitesCache, strings.ToUpper(strings.TrimSpace(projectCode)))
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
	s.cacheGen++
	s.projectsCache = qaseProjectsCacheEntry{}
	clear(s.suitesCache)
	return cur.View(), nil
}

// ClearConfig removes the saved Qase API configuration.
func (s *QaseService) ClearConfig() (qase.ConfigView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := qase.ClearConfig(s.dataDir); err != nil {
		return qase.ConfigView{}, apperr.New(apperr.KindIO, err.Error())
	}
	s.cacheGen++
	s.projectsCache = qaseProjectsCacheEntry{}
	clear(s.suitesCache)
	return qase.LoadConfig(s.dataDir).View(), nil
}

// ListProjects verifies the API token and returns accessible Qase projects.
// Results are cached in memory for 5 minutes per API URL/token.
func (s *QaseService) ListProjects() ([]qase.Project, error) {
	client, cfgKey, err := s.newClientWithKey()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	gen := s.cacheGen
	if s.projectsCache.key == cfgKey && time.Now().Before(s.projectsCache.expiresAt) {
		cached := append([]qase.Project(nil), s.projectsCache.items...)
		s.mu.Unlock()
		return cached, nil
	}
	s.mu.Unlock()

	list, err := client.ListProjects(context.Background())
	if err != nil {
		return nil, mapQaseError(err)
	}
	s.mu.Lock()
	if s.cacheGen == gen {
		s.projectsCache = qaseProjectsCacheEntry{
			key:       cfgKey,
			items:     append([]qase.Project(nil), list...),
			expiresAt: time.Now().Add(qaseCacheTTL),
		}
	}
	s.mu.Unlock()
	return list, nil
}

// ListSuites returns all test suites for a Qase project code.
// Results are cached in memory for 5 minutes per project/API URL/token.
func (s *QaseService) ListSuites(projectCode string) ([]qase.SuiteSummary, error) {
	client, cfgKey, err := s.newClientWithKey()
	if err != nil {
		return nil, err
	}
	normCode := strings.ToUpper(strings.TrimSpace(projectCode))
	s.mu.Lock()
	gen := s.cacheGen
	if entry, ok := s.suitesCache[normCode]; ok && entry.key == cfgKey && time.Now().Before(entry.expiresAt) {
		cached := append([]qase.SuiteSummary(nil), entry.items...)
		s.mu.Unlock()
		return cached, nil
	}
	s.mu.Unlock()

	list, err := client.ListSuites(context.Background(), projectCode)
	if err != nil {
		return nil, mapQaseError(err)
	}
	s.mu.Lock()
	if s.cacheGen == gen {
		if s.suitesCache == nil {
			s.suitesCache = make(map[string]qaseSuitesCacheEntry)
		}
		s.suitesCache[normCode] = qaseSuitesCacheEntry{
			key:       cfgKey,
			items:     append([]qase.SuiteSummary(nil), list...),
			expiresAt: time.Now().Add(qaseCacheTTL),
		}
	}
	s.mu.Unlock()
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

func (s *QaseService) resolvePushAttachments(ctx context.Context, client *qase.Client, projectCode string, results []qase.ResultInput) error {
	hasAny := false
	for _, r := range results {
		if len(r.Attachments) > 0 {
			hasAny = true
			break
		}
		for _, st := range r.Steps {
			if len(st.Attachments) > 0 {
				hasAny = true
				break
			}
		}
		if hasAny {
			break
		}
	}
	if !hasAny {
		return nil
	}

	s.mu.Lock()
	active := vault.LoadRegistry(s.dataDir).ActivePath
	s.mu.Unlock()
	if active == "" {
		return apperr.New(apperr.KindNotFound, "no active vault")
	}

	const maxUploadBytes int64 = 32 << 20
	const uploadWorkers = 4

	type uploadJob struct {
		key  string
		rel  string
		full string
	}
	uniqueJobs := make([]uploadJob, 0)
	keySet := make(map[string]bool)
	resolveKey := func(rel string) (string, string, error) {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			return "", "", nil
		}
		full, err := vault.ResolveFilePath(active, rel)
		if err != nil {
			return "", "", mapVaultError(err)
		}
		k := filepath.Clean(full)
		if runtime.GOOS == "windows" {
			k = strings.ToLower(k)
		}
		return k, full, nil
	}
	enqueue := func(paths []string) error {
		for _, rel := range paths {
			k, full, err := resolveKey(rel)
			if err != nil {
				return err
			}
			if k == "" || keySet[k] {
				continue
			}
			keySet[k] = true
			uniqueJobs = append(uniqueJobs, uploadJob{key: k, rel: strings.TrimSpace(rel), full: full})
		}
		return nil
	}
	for i := range results {
		if err := enqueue(results[i].Attachments); err != nil {
			return err
		}
		for j := range results[i].Steps {
			if err := enqueue(results[i].Steps[j].Attachments); err != nil {
				return err
			}
		}
	}

	cache := make(map[string]string, len(uniqueJobs))
	if len(uniqueJobs) > 0 {
		uploadCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		jobCh := make(chan uploadJob)
		var (
			wg       sync.WaitGroup
			mu       sync.Mutex
			firstErr error
		)
		workers := uploadWorkers
		if len(uniqueJobs) < workers {
			workers = len(uniqueJobs)
		}
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for job := range jobCh {
					if uploadCtx.Err() != nil {
						return
					}
					info, err := os.Stat(job.full)
					var uErr error
					var h string
					switch {
					case err != nil:
						uErr = apperr.New(apperr.KindIO, err.Error())
					case info.Size() == 0:
						uErr = apperr.New(apperr.KindInvalid, "attachment is empty: "+job.rel)
					case info.Size() > maxUploadBytes:
						uErr = apperr.New(apperr.KindInvalid, "attachment exceeds Qase 32 MB limit: "+job.rel)
					default:
						data, rErr := os.ReadFile(job.full)
						if rErr != nil {
							uErr = apperr.New(apperr.KindIO, rErr.Error())
						} else {
							h, rErr = client.UploadAttachment(uploadCtx, projectCode, filepath.Base(job.full), data)
							if rErr != nil {
								uErr = mapQaseError(rErr)
							}
						}
					}
					mu.Lock()
					if uErr != nil {
						if firstErr == nil {
							firstErr = uErr
							cancel()
						}
					} else {
						cache[job.key] = h
					}
					mu.Unlock()
				}
			}()
		}
		for _, job := range uniqueJobs {
			select {
			case <-uploadCtx.Done():
			case jobCh <- job:
				continue
			}
			break
		}
		close(jobCh)
		wg.Wait()
		if firstErr == nil && uploadCtx.Err() != nil {
			return mapQaseError(uploadCtx.Err())
		}
		if firstErr != nil {
			return firstErr
		}
	}

	mapHashes := func(paths []string) []string {
		if len(paths) == 0 {
			return nil
		}
		hashes := make([]string, 0, len(paths))
		seenHash := make(map[string]bool, len(paths))
		for _, rel := range paths {
			k, _, err := resolveKey(rel)
			if err != nil || k == "" {
				continue
			}
			h := cache[k]
			if h != "" && !seenHash[h] {
				seenHash[h] = true
				hashes = append(hashes, h)
			}
		}
		return hashes
	}

	for i := range results {
		results[i].Attachments = mapHashes(results[i].Attachments)
		for j := range results[i].Steps {
			results[i].Steps[j].Attachments = mapHashes(results[i].Steps[j].Attachments)
		}
	}
	return nil
}

// GetRunState returns the portable runner progress and linked bug file for
// relPath from <activeVault>/.bugvault/qase-runs.json.
func (s *QaseService) GetRunState(relPath string) (qase.RunSidecarEntry, error) {
	s.mu.Lock()
	active := vault.LoadRegistry(s.dataDir).ActivePath
	s.mu.Unlock()
	if active == "" {
		return qase.RunSidecarEntry{}, nil
	}
	entry, _ := qase.LoadRunState(active, relPath)
	return entry, nil
}

// SaveRunState persists the runner progress and linked bug file for relPath
// atomically in <activeVault>/.bugvault/qase-runs.json.
func (s *QaseService) SaveRunState(relPath string, entry qase.RunSidecarEntry) error {
	s.mu.Lock()
	active := vault.LoadRegistry(s.dataDir).ActivePath
	s.mu.Unlock()
	if active == "" {
		return apperr.New(apperr.KindNotFound, "no active vault")
	}
	if err := qase.SaveRunState(active, relPath, entry); err != nil {
		return mapVaultError(err)
	}
	return nil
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
	// Upload and validate attachments BEFORE creating a new Qase run so any
	// attachment failure never leaves an empty orphaned run behind.
	if err := s.resolvePushAttachments(ctx, client, projectCode, results); err != nil {
		return qase.PushRunSummary{}, err
	}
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
	client, _, err := s.newClientWithKey()
	return client, err
}

func (s *QaseService) newClientWithKey() (*qase.Client, string, error) {
	s.mu.Lock()
	enabled := plugins.IsEnabled(s.dataDir, plugins.IDQase)
	cfg := qase.LoadConfig(s.dataDir)
	key := qaseConfigCacheKey(cfg)
	if enabled && s.cachedClient != nil && s.cachedKey == key {
		c := s.cachedClient
		s.mu.Unlock()
		return c, key, nil
	}
	s.mu.Unlock()
	if !enabled {
		return nil, "", apperr.New(apperr.KindInvalid, "Qase plugin is disabled (enable it in Settings → Plugins)")
	}
	client, err := qase.NewClient(cfg)
	if err != nil {
		return nil, "", mapQaseError(err)
	}
	s.mu.Lock()
	s.cachedClient = client
	s.cachedKey = key
	s.mu.Unlock()
	return client, key, nil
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
