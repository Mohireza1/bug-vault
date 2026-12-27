package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/plugins"
	"bug-vault/internal/core/qase"
	"bug-vault/internal/core/vault"
)

const syncWorkerCount = 3

var qaseSyncExecMu sync.Mutex

// LinkSyncTarget creates an empty sync baseline for a locally authored
// *.cases.json file pointing at projectCode and an optional target parent
// suite (rootSuiteID == 0 for project root), so the user can preview and push
// local suites & cases to Qase without pulling first.
func (s *QaseService) LinkSyncTarget(targetRelPath, projectCode string, rootSuiteID int64) error {
	if err := rejectSourceVirtualPath(targetRelPath); err != nil {
		return err
	}
	code := strings.ToUpper(strings.TrimSpace(projectCode))
	if code == "" {
		return apperr.New(apperr.KindInvalid, "Qase project code is required")
	}
	if rootSuiteID < 0 {
		rootSuiteID = 0
	}
	s.mu.Lock()
	enabled := plugins.IsEnabled(s.dataDir, plugins.IDQase)
	active := vault.LoadRegistry(s.dataDir).ActivePath
	s.mu.Unlock()
	if !enabled {
		return apperr.New(apperr.KindInvalid, "Qase plugin is disabled (enable it in Settings → Plugins)")
	}
	if active == "" {
		return apperr.New(apperr.KindNotFound, "no active vault")
	}
	if existing, ok := qase.LoadSyncBaseline(active, targetRelPath); ok &&
		strings.EqualFold(existing.ProjectCode, code) && existing.RootSuiteID == rootSuiteID {
		return nil
	}
	baseline := qase.SyncBaseline{
		ProjectCode: code,
		RootSuiteID: rootSuiteID,
		Suites:      map[int64]qase.SuiteBaseline{},
		Cases:       map[int64]qase.CaseBaseline{},
	}
	if err := qase.SaveSyncBaseline(active, targetRelPath, baseline); err != nil {
		return apperr.New(apperr.KindIO, err.Error())
	}
	return nil
}

// SyncPreview computes an instant offline diff between localJSON and the last
// pulled Qase baseline stored in .bugvault/qase-sync.json (0 API calls).
func (s *QaseService) SyncPreview(targetRelPath, localJSON string) (qase.SyncPlan, error) {
	s.mu.Lock()
	enabled := plugins.IsEnabled(s.dataDir, plugins.IDQase)
	active := vault.LoadRegistry(s.dataDir).ActivePath
	s.mu.Unlock()
	if !enabled {
		return qase.SyncPlan{}, apperr.New(apperr.KindInvalid, "Qase plugin is disabled (enable it in Settings → Plugins)")
	}
	if active == "" {
		return qase.SyncPlan{}, apperr.New(apperr.KindNotFound, "no active vault")
	}

	baseline, ok := qase.LoadSyncBaseline(active, targetRelPath)
	if !ok {
		return qase.SyncPlan{
			HasBaseline:    false,
			SuitesToCreate: []qase.SyncDiffItem{},
			SuitesToUpdate: []qase.SyncDiffItem{},
			SuitesToDelete: []qase.SyncDiffItem{},
			CasesToCreate:  []qase.SyncDiffItem{},
			CasesToUpdate:  []qase.SyncDiffItem{},
			CasesToDelete:  []qase.SyncDiffItem{},
		}, nil
	}

	var doc qase.ExportDocument
	if err := json.Unmarshal([]byte(localJSON), &doc); err != nil {
		return qase.SyncPlan{}, apperr.New(apperr.KindInvalid, "invalid Qase JSON: "+err.Error())
	}
	if err := validateUniquePositiveIDs(doc); err != nil {
		return qase.SyncPlan{}, apperr.New(apperr.KindInvalid, err.Error())
	}
	return qase.ComputeSyncPlan(baseline, doc), nil
}

