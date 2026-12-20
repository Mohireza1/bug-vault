package qase

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const syncFileName = "qase-sync.json"

var syncStoreMu sync.Mutex

// SyncStore maps vault-relative *.cases.json paths to their Qase pull baseline.
// Stored at <vaultPath>/.bugvault/qase-sync.json so *.cases.json stays pure Qase schema.
type SyncStore map[string]SyncBaseline

// SuiteBaseline records the last-synced state of a Qase suite.
type SuiteBaseline struct {
	Hash     string `json:"hash"`
	ParentID int64  `json:"parentId"`
	Title    string `json:"title"`
}

// CaseBaseline records the last-synced state of a Qase test case.
type CaseBaseline struct {
	Hash    string `json:"hash"`
	SuiteID int64  `json:"suiteId"`
	Title   string `json:"title"`
}

// SyncBaseline tracks the Qase project, parent suite, and entity hashes from the last pull/sync.
type SyncBaseline struct {
	ProjectCode  string                   `json:"projectCode"`
	RootSuiteID  int64                    `json:"rootSuiteId"`
	LastPulledAt string                   `json:"lastPulledAt"`
	Suites       map[int64]SuiteBaseline  `json:"suites"`
	Cases        map[int64]CaseBaseline   `json:"cases"`
}

// SyncDiffItem describes a single suite or case change in a SyncPlan.
type SyncDiffItem struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	ParentID int64  `json:"parentId"`
}

// SyncPlan is the offline diff between local *.cases.json and the last synced baseline.
type SyncPlan struct {
	HasBaseline     bool           `json:"hasBaseline"`
	ProjectCode     string         `json:"projectCode"`
	RootSuiteID     int64          `json:"rootSuiteId"`
	LastPulledAt    string         `json:"lastPulledAt"`
	SuitesToCreate  []SyncDiffItem `json:"suitesToCreate"`
	SuitesToUpdate  []SyncDiffItem `json:"suitesToUpdate"`
	SuitesToDelete  []SyncDiffItem `json:"suitesToDelete"`
	CasesToCreate   []SyncDiffItem `json:"casesToCreate"`
	CasesToUpdate   []SyncDiffItem `json:"casesToUpdate"`
	CasesToDelete   []SyncDiffItem `json:"casesToDelete"`
	UnchangedSuites int            `json:"unchangedSuites"`
	UnchangedCases  int            `json:"unchangedCases"`
}

// SyncApplyResult summarizes what ApplySync actually pushed to Qase.
type SyncApplyResult struct {
	SuitesCreated int    `json:"suitesCreated"`
	SuitesUpdated int    `json:"suitesUpdated"`
	SuitesDeleted int    `json:"suitesDeleted"`
	CasesCreated  int    `json:"casesCreated"`
	CasesUpdated  int    `json:"casesUpdated"`
	CasesDeleted  int    `json:"casesDeleted"`
	UpdatedText   string `json:"updatedText"`
	PartialError  string `json:"partialError,omitempty"`
}

// LoadSyncBaseline returns the saved baseline for relPath inside vaultPath.
func LoadSyncBaseline(vaultPath, relPath string) (SyncBaseline, bool) {
	syncStoreMu.Lock()
	defer syncStoreMu.Unlock()
	store := loadSyncStore(vaultPath)
	b, ok := store[normalizeRelKey(relPath)]
	return b, ok
}

// SaveSyncBaseline persists the baseline for relPath atomically in <vaultPath>/.bugvault/qase-sync.json.
func SaveSyncBaseline(vaultPath, relPath string, baseline SyncBaseline) error {
	syncStoreMu.Lock()
	defer syncStoreMu.Unlock()
	store := loadSyncStore(vaultPath)
	store[normalizeRelKey(relPath)] = baseline
	return saveSyncStore(vaultPath, store)
}

