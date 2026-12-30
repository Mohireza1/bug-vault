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
	EventCaseReset         = "case_reset"
	EventCleanSweep        = "clean_sweep"
	EventReleaseShipped    = "release_shipped"
)

// Badge describes an unlockable achievement with live progress metadata.
type Badge struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Sprite      string `json:"sprite"`
	Progress    int    `json:"progress"`
	Goal        int    `json:"goal"`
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
	EarlyBirdActions   int            `json:"earlyBirdActions"`
	WeekendActions     int            `json:"weekendActions"`
	ActiveDays         int            `json:"activeDays"`
	PeakDayActions     int            `json:"peakDayActions"`
	DailyQuestsDone    int            `json:"dailyQuestsDone"`
	TotalActions       int            `json:"totalActions"`
	FirstActiveDate    string         `json:"firstActiveDate,omitempty"`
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
	{16, 45000, "Chaos Tamer"},
	{17, 58000, "Heisenbug Whisperer"},
	{18, 74000, "Regression Slayer"},
	{19, 94000, "Prod Shield"},
	{20, 118000, "Zero-Defect Oracle"},
	{21, 148000, "Flake Annihilator"},
	{22, 185000, "Timeline Guardian"},
	{23, 230000, "QA Sovereign"},
	{24, 285000, "Eternal Verifier"},
	{25, 350000, "Cosmic Bugbane"},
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

func makeBadge(id, name, desc, category, sprite string, cur, goal int) Badge {
	if goal < 1 {
		goal = 1
	}
	unlocked := cur >= goal
	if cur > goal {
		cur = goal
	}
	if cur < 0 {
		cur = 0
	}
	return Badge{
		ID:          id,
		Name:        name,
		Description: desc,
		Category:    category,
		Sprite:      sprite,
		Progress:    cur,
		Goal:        goal,
		Unlocked:    unlocked,
	}
}

func fullStackProgress(st State) int {
	n := 0
	if st.BugsLogged >= 1 {
		n++
	}
	if st.BugsClosed >= 1 {
		n++
	}
	if st.CriticalBugsClosed >= 1 {
		n++
	}
	if st.BugsLinked >= 1 {
		n++
	}
	if st.ScreenshotsAdded >= 1 {
		n++
	}
	if st.CasesExecuted >= 1 {
		n++
	}
	if st.CleanSweeps >= 1 {
		n++
	}
	if st.ReleasesShipped >= 1 {
		n++
	}
	return n
}

func tripleThreatProgress(st State) int {
	n := 0
	if st.BugsClosed >= 10 {
		n++
	}
	if st.CasesExecuted >= 50 {
		n++
	}
	if st.ReleasesShipped >= 3 {
		n++
	}
	return n
}

