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
	XP                 int            `json:"xp"`
	BugsLogged         int            `json:"bugsLogged"`
	BugsClosed         int            `json:"bugsClosed"`
	CriticalBugsClosed int            `json:"criticalBugsClosed"`
	BugsLinked         int            `json:"bugsLinked"`
	ScreenshotsAdded   int            `json:"screenshotsAdded"`
	CasesExecuted      int            `json:"casesExecuted"`
	CleanSweeps        int            `json:"cleanSweeps"`
	ReleasesShipped    int            `json:"releasesShipped"`
	NightOwlActions    int            `json:"nightOwlActions"`
	CurrentStreak      int            `json:"currentStreak"`
	BestStreak         int            `json:"bestStreak"`
	LastActiveDate     string         `json:"lastActiveDate"`
	UnlockedBadges     []string       `json:"unlockedBadges"`
	DailyDate          string         `json:"dailyDate,omitempty"`
	DailyCounts        map[string]int `json:"dailyCounts,omitempty"`
	DailyClaimed       []string       `json:"dailyClaimed,omitempty"`
	StoryClaimed       []string       `json:"storyClaimed,omitempty"`
}

// Snapshot is the derived UI view returned to the frontend.
type Snapshot struct {
	State
	Level         LevelInfo   `json:"level"`
	Badges        []Badge     `json:"badges"`
	UnlockedCount int         `json:"unlockedCount"`
	NewBadges     []string    `json:"newBadges"`
	Quests        []Quest     `json:"quests"`
	Story         StoryStage  `json:"story"`
	Wrapped       WrappedCard `json:"wrapped"`
}

type levelThreshold struct {
	level int
	minXP int
	title string
}

var levels = []levelThreshold{
	{1, 0, "Intern"},
	{2, 150, "Tester"},
	{3, 400, "Bug Spotter"},
	{4, 800, "Bug Hunter"},
	{5, 1400, "Issue Tracker"},
	{6, 2200, "QA Detective"},
	{7, 3300, "Regression Pro"},
	{8, 4700, "Edge-Case Seeker"},
	{9, 6500, "Test Architect"},
	{10, 8800, "Release Guardian"},
	{11, 11800, "Quality Champion"},
	{12, 15600, "Zero-Bug Sentinel"},
	{13, 20500, "Grand QA Master"},
	{14, 27000, "Defect Legend"},
	{15, 35000, "Mythic Shipper"},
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
		// Bug logging
		{ID: "first-blood", Name: "First Blood", Description: "Log your first bug", Unlocked: st.BugsLogged >= 1},
		{ID: "bug-finder", Name: "Bug Finder", Description: "Log 10 bugs", Unlocked: st.BugsLogged >= 10},
		{ID: "bug-hunter-pro", Name: "Bug Hunter Pro", Description: "Log 25 bugs", Unlocked: st.BugsLogged >= 25},
		{ID: "bug-encyclopedia", Name: "Bug Encyclopedia", Description: "Log 50 bugs", Unlocked: st.BugsLogged >= 50},
		// Bug squashing
		{ID: "quick-fix", Name: "Quick Fix", Description: "Close your first bug", Unlocked: st.BugsClosed >= 1},
		{ID: "bug-squasher", Name: "Bug Squasher", Description: "Close 10 bugs", Unlocked: st.BugsClosed >= 10},
		{ID: "exterminator", Name: "Exterminator", Description: "Close 25 bugs", Unlocked: st.BugsClosed >= 25},
		{ID: "centurion", Name: "Centurion", Description: "Close 100 bugs", Unlocked: st.BugsClosed >= 100},
		// Critical bugs
		{ID: "firefighter", Name: "Firefighter", Description: "Close a critical or P0 bug", Unlocked: st.CriticalBugsClosed >= 1},
		{ID: "crisis-manager", Name: "Crisis Manager", Description: "Close 5 critical/P0 bugs", Unlocked: st.CriticalBugsClosed >= 5},
		{ID: "disaster-averted", Name: "Disaster Averted", Description: "Close 15 critical/P0 bugs", Unlocked: st.CriticalBugsClosed >= 15},
		// Case linking
		{ID: "reproducible", Name: "Reproducible", Description: "Link a bug to a test case", Unlocked: st.BugsLinked >= 1},
		{ID: "cartographer", Name: "Cartographer", Description: "Link 10 bugs to test cases", Unlocked: st.BugsLinked >= 10},
		// Screenshots
		{ID: "shutterbug", Name: "Shutterbug", Description: "Attach your first screenshot", Unlocked: st.ScreenshotsAdded >= 1},
		{ID: "screenshot-pro", Name: "Screenshot Pro", Description: "Attach 10 screenshots", Unlocked: st.ScreenshotsAdded >= 10},
		{ID: "paparazzi", Name: "Paparazzi", Description: "Attach 25 screenshots", Unlocked: st.ScreenshotsAdded >= 25},
		// Test runs
		{ID: "first-check", Name: "First Check", Description: "Execute your first test case", Unlocked: st.CasesExecuted >= 1},
		{ID: "marathon-runner", Name: "Marathon Runner", Description: "Execute 50 test cases", Unlocked: st.CasesExecuted >= 50},
		{ID: "test-machine", Name: "Test Machine", Description: "Execute 200 test cases", Unlocked: st.CasesExecuted >= 200},
		// Clean sweeps
		{ID: "clean-sweep", Name: "Clean Sweep", Description: "Finish a run with 100% pass rate", Unlocked: st.CleanSweeps >= 1},
		{ID: "flawless-streak", Name: "Flawless Run", Description: "Achieve 5 clean sweeps", Unlocked: st.CleanSweeps >= 5},
		// Streaks & Night Owl
		{ID: "on-a-roll", Name: "On a Roll", Description: "Reach a 3-day QA streak", Unlocked: st.BestStreak >= 3},
		{ID: "weekly-warrior", Name: "Weekly Warrior", Description: "Reach a 7-day QA streak", Unlocked: st.BestStreak >= 7},
		{ID: "iron-streak", Name: "Iron Streak", Description: "Reach a 30-day QA streak", Unlocked: st.BestStreak >= 30},
		{ID: "night-owl", Name: "Night Owl", Description: "Log or close work after midnight", Unlocked: st.NightOwlActions >= 1},
		{ID: "insomniac", Name: "Insomniac", Description: "Complete 10 late-night actions", Unlocked: st.NightOwlActions >= 10},
		// Releases
		{ID: "ship-it", Name: "Ship It", Description: "Ship a release via Finish Project", Unlocked: st.ReleasesShipped >= 1},
		{ID: "serial-shipper", Name: "Serial Shipper", Description: "Ship 5 releases", Unlocked: st.ReleasesShipped >= 5},
		{ID: "release-captain", Name: "Release Captain", Description: "Ship 10 releases", Unlocked: st.ReleasesShipped >= 10},
	}
}

