package stats

import (
	"hash/fnv"
	"time"
)

// Quest describes a single active quest objective (daily or story).
type Quest struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Metric   string `json:"metric"`
	Progress int    `json:"progress"`
	Goal     int    `json:"goal"`
	BonusXP  int    `json:"bonusXp"`
	Done     bool   `json:"done"`
}

// StoryStage describes the user's current chapter in the multi-stage QA campaign.
type StoryStage struct {
	Stage       int     `json:"stage"`
	TotalStages int     `json:"totalStages"`
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Subtitle    string  `json:"subtitle"`
	Sprite      string  `json:"sprite"`
	RewardXP    int     `json:"rewardXp"`
	Quests      []Quest `json:"quests"`
	Completed   bool    `json:"completed"`
}

// WrappedCard summarizes a shareable QA archetype card derived from stats.
type WrappedCard struct {
	Archetype   string `json:"archetype"`
	Tagline     string `json:"tagline"`
	Sprite      string `json:"sprite"`
	Level       int    `json:"level"`
	Title       string `json:"title"`
	XP          int    `json:"xp"`
	BugsLogged  int    `json:"bugsLogged"`
	BugsClosed  int    `json:"bugsClosed"`
	Criticals   int    `json:"criticals"`
	CasesRun    int    `json:"casesRun"`
	CleanSweeps int    `json:"cleanSweeps"`
	BestStreak  int    `json:"bestStreak"`
	Releases    int    `json:"releases"`
	BadgeCount  int    `json:"badgeCount"`
}

type questTemplate struct {
	id      string
	title   string
	detail  string
	metric  string
	goal    int
	bonusXP int
}

var questPool = []questTemplate{
	{id: "bug-spotter", title: "Bug Spotter", detail: "Log 2 bugs", metric: EventBugLogged, goal: 2, bonusXP: 25},
	{id: "bug-squasher-d", title: "Bug Squasher", detail: "Close 3 bugs", metric: EventBugClosed, goal: 3, bonusXP: 35},
	{id: "fire-drill", title: "Put Out a Fire", detail: "Close 1 critical/P0 bug", metric: EventCriticalBugClosed, goal: 1, bonusXP: 50},
	{id: "connect-dots", title: "Connect the Dots", detail: "Link 1 bug to a case", metric: EventBugLinked, goal: 1, bonusXP: 25},
	{id: "pics-or-no", title: "Receipt Collector", detail: "Attach 2 screenshots", metric: EventScreenshotAdded, goal: 2, bonusXP: 25},
	{id: "check-twice", title: "Check It Twice", detail: "Execute 5 test cases", metric: EventCaseExecuted, goal: 5, bonusXP: 30},
	{id: "zero-red", title: "Zero Red", detail: "Finish a 100% pass run", metric: EventCleanSweep, goal: 1, bonusXP: 60},
	{id: "midnight-qa", title: "Midnight QA", detail: "Do QA work after midnight", metric: "night_owl", goal: 1, bonusXP: 30},
	{id: "deep-dive", title: "Deep Dive", detail: "Log 3 bugs today", metric: EventBugLogged, goal: 3, bonusXP: 40},
	{id: "quick-win", title: "Quick Win", detail: "Close 1 bug", metric: EventBugClosed, goal: 1, bonusXP: 15},
	{id: "sprint-mode", title: "Sprint Mode", detail: "Execute 10 test cases", metric: EventCaseExecuted, goal: 10, bonusXP: 50},
	{id: "first-snap", title: "Evidence Drop", detail: "Attach 1 screenshot", metric: EventScreenshotAdded, goal: 1, bonusXP: 15},
	{id: "traceability", title: "Traceability Boss", detail: "Link 2 bugs to cases", metric: EventBugLinked, goal: 2, bonusXP: 35},
	{id: "warm-up", title: "Warm-Up", detail: "Execute 1 test case", metric: EventCaseExecuted, goal: 1, bonusXP: 15},
	{id: "launch-day", title: "Launch Day", detail: "Ship a release", metric: EventReleaseShipped, goal: 1, bonusXP: 80},
	{id: "blitz-10", title: "Momentum Check", detail: "Complete 10 QA actions today", metric: "total_today", goal: 10, bonusXP: 35},
	{id: "blitz-20", title: "Full Throttle", detail: "Complete 20 QA actions today", metric: "total_today", goal: 20, bonusXP: 60},
	{id: "dawn-patrol", title: "Dawn Patrol", detail: "Do QA work before 8 AM", metric: "early_bird", goal: 1, bonusXP: 30},
	{id: "double-fire", title: "Double Alarm", detail: "Close 2 critical/P0 bugs today", metric: EventCriticalBugClosed, goal: 2, bonusXP: 75},
	{id: "case-sprint", title: "Suite Blitz", detail: "Execute 25 test cases today", metric: EventCaseExecuted, goal: 25, bonusXP: 75},
	{id: "clean-desk", title: "Clean Desk", detail: "Close 5 bugs today", metric: EventBugClosed, goal: 5, bonusXP: 50},
	{id: "paper-trail", title: "Paper Trail", detail: "Attach 4 screenshots today", metric: EventScreenshotAdded, goal: 4, bonusXP: 40},
}

