// Package stats tracks optional, local-only QA gamification stats (streaks,
// XP/levels, counters, and quiet badges) in <AppData>/BugVault/stats.json.
// Keeping this outside vaults ensures project Git histories stay clean.
package stats

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"bug-vault/internal/platform"
)

const statsFileName = "stats.json"

var mu sync.Mutex

// Event names accepted by RecordEvent.
const (
	EventBugLogged         = "bug_logged"
	EventBugClosed         = "bug_closed"
	EventCriticalBugClosed = "critical_bug_closed"
	EventBugLinked         = "bug_linked"
	EventScreenshotAdded   = "screenshot_added"
	EventCaseExecuted      = "case_executed"
	EventCleanSweep        = "clean_sweep"
	EventReleaseShipped    = "release_shipped"
)

// Badge describes an unlockable achievement.
type Badge struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Unlocked    bool   `json:"unlocked"`
}

// LevelInfo describes the user's current XP progression level.
type LevelInfo struct {
	Level     int    `json:"level"`
	Title     string `json:"title"`
	XP        int    `json:"xp"`
	LevelMin  int    `json:"levelMin"`
	LevelNext int    `json:"levelNext"`
}

// State is the raw persisted stats stored in <dataDir>/stats.json.
type State struct {
	XP                 int      `json:"xp"`
	BugsLogged         int      `json:"bugsLogged"`
	BugsClosed         int      `json:"bugsClosed"`
	CriticalBugsClosed int      `json:"criticalBugsClosed"`
	BugsLinked         int      `json:"bugsLinked"`
	ScreenshotsAdded   int      `json:"screenshotsAdded"`
	CasesExecuted      int      `json:"casesExecuted"`
	CleanSweeps        int      `json:"cleanSweeps"`
	ReleasesShipped    int      `json:"releasesShipped"`
	NightOwlActions    int      `json:"nightOwlActions"`
	CurrentStreak      int      `json:"currentStreak"`
	BestStreak         int      `json:"bestStreak"`
	LastActiveDate     string   `json:"lastActiveDate"`
	UnlockedBadges     []string `json:"unlockedBadges"`
}

// Snapshot is the derived UI view returned to the frontend.
type Snapshot struct {
	State
	Level         LevelInfo `json:"level"`
	Badges        []Badge   `json:"badges"`
	UnlockedCount int       `json:"unlockedCount"`
	NewBadges     []string  `json:"newBadges"`
}

type levelThreshold struct {
	level int
	minXP int
	title string
}

var levels = []levelThreshold{
	{1, 0, "Tester"},
	{2, 100, "Bug Hunter"},
	{3, 300, "QA Detective"},
	{4, 700, "Release Guardian"},
	{5, 1400, "Zero-Bug Legend"},
}

func computeLevel(xp int) LevelInfo {
	cur := levels[0]
	next := levels[len(levels)-1].minXP
	for i, lv := range levels {
		if xp >= lv.minXP {
			cur = lv
			if i+1 < len(levels) {
				next = levels[i+1].minXP
			} else {
				next = lv.minXP
			}
		}
	}
	return LevelInfo{
		Level:     cur.level,
		Title:     cur.title,
		XP:        xp,
		LevelMin:  cur.minXP,
		LevelNext: next,
	}
}

func computeBadges(st State) []Badge {
	return []Badge{
		{ID: "first-blood", Name: "First Blood", Description: "Log your first bug", Unlocked: st.BugsLogged >= 1},
		{ID: "bug-squasher", Name: "Bug Squasher", Description: "Close 10 bugs", Unlocked: st.BugsClosed >= 10},
		{ID: "reproducible", Name: "Reproducible", Description: "Link a bug to a test case", Unlocked: st.BugsLinked >= 1},
		{ID: "screenshot-pro", Name: "Screenshot Pro", Description: "Attach 10 screenshots", Unlocked: st.ScreenshotsAdded >= 10},
		{ID: "clean-sweep", Name: "Clean Sweep", Description: "Finish a run with 100% pass rate", Unlocked: st.CleanSweeps >= 1},
		{ID: "on-a-roll", Name: "On a Roll", Description: "Reach a 3-day QA streak", Unlocked: st.BestStreak >= 3},
		{ID: "night-owl", Name: "Night Owl", Description: "Log or close work after midnight", Unlocked: st.NightOwlActions >= 1},
		{ID: "ship-it", Name: "Ship It", Description: "Ship a release via Finish Project", Unlocked: st.ReleasesShipped >= 1},
	}
}