// BuildBaseline computes canonical hashes for every suite and case in doc.
func BuildBaseline(projectCode string, rootSuiteID int64, doc ExportDocument) SyncBaseline {
	b := SyncBaseline{
		ProjectCode:  strings.ToUpper(strings.TrimSpace(projectCode)),
		RootSuiteID:  rootSuiteID,
		LastPulledAt: time.Now().UTC().Format(time.RFC3339),
		Suites:       map[int64]SuiteBaseline{},
		Cases:        map[int64]CaseBaseline{},
	}

	var walk func(list []ExportSuite, parentID int64)
	walk = func(list []ExportSuite, parentID int64) {
		for _, s := range list {
			if s.ID > 0 {
				b.Suites[s.ID] = SuiteBaseline{
					Hash:     hashSuite(s, parentID),
					ParentID: parentID,
					Title:    s.Title,
				}
			}
			for _, c := range s.Cases {
				if c.ID > 0 {
					b.Cases[c.ID] = CaseBaseline{
						Hash:    hashCase(c, s.ID),
						SuiteID: s.ID,
						Title:   c.Title,
					}
				}
			}
			if len(s.Suites) > 0 {
				walk(s.Suites, s.ID)
			}
		}
	}
	walk(doc.Suites, rootSuiteID)
	return b
}

// ComputeSyncPlan calculates the minimal create/update/delete diff between doc and baseline.
func ComputeSyncPlan(baseline SyncBaseline, doc ExportDocument) SyncPlan {
	plan := SyncPlan{
		HasBaseline:    true,
		ProjectCode:    baseline.ProjectCode,
		RootSuiteID:    baseline.RootSuiteID,
		LastPulledAt:   baseline.LastPulledAt,
		SuitesToCreate: []SyncDiffItem{},
		SuitesToUpdate: []SyncDiffItem{},
		SuitesToDelete: []SyncDiffItem{},
		CasesToCreate:  []SyncDiffItem{},
		CasesToUpdate:  []SyncDiffItem{},
		CasesToDelete:  []SyncDiffItem{},
	}

	seenSuites := map[int64]bool{}
	seenCases := map[int64]bool{}

	var walk func(list []ExportSuite, parentID int64)
	walk = func(list []ExportSuite, parentID int64) {
		for _, s := range list {
			effectiveParent := parentID
			if effectiveParent == 0 && baseline.RootSuiteID > 0 && s.ID != baseline.RootSuiteID {
				effectiveParent = baseline.RootSuiteID
			}
			// Keep the original root suite's parent as-is when already tracked.
			if prev, exists := baseline.Suites[s.ID]; exists && s.ID == baseline.RootSuiteID {
				effectiveParent = prev.ParentID
			}

			if prev, exists := baseline.Suites[s.ID]; !exists || s.ID <= 0 {
				plan.SuitesToCreate = append(plan.SuitesToCreate, SyncDiffItem{
					ID:       s.ID,
					Title:    s.Title,
					ParentID: effectiveParent,
				})
			} else {
				seenSuites[s.ID] = true
				if prev.Hash != hashSuite(s, effectiveParent) {
					plan.SuitesToUpdate = append(plan.SuitesToUpdate, SyncDiffItem{
						ID:       s.ID,
						Title:    s.Title,
						ParentID: effectiveParent,
					})
				} else {
					plan.UnchangedSuites++
				}
			}

			caseSuiteID := s.ID
			if caseSuiteID <= 0 && baseline.RootSuiteID > 0 {
				caseSuiteID = baseline.RootSuiteID
			}
			for _, c := range s.Cases {
				if prev, exists := baseline.Cases[c.ID]; !exists || c.ID <= 0 {
					plan.CasesToCreate = append(plan.CasesToCreate, SyncDiffItem{
						ID:       c.ID,
						Title:    c.Title,
						ParentID: caseSuiteID,
					})
				} else {
					seenCases[c.ID] = true
					if prev.Hash != hashCase(c, caseSuiteID) {
						plan.CasesToUpdate = append(plan.CasesToUpdate, SyncDiffItem{
							ID:       c.ID,
							Title:    c.Title,
							ParentID: caseSuiteID,
						})
					} else {
						plan.UnchangedCases++
					}
				}
			}

			if len(s.Suites) > 0 {
				walk(s.Suites, s.ID)
			}
		}
	}
	walk(doc.Suites, baseline.RootSuiteID)

	for id, sb := range baseline.Suites {
		if !seenSuites[id] {
			plan.SuitesToDelete = append(plan.SuitesToDelete, SyncDiffItem{
				ID:       id,
				Title:    sb.Title,
				ParentID: sb.ParentID,
			})
		}
	}
	// Guarantee leaf-first deterministic deletion order (children before parents).
	sortSuitesLeafFirst(plan.SuitesToDelete, baseline.Suites)
	for id, cb := range baseline.Cases {
		if !seenCases[id] {
			plan.CasesToDelete = append(plan.CasesToDelete, SyncDiffItem{
				ID:       id,
				Title:    cb.Title,
				ParentID: cb.SuiteID,
			})
		}
	}
	sort.Slice(plan.CasesToDelete, func(i, j int) bool {
		return plan.CasesToDelete[i].ID < plan.CasesToDelete[j].ID
	})
	return plan
}