func dailyQuestTemplates(today string) []questTemplate {
	h := fnv.New32a()
	_, _ = h.Write([]byte("bugvault-quests-" + today))
	seed := int(h.Sum32())
	n := len(questPool)
	picked := make([]questTemplate, 0, 3)
	used := map[string]bool{}
	for i := 0; len(picked) < 3 && i < n*2; i++ {
		idx := (seed + i*7) % n
		if idx < 0 {
			idx = -idx
		}
		q := questPool[idx]
		if used[q.metric] {
			continue
		}
		used[q.metric] = true
		picked = append(picked, q)
	}
	return picked
}

func buildDailyQuests(st State, now time.Time) []Quest {
	today := now.Format("2006-01-02")
	templates := dailyQuestTemplates(today)
	counts := st.DailyCounts
	if st.DailyDate != today || counts == nil {
		counts = map[string]int{}
	}
	out := make([]Quest, 0, len(templates))
	for _, qt := range templates {
		cur := counts[qt.metric]
		if cur > qt.goal {
			cur = qt.goal
		}
		out = append(out, Quest{
			ID:       qt.id,
			Title:    qt.title,
			Detail:   qt.detail,
			Metric:   qt.metric,
			Progress: cur,
			Goal:     qt.goal,
			BonusXP:  qt.bonusXP,
			Done:     cur >= qt.goal,
		})
	}
	return out
}

type storyChapterTemplate struct {
	id       string
	title    string
	subtitle string
	sprite   string
	rewardXP int
	quests   []questTemplate
}