func computeBadges(st State) []Badge {
	zeroDebtCur := 0
	if st.BugsLogged >= 20 && st.BugsClosed >= st.BugsLogged {
		zeroDebtCur = 1
	}

	badges := []Badge{
		// Bug logging (7)
		makeBadge("first-blood", "First Blood", "Log your first bug", "bugs", "first-blood", st.BugsLogged, 1),
		makeBadge("bug-finder", "Bug Finder", "Log 10 bugs", "bugs", "bug-finder", st.BugsLogged, 10),
		makeBadge("bug-hunter-pro", "Bug Hunter Pro", "Log 25 bugs", "bugs", "bug-hunter-pro", st.BugsLogged, 25),
		makeBadge("bug-encyclopedia", "Bug Encyclopedia", "Log 50 bugs", "bugs", "bug-encyclopedia", st.BugsLogged, 50),
		makeBadge("defect-archivist", "Defect Archivist", "Log 150 bugs", "bugs", "bug-encyclopedia", st.BugsLogged, 150),
		makeBadge("swarm-spotter", "Swarm Spotter", "Log 300 bugs", "bugs", "bug-hunter-pro", st.BugsLogged, 300),
		makeBadge("bug-whisperer", "Bug Whisperer", "Log 500 bugs", "bugs", "lvl-17", st.BugsLogged, 500),

		// Bug squashing (7)
		makeBadge("quick-fix", "Quick Fix", "Close your first bug", "bugs", "quick-fix", st.BugsClosed, 1),
		makeBadge("bug-squasher", "Bug Squasher", "Close 10 bugs", "bugs", "bug-squasher", st.BugsClosed, 10),
		makeBadge("exterminator", "Exterminator", "Close 25 bugs", "bugs", "exterminator", st.BugsClosed, 25),
		makeBadge("centurion", "Centurion", "Close 100 bugs", "bugs", "centurion", st.BugsClosed, 100),
		makeBadge("pest-control-ceo", "Pest Control CEO", "Close 250 bugs", "bugs", "exterminator", st.BugsClosed, 250),
		makeBadge("extinction-event", "Extinction Event", "Close 500 bugs", "bugs", "lvl-18", st.BugsClosed, 500),
		makeBadge("thousand-cuts", "Thousand Cuts", "Close 1,000 bugs", "bugs", "lvl-25", st.BugsClosed, 1000),

		// Critical bugs (5)
		makeBadge("firefighter", "Firefighter", "Close a critical or P0 bug", "bugs", "firefighter", st.CriticalBugsClosed, 1),
		makeBadge("crisis-manager", "Crisis Manager", "Close 5 critical/P0 bugs", "bugs", "crisis-manager", st.CriticalBugsClosed, 5),
		makeBadge("disaster-averted", "Disaster Averted", "Close 15 critical/P0 bugs", "bugs", "disaster-averted", st.CriticalBugsClosed, 15),
		makeBadge("defcon-zero", "DEFCON Zero", "Close 35 critical/P0 bugs", "bugs", "lvl-19", st.CriticalBugsClosed, 35),
		makeBadge("apocalypse-preventer", "Apocalypse Preventer", "Close 75 critical/P0 bugs", "bugs", "lvl-16", st.CriticalBugsClosed, 75),

		// Traceability / case links (5)
		makeBadge("reproducible", "Reproducible", "Link a bug to a test case", "bugs", "reproducible", st.BugsLinked, 1),
		makeBadge("cartographer", "Cartographer", "Link 10 bugs to test cases", "bugs", "cartographer", st.BugsLinked, 10),
		makeBadge("red-string-board", "Red String Board", "Link 25 bugs to test cases", "bugs", "cartographer", st.BugsLinked, 25),
		makeBadge("forensic-archivist", "Forensic Archivist", "Link 75 bugs to test cases", "bugs", "lvl-20", st.BugsLinked, 75),
		makeBadge("web-of-truth", "Web of Truth", "Link 150 bugs to test cases", "bugs", "lvl-22", st.BugsLinked, 150),

		// Screenshots & evidence (5)
		makeBadge("shutterbug", "Shutterbug", "Attach your first screenshot", "bugs", "shutterbug", st.ScreenshotsAdded, 1),
		makeBadge("screenshot-pro", "Screenshot Pro", "Attach 10 screenshots", "bugs", "screenshot-pro", st.ScreenshotsAdded, 10),
		makeBadge("paparazzi", "Paparazzi", "Attach 25 screenshots", "bugs", "paparazzi", st.ScreenshotsAdded, 25),
		makeBadge("crime-scene-photo", "Crime Scene Photographer", "Attach 75 screenshots", "bugs", "paparazzi", st.ScreenshotsAdded, 75),
		makeBadge("four-k-receipts", "4K Receipts", "Attach 200 screenshots", "bugs", "screenshot-pro", st.ScreenshotsAdded, 200),

		// Test execution (7)
		makeBadge("first-check", "First Check", "Execute your first test case", "tests", "first-check", st.CasesExecuted, 1),
		makeBadge("marathon-runner", "Marathon Runner", "Execute 50 test cases", "tests", "marathon-runner", st.CasesExecuted, 50),
		makeBadge("test-machine", "Test Machine", "Execute 200 test cases", "tests", "test-machine", st.CasesExecuted, 200),
		makeBadge("regression-juggernaut", "Regression Juggernaut", "Execute 500 test cases", "tests", "test-machine", st.CasesExecuted, 500),
		makeBadge("millennium-tester", "Millennium Tester", "Execute 1,000 test cases", "tests", "lvl-21", st.CasesExecuted, 1000),
		makeBadge("qabot-9000", "QA-Bot 9000", "Execute 2,500 test cases", "tests", "lvl-24", st.CasesExecuted, 2500),
		makeBadge("clickstorm", "Clickstorm", "Execute 5,000 test cases", "tests", "lightning", st.CasesExecuted, 5000),

		// Clean sweeps (5)
		makeBadge("clean-sweep", "Clean Sweep", "Finish a run with 100% pass rate", "tests", "clean-sweep", st.CleanSweeps, 1),
		makeBadge("flawless-streak", "Flawless Run", "Achieve 5 clean sweeps", "tests", "flawless-streak", st.CleanSweeps, 5),
		makeBadge("green-wall", "Green Wall", "Achieve 15 clean sweeps", "tests", "flawless-streak", st.CleanSweeps, 15),
		makeBadge("perfectionist", "Perfectionist", "Achieve 30 clean sweeps", "tests", "lvl-20", st.CleanSweeps, 30),
		makeBadge("untouchable", "Untouchable", "Achieve 75 clean sweeps", "tests", "lvl-23", st.CleanSweeps, 75),

		// Releases (5)
		makeBadge("ship-it", "Ship It", "Ship a release via Finish Project", "tests", "ship-it", st.ReleasesShipped, 1),
		makeBadge("serial-shipper", "Serial Shipper", "Ship 5 releases", "tests", "serial-shipper", st.ReleasesShipped, 5),
		makeBadge("release-captain", "Release Captain", "Ship 10 releases", "tests", "release-captain", st.ReleasesShipped, 10),
		makeBadge("admiral-of-prod", "Admiral of Prod", "Ship 25 releases", "tests", "release-captain", st.ReleasesShipped, 25),
		makeBadge("fleet-legend", "Fleet Legend", "Ship 50 releases", "tests", "lvl-23", st.ReleasesShipped, 50),

		// Streaks & time-of-day (10)
		makeBadge("on-a-roll", "On a Roll", "Reach a 3-day QA streak", "time", "on-a-roll", st.BestStreak, 3),
		makeBadge("weekly-warrior", "Weekly Warrior", "Reach a 7-day QA streak", "time", "weekly-warrior", st.BestStreak, 7),
		makeBadge("fortnight-force", "Fortnight Force", "Reach a 14-day QA streak", "time", "weekly-warrior", st.BestStreak, 14),
		makeBadge("iron-streak", "Iron Streak", "Reach a 30-day QA streak", "time", "iron-streak", st.BestStreak, 30),
		makeBadge("centurion-streak", "Centurion Streak", "Reach a 100-day QA streak", "time", "lvl-22", st.BestStreak, 100),
		makeBadge("night-owl", "Night Owl", "Log or close work after midnight", "time", "night-owl", st.NightOwlActions, 1),
		makeBadge("insomniac", "Insomniac", "Complete 10 late-night actions", "time", "insomniac", st.NightOwlActions, 10),
		makeBadge("vampire-shift", "Vampire Shift", "Complete 50 late-night actions", "time", "insomniac", st.NightOwlActions, 50),
		makeBadge("early-bird", "Early Bird", "Complete 5 actions between 05:00–07:59", "time", "early-bird", st.EarlyBirdActions, 5),
		makeBadge("sunrise-sentinel", "Sunrise Sentinel", "Complete 25 actions between 05:00–07:59", "time", "early-bird", st.EarlyBirdActions, 25),

		// Special, cadence & combo achievements (13 + 1 meta = 14 -> 70 total)
		makeBadge("weekend-warrior", "Weekend Warrior", "Complete 10 QA actions on weekends", "special", "weekend-warrior", st.WeekendActions, 10),
		makeBadge("no-days-off", "No Days Off", "Complete 50 QA actions on weekends", "special", "weekend-warrior", st.WeekendActions, 50),
		makeBadge("blitz-day", "Blitz Day", "Complete 15 QA actions in a single day", "special", "blitz-day", st.PeakDayActions, 15),
		makeBadge("hyperfocus", "Hyperfocus", "Complete 40 QA actions in a single day", "special", "blitz-day", st.PeakDayActions, 40),
		makeBadge("unstoppable-day", "Unstoppable Day", "Complete 100 QA actions in a single day", "special", "lightning", st.PeakDayActions, 100),
		makeBadge("quest-seeker", "Quest Seeker", "Complete 5 daily quests", "special", "quest-master", st.DailyQuestsDone, 5),
		makeBadge("quest-master", "Quest Master", "Complete 25 daily quests", "special", "quest-master", st.DailyQuestsDone, 25),
		makeBadge("bounty-hunter", "Bounty Hunter", "Complete 75 daily quests", "special", "trophy", st.DailyQuestsDone, 75),
		makeBadge("seasoned-vet", "Seasoned Vet", "Be active on 14 distinct calendar days", "special", "gem", st.ActiveDays, 14),
		makeBadge("year-round-guardian", "Year-Round Guardian", "Be active on 60 distinct calendar days", "special", "lvl-24", st.ActiveDays, 60),
		makeBadge("zero-debt-cleaner", "Zero-Debt Cleaner", "Close at least as many bugs as logged (20+ logged)", "special", "clean-sweep", zeroDebtCur, 1),
		makeBadge("full-stack-qa", "Full-Stack QA", "Record every QA action type at least once", "special", "full-stack-qa", fullStackProgress(st), 8),
		makeBadge("triple-threat", "Triple Threat", "Close 10 bugs, run 50 cases & ship 3 releases", "special", "lvl-21", tripleThreatProgress(st), 3),
	}

	unlockedSoFar := 0
	for _, b := range badges {
		if b.Unlocked {
			unlockedSoFar++
		}
	}
	badges = append(badges, makeBadge(
		"mythic-collector",
		"Mythic Collector",
		"Unlock 40 other QA achievements",
		"special",
		"lvl-25",
		unlockedSoFar,
		40,
	))
	return badges
}

