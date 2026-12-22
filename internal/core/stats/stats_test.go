package stats

import (
	"testing"
	"time"
)

func TestStatsStreaksLevelsAndBadges(t *testing.T) {
	dir := t.TempDir()
	day1 := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 12, 21, 1, 30, 0, 0, time.UTC)
	day3 := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	snap, err := RecordEvent(dir, EventBugLogged, day1)
	if err != nil {
		t.Fatalf("RecordEvent bug_logged: %v", err)
	}
	if snap.BugsLogged != 1 || snap.XP < 10 || snap.CurrentStreak != 1 {
		t.Fatalf("unexpected snap after day1: %+v", snap)
	}
	if len(snap.NewBadges) != 1 || snap.NewBadges[0] != "first-blood" {
		t.Fatalf("expected first-blood badge, got %+v", snap.NewBadges)
	}

	// Same day does not double-count streak.
	snap, err = RecordEvent(dir, EventBugLinked, day1)
	if err != nil {
		t.Fatal(err)
	}
	if snap.CurrentStreak != 1 || snap.BugsLinked != 1 {
		t.Fatalf("expected streak=1 on same day, got %+v", snap)
	}

	// Consecutive day increments streak.
	snap, err = RecordEvent(dir, EventCriticalBugClosed, day2)
	if err != nil {
		t.Fatal(err)
	}
	if snap.CurrentStreak != 2 || snap.CriticalBugsClosed != 1 {
		t.Fatalf("expected streak=2 on day2, got %+v", snap)
	}

	// Day 3 + release shipped reaches level 2 (Bug Hunter) and unlocks On a Roll + Ship It.
	snap, err = RecordEvent(dir, EventReleaseShipped, day3)
	if err != nil {
		t.Fatal(err)
	}
	if snap.CurrentStreak != 3 || snap.BestStreak != 3 || snap.ReleasesShipped != 1 {
		t.Fatalf("unexpected streak/ship state: %+v", snap)
	}
	if snap.Level.Level < 2 {
		t.Fatalf("expected level >= 2 after shipping release, got %+v", snap.Level)
	}

	// Reset clears everything cleanly.
	afterReset, err := Reset(dir)
	if err != nil {
		t.Fatal(err)
	}
	if afterReset.XP != 0 || afterReset.BugsLogged != 0 || afterReset.UnlockedCount != 0 {
		t.Fatalf("expected cleared stats after reset, got %+v", afterReset)
	}
	if len(afterReset.Quests) != 3 {
		t.Fatalf("expected 3 daily quests, got %d", len(afterReset.Quests))
	}
	if afterReset.Wrapped.Archetype == "" {
		t.Fatalf("expected wrapped archetype populated")
	}
	if afterReset.Story.Stage != 1 || afterReset.Story.TotalStages != len(storyChapters) {
		t.Fatalf("expected story reset to stage 1, got %+v", afterReset.Story)
	}
}

func TestStoryQuestProgression(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	snap := Load(dir)
	if snap.Story.Stage != 1 || snap.Story.Completed {
		t.Fatalf("expected initial stage 1, got %+v", snap.Story)
	}

	// Complete Chapter 1 objectives: 1 bug, 1 screenshot, 1 test case.
	snap, err := RecordEvent(dir, EventBugLogged, now)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Story.Stage != 1 {
		t.Fatalf("should still be on stage 1 after 1/3 objectives, got %d", snap.Story.Stage)
	}

	snap, err = RecordEvent(dir, EventScreenshotAdded, now)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Story.Stage != 1 {
		t.Fatalf("should still be on stage 1 after 2/3 objectives, got %d", snap.Story.Stage)
	}

	xpBeforeFinish := snap.XP
	snap, err = RecordEvent(dir, EventCaseExecuted, now)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Story.Stage != 2 {
		t.Fatalf("expected advancement to stage 2 after completing all stage 1 objectives, got %d", snap.Story.Stage)
	}
	// Must include case_executed (5) + st-1-case (10) + ch-1 reward (30) = at least +45 XP.
	if snap.XP-xpBeforeFinish < 45 {
		t.Fatalf("expected chapter completion bonus XP, got delta=%d", snap.XP-xpBeforeFinish)
	}

	// Recording another screenshot must not re-award Chapter 1 bonus.
	xpStage2 := snap.XP
	snap, err = RecordEvent(dir, EventScreenshotAdded, now)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Story.Stage != 2 {
		t.Fatalf("expected to remain on stage 2, got %d", snap.Story.Stage)
	}
	if snap.XP-xpStage2 > 50 {
		t.Fatalf("unexpected duplicate chapter XP awarded: delta=%d", snap.XP-xpStage2)
	}
}
