package services

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/qase"
	"bug-vault/internal/core/vault"
)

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
// to Qase, assigns real Qase IDs back into targetRelPath, and updates the sync baseline.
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
			if mapped, ok := suiteIDMap[effParent]; ok {
				effParent = mapped
			}

			oldSuiteID := su.ID
			if _, exists := baseline.Suites[oldSuiteID]; !exists || oldSuiteID <= 0 {
				newID, err := client.CreateSuite(ctx, project, *su, effParent)
				if err != nil {
					return err
				}
				suiteIDMap[oldSuiteID] = newID
				su.ID = newID
				res.SuitesCreated++
			} else if updateSetSuite[oldSuiteID] {
				if err := client.UpdateSuite(ctx, project, oldSuiteID, *su, effParent); err != nil {
					return err
				}
				res.SuitesUpdated++
			}

			if len(su.Suites) > 0 {
				if err := walkSuites(su.Suites, su.ID); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walkSuites(doc.Suites, baseline.RootSuiteID); err != nil {
		slog.Error("qase sync suite phase failed", "project", project, "err", err)
		return res, mapQaseError(err)
	}

	// 2. Walk suites to create new cases & update modified cases using real Qase suite IDs.
	var walkCases func(list []qase.ExportSuite) error
	walkCases = func(list []qase.ExportSuite) error {
		for i := range list {
			su := &list[i]
			targetSuiteID := su.ID
			if targetSuiteID <= 0 && baseline.RootSuiteID > 0 {
				targetSuiteID = baseline.RootSuiteID
			}
			for j := range su.Cases {
				tc := &su.Cases[j]
				if _, exists := baseline.Cases[tc.ID]; !exists || tc.ID <= 0 {
					newID, err := client.CreateCase(ctx, project, *tc, targetSuiteID)
					if err != nil {
						return err
					}
					tc.ID = newID
					res.CasesCreated++
				} else if updateSetCase[tc.ID] {
					if err := client.UpdateCase(ctx, project, tc.ID, *tc, targetSuiteID); err != nil {
						return err
					}
					res.CasesUpdated++
				}
			}
			if len(su.Suites) > 0 {
				if err := walkCases(su.Suites); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walkCases(doc.Suites); err != nil {
		slog.Error("qase sync case phase failed", "project", project, "err", err)
		return res, mapQaseError(err)
	}

	// 3. Optional deletions: cases first, then suites (reverse order).
	if includeDeletes {
		for _, it := range plan.CasesToDelete {
			if err := client.DeleteCase(ctx, project, it.ID); err != nil {
				slog.Error("qase sync delete case failed", "caseId", it.ID, "err", err)
				return res, mapQaseError(err)
			}
			res.CasesDeleted++
		}
		for i := len(plan.SuitesToDelete) - 1; i >= 0; i-- {
			it := plan.SuitesToDelete[i]
			if err := client.DeleteSuite(ctx, project, it.ID); err != nil {
				slog.Error("qase sync delete suite failed", "suiteId", it.ID, "err", err)
				return res, mapQaseError(err)
			}
			res.SuitesDeleted++
		}
	}

	// 4. Write back updated local *.cases.json (with real assigned Qase IDs) & save new baseline.
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return res, apperr.New(apperr.KindIO, err.Error())
	}
	updatedText := strings.TrimSpace(string(b)) + "\n"
	if err := vault.WriteFile(active, targetRelPath, updatedText); err != nil {
		return res, mapVaultError(err)
	}
	if err := qase.SaveSyncBaseline(active, targetRelPath, qase.BuildBaseline(project, baseline.RootSuiteID, doc)); err != nil {
		slog.Warn("update qase sync baseline failed", "path", targetRelPath, "err", err)
	}
	res.UpdatedText = updatedText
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
