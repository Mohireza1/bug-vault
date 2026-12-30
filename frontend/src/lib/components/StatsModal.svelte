<script lang="ts">
  import { onDestroy } from "svelte";
  import { statsStore } from "../state/stats.svelte";
  import PixelSprite from "./PixelSprite.svelte";

  const RANKS = [
    { level: 1, title: "Intern", minXP: 0 },
    { level: 2, title: "Tester", minXP: 150 },
    { level: 3, title: "Bug Spotter", minXP: 400 },
    { level: 4, title: "Bug Hunter", minXP: 800 },
    { level: 5, title: "Issue Tracker", minXP: 1400 },
    { level: 6, title: "QA Detective", minXP: 2200 },
    { level: 7, title: "Regression Pro", minXP: 3300 },
    { level: 8, title: "Edge-Case Seeker", minXP: 4700 },
    { level: 9, title: "Test Architect", minXP: 6500 },
    { level: 10, title: "Release Guardian", minXP: 8800 },
    { level: 11, title: "Quality Champion", minXP: 11800 },
    { level: 12, title: "Zero-Bug Sentinel", minXP: 15600 },
    { level: 13, title: "Grand QA Master", minXP: 20500 },
    { level: 14, title: "Defect Legend", minXP: 27000 },
    { level: 15, title: "Mythic Shipper", minXP: 35000 },
    { level: 16, title: "Chaos Tamer", minXP: 45000 },
    { level: 17, title: "Heisenbug Whisperer", minXP: 58000 },
    { level: 18, title: "Regression Slayer", minXP: 74000 },
    { level: 19, title: "Prod Shield", minXP: 94000 },
    { level: 20, title: "Zero-Defect Oracle", minXP: 118000 },
    { level: 21, title: "Flake Annihilator", minXP: 148000 },
    { level: 22, title: "Timeline Guardian", minXP: 185000 },
    { level: 23, title: "QA Sovereign", minXP: 230000 },
    { level: 24, title: "Eternal Verifier", minXP: 285000 },
    { level: 25, title: "Cosmic Bugbane", minXP: 350000 },
  ] as const;

  type BadgeFilter = "all" | "bugs" | "tests" | "time" | "special" | "unlocked";
  let badgeFilter = $state<BadgeFilter>("all");

  let confirmingReset = $state(false);
  let activeTab = $state<"overview" | "quests" | "badges" | "wrapped">("overview");
  let wrappedCopied = $state(false);
  let wrappedCopiedTimer: ReturnType<typeof setTimeout> | null = null;

  onDestroy(() => {
    if (wrappedCopiedTimer) clearTimeout(wrappedCopiedTimer);
  });
  let snap = $derived(statsStore.snapshot);
  let badges = $derived(snap?.badges ?? []);
  let filteredBadges = $derived.by(() => {
    if (badgeFilter === "all") return badges;
    if (badgeFilter === "unlocked") return badges.filter((b) => b.unlocked);
    return badges.filter((b) => b.category === badgeFilter);
  });
  let squashRate = $derived(
    snap && snap.bugsLogged > 0 ? Math.round((snap.bugsClosed / snap.bugsLogged) * 100) : 0,
  );
  let avgActionsPerDay = $derived(
    snap && snap.activeDays > 0 ? Math.round((snap.totalActions / snap.activeDays) * 10) / 10 : 0,
  );
  let quests = $derived(snap?.quests ?? []);
  let story = $derived(snap?.story ?? null);
  let storyQuests = $derived(story?.quests ?? []);
  let doneQuests = $derived(quests.filter((q) => q.done).length);

  async function copyWrapped(): Promise<void> {
    if (!snap) return;
    const w = snap.wrapped;
    const md = [
      `## QA Wrapped — ${w.archetype}`,
      `> ${w.tagline}`,
      "",
      `- **Rank:** LVL ${w.level} · ${w.title} (${w.xp} XP)`,
      `- **Bugs:** ${w.bugsLogged} logged · ${w.bugsClosed} squashed (${w.criticals} critical)`,
      `- **Tests:** ${w.casesRun} executed · ${w.cleanSweeps} clean sweeps`,
      `- **Streak:** ${w.bestStreak}d best · **Releases:** ${w.releases} · **Badges:** ${w.badgeCount}`,
    ].join("\n");
    try {
      await navigator.clipboard.writeText(md);
      wrappedCopied = true;
      if (wrappedCopiedTimer) clearTimeout(wrappedCopiedTimer);
      wrappedCopiedTimer = setTimeout(() => {
        wrappedCopied = false;
        wrappedCopiedTimer = null;
      }, 1800);
    } catch {
      // Clipboard may be unavailable.
    }
  }
  let progressPct = $derived.by(() => {
    if (!snap) return 0;
    const { xp, levelMin, levelNext } = snap.level;
    if (levelNext <= levelMin) return 100;
    return Math.min(100, Math.max(0, Math.round(((xp - levelMin) / (levelNext - levelMin)) * 100)));
  });
  let xpRemaining = $derived(
    snap && snap.level.levelNext > snap.level.levelMin
      ? Math.max(0, snap.level.levelNext - snap.level.xp)
      : 0,
  );
  let filledSegments = $derived(Math.round((progressPct / 100) * 16));

  function badgeColorClass(category: string, unlocked: boolean): string {
    if (!unlocked) return "text-subtle";
    switch (category) {
      case "bugs":
        return "text-danger";
      case "tests":
        return "text-h2";
      case "time":
        return "text-h3";
      default:
        return "text-accent";
    }
  }

  function questSprite(metric: string): string {
    switch (metric) {
      case "bug_logged":
        return "first-blood";
      case "bug_closed":
        return "bug-squasher";
      case "critical_bug_closed":
        return "firefighter";
      case "bug_linked":
        return "reproducible";
      case "screenshot_added":
        return "screenshot-pro";
      case "case_executed":
        return "first-check";
      case "clean_sweep":
        return "clean-sweep";
      case "night_owl":
        return "night-owl";
      case "early_bird":
        return "early-bird";
      case "weekend":
        return "weekend-warrior";
      case "total_today":
      case "peak_day":
        return "blitz-day";
      case "daily_quests":
        return "quest-master";
      case "active_days":
        return "gem";
      case "release_shipped":
        return "ship-it";
      case "streak":
        return "on-a-roll";
      default:
        return "lightning";
    }
  }

  function closeModal(): void {
    confirmingReset = false;
    statsStore.closeModal();
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (statsStore.modalOpen && e.key === "Escape") {
      e.preventDefault();
      closeModal();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if statsStore.modalOpen && statsStore.enabled}
  <div
    class="bv-anim-backdrop fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="stats-modal-title"
  >
    <div
      class="modal-pop @container flex h-[min(560px,100%)] w-full max-w-lg flex-col overflow-hidden rounded-lg border border-border bg-surface shadow-2xl"
    >
      <div class="flex items-center justify-between border-b border-border px-4 py-3">
        <div class="flex items-center gap-2.5">
          <div
            class="flex h-8 w-8 items-center justify-center rounded-md border border-accent/30 bg-accent/10 text-accent"
          >
            <PixelSprite name="trophy" size={18} />
          </div>
          <div>
            <h2 id="stats-modal-title" class="text-[13.5px] font-semibold text-text">
              QA Stats &amp; Badges
            </h2>
            <p class="text-[11px] text-subtle">Local only · saved in stats.json</p>
          </div>
        </div>
        <button
          type="button"
          onclick={closeModal}
          class="flex h-7 w-7 items-center justify-center rounded text-subtle transition-colors hover:bg-hover hover:text-text"
          title="Close (Esc)"
          aria-label="Close QA Stats"
        >
          <svg
            class="h-3.5 w-3.5"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            aria-hidden="true"
          >
            <path d="M18 6 6 18M6 6l12 12" />
          </svg>
        </button>
      </div>

      <!-- Pinned tab switcher -->
      {#if snap}
        <div class="shrink-0 border-b border-border/70 px-4 py-2">
          <div
            class="grid grid-cols-4 gap-1 rounded-md border border-border bg-bg p-0.5 text-[11px]"
            role="tablist"
            aria-label="Stats sections"
          >
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "overview"}
              onclick={() => (activeTab = "overview")}
              class="rounded-sm px-2 py-1 transition-colors {activeTab === 'overview'
                ? 'bg-surface font-medium text-text'
                : 'text-subtle hover:text-text'}"
            >
              Rank
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "quests"}
              onclick={() => (activeTab = "quests")}
              class="inline-flex items-center justify-center gap-1 rounded-sm px-2 py-1 transition-colors {activeTab ===
              'quests'
                ? 'bg-surface font-medium text-text'
                : 'text-subtle hover:text-text'}"
            >
              <span>Quests</span>
              <span class="hidden font-mono text-[9.5px] text-h2 @[380px]:inline">
                {doneQuests}/{quests.length}
              </span>
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "badges"}
              onclick={() => (activeTab = "badges")}
              class="inline-flex items-center justify-center gap-1 rounded-sm px-2 py-1 transition-colors {activeTab ===
              'badges'
                ? 'bg-surface font-medium text-text'
                : 'text-subtle hover:text-text'}"
            >
              <span>Badges</span>
              <span class="hidden font-mono text-[9.5px] text-subtle @[380px]:inline">
                {snap.unlockedCount}/{badges.length}
              </span>
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "wrapped"}
              onclick={() => (activeTab = "wrapped")}
              class="rounded-sm px-2 py-1 transition-colors {activeTab === 'wrapped'
                ? 'bg-surface font-medium text-text'
                : 'text-subtle hover:text-text'}"
            >
              Wrapped
            </button>
          </div>
        </div>
      {/if}

      <div class="min-h-0 flex-1 space-y-3.5 overflow-y-auto px-4 py-3.5">
        {#if statsStore.error}
          <p class="rounded border border-danger/30 bg-danger/10 px-3 py-2 text-[12px] text-danger">
            {statsStore.error}
          </p>
        {/if}

        {#if statsStore.loading && !snap}
          <p class="py-8 text-center text-[12px] text-subtle">Loading stats…</p>
        {:else if snap}
          {#if activeTab === "overview"}
            <!-- Rank card with animated sprite & segmented XP bar -->
            <div class="rounded-md border border-accent/25 bg-bg/60 px-3.5 py-3">
              <div class="flex items-center gap-3">
                <div
                  class="sprite-float flex h-12 w-12 shrink-0 items-center justify-center rounded-md border border-accent/40 bg-accent/10 text-accent"
                >
                  <PixelSprite name="lvl-{snap.level.level}" size={30} />
                </div>
                <div class="min-w-0 flex-1">
                  <div class="flex items-baseline justify-between gap-2">
                    <div class="truncate">
                      <span class="font-mono text-[10.5px] font-semibold text-accent">
                        LVL {snap.level.level}
                      </span>
                      <span class="ml-1.5 text-[14px] font-semibold text-text">
                        {snap.level.title}
                      </span>
                    </div>
                    <span class="shrink-0 font-mono text-[11px] text-muted">
                      {snap.level.xp} XP
                    </span>
                  </div>

                  <div
                    class="mt-2 grid grid-cols-16 gap-0.5"
                    role="progressbar"
                    aria-valuenow={progressPct}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-label="XP progress to next level"
                  >
                    {#each Array.from({ length: 16 }, (_, i) => i) as idx (idx)}
                      <span
                        class="xp-seg h-2 rounded-[1px] transition-all duration-300 {idx <
                        filledSegments
                          ? 'bg-accent'
                          : 'bg-surface'}"
                        style="transition-delay: {idx * 25}ms"
                      ></span>
                    {/each}
                  </div>

                  <div
                    class="mt-1.5 flex items-center justify-between font-mono text-[10px] text-subtle"
                  >
                    <span>{progressPct}%</span>
                    <span>
                      {#if xpRemaining > 0}
                        {xpRemaining} XP to next rank
                      {:else}
                        Max rank reached
                      {/if}
                    </span>
                  </div>
                </div>
              </div>

              <!-- 5x5 Rank ladder showing all 25 ranks cleanly without clipping -->
              <div class="mt-3 grid grid-cols-5 gap-1.5 border-t border-border/60 pt-2.5">
                {#each RANKS as r (r.level)}
                  {@const reached = snap.level.level >= r.level}
                  {@const isCurrent = snap.level.level === r.level}
                  <div
                    class="flex flex-col items-center rounded border px-1 py-1.5 text-center transition-colors {isCurrent
                      ? 'border-accent/50 bg-accent/15 text-accent'
                      : reached
                        ? 'border-border/60 bg-surface/60 text-accent'
                        : 'border-transparent text-subtle opacity-45'}"
                    title="LVL {r.level} · {r.title} ({r.minXP} XP)"
                  >
                    <PixelSprite name="lvl-{r.level}" size={16} />
                    <span class="mt-0.5 font-mono text-[9px] text-muted">L{r.level}</span>
                  </div>
                {/each}
              </div>
            </div>

            <!-- Counters & streaks with pixel sprites -->
            <div class="grid grid-cols-2 gap-2 @[440px]:grid-cols-4">
              <div class="rounded-md border border-border bg-bg/50 px-2.5 py-2 text-center">
                <div class="flex items-center justify-center gap-1 text-h3">
                  <PixelSprite name="on-a-roll" size={14} />
                  <span class="font-mono text-[15px] font-semibold text-text">
                    {snap.currentStreak}d
                  </span>
                </div>
                <div class="mt-0.5 text-[10.5px] text-subtle">Streak · best {snap.bestStreak}</div>
              </div>
              <div class="rounded-md border border-border bg-bg/50 px-2.5 py-2 text-center">
                <div class="flex items-center justify-center gap-1 text-danger">
                  <PixelSprite name="first-blood" size={14} />
                  <span class="font-mono text-[15px] font-semibold text-text">
                    {snap.bugsClosed}
                  </span>
                </div>
                <div class="mt-0.5 text-[10.5px] text-subtle">Bugs squashed</div>
              </div>
              <div class="rounded-md border border-border bg-bg/50 px-2.5 py-2 text-center">
                <div class="flex items-center justify-center gap-1 text-accent">
                  <PixelSprite name="clean-sweep" size={14} />
                  <span class="font-mono text-[15px] font-semibold text-text">
                    {snap.casesExecuted}
                  </span>
                </div>
                <div class="mt-0.5 text-[10.5px] text-subtle">Cases run</div>
              </div>
              <div class="rounded-md border border-border bg-bg/50 px-2.5 py-2 text-center">
                <div class="flex items-center justify-center gap-1 text-h2">
                  <PixelSprite name="ship-it" size={14} />
                  <span class="font-mono text-[15px] font-semibold text-text">
                    {snap.releasesShipped}
                  </span>
                </div>
                <div class="mt-0.5 text-[10.5px] text-subtle">Releases</div>
              </div>
            </div>

            <!-- Detailed lifetime telemetry -->
            <div class="rounded-md border border-border bg-bg/40 p-3">
              <div
                class="mb-2 flex items-center justify-between text-[11px] font-medium text-muted"
              >
                <span>Detailed stats</span>
                <span class="font-mono text-[10px] text-subtle">
                  {snap.totalActions ?? 0} total actions
                </span>
              </div>
              <div class="grid grid-cols-2 gap-x-4 gap-y-1.5 text-[11.5px] @[440px]:grid-cols-3">
                <div class="flex items-center justify-between gap-2">
                  <span class="text-subtle">Squash rate</span>
                  <span class="font-mono text-text tabular-nums">{squashRate}%</span>
                </div>
                <div class="flex items-center justify-between gap-2">
                  <span class="text-subtle">Criticals</span>
                  <span class="font-mono text-danger tabular-nums">{snap.criticalBugsClosed}</span>
                </div>
                <div class="flex items-center justify-between gap-2">
                  <span class="text-subtle">Clean sweeps</span>
                  <span class="font-mono text-h2 tabular-nums">{snap.cleanSweeps}</span>
                </div>
                <div class="flex items-center justify-between gap-2">
                  <span class="text-subtle">Bugs linked</span>
                  <span class="font-mono text-text tabular-nums">{snap.bugsLinked}</span>
                </div>
                <div class="flex items-center justify-between gap-2">
                  <span class="text-subtle">Screenshots</span>
                  <span class="font-mono text-text tabular-nums">{snap.screenshotsAdded}</span>
                </div>
                <div class="flex items-center justify-between gap-2">
                  <span class="text-subtle">Peak day</span>
                  <span class="font-mono text-accent tabular-nums">{snap.peakDayActions ?? 0}</span>
                </div>
                <div class="flex items-center justify-between gap-2 whitespace-nowrap">
                  <span class="text-subtle">Active days</span>
                  <span class="font-mono text-text tabular-nums">
                    {snap.activeDays ?? 0} ({avgActionsPerDay}/d)
                  </span>
                </div>
                <div class="flex items-center justify-between gap-2 whitespace-nowrap">
                  <span class="text-subtle">Daily quests</span>
                  <span class="font-mono text-text tabular-nums">{snap.dailyQuestsDone ?? 0}</span>
                </div>
                <div class="flex items-center justify-between gap-2 whitespace-nowrap">
                  <span class="text-subtle">Night owl</span>
                  <span class="font-mono text-h3 tabular-nums">{snap.nightOwlActions}</span>
                </div>
                <div class="flex items-center justify-between gap-2 whitespace-nowrap">
                  <span class="text-subtle">Early bird</span>
                  <span class="font-mono text-h3 tabular-nums">{snap.earlyBirdActions ?? 0}</span>
                </div>
                <div class="flex items-center justify-between gap-2 whitespace-nowrap">
                  <span class="text-subtle">Weekend</span>
                  <span class="font-mono text-h3 tabular-nums">{snap.weekendActions ?? 0}</span>
                </div>
              </div>
            </div>

            <!-- Quests tab: Story Campaign + 3 Daily Quests -->
          {:else if activeTab === "quests"}
            <div class="space-y-3">
              {#if story}
                <div
                  class="rounded-md border px-3 py-2.5 {story.completed
                    ? 'border-h2/40 bg-h2/10'
                    : 'border-accent/30 bg-accent/5'}"
                >
                  <div class="flex items-center justify-between gap-2">
                    <div class="flex min-w-0 items-center gap-2.5">
                      <div
                        class="flex h-8 w-8 shrink-0 items-center justify-center rounded border {story.completed
                          ? 'border-h2/40 bg-h2/15 text-h2'
                          : 'border-accent/35 bg-accent/10 text-accent'}"
                      >
                        <PixelSprite name={story.sprite} size={20} />
                      </div>
                      <div class="min-w-0">
                        <div class="flex items-center gap-1.5">
                          <span
                            class="rounded px-1 py-0.5 font-mono text-[9px] font-semibold {story.completed
                              ? 'bg-h2/20 text-h2'
                              : 'bg-accent/15 text-accent'}"
                          >
                            {story.completed
                              ? `CH ${story.totalStages}/${story.totalStages}`
                              : `CH ${story.stage}/${story.totalStages}`}
                          </span>
                          <span class="truncate text-[12.5px] font-semibold text-text">
                            {story.title}
                          </span>
                        </div>
                        <div class="truncate text-[10.5px] text-subtle">{story.subtitle}</div>
                      </div>
                    </div>
                    <span
                      class="shrink-0 font-mono text-[10.5px] font-semibold {story.completed
                        ? 'text-h2'
                        : 'text-accent'}"
                      title="Chapter completion bonus"
                    >
                      {story.completed ? "✓" : `+${story.rewardXp} XP`}
                    </span>
                  </div>

                  <!-- Stage pips -->
                  <div
                    class="mt-2 grid gap-1"
                    style="grid-template-columns: repeat({story.totalStages}, minmax(0, 1fr))"
                    aria-label="Campaign progress"
                  >
                    {#each Array.from({ length: story.totalStages }, (_, i) => i + 1) as s (s)}
                      <span
                        class="h-1 rounded-full {story.completed || s < story.stage
                          ? 'bg-h2'
                          : s === story.stage
                            ? 'bg-accent'
                            : 'bg-surface'}"
                      ></span>
                    {/each}
                  </div>

                  <div class="mt-2.5 space-y-1.5">
                    {#each storyQuests as sq (sq.id)}
                      {@const sqPct = Math.round((sq.progress / Math.max(1, sq.goal)) * 100)}
                      <div
                        class="rounded border px-2.5 py-1.5 transition-colors {sq.done
                          ? 'border-h2/35 bg-h2/10'
                          : 'border-border/80 bg-bg/50'}"
                      >
                        <div class="flex items-center justify-between gap-2">
                          <div class="flex min-w-0 items-center gap-2">
                            <span class={sq.done ? "text-h2" : "text-accent"}>
                              <PixelSprite
                                name={sq.done ? "check" : questSprite(sq.metric)}
                                size={14}
                              />
                            </span>
                            <span class="truncate text-[11.5px] font-medium text-text">
                              {sq.title}
                            </span>
                            <span class="truncate text-[10px] text-subtle">· {sq.detail}</span>
                          </div>
                          <div class="flex shrink-0 items-center gap-2 font-mono text-[10px]">
                            <span class="text-subtle">{sq.progress}/{sq.goal}</span>
                            <span class={sq.done ? "text-h2" : "text-accent"}>+{sq.bonusXp}</span>
                          </div>
                        </div>
                        <div class="mt-1 h-1 overflow-hidden rounded-full bg-surface">
                          <div
                            class="h-full rounded-full transition-all duration-500 {sq.done
                              ? 'bg-h2'
                              : 'bg-accent'}"
                            style="width: {sqPct}%"
                          ></div>
                        </div>
                      </div>
                    {/each}
                  </div>
                </div>
              {/if}

              <div class="space-y-2">
                <div class="flex items-center justify-between px-0.5">
                  <span class="text-[11px] font-medium text-muted">Daily</span>
                  <span class="font-mono text-[10px] text-subtle">
                    {doneQuests}/{quests.length}
                  </span>
                </div>
                {#each quests as q (q.id)}
                  {@const qPct = Math.round((q.progress / Math.max(1, q.goal)) * 100)}
                  <div
                    class="rounded-md border px-3 py-2 transition-colors {q.done
                      ? 'border-h2/40 bg-h2/10'
                      : 'border-border bg-bg/40'}"
                  >
                    <div class="flex items-center justify-between gap-2">
                      <div class="flex min-w-0 items-center gap-2">
                        <span class={q.done ? "text-h2" : "text-accent"}>
                          <PixelSprite name={q.done ? "check" : questSprite(q.metric)} size={16} />
                        </span>
                        <div class="min-w-0">
                          <div class="truncate text-[12px] font-medium text-text">{q.title}</div>
                          <div class="truncate text-[10.5px] text-subtle">{q.detail}</div>
                        </div>
                      </div>
                      <div class="shrink-0 text-right font-mono">
                        <div
                          class="text-[10.5px] font-semibold {q.done ? 'text-h2' : 'text-accent'}"
                        >
                          +{q.bonusXp} XP
                        </div>
                        <div class="text-[9.5px] text-subtle">{q.progress}/{q.goal}</div>
                      </div>
                    </div>
                    <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface">
                      <div
                        class="h-full rounded-full transition-all duration-500 {q.done
                          ? 'bg-h2'
                          : 'bg-accent'}"
                        style="width: {qPct}%"
                      ></div>
                    </div>
                  </div>
                {/each}
              </div>
            </div>

            <!-- Badges tab -->
          {:else if activeTab === "badges"}
            <!-- Badges grid with category filters and live progress bars -->
            <div>
              <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
                <div
                  class="flex flex-wrap items-center gap-1"
                  role="group"
                  aria-label="Badge filter"
                >
                  {#each [{ id: "all", label: "All" }, { id: "bugs", label: "Bugs" }, { id: "tests", label: "Tests" }, { id: "time", label: "Time" }, { id: "special", label: "Special" }, { id: "unlocked", label: "Unlocked" }] as tab (tab.id)}
                    <button
                      type="button"
                      onclick={() => (badgeFilter = tab.id as BadgeFilter)}
                      aria-pressed={badgeFilter === tab.id}
                      class="rounded px-2 py-0.5 text-[11px] transition-colors {badgeFilter ===
                      tab.id
                        ? 'bg-accent/15 font-medium text-accent'
                        : 'text-subtle hover:bg-hover hover:text-text'}"
                    >
                      {tab.label}
                    </button>
                  {/each}
                </div>
                <span class="rounded bg-bg px-1.5 py-0.5 font-mono text-[10.5px] text-subtle">
                  {snap.unlockedCount}/{badges.length}
                </span>
              </div>
              {#if filteredBadges.length === 0}
                <div
                  class="rounded-md border border-dashed border-border bg-bg/30 px-3 py-6 text-center text-[11.5px] text-subtle"
                >
                  No badges in this filter yet.
                </div>
              {:else}
                <div class="grid grid-cols-1 gap-1.5 @[440px]:grid-cols-2">
                  {#each filteredBadges as badge (badge.id)}
                    {@const goal = Math.max(1, badge.goal || 1)}
                    {@const cur = Math.min(goal, badge.progress || 0)}
                    {@const bPct = Math.round((cur / goal) * 100)}
                    <div
                      class="flex items-start gap-2.5 rounded-md border px-2.5 py-2 transition-colors {badge.unlocked
                        ? 'border-h2/35 bg-h2/10'
                        : 'border-border bg-bg/30 opacity-75'}"
                    >
                      <div
                        class="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded border {badge.unlocked
                          ? 'border-border/80 bg-surface'
                          : 'border-border/40 bg-bg/60'} {badgeColorClass(
                          badge.category,
                          badge.unlocked,
                        )}"
                      >
                        <PixelSprite name={badge.sprite || badge.id} size={20} />
                      </div>
                      <div class="min-w-0 flex-1">
                        <div class="flex items-start justify-between gap-1">
                          <span
                            class="text-[12px] leading-tight font-medium {badge.unlocked
                              ? 'text-text'
                              : 'text-muted'}"
                          >
                            {badge.name}
                          </span>
                          {#if !badge.unlocked && goal > 1}
                            <span class="shrink-0 font-mono text-[9.5px] text-subtle">
                              {cur}/{goal}
                            </span>
                          {/if}
                        </div>
                        <div class="mt-0.5 text-[10.5px] leading-snug text-subtle">
                          {badge.description}
                        </div>
                        {#if !badge.unlocked && goal > 1}
                          <div class="mt-1 h-1 overflow-hidden rounded-full bg-surface">
                            <div
                              class="h-full rounded-full bg-accent transition-all duration-500"
                              style="width: {bPct}%"
                            ></div>
                          </div>
                        {/if}
                      </div>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>

            <!-- Wrapped tab -->
          {:else if activeTab === "wrapped"}
            {@const w = snap.wrapped}
            <div class="rounded-lg border border-accent/35 bg-bg/60 p-4 text-center">
              <div
                class="sprite-float mx-auto flex h-14 w-14 items-center justify-center rounded-lg border border-accent/40 bg-accent/10 text-accent"
              >
                <PixelSprite name={w.sprite} size={32} />
              </div>
              <div class="mt-2 font-mono text-[10px] tracking-wider text-accent uppercase">
                QA Archetype
              </div>
              <h3 class="mt-0.5 text-[16px] font-semibold text-text">{w.archetype}</h3>
              <p class="mt-1 text-[11.5px] text-muted">{w.tagline}</p>

              <div class="mt-3 grid grid-cols-3 gap-1.5 font-mono text-[11px]">
                <div class="rounded border border-border bg-surface/60 px-2 py-1.5">
                  <div class="font-semibold text-text">{w.bugsClosed}</div>
                  <div class="text-[9.5px] text-subtle">Squashed</div>
                </div>
                <div class="rounded border border-border bg-surface/60 px-2 py-1.5">
                  <div class="font-semibold text-h3">{w.criticals}</div>
                  <div class="text-[9.5px] text-subtle">Criticals</div>
                </div>
                <div class="rounded border border-border bg-surface/60 px-2 py-1.5">
                  <div class="font-semibold text-h2">{w.cleanSweeps}</div>
                  <div class="text-[9.5px] text-subtle">Sweeps</div>
                </div>
              </div>

              <button
                type="button"
                onclick={() => void copyWrapped()}
                class="mt-3 inline-flex h-7 items-center gap-1.5 rounded border border-border bg-surface px-3 text-[11.5px] {wrappedCopied
                  ? 'text-h2'
                  : 'text-text hover:bg-hover'}"
                title="Copy Wrapped card as Markdown"
              >
                <PixelSprite name={wrappedCopied ? "check" : "reproducible"} size={12} />
                {wrappedCopied ? "Copied" : "Copy Card"}
              </button>
            </div>
          {/if}
        {/if}
      </div>

      <!-- Pinned footer -->
      {#if snap}
        <div
          class="flex shrink-0 items-center justify-between gap-2 border-t border-border bg-bg/40 px-4 py-2.5"
        >
          <span class="font-mono text-[10.5px] text-subtle">
            LVL {snap.level.level} · {snap.unlockedCount}/{badges.length} badges
          </span>
          <div class="flex items-center gap-2">
            {#if confirmingReset}
              <span class="text-[11.5px] text-muted">Reset all local stats?</span>
              <button
                type="button"
                onclick={() => {
                  confirmingReset = false;
                  void statsStore.reset();
                }}
                class="h-7 rounded bg-danger px-2.5 text-[11.5px] font-medium text-bg hover:opacity-90"
              >
                Reset
              </button>
              <button
                type="button"
                onclick={() => (confirmingReset = false)}
                class="h-7 rounded border border-border px-2.5 text-[11.5px] text-muted hover:text-text"
              >
                Cancel
              </button>
            {:else}
              <button
                type="button"
                onclick={() => (confirmingReset = true)}
                title="Reset stats"
                aria-label="Reset stats"
                class="flex h-7 w-7 items-center justify-center rounded border border-border text-subtle hover:bg-hover hover:text-danger"
              >
                <svg
                  class="h-3.5 w-3.5"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="1.75"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  aria-hidden="true"
                >
                  <path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6" />
                </svg>
              </button>
            {/if}
          </div>
        </div>
      {/if}
    </div>
  </div>
{/if}

<style>
  @keyframes modal-pop {
    0% {
      opacity: 0;
      transform: translateY(8px) scale(0.97);
    }
    100% {
      opacity: 1;
      transform: translateY(0) scale(1);
    }
  }
  @keyframes sprite-float {
    0%,
    100% {
      transform: translateY(0);
    }
    50% {
      transform: translateY(-2px);
    }
  }
  .modal-pop {
    animation: modal-pop 0.2s cubic-bezier(0.22, 1, 0.36, 1) forwards;
  }
  .sprite-float {
    animation: sprite-float 2s steps(3, end) infinite;
  }
  @media (prefers-reduced-motion: reduce) {
    .modal-pop,
    .sprite-float {
      animation: none;
    }
  }
</style>
