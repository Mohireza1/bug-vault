package vault

import (
	"errors"
	"testing"
)

func TestStandardsEnforcementAndFinishGate(t *testing.T) {
	parent := t.TempDir()
	entry, err := CreateVault(parent, "GameProj", "qa-standard")
	if err != nil {
		t.Fatal(err)
	}

	// Default checklist is loaded automatically.
	items := ReadStandards(entry.Path)
	if len(items) != 9 {
		t.Fatalf("expected 9 default standards, got %d", len(items))
	}

	// Cannot finish initially (standards incomplete).
	if _, err := FinishProject(entry.Path); !errors.Is(err, ErrProjectNotReady) {
		t.Fatalf("expected ErrProjectNotReady, got %v", err)
	}

	// Add an open bug.
	bugLine := "- [ ] Crash on shop open [severity:: high] [priority:: p1] [created:: 2026-12-19 10:00]\n"
	if err := WriteFile(entry.Path, "bugs/tracker.bugs.md", bugLine); err != nil {
		t.Fatal(err)
	}

	// Complete all standards and subtasks (parent with unchecked subtask must stay incomplete).
	items[6].Done = true // Header and Footer has unchecked subtask "Microphone and stuff"
	saved, err := SaveStandards(entry.Path, items)
	if err != nil {
		t.Fatal(err)
	}
	if saved[6].Done {
		t.Fatal("parent with unchecked subtask must not be marked done")
	}

	// Completing all subtasks must NOT auto-check the parent item, and unchecking
	// a parent with all subtasks done must persist as false.
	saved[6].Done = false
	for j := range saved[6].Subtasks {
		saved[6].Subtasks[j].Done = true
	}
	res, err := SaveStandards(entry.Path, saved)
	if err != nil {
		t.Fatal(err)
	}
	if res[6].Done {
		t.Fatal("completing all subtasks must not auto-check parent standard")
	}

	for i := range saved {
		saved[i].Done = true
		for j := range saved[i].Subtasks {
			saved[i].Subtasks[j].Done = true
		}
	}
	if _, err := SaveStandards(entry.Path, saved); err != nil {
		t.Fatal(err)
	}

	// Still blocked because 1 bug is open.
	status, err := EvaluateReadiness(entry.Path)
	if err != nil {
		t.Fatal(err)
	}
	if status.OpenBugs != 1 || status.Ready {
		t.Fatalf("expected blocked by 1 open bug, got %+v", status)
	}
	if _, err := FinishProject(entry.Path); !errors.Is(err, ErrProjectNotReady) {
		t.Fatalf("expected ErrProjectNotReady with open bug, got %v", err)
	}

	// Close the bug -> now project can be finished!
	doneLine := "- [x] Crash on shop open [severity:: high] [priority:: p1] [created:: 2026-12-19 10:00] [completed:: 2026-12-19 11:00]\n"
	if err := WriteFile(entry.Path, "bugs/tracker.bugs.md", doneLine); err != nil {
		t.Fatal(err)
	}
	finished, err := FinishProject(entry.Path)
	if err != nil {
		t.Fatalf("expected FinishProject to succeed: %v", err)
	}
	if !finished.Ready || finished.FinishedAt == "" {
		t.Fatalf("unexpected finished state: %+v", finished)
	}

	// Reopen clears FinishedAt.
	reopened, err := ReopenProject(entry.Path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.FinishedAt != "" {
		t.Fatalf("expected FinishedAt cleared, got %q", reopened.FinishedAt)
	}
}

func TestNormalizeStandardsGuaranteesUniqueIDs(t *testing.T) {
	items := normalizeStandards([]StandardItem{
		{
			ID:    "",
			Title: "Shop Tab",
			Subtasks: []StandardSubtask{
				{ID: "", Title: "Buy"},
				{ID: "", Title: "Buy"},
			},
		},
		{
			ID:    "",
			Title: "Shop Tab",
		},
	})
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[0].ID == "" || items[1].ID == "" || items[0].ID == items[1].ID {
		t.Fatalf("expected unique non-empty item IDs, got %q and %q", items[0].ID, items[1].ID)
	}
	if len(items[0].Subtasks) != 2 {
		t.Fatalf("expected 2 subtasks, got %d", len(items[0].Subtasks))
	}
	s0, s1 := items[0].Subtasks[0].ID, items[0].Subtasks[1].ID
	if s0 == "" || s1 == "" || s0 == s1 {
		t.Fatalf("expected unique non-empty subtask IDs, got %q and %q", s0, s1)
	}
}