func toSnapshot(st State, newBadges []string, now time.Time) Snapshot {
	return toSnapshotWithBadges(st, computeBadges(st), newBadges, now)
}

func toSnapshotWithBadges(st State, badges []Badge, newBadges []string, now time.Time) Snapshot {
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
	// Backfill new v0.14.0 lifetime fields gracefully for existing stats.json files.
	actionFloor := st.BugsLogged + st.BugsClosed + st.BugsLinked + st.ScreenshotsAdded + st.CasesExecuted + st.CleanSweeps + st.ReleasesShipped
	if st.TotalActions < actionFloor {
		st.TotalActions = actionFloor
	}
	if st.ActiveDays < st.BestStreak {
		st.ActiveDays = st.BestStreak
	}
	if st.ActiveDays == 0 && st.LastActiveDate != "" {
		st.ActiveDays = 1
	}
	if todayTotal := st.DailyCounts["total_today"]; st.PeakDayActions < todayTotal {
		st.PeakDayActions = todayTotal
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
	if event == EventCaseReset {
		if st.CasesExecuted > 0 {
			st.CasesExecuted--
		}
		if st.XP >= 5 {
			st.XP -= 5
		} else {
			st.XP = 0
		}
		if st.TotalActions > 0 {
			st.TotalActions--
		}
		today := now.Format("2006-01-02")
		if st.DailyDate == today && st.DailyCounts != nil {
			if st.DailyCounts[EventCaseExecuted] > 0 {
				st.DailyCounts[EventCaseExecuted]--
			}
			if st.DailyCounts["total_today"] > 0 {
				st.DailyCounts["total_today"]--
			}
		}
		target := filepath.Join(filepath.Clean(dataDir), statsFileName)
		if err := platform.WriteJSONAtomic(target, st, 0o644); err != nil {
			return Snapshot{}, fmt.Errorf("save stats: %w", err)
		}
		return toSnapshot(st, nil, now), nil
	}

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
	st.TotalActions++

	// Streak & daily quest tracking (respects now's location: local in prod, UTC in tests).
	today := now.Format("2006-01-02")
	if st.FirstActiveDate == "" {
		st.FirstActiveDate = today
	}
	if st.DailyDate != today {
		st.DailyDate = today
		st.DailyCounts = map[string]int{}
		st.DailyClaimed = []string{}
	}
	if st.DailyCounts == nil {
		st.DailyCounts = map[string]int{}
	}
	st.DailyCounts[event]++
	st.DailyCounts["total_today"]++
	if st.DailyCounts["total_today"] > st.PeakDayActions {
		st.PeakDayActions = st.DailyCounts["total_today"]
	}
	if event == EventCriticalBugClosed {
		st.DailyCounts[EventBugClosed]++
	}

	if st.LastActiveDate != today {
		st.ActiveDays++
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

	// Quiet time-of-day and weekend tracking.
	if h := now.Hour(); h >= 0 && h < 5 {
		st.NightOwlActions++
		st.DailyCounts["night_owl"]++
	} else if h >= 5 && h < 8 {
		st.EarlyBirdActions++
		st.DailyCounts["early_bird"]++
	}
	if wd := now.Weekday(); wd == time.Saturday || wd == time.Sunday {
		st.WeekendActions++
		st.DailyCounts["weekend"]++
	}

	// Award bonus XP once per completed daily quest.
	claimed := make(map[string]bool, len(st.DailyClaimed))
	for _, id := range st.DailyClaimed {
		claimed[id] = true
	}
	for _, q := range buildDailyQuests(st, now) {
		if q.Done && !claimed[q.ID] {
			st.DailyClaimed = append(st.DailyClaimed, q.ID)
			st.DailyQuestsDone++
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
	badges := computeBadges(st)
	for _, b := range badges {
		if b.Unlocked && !known[b.ID] {
			st.UnlockedBadges = append(st.UnlockedBadges, b.ID)
			newBadges = append(newBadges, b.ID)
		}
	}

	target := filepath.Join(filepath.Clean(dataDir), statsFileName)
	if err := platform.WriteJSONAtomic(target, st, 0o644); err != nil {
		return Snapshot{}, fmt.Errorf("save stats: %w", err)
	}
	return toSnapshotWithBadges(st, badges, newBadges, now), nil
}