func toSnapshot(st State, newBadges []string) Snapshot {
	badges := computeBadges(st)
	unlocked := 0
	for _, b := range badges {
		if b.Unlocked {
			unlocked++
		}
	}
	if st.UnlockedBadges == nil {
		st.UnlockedBadges = []string{}
	}
	if newBadges == nil {
		newBadges = []string{}
	}
	return Snapshot{
		State:         st,
		Level:         computeLevel(st.XP),
		Badges:        badges,
		UnlockedCount: unlocked,
		NewBadges:     newBadges,
	}
}

func loadRaw(dataDir string) State {
	path := filepath.Join(filepath.Clean(dataDir), statsFileName)
	b, err := os.ReadFile(path)
	if err != nil {
		return State{UnlockedBadges: []string{}}
	}
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return State{UnlockedBadges: []string{}}
	}
	if st.UnlockedBadges == nil {
		st.UnlockedBadges = []string{}
	}
	return st
}

// Load returns the current derived Snapshot from <dataDir>/stats.json.
func Load(dataDir string) Snapshot {
	mu.Lock()
	defer mu.Unlock()
	return toSnapshot(loadRaw(dataDir), nil)
}

// Reset clears <dataDir>/stats.json and returns an empty Snapshot.
func Reset(dataDir string) (Snapshot, error) {
	mu.Lock()
	defer mu.Unlock()
	path := filepath.Join(filepath.Clean(dataDir), statsFileName)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, fmt.Errorf("reset stats: %w", err)
	}
	return toSnapshot(State{UnlockedBadges: []string{}}, nil), nil
}

// RecordEvent applies a QA action event, updates streaks/XP/badges atomically,
// and returns the updated Snapshot (with any newly unlocked badge IDs in NewBadges).
func RecordEvent(dataDir, event string, now time.Time) (Snapshot, error) {
	mu.Lock()
	defer mu.Unlock()

	st := loadRaw(dataDir)
	xpGain := 0
	switch event {
	case EventBugLogged:
		st.BugsLogged++
		xpGain = 10
	case EventBugClosed:
		st.BugsClosed++
		xpGain = 15
	case EventCriticalBugClosed:
		st.BugsClosed++
		st.CriticalBugsClosed++
		xpGain = 35
	case EventBugLinked:
		st.BugsLinked++
		xpGain = 10
	case EventScreenshotAdded:
		st.ScreenshotsAdded++
		xpGain = 5
	case EventCaseExecuted:
		st.CasesExecuted++
		xpGain = 5
	case EventCleanSweep:
		st.CleanSweeps++
		xpGain = 40
	case EventReleaseShipped:
		st.ReleasesShipped++
		xpGain = 100
	default:
		return toSnapshot(st, nil), fmt.Errorf("unknown stats event: %q", event)
	}

	st.XP += xpGain

	// Local-time streak tracking.
	local := now.Local()
	today := local.Format("2006-01-02")
	if st.LastActiveDate != today {
		yesterday := local.AddDate(0, 0, -1).Format("2006-01-02")
		if st.LastActiveDate == yesterday {
			st.CurrentStreak++
		} else {
			st.CurrentStreak = 1
		}
		if st.CurrentStreak > st.BestStreak {
			st.BestStreak = st.CurrentStreak
		}
		st.LastActiveDate = today
	}

	// Quiet "Night Owl" credit between 00:00 and 04:59 local time.
	if h := local.Hour(); h >= 0 && h < 5 {
		st.NightOwlActions++
	}

	// Detect newly unlocked badges.
	known := make(map[string]bool, len(st.UnlockedBadges))
	for _, id := range st.UnlockedBadges {
		known[id] = true
	}
	var newBadges []string
	for _, b := range computeBadges(st) {
		if b.Unlocked && !known[b.ID] {
			st.UnlockedBadges = append(st.UnlockedBadges, b.ID)
			newBadges = append(newBadges, b.ID)
		}
	}

	target := filepath.Join(filepath.Clean(dataDir), statsFileName)
	if err := platform.WriteJSONAtomic(target, st, 0o644); err != nil {
		return Snapshot{}, fmt.Errorf("save stats: %w", err)
	}
	return toSnapshot(st, newBadges), nil
}
