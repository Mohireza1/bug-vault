package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const standardsFileName = "standards.json"

// ErrProjectNotReady is returned when trying to finish a project with open bugs
// or incomplete standards/subtasks.
var ErrProjectNotReady = errors.New("project is not ready to finish")

// StandardSubtask is a single checkable requirement under a StandardItem.
type StandardSubtask struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// StandardItem is a project-level quality standard checked independently of bugs.
type StandardItem struct {
	ID       string            `json:"id"`
	Title    string            `json:"title"`
	Done     bool              `json:"done"`
	Subtasks []StandardSubtask `json:"subtasks"`
}

// BugFileStatus summarizes open/completed counts for a single *.bugs.md file.
type BugFileStatus struct {
	RelPath string `json:"relPath"`
	Open    int    `json:"open"`
	Done    int    `json:"done"`
}

// ProjectReadiness is the live gate status required before finishing a project.
type ProjectReadiness struct {
	OpenBugs            int             `json:"openBugs"`
	TotalBugs           int             `json:"totalBugs"`
	BugFiles            []BugFileStatus `json:"bugFiles"`
	StandardsDone       int             `json:"standardsDone"`
	StandardsTotal      int             `json:"standardsTotal"`
	SubtasksDone        int             `json:"subtasksDone"`
	SubtasksTotal       int             `json:"subtasksTotal"`
	RequireZeroOpenBugs bool            `json:"requireZeroOpenBugs"`
	Ready               bool            `json:"ready"`
	FinishedAt          string          `json:"finishedAt"`
}

// DefaultStandards returns the standard pre-release QA checklist for each project.
func DefaultStandards() []StandardItem {
	return []StandardItem{
		{ID: "game-tile-start", Title: "Game tile and start", Subtasks: []StandardSubtask{}},
		{ID: "shop-tab", Title: "Shop Tab in Game Panel", Subtasks: []StandardSubtask{}},
		{ID: "xp", Title: "XP", Subtasks: []StandardSubtask{}},
		{ID: "xp-2-5x", Title: "2.5x XP", Subtasks: []StandardSubtask{}},
		{ID: "inside-shop", Title: "Inside shop", Subtasks: []StandardSubtask{}},
		{ID: "durations", Title: "Durations", Subtasks: []StandardSubtask{}},
		{
			ID:    "header-footer",
			Title: "Header and Footer",
			Subtasks: []StandardSubtask{
				{ID: "header-footer-mic", Title: "Microphone and stuff", Done: false},
			},
		},
		{ID: "tutorial", Title: "Tutorial", Subtasks: []StandardSubtask{}},
		{
			ID:    "ux",
			Title: "UX!!!",
			Subtasks: []StandardSubtask{
				{ID: "ux-no-fenglish", Title: "No Fenglish", Done: false},
			},
		},
	}
}

// ReadStandards loads <vaultPath>/.bugvault/standards.json, returning
// DefaultStandards() only when the file does not exist yet.
func ReadStandards(vaultPath string) []StandardItem {
	items, err := readStandardsStrict(vaultPath)
	if err != nil {
		return []StandardItem{}
	}
	return items
}

func readStandardsStrict(vaultPath string) ([]StandardItem, error) {
	path := filepath.Join(vaultPath, metaDirName, standardsFileName)
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultStandards(), nil
		}
		return nil, fmt.Errorf("read standards: %w", err)
	}
	var items []StandardItem
	if err := json.Unmarshal(b, &items); err != nil || items == nil {
		return nil, fmt.Errorf("invalid standards.json: %w", err)
	}
	return normalizeStandards(items), nil
}

// SaveStandards persists the checklist atomically to .bugvault/standards.json.
func SaveStandards(vaultPath string, items []StandardItem) ([]StandardItem, error) {
	normalized := normalizeStandards(items)
	b, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal standards: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(vaultPath, metaDirName, standardsFileName), b, 0o644); err != nil {
		return nil, err
	}
	return normalized, nil
}

// normalizeStandards enforces completion consistency (an item with subtasks is
// complete only when every subtask is done) and guarantees every standard item
// and subtask has a non-empty unique ID so UI keyed lists never crash.
func normalizeStandards(items []StandardItem) []StandardItem {
	out := make([]StandardItem, 0, len(items))
	seenItems := make(map[string]bool, len(items))
	for i, it := range items {
		title := strings.TrimSpace(it.Title)
		if title == "" {
			continue
		}
		itemID := strings.TrimSpace(it.ID)
		if itemID == "" {
			itemID = sanitizeStem(title)
			if itemID == "" {
				itemID = fmt.Sprintf("std-%d", i+1)
			}
		}
		baseItemID := itemID
		for n := 2; seenItems[itemID]; n++ {
			itemID = fmt.Sprintf("%s-%d", baseItemID, n)
		}
		seenItems[itemID] = true

		subs := make([]StandardSubtask, 0, len(it.Subtasks))
		seenSubs := make(map[string]bool, len(it.Subtasks))
		allSubsDone := true
		for j, sub := range it.Subtasks {
			st := strings.TrimSpace(sub.Title)
			if st == "" {
				continue
			}
			subID := strings.TrimSpace(sub.ID)
			if subID == "" {
				stem := sanitizeStem(st)
				if stem == "" {
					stem = fmt.Sprintf("sub-%d", j+1)
				}
				subID = itemID + "-" + stem
			}
			baseSubID := subID
			for n := 2; seenSubs[subID]; n++ {
				subID = fmt.Sprintf("%s-%d", baseSubID, n)
			}
			seenSubs[subID] = true
			if !sub.Done {
				allSubsDone = false
			}
			subs = append(subs, StandardSubtask{ID: subID, Title: st, Done: sub.Done})
		}
		done := it.Done
		if len(subs) > 0 && !allSubsDone {
			done = false
		}
		out = append(out, StandardItem{
			ID:       itemID,
			Title:    title,
			Done:     done,
			Subtasks: subs,
		})
	}
	return out
}