var storyChapters = []storyChapterTemplate{
	{
		id:       "ch-1",
		title:    "First Footsteps",
		subtitle: "Learn the ropes of logging, capturing, and testing.",
		sprite:   "lvl-1",
		rewardXP: 30,
		quests: []questTemplate{
			{id: "st-1-bug", title: "First Report", detail: "Log 1 bug", metric: EventBugLogged, goal: 1, bonusXP: 10},
			{id: "st-1-shot", title: "Proof in Pixels", detail: "Attach 1 screenshot", metric: EventScreenshotAdded, goal: 1, bonusXP: 10},
			{id: "st-1-case", title: "First Run", detail: "Execute 1 test case", metric: EventCaseExecuted, goal: 1, bonusXP: 10},
		},
	},
	{
		id:       "ch-2",
		title:    "Connecting the Dots",
		subtitle: "Build traceability between bugs and test cases.",
		sprite:   "lvl-3",
		rewardXP: 50,
		quests: []questTemplate{
			{id: "st-2-bugs", title: "Keen Eye", detail: "Log 5 bugs", metric: EventBugLogged, goal: 5, bonusXP: 15},
			{id: "st-2-link", title: "Trace It Back", detail: "Link 1 bug to a test case", metric: EventBugLinked, goal: 1, bonusXP: 15},
			{id: "st-2-close", title: "Verified Fixed", detail: "Close 3 bugs", metric: EventBugClosed, goal: 3, bonusXP: 20},
		},
	},
	{
		id:       "ch-3",
		title:    "Maiden Voyage",
		subtitle: "Drive a clean test pass all the way to production.",
		sprite:   "ship-it",
		rewardXP: 75,
		quests: []questTemplate{
			{id: "st-3-cases", title: "Suite Runner", detail: "Execute 15 test cases", metric: EventCaseExecuted, goal: 15, bonusXP: 20},
			{id: "st-3-sweep", title: "All Green", detail: "Finish 1 clean sweep", metric: EventCleanSweep, goal: 1, bonusXP: 25},
			{id: "st-3-ship", title: "Cut the Ribbon", detail: "Ship 1 release", metric: EventReleaseShipped, goal: 1, bonusXP: 35},
		},
	},
	{
		id:       "ch-4",
		title:    "Trial by Fire",
		subtitle: "Contain critical defects and build daily momentum.",
		sprite:   "firefighter",
		rewardXP: 100,
		quests: []questTemplate{
			{id: "st-4-crit", title: "P0 Extinguished", detail: "Close 1 critical/P0 bug", metric: EventCriticalBugClosed, goal: 1, bonusXP: 30},
			{id: "st-4-shots", title: "Case File", detail: "Attach 10 screenshots", metric: EventScreenshotAdded, goal: 10, bonusXP: 25},
			{id: "st-4-streak", title: "Steady Hands", detail: "Reach a 3-day streak", metric: "streak", goal: 3, bonusXP: 30},
		},
	},
	{
		id:       "ch-5",
		title:    "Holding the Line",
		subtitle: "Keep regressions locked down across full suites.",
		sprite:   "lvl-7",
		rewardXP: 150,
		quests: []questTemplate{
			{id: "st-5-cases", title: "Suite Veteran", detail: "Execute 50 test cases", metric: EventCaseExecuted, goal: 50, bonusXP: 40},
			{id: "st-5-close", title: "Bug Cleaner", detail: "Close 20 bugs", metric: EventBugClosed, goal: 20, bonusXP: 45},
			{id: "st-5-link", title: "Linked Archive", detail: "Link 5 bugs to test cases", metric: EventBugLinked, goal: 5, bonusXP: 35},
		},
	},
	{
		id:       "ch-6",
		title:    "Eye of the Storm",
		subtitle: "Stay calm under pressure when severity spikes.",
		sprite:   "crisis-manager",
		rewardXP: 200,
		quests: []questTemplate{
			{id: "st-6-crit", title: "Zero Meltdowns", detail: "Close 5 critical/P0 bugs", metric: EventCriticalBugClosed, goal: 5, bonusXP: 50},
			{id: "st-6-sweep", title: "Flawless Trio", detail: "Finish 3 clean sweeps", metric: EventCleanSweep, goal: 3, bonusXP: 50},
			{id: "st-6-streak", title: "Full Week", detail: "Reach a 7-day streak", metric: "streak", goal: 7, bonusXP: 50},
		},
	},
	{
		id:       "ch-7",
		title:    "Unbroken Cadence",
		subtitle: "Protect multiple launches with relentless coverage.",
		sprite:   "lvl-10",
		rewardXP: 275,
		quests: []questTemplate{
			{id: "st-7-ship", title: "Launch Veteran", detail: "Ship 5 releases", metric: EventReleaseShipped, goal: 5, bonusXP: 75},
			{id: "st-7-bugs", title: "Defect Archive", detail: "Log 40 bugs", metric: EventBugLogged, goal: 40, bonusXP: 60},
			{id: "st-7-cases", title: "Coverage Engine", detail: "Execute 150 test cases", metric: EventCaseExecuted, goal: 150, bonusXP: 70},
		},
	},
	{
		id:       "ch-8",
		title:    "Hall of Legends",
		subtitle: "Master every discipline of QA craftsmanship.",
		sprite:   "lvl-15",
		rewardXP: 400,
		quests: []questTemplate{
			{id: "st-8-close", title: "Centurion Sweep", detail: "Close 100 bugs", metric: EventBugClosed, goal: 100, bonusXP: 100},
			{id: "st-8-ship", title: "Fleet Captain", detail: "Ship 10 releases", metric: EventReleaseShipped, goal: 10, bonusXP: 120},
			{id: "st-8-streak", title: "Iron Discipline", detail: "Reach a 30-day streak", metric: "streak", goal: 30, bonusXP: 150},
		},
	},
	{
		id:       "ch-9",
		title:    "Taming the Chaos",
		subtitle: "Hunt down deep regressions and leave airtight trails.",
		sprite:   "lvl-16",
		rewardXP: 500,
		quests: []questTemplate{
			{id: "st-9-bugs", title: "Defect Archivist", detail: "Log 150 bugs", metric: EventBugLogged, goal: 150, bonusXP: 120},
			{id: "st-9-link", title: "Red String Board", detail: "Link 25 bugs to test cases", metric: EventBugLinked, goal: 25, bonusXP: 110},
			{id: "st-9-shots", title: "Visual Forensics", detail: "Attach 75 screenshots", metric: EventScreenshotAdded, goal: 75, bonusXP: 110},
		},
	},
	{
		id:       "ch-10",
		title:    "Prod Shield",
		subtitle: "Stand between users and high-severity disasters.",
		sprite:   "lvl-19",
		rewardXP: 650,
		quests: []questTemplate{
			{id: "st-10-crit", title: "DEFCON Zero", detail: "Close 35 critical/P0 bugs", metric: EventCriticalBugClosed, goal: 35, bonusXP: 160},
			{id: "st-10-cases", title: "Regression Juggernaut", detail: "Execute 500 test cases", metric: EventCaseExecuted, goal: 500, bonusXP: 160},
			{id: "st-10-sweep", title: "Green Wall", detail: "Finish 15 clean sweeps", metric: EventCleanSweep, goal: 15, bonusXP: 150},
		},
	},
	{
		id:       "ch-11",
		title:    "Timeline Guardian",
		subtitle: "Sustain elite execution day after day.",
		sprite:   "lvl-22",
		rewardXP: 850,
		quests: []questTemplate{
			{id: "st-11-days", title: "Year-Round Presence", detail: "Be active on 60 days", metric: "active_days", goal: 60, bonusXP: 200},
			{id: "st-11-quests", title: "Quest Master", detail: "Complete 25 daily quests", metric: "daily_quests", goal: 25, bonusXP: 180},
			{id: "st-11-ship", title: "Admiral of Prod", detail: "Ship 25 releases", metric: EventReleaseShipped, goal: 25, bonusXP: 220},
		},
	},
	{
		id:       "ch-12",
		title:    "Cosmic Bugbane",
		subtitle: "The final mythic summit of software quality.",
		sprite:   "lvl-25",
		rewardXP: 1200,
		quests: []questTemplate{
			{id: "st-12-close", title: "Extinction Event", detail: "Close 500 bugs", metric: EventBugClosed, goal: 500, bonusXP: 300},
			{id: "st-12-cases", title: "Millennium Tester", detail: "Execute 1,000 test cases", metric: EventCaseExecuted, goal: 1000, bonusXP: 300},
			{id: "st-12-peak", title: "Hyperfocus Legend", detail: "Hit 40 actions in one day", metric: "peak_day", goal: 40, bonusXP: 250},
		},
	},
}