func validateUniquePositiveIDs(doc qase.ExportDocument) error {
	seenSuites := map[int64]string{}
	seenCases := map[int64]string{}
	var walk func(list []qase.ExportSuite) error
	walk = func(list []qase.ExportSuite) error {
		for _, su := range list {
			if su.ID > 0 {
				if prev, dup := seenSuites[su.ID]; dup {
					return fmt.Errorf("duplicate suite ID %d (%q and %q) — give new suites ID 0 or a unique negative ID", su.ID, prev, su.Title)
				}
				seenSuites[su.ID] = su.Title
			}
			for _, tc := range su.Cases {
				if tc.ID > 0 {
					if prev, dup := seenCases[tc.ID]; dup {
						return fmt.Errorf("duplicate case ID %d (%q and %q) — give new cases ID 0 or a unique negative ID", tc.ID, prev, tc.Title)
					}
					seenCases[tc.ID] = tc.Title
				}
			}
			if len(su.Suites) > 0 {
				if err := walk(su.Suites); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(doc.Suites)
}

// ApplySync pushes only changed/added (and optionally deleted) suites and cases
// to Qase with crash/retry-safe partial checkpointing, deterministic leaf-first
// suite deletion order, and bounded concurrency for case updates & deletes.
func (s *QaseService) ApplySync(targetRelPath, localJSON string, includeDeletes bool) (qase.SyncApplyResult, error) {
	qaseSyncExecMu.Lock()
	defer qaseSyncExecMu.Unlock()

	if err := rejectSourceVirtualPath(targetRelPath); err != nil {
		return qase.SyncApplyResult{}, err
	}
	s.mu.Lock()
	active := vault.LoadRegistry(s.dataDir).ActivePath
	s.mu.Unlock()
	if active == "" {
		return qase.SyncApplyResult{}, apperr.New(apperr.KindNotFound, "no active vault")
	}

	baseline, ok := qase.LoadSyncBaseline(active, targetRelPath)
	if !ok {
		return qase.SyncApplyResult{}, apperr.New(apperr.KindInvalid, "pull from Qase first to establish a sync baseline")
	}
	var doc qase.ExportDocument
	if err := json.Unmarshal([]byte(localJSON), &doc); err != nil {
		return qase.SyncApplyResult{}, apperr.New(apperr.KindInvalid, "invalid Qase JSON: "+err.Error())
	}
	if err := validateUniquePositiveIDs(doc); err != nil {
		return qase.SyncApplyResult{}, apperr.New(apperr.KindInvalid, err.Error())
	}

	client, err := s.newClient()
	if err != nil {
		return qase.SyncApplyResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	plan := qase.ComputeSyncPlan(baseline, doc)
	updateSetSuite := map[int64]bool{}
	for _, it := range plan.SuitesToUpdate {
		updateSetSuite[it.ID] = true
	}
	updateSetCase := map[int64]bool{}
	for _, it := range plan.CasesToUpdate {
		updateSetCase[it.ID] = true
	}

	res := qase.SyncApplyResult{}
	suiteIDMap := map[int64]int64{} // positive localSuiteID -> real Qase suiteID
	project := baseline.ProjectCode
	mutated := false
	baselineMu := sync.Mutex{}

	// Always checkpoint both the file (with assigned IDs) and the in-place updated
	// baseline whenever at least one remote mutation succeeded. Keeping baseline
	// updated in-place preserves un-deleted entries when includeDeletes == false.
	checkpoint := func() {
		if !mutated {
			return
		}
		if b, mErr := json.MarshalIndent(doc, "", "  "); mErr != nil {
			slog.Warn("checkpoint marshal failed", "err", mErr)
		} else {
			updatedText := strings.TrimSpace(string(b)) + "\n"
			if wErr := vault.WriteFile(active, targetRelPath, updatedText); wErr != nil {
				slog.Warn("checkpoint write failed", "path", targetRelPath, "err", wErr)
			} else {
				res.UpdatedText = updatedText
			}
		}
		baseline.LastPulledAt = time.Now().UTC().Format(time.RFC3339)
		if bErr := qase.SaveSyncBaseline(active, targetRelPath, baseline); bErr != nil {
			slog.Warn("save qase sync baseline failed", "path", targetRelPath, "err", bErr)
		}
		if res.SuitesCreated > 0 || res.SuitesUpdated > 0 || res.SuitesDeleted > 0 ||
			res.CasesCreated > 0 || res.CasesDeleted > 0 {
			s.mu.Lock()
			s.invalidateSuitesLocked(project)
			s.mu.Unlock()
		}
	}
	defer checkpoint()

	partialReturn := func(phase string, opErr error) (qase.SyncApplyResult, error) {
		slog.Error("qase sync failed", "phase", phase, "project", project, "err", opErr)
		mapped := mapQaseError(opErr)
		if mutated {
			// Return nil error so Wails IPC delivers UpdatedText + PartialError cleanly.
			res.PartialError = mapped.Message
			return res, nil
		}
		return res, mapped
	}

	// 1. Walk top-down: create new suites (parents before children) & update modified suites.
	var walkSuites func(list []qase.ExportSuite, parentID int64) error
	walkSuites = func(list []qase.ExportSuite, parentID int64) error {
		for i := range list {
			su := &list[i]
			prev, exists := baseline.Suites[su.ID]
			effParent := parentID
			if effParent == 0 && baseline.RootSuiteID > 0 && (!exists || su.ID != baseline.RootSuiteID) {
				effParent = baseline.RootSuiteID
			}
			if exists && su.ID == baseline.RootSuiteID {
				effParent = prev.ParentID
			}
			// Never remap effParent == 0 through suiteIDMap (prevents reparenting siblings).
			if effParent > 0 {
				if mapped, exists := suiteIDMap[effParent]; exists {
					effParent = mapped
				}
			}

			oldSuiteID := su.ID
			if _, exists := baseline.Suites[oldSuiteID]; !exists || oldSuiteID <= 0 {
				newID, cErr := client.CreateSuite(ctx, project, *su, effParent)
				if cErr != nil {
					return cErr
				}
				if oldSuiteID > 0 {
					suiteIDMap[oldSuiteID] = newID
				}
				su.ID = newID
				partial := qase.BuildBaseline(project, baseline.RootSuiteID, qase.ExportDocument{
					Suites: []qase.ExportSuite{{ID: newID, Title: su.Title, Description: su.Description, Preconditions: su.Preconditions}},
				})
				if sb, ok := partial.Suites[newID]; ok {
					sb.ParentID = effParent
					baseline.Suites[newID] = sb
				}
				mutated = true
				res.SuitesCreated++
			} else if updateSetSuite[oldSuiteID] {
				if uErr := client.UpdateSuite(ctx, project, oldSuiteID, *su, effParent); uErr != nil {
					return uErr
				}
				partial := qase.BuildBaseline(project, baseline.RootSuiteID, qase.ExportDocument{
					Suites: []qase.ExportSuite{{ID: oldSuiteID, Title: su.Title, Description: su.Description, Preconditions: su.Preconditions}},
				})
				if sb, ok := partial.Suites[oldSuiteID]; ok {
					sb.ParentID = effParent
					baseline.Suites[oldSuiteID] = sb
				}
				mutated = true
				res.SuitesUpdated++
			}

			if len(su.Suites) > 0 {
				if wErr := walkSuites(su.Suites, su.ID); wErr != nil {
					return wErr
				}
			}
		}
		return nil
	}
	if err := walkSuites(doc.Suites, baseline.RootSuiteID); err != nil {
		return partialReturn("suites", err)
	}

	// 2. Collect case creates & updates using the finalized Qase suite IDs.
	type caseJob struct {
		tc      *qase.ExportCase
		suiteID int64
	}
	var createJobs []caseJob
	var updateJobs []caseJob
	var collectCases func(list []qase.ExportSuite)
	collectCases = func(list []qase.ExportSuite) {
		for i := range list {
			su := &list[i]
			targetSuiteID := su.ID
			if targetSuiteID <= 0 && baseline.RootSuiteID > 0 {
				targetSuiteID = baseline.RootSuiteID
			}
			for j := range su.Cases {
				tc := &su.Cases[j]
				if _, exists := baseline.Cases[tc.ID]; !exists || tc.ID <= 0 {
					createJobs = append(createJobs, caseJob{tc: tc, suiteID: targetSuiteID})
				} else if updateSetCase[tc.ID] {
					updateJobs = append(updateJobs, caseJob{tc: tc, suiteID: targetSuiteID})
				}
			}
			if len(su.Suites) > 0 {
				collectCases(su.Suites)
			}
		}
	}
	collectCases(doc.Suites)

	// 2a. Create new cases in bulk chunks (up to 100/request) for speed, falling
	// back to single-case creation if a server does not support the bulk endpoint.
	const bulkCreateLimit = 100
	recordCreatedCase := func(job caseJob, newID int64) {
		job.tc.ID = newID
		partial := qase.BuildBaseline(project, baseline.RootSuiteID, qase.ExportDocument{
			Suites: []qase.ExportSuite{{ID: job.suiteID, Cases: []qase.ExportCase{*job.tc}}},
		})
		if cb, ok := partial.Cases[newID]; ok {
			baseline.Cases[newID] = cb
		}
		mutated = true
		res.CasesCreated++
	}
	createOneByOne := func(jobs []caseJob) error {
		for _, job := range jobs {
			newID, cErr := client.CreateCase(ctx, project, *job.tc, job.suiteID)
			if cErr != nil {
				return cErr
			}
			recordCreatedCase(job, newID)
		}
		return nil
	}
	if len(createJobs) == 1 {
		if err := createOneByOne(createJobs); err != nil {
			return partialReturn("create-case", err)
		}
	} else if len(createJobs) > 1 {
		for start := 0; start < len(createJobs); start += bulkCreateLimit {
			end := start + bulkCreateLimit
			if end > len(createJobs) {
				end = len(createJobs)
			}
			chunk := createJobs[start:end]
			inputs := make([]qase.BulkCaseInput, len(chunk))
			for i, job := range chunk {
				inputs[i] = qase.BulkCaseInput{Case: *job.tc, SuiteID: job.suiteID}
			}
			ids, bErr := client.BulkCreateCases(ctx, project, inputs)
			if bErr != nil {
				// Fall back to sequential single-case creates if bulk endpoint is unsupported.
				if start == 0 && errors.Is(bErr, qase.ErrNotFound) {
					if sErr := createOneByOne(createJobs); sErr != nil {
						return partialReturn("create-case", sErr)
					}
					break
				}
				return partialReturn("create-case", bErr)
			}
			for i, job := range chunk {
				recordCreatedCase(job, ids[i])
			}
		}
	}

	// 2b. Update modified cases concurrently with a bounded worker pool.
	if len(updateJobs) > 0 {
		var (
			wg                  sync.WaitGroup
			firstErr            error
			errMu               sync.Mutex
			updatedN            atomic.Int64
			sem                 = make(chan struct{}, syncWorkerCount)
			workCtx, workCancel = context.WithCancel(ctx)
		)
		for _, job := range updateJobs {
			if workCtx.Err() != nil {
				break
			}
			sem <- struct{}{}
			wg.Add(1)
			go func(j caseJob) {
				defer wg.Done()
				defer func() { <-sem }()
				if uErr := client.UpdateCase(workCtx, project, j.tc.ID, *j.tc, j.suiteID); uErr != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = uErr
						workCancel()
					}
					errMu.Unlock()
					return
				}
				partial := qase.BuildBaseline(project, baseline.RootSuiteID, qase.ExportDocument{
					Suites: []qase.ExportSuite{{ID: j.suiteID, Cases: []qase.ExportCase{*j.tc}}},
				})
				if cb, ok := partial.Cases[j.tc.ID]; ok {
					baselineMu.Lock()
					baseline.Cases[j.tc.ID] = cb
					baselineMu.Unlock()
				}
				updatedN.Add(1)
			}(job)
		}
		wg.Wait()
		workCancel()
		if firstErr == nil && ctx.Err() != nil {
			firstErr = ctx.Err()
		}
		if n := int(updatedN.Load()); n > 0 {
			mutated = true
			res.CasesUpdated = n
		}
		if firstErr != nil {
			return partialReturn("update-case", firstErr)
		}
	}

	// 3. Optional deletions: cases concurrently, then suites strictly leaf-first.
	if includeDeletes {
		if len(plan.CasesToDelete) > 0 {
			var (
				wg                sync.WaitGroup
				firstErr          error
				errMu             sync.Mutex
				deletedN          atomic.Int64
				sem               = make(chan struct{}, syncWorkerCount)
				delCtx, delCancel = context.WithCancel(ctx)
			)
			for _, it := range plan.CasesToDelete {
				if delCtx.Err() != nil {
					break
				}
				sem <- struct{}{}
				wg.Add(1)
				go func(caseID int64) {
					defer wg.Done()
					defer func() { <-sem }()
					if dErr := client.DeleteCase(delCtx, project, caseID); dErr != nil {
						errMu.Lock()
						if firstErr == nil {
							firstErr = dErr
							delCancel()
						}
						errMu.Unlock()
						return
					}
					baselineMu.Lock()
					delete(baseline.Cases, caseID)
					baselineMu.Unlock()
					deletedN.Add(1)
				}(it.ID)
			}
			wg.Wait()
			delCancel()
			if firstErr == nil && ctx.Err() != nil {
				firstErr = ctx.Err()
			}
			if n := int(deletedN.Load()); n > 0 {
				mutated = true
				res.CasesDeleted = n
			}
			if firstErr != nil {
				return partialReturn("delete-case", firstErr)
			}
		}

		// plan.SuitesToDelete is already sorted strictly leaf-first.
		for _, it := range plan.SuitesToDelete {
			if dErr := client.DeleteSuite(ctx, project, it.ID); dErr != nil {
				return partialReturn("delete-suite", dErr)
			}
			delete(baseline.Suites, it.ID)
			mutated = true
			res.SuitesDeleted++
		}
	}

	slog.Info("qase sync applied",
		"project", project,
		"casesCreated", res.CasesCreated,
		"casesUpdated", res.CasesUpdated,
		"casesDeleted", res.CasesDeleted,
		"suitesCreated", res.SuitesCreated,
		"suitesUpdated", res.SuitesUpdated,
		"suitesDeleted", res.SuitesDeleted,
	)
	return res, nil
}