func sortSuitesLeafFirst(items []SyncDiffItem, suites map[int64]SuiteBaseline) {
	depthOf := func(id int64) int {
		depth := 0
		cur := id
		seen := map[int64]bool{}
		for {
			if seen[cur] {
				break
			}
			seen[cur] = true
			sb, ok := suites[cur]
			if !ok || sb.ParentID <= 0 {
				break
			}
			if _, parentExists := suites[sb.ParentID]; !parentExists {
				break
			}
			depth++
			cur = sb.ParentID
		}
		return depth
	}
	sort.Slice(items, func(i, j int) bool {
		di, dj := depthOf(items[i].ID), depthOf(items[j].ID)
		if di != dj {
			return di > dj
		}
		return items[i].ID > items[j].ID
	})
}

func hashSuite(s ExportSuite, parentID int64) string {
	canonical := struct {
		Title         string `json:"title"`
		Description   string `json:"description"`
		Preconditions string `json:"preconditions"`
		ParentID      int64  `json:"parentId"`
	}{
		Title:         strings.TrimSpace(s.Title),
		Description:   strings.TrimSpace(s.Description),
		Preconditions: strings.TrimSpace(s.Preconditions),
		ParentID:      parentID,
	}
	return sha256JSON(canonical)
}

func hashCase(c ExportCase, suiteID int64) string {
	strVal := func(p *string) string {
		if p == nil {
			return ""
		}
		return strings.TrimSpace(*p)
	}
	steps := c.Steps
	if steps == nil {
		steps = []ExportStep{}
	}
	tags := c.Tags
	if tags == nil {
		tags = []string{}
	}
	canonical := struct {
		Title          string       `json:"title"`
		Description    string       `json:"description"`
		Preconditions  string       `json:"preconditions"`
		Postconditions string       `json:"postconditions"`
		Priority       string       `json:"priority"`
		Severity       string       `json:"severity"`
		Type           string       `json:"type"`
		Behavior       string       `json:"behavior"`
		Automation     string       `json:"automation"`
		Status         string       `json:"status"`
		IsFlaky        string       `json:"is_flaky"`
		Layer          string       `json:"layer"`
		StepsType      string       `json:"steps_type"`
		Steps          []ExportStep `json:"steps"`
		Tags           []string     `json:"tags"`
		IsMuted        string       `json:"is_muted"`
		SuiteID        int64        `json:"suite_id"`
	}{
		Title:          strings.TrimSpace(c.Title),
		Description:    strVal(c.Description),
		Preconditions:  strVal(c.Preconditions),
		Postconditions: strVal(c.Postconditions),
		Priority:       c.Priority,
		Severity:       c.Severity,
		Type:           c.Type,
		Behavior:       c.Behavior,
		Automation:     c.Automation,
		Status:         c.Status,
		IsFlaky:        c.IsFlaky,
		Layer:          c.Layer,
		StepsType:      c.StepsType,
		Steps:          steps,
		Tags:           tags,
		IsMuted:        c.IsMuted,
		SuiteID:        suiteID,
	}
	return sha256JSON(canonical)
}

func sha256JSON(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func normalizeRelKey(relPath string) string {
	return strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
}

func loadSyncStore(vaultPath string) SyncStore {
	path := filepath.Join(vaultPath, ".bugvault", syncFileName)
	b, err := os.ReadFile(path)
	if err != nil {
		return SyncStore{}
	}
	var store SyncStore
	if err := json.Unmarshal(b, &store); err != nil || store == nil {
		return SyncStore{}
	}
	return store
}

func saveSyncStore(vaultPath string, store SyncStore) error {
	dir := filepath.Join(vaultPath, ".bugvault")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create .bugvault dir: %w", err)
	}
	b, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal qase sync store: %w", err)
	}
	target := filepath.Join(dir, syncFileName)
	tmp, err := os.CreateTemp(dir, "qase-sync-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp qase sync store: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write qase sync store: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close qase sync store: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return fmt.Errorf("commit qase sync store: %w", err)
	}
	cleanup = false
	return nil
}
