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
	if snap.BugsLogged != 1 || snap.XP != 10 || snap.CurrentStreak != 1 {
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
}
