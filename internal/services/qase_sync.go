package services

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/qase"
	"bug-vault/internal/core/vault"
)

const syncWorkerCount = 3

// SyncPreview computes an instant offline diff between localJSON and the last
// pulled Qase baseline stored in .bugvault/qase-sync.json (0 API calls).
func (s *QaseService) SyncPreview(targetRelPath, localJSON string) (qase.SyncPlan, error) {
	s.mu.Lock()
	active := vault.LoadRegistry(s.dataDir).ActivePath
	s.mu.Unlock()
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
	return qase.ComputeSyncPlan(baseline, doc), nil
}

// ApplySync pushes only changed/added (and optionally deleted) suites and cases
// to Qase with crash/retry-safe partial checkpointing, deterministic leaf-first
// suite deletion order, and bounded concurrency for case updates & deletes.
func (s *QaseService) ApplySync(targetRelPath, localJSON string, includeDeletes bool) (qase.SyncApplyResult, error) {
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
	suiteIDMap := map[int64]int64{} // localSuiteID -> real Qase suiteID
	project := baseline.ProjectCode
	mutated := false
	completed := false

	// Track partial progress so if an error occurs mid-sync, already-created IDs
	// and updated hashes are still checkpointed to disk (preventing duplicates on retry).
	checkpoint := func() {
		if !mutated {
			return
		}
		b, mErr := json.MarshalIndent(doc, "", "  ")
		if mErr != nil {
			slog.Warn("checkpoint marshal failed", "err", mErr)
			return
		}
		updatedText := strings.TrimSpace(string(b)) + "\n"
		if wErr := vault.WriteFile(active, targetRelPath, updatedText); wErr != nil {
			slog.Warn("checkpoint write failed", "path", targetRelPath, "err", wErr)
			return
		}
		res.UpdatedText = updatedText
		if completed {
			if bErr := qase.SaveSyncBaseline(active, targetRelPath, qase.BuildBaseline(project, baseline.RootSuiteID, doc)); bErr != nil {
				slog.Warn("update qase sync baseline failed", "path", targetRelPath, "err", bErr)
			}
		} else {
			if bErr := qase.SaveSyncBaseline(active, targetRelPath, baseline); bErr != nil {
				slog.Warn("checkpoint qase sync baseline failed", "path", targetRelPath, "err", bErr)
			}
		}
	}
	defer checkpoint()

	// 1. Walk top-down: create new suites (parents before children) & update modified suites.
	var walkSuites func(list []qase.ExportSuite, parentID int64) error
	walkSuites = func(list []qase.ExportSuite, parentID int64) error {
		for i := range list {
			su := &list[i]
			effParent := parentID
			if effParent == 0 && baseline.RootSuiteID > 0 && su.ID != baseline.RootSuiteID {
				effParent = baseline.RootSuiteID
			}
			if prev, exists := baseline.Suites[su.ID]; exists && su.ID == baseline.RootSuiteID {
				effParent = prev.ParentID
			}
			if mapped, exists := suiteIDMap[effParent]; exists {
				effParent = mapped
			}

			oldSuiteID := su.ID
			if _, exists := baseline.Suites[oldSuiteID]; !exists || oldSuiteID <= 0 {
				newID, cErr := client.CreateSuite(ctx, project, *su, effParent)
				if cErr != nil {
					return cErr
				}
				suiteIDMap[oldSuiteID] = newID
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
		slog.Error("qase sync suite phase failed", "project", project, "err", err)
		return res, mapQaseError(err)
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

	// 2a. Create new cases sequentially so ID write-back & baseline updates stay trivial and exact.
	for _, job := range createJobs {
		newID, cErr := client.CreateCase(ctx, project, *job.tc, job.suiteID)
		if cErr != nil {
			slog.Error("qase sync create case failed", "project", project, "title", job.tc.Title, "err", cErr)
			return res, mapQaseError(cErr)
		}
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

	// 2b. Update modified cases concurrently with a bounded worker pool.
	if len(updateJobs) > 0 {
		var (
			wg        sync.WaitGroup
			firstErr  error
			errMu     sync.Mutex
			updatedN  atomic.Int64
			sem       = make(chan struct{}, syncWorkerCount)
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
				updatedN.Add(1)
			}(job)
		}
		wg.Wait()
		workCancel()
		if n := int(updatedN.Load()); n > 0 {
			mutated = true
			res.CasesUpdated = n
		}
		if firstErr != nil {
			slog.Error("qase sync update case failed", "project", project, "err", firstErr)
			return res, mapQaseError(firstErr)
		}
	}

	// 3. Optional deletions: cases concurrently, then suites strictly leaf-first.
	if includeDeletes {
		if len(plan.CasesToDelete) > 0 {
			var (
				wg       sync.WaitGroup
				firstErr error
				errMu    sync.Mutex
				delMu    sync.Mutex
				deletedN atomic.Int64
				sem      = make(chan struct{}, syncWorkerCount)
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
					delMu.Lock()
					delete(baseline.Cases, caseID)
					delMu.Unlock()
					deletedN.Add(1)
				}(it.ID)
			}
			wg.Wait()
			delCancel()
			if n := int(deletedN.Load()); n > 0 {
				mutated = true
				res.CasesDeleted = n
			}
			if firstErr != nil {
				slog.Error("qase sync delete case failed", "project", project, "err", firstErr)
				return res, mapQaseError(firstErr)
			}
		}

		// plan.SuitesToDelete is already sorted strictly leaf-first.
		for _, it := range plan.SuitesToDelete {
			if dErr := client.DeleteSuite(ctx, project, it.ID); dErr != nil {
				slog.Error("qase sync delete suite failed", "suiteId", it.ID, "err", dErr)
				return res, mapQaseError(dErr)
			}
			delete(baseline.Suites, it.ID)
			mutated = true
			res.SuitesDeleted++
		}
	}

	completed = true
	mutated = true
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
