package stats

import (
	"hash/fnv"
	"time"
)

// Quest describes one of today's active Daily QA Quests.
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
	today := now.Local().Format("2006-01-02")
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

func computeWrapped(st State, lv LevelInfo, badgeCount int) WrappedCard {
	archetype, tagline, sprite := "The Fresh Recruit", "Every great release starts with one bug report.", "lvl-1"
	switch {
	case st.ReleasesShipped >= 5:
		archetype, tagline, sprite = "The Serial Shipper", "Turns chaotic branches into calm releases.", "ship-it"
	case st.CriticalBugsClosed >= 5:
		archetype, tagline, sprite = "The Fire Warden", "Calmly extinguishes P0 disasters before launch.", "on-a-roll"
	case st.CleanSweeps >= 3:
		archetype, tagline, sprite = "The Clean Sweeper", "Nothing but green checkmarks left behind.", "clean-sweep"
	case st.BestStreak >= 7:
		archetype, tagline, sprite = "The Iron Streak", "Consistency is your sharpest testing tool.", "lightning"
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