func toSnapshot(st State, newBadges []string, now time.Time) Snapshot {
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
	lv := computeLevel(st.XP)
	return Snapshot{
		State:         st,
		Level:         lv,
		Badges:        badges,
		UnlockedCount: unlocked,
		NewBadges:     newBadges,
		Quests:        buildDailyQuests(st, now),
		Story:         buildStoryStage(st),
		Wrapped:       computeWrapped(st, lv, unlocked),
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
	return toSnapshot(loadRaw(dataDir), nil, time.Now())
}

// Reset clears <dataDir>/stats.json and returns an empty Snapshot.
func Reset(dataDir string) (Snapshot, error) {
	mu.Lock()
	defer mu.Unlock()
	path := filepath.Join(filepath.Clean(dataDir), statsFileName)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, fmt.Errorf("reset stats: %w", err)
	}
	return toSnapshot(State{UnlockedBadges: []string{}}, nil, time.Now()), nil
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
		return toSnapshot(st, nil, now), fmt.Errorf("unknown stats event: %q", event)
	}

	st.XP += xpGain

	// Streak & daily quest tracking (respects now's location: local in prod, UTC in tests).
	today := now.Format("2006-01-02")
	if st.DailyDate != today {
		st.DailyDate = today
		st.DailyCounts = map[string]int{}
		st.DailyClaimed = []string{}
	}
	if st.DailyCounts == nil {
		st.DailyCounts = map[string]int{}
	}
	st.DailyCounts[event]++
	if event == EventCriticalBugClosed {
		st.DailyCounts[EventBugClosed]++
	}

	if st.LastActiveDate != today {
		yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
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

	// Quiet "Night Owl" credit between 00:00 and 04:59.
	if h := now.Hour(); h >= 0 && h < 5 {
		st.NightOwlActions++
		st.DailyCounts["night_owl"]++
	}

	// Award bonus XP once per completed daily quest.
	claimed := make(map[string]bool, len(st.DailyClaimed))
	for _, id := range st.DailyClaimed {
		claimed[id] = true
	}
	for _, q := range buildDailyQuests(st, now) {
		if q.Done && !claimed[q.ID] {
			st.DailyClaimed = append(st.DailyClaimed, q.ID)
			st.XP += q.BonusXP
		}
	}

	// Award one-time XP for completed story quest objectives & chapters.
	applyStoryRewards(&st)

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
	return toSnapshot(st, newBadges, now), nil
}