// EvaluateReadiness checks all *.bugs.md files and all standards/subtasks in
// the vault to determine whether the project may be finished.
func EvaluateReadiness(vaultPath string) (ProjectReadiness, error) {
	items, err := readStandardsStrict(vaultPath)
	if err != nil {
		return ProjectReadiness{}, err
	}
	bugFiles, openBugs, totalBugs, err := scanBugFiles(vaultPath)
	if err != nil {
		return ProjectReadiness{}, err
	}

	stdDone := 0
	subDone := 0
	subTotal := 0
	for _, it := range items {
		if it.Done {
			stdDone++
		}
		for _, sub := range it.Subtasks {
			subTotal++
			if sub.Done {
				subDone++
			}
		}
	}

	finishedAt := ""
	requireZeroOpen := true
	if m, err := readMeta(vaultPath); err == nil {
		finishedAt = m.FinishedAt
		if m.RequireZeroOpenBugs != nil {
			requireZeroOpen = *m.RequireZeroOpenBugs
		}
	}

	bugsOK := !requireZeroOpen || openBugs == 0
	ready := bugsOK && (len(items) == 0 || stdDone == len(items))
	return ProjectReadiness{
		OpenBugs:            openBugs,
		TotalBugs:           totalBugs,
		BugFiles:            bugFiles,
		StandardsDone:       stdDone,
		StandardsTotal:      len(items),
		SubtasksDone:        subDone,
		SubtasksTotal:       subTotal,
		RequireZeroOpenBugs: requireZeroOpen,
		Ready:               ready,
		FinishedAt:          finishedAt,
	}, nil
}

// FinishProject enforces all readiness gates and stamps finishedAt in vault.json.
func FinishProject(vaultPath string) (ProjectReadiness, error) {
	status, err := EvaluateReadiness(vaultPath)
	if err != nil {
		return ProjectReadiness{}, err
	}
	if !status.Ready {
		return status, ErrProjectNotReady
	}
	m, err := readMeta(vaultPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return ProjectReadiness{}, fmt.Errorf("read vault metadata: %w", err)
		}
		m = Meta{Name: filepath.Base(vaultPath), Template: "existing"}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	m.FinishedAt = now
	if err := writeMeta(vaultPath, m); err != nil {
		return ProjectReadiness{}, err
	}
	status.FinishedAt = now
	return status, nil
}

// ReopenProject clears finishedAt on the vault.
func ReopenProject(vaultPath string) (ProjectReadiness, error) {
	m, err := readMeta(vaultPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return ProjectReadiness{}, fmt.Errorf("read vault metadata: %w", err)
	}
	if err == nil {
		m.FinishedAt = ""
		if err := writeMeta(vaultPath, m); err != nil {
			return ProjectReadiness{}, err
		}
	}
	return EvaluateReadiness(vaultPath)
}

func scanBugFiles(vaultPath string) (files []BugFileStatus, openTotal, allTotal int, err error) {
	files = []BugFileStatus{}
	root := filepath.Clean(vaultPath)
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != root && isIgnoredDirName(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".bugs.md") {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		open, done := countBugLines(string(data))
		rel, _ := filepath.Rel(root, path)
		files = append(files, BugFileStatus{
			RelPath: filepath.ToSlash(rel),
			Open:    open,
			Done:    done,
		})
		openTotal += open
		allTotal += open + done
		return nil
	})
	return files, openTotal, allTotal, err
}

func countBugLines(content string) (open, done int) {
	inFence := false
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || len(trimmed) < 5 {
			continue
		}
		bullet := trimmed[0]
		if (bullet != '-' && bullet != '*' && bullet != '+') || trimmed[1] != ' ' {
			continue
		}
		rest := strings.TrimSpace(trimmed[2:])
		if !strings.HasPrefix(rest, "[") || len(rest) < 3 || rest[2] != ']' {
			continue
		}
		if len(rest) > 3 && rest[3] != ' ' && rest[3] != '\t' {
			continue
		}
		switch rest[1] {
		case ' ':
			open++
		case 'x', 'X':
			done++
		}
	}
	return open, done
}

// countTopLevelOpenTasks counts unindented open task checkboxes (`- [ ] ...`)
// outside fenced code blocks so indented subtasks are not double-counted.
func countTopLevelOpenTasks(content string) int {
	inFence := false
	open := 0
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || len(line) < 5 {
			continue
		}
		// Skip indented lines (subtasks).
		if line[0] == ' ' || line[0] == '\t' {
			continue
		}
		bullet := line[0]
		if (bullet != '-' && bullet != '*' && bullet != '+') || line[1] != ' ' {
			continue
		}
		rest := strings.TrimSpace(line[2:])
		if !strings.HasPrefix(rest, "[") || len(rest) < 3 || rest[2] != ']' {
			continue
		}
		if len(rest) > 3 && rest[3] != ' ' && rest[3] != '\t' {
			continue
		}
		if rest[1] == ' ' {
			open++
		}
	}
	return open
}