func lifetimeMetricValue(st State, metric string) int {
	switch metric {
	case EventBugLogged:
		return st.BugsLogged
	case EventBugClosed:
		return st.BugsClosed
	case EventCriticalBugClosed:
		return st.CriticalBugsClosed
	case EventBugLinked:
		return st.BugsLinked
	case EventScreenshotAdded:
		return st.ScreenshotsAdded
	case EventCaseExecuted:
		return st.CasesExecuted
	case EventCleanSweep:
		return st.CleanSweeps
	case EventReleaseShipped:
		return st.ReleasesShipped
	case "streak":
		return st.BestStreak
	case "night_owl":
		return st.NightOwlActions
	case "early_bird":
		return st.EarlyBirdActions
	case "weekend":
		return st.WeekendActions
	case "active_days":
		return st.ActiveDays
	case "peak_day":
		return st.PeakDayActions
	case "daily_quests":
		return st.DailyQuestsDone
	default:
		return 0
	}
}

func evalChapter(st State, idx int) (StoryStage, bool) {
	ch := storyChapters[idx]
	quests := make([]Quest, 0, len(ch.quests))
	allDone := true
	for _, qt := range ch.quests {
		cur := lifetimeMetricValue(st, qt.metric)
		if cur > qt.goal {
			cur = qt.goal
		}
		done := cur >= qt.goal
		if !done {
			allDone = false
		}
		quests = append(quests, Quest{
			ID:       qt.id,
			Title:    qt.title,
			Detail:   qt.detail,
			Metric:   qt.metric,
			Progress: cur,
			Goal:     qt.goal,
			BonusXP:  qt.bonusXP,
			Done:     done,
		})
	}
	return StoryStage{
		Stage:       idx + 1,
		TotalStages: len(storyChapters),
		ID:          ch.id,
		Title:       ch.title,
		Subtitle:    ch.subtitle,
		Sprite:      ch.sprite,
		RewardXP:    ch.rewardXP,
		Quests:      quests,
		Completed:   false,
	}, allDone
}

// buildStoryStage returns the first incomplete story chapter, or the final
// chapter marked Completed=true once all chapters are finished.
func buildStoryStage(st State) StoryStage {
	for i := range storyChapters {
		stage, allDone := evalChapter(st, i)
		if !allDone {
			return stage
		}
	}
	last, _ := evalChapter(st, len(storyChapters)-1)
	last.Completed = true
	return last
}

// applyStoryRewards awards one-time XP for completed story objectives and
// chapters in order, stopping at the first incomplete chapter.
func applyStoryRewards(st *State) {
	claimed := make(map[string]bool, len(st.StoryClaimed))
	for _, id := range st.StoryClaimed {
		claimed[id] = true
	}
	for i := range storyChapters {
		stage, allDone := evalChapter(*st, i)
		for _, q := range stage.Quests {
			if q.Done && !claimed[q.ID] {
				claimed[q.ID] = true
				st.StoryClaimed = append(st.StoryClaimed, q.ID)
				st.XP += q.BonusXP
			}
		}
		if !allDone {
			return
		}
		chapterKey := "chapter:" + stage.ID
		if !claimed[chapterKey] {
			claimed[chapterKey] = true
			st.StoryClaimed = append(st.StoryClaimed, chapterKey)
			st.XP += stage.RewardXP
		}
	}
}

func computeWrapped(st State, lv LevelInfo, badgeCount int) WrappedCard {
	archetype, tagline, sprite := "The Fresh Recruit", "Every great release starts with one bug report.", "lvl-1"
	switch {
	case lv.Level >= 25 || badgeCount >= 45:
		archetype, tagline, sprite = "The Cosmic Bugbane", "Bugs whisper your name in fear before compile time.", "lvl-25"
	case fullStackProgress(st) == 8 && st.ReleasesShipped >= 10:
		archetype, tagline, sprite = "The Full-Stack Sentinel", "Master of every corner from repro to production ship.", "full-stack-qa"
	case st.ReleasesShipped >= 5:
		archetype, tagline, sprite = "The Serial Shipper", "Turns chaotic branches into calm releases.", "ship-it"
	case st.CriticalBugsClosed >= 5:
		archetype, tagline, sprite = "The Fire Warden", "Calmly extinguishes P0 disasters before launch.", "on-a-roll"
	case st.PeakDayActions >= 40:
		archetype, tagline, sprite = "The Blitz Runner", "Moves through entire test cycles at warp speed.", "blitz-day"
	case st.CleanSweeps >= 3:
		archetype, tagline, sprite = "The Clean Sweeper", "Nothing but green checkmarks left behind.", "clean-sweep"
	case st.DailyQuestsDone >= 15:
		archetype, tagline, sprite = "The Quest Hunter", "Never leaves a daily objective unchecked.", "quest-master"
	case st.BestStreak >= 7:
		archetype, tagline, sprite = "The Iron Streak", "Consistency is your sharpest testing tool.", "lightning"
	case st.EarlyBirdActions >= 10:
		archetype, tagline, sprite = "The Early Bird", "Catches regressions before the first standup.", "early-bird"
	case st.WeekendActions >= 15:
		archetype, tagline, sprite = "The Weekend Warrior", "Keeps quality sharp even off the clock.", "weekend-warrior"
	case st.NightOwlActions >= 5:
		archetype, tagline, sprite = "The Night Shift", "Finds the weirdest bugs after midnight.", "night-owl"
	case st.CasesExecuted >= 50:
		archetype, tagline, sprite = "The Marathon Runner", "Executes whole regression suites without blinking.", "gem"
	case st.BugsClosed >= 20:
		archetype, tagline, sprite = "The Exterminator", "Zero mercy for flaky regressions.", "bug-squasher"
	case st.ScreenshotsAdded >= 10:
		archetype, tagline, sprite = "The Evidence Collector", "No one dares say 'cannot reproduce' to you.", "screenshot-pro"
	case st.BugsLinked >= 5:
		archetype, tagline, sprite = "The Cartographer", "Maps every bug straight back to its test case.", "reproducible"
	case st.BugsLogged >= 10 && st.BugsLogged > st.BugsClosed*2:
		archetype, tagline, sprite = "The Bug Magnet", "If something can break, you will find it first.", "first-blood"
	case st.CriticalBugsClosed >= 1:
		archetype, tagline, sprite = "The Precision Sniper", "Low noise, high-impact catches only.", "lvl-4"
	}
	return WrappedCard{
		Archetype:   archetype,
		Tagline:     tagline,
		Sprite:      sprite,
		Level:       lv.Level,
		Title:       lv.Title,
		XP:          st.XP,
		BugsLogged:  st.BugsLogged,
		BugsClosed:  st.BugsClosed,
		Criticals:   st.CriticalBugsClosed,
		CasesRun:    st.CasesExecuted,
		CleanSweeps: st.CleanSweeps,
		BestStreak:  st.BestStreak,
		Releases:    st.ReleasesShipped,
		BadgeCount:  badgeCount,
	}
}
