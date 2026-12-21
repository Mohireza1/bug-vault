<script lang="ts">
  import type { StatsSnapshot } from "../ipc";
  import { statsStore } from "../state/stats.svelte";
  import PixelSprite from "./PixelSprite.svelte";

  const RANKS = [
    { level: 1, title: "Tester", minXP: 0 },
    { level: 2, title: "Bug Hunter", minXP: 100 },
    { level: 3, title: "QA Detective", minXP: 300 },
    { level: 4, title: "Release Guardian", minXP: 700 },
    { level: 5, title: "Zero-Bug Legend", minXP: 1400 },
  ] as const;

  let confirmingReset = $state(false);
  let snap = $derived(statsStore.snapshot);
  let badges = $derived(snap?.badges ?? []);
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

  function badgeProgress(id: string, s: StatsSnapshot): { cur: number; goal: number } {
    switch (id) {
      case "first-blood":
        return { cur: Math.min(1, s.bugsLogged), goal: 1 };
      case "bug-squasher":
        return { cur: Math.min(10, s.bugsClosed), goal: 10 };
      case "reproducible":
        return { cur: Math.min(1, s.bugsLinked), goal: 1 };
      case "screenshot-pro":
        return { cur: Math.min(10, s.screenshotsAdded), goal: 10 };
      case "clean-sweep":
        return { cur: Math.min(1, s.cleanSweeps), goal: 1 };
      case "on-a-roll":
        return { cur: Math.min(3, s.bestStreak), goal: 3 };
      case "night-owl":
        return { cur: Math.min(1, s.nightOwlActions), goal: 1 };
      case "ship-it":
        return { cur: Math.min(1, s.releasesShipped), goal: 1 };
      default:
        return { cur: 0, goal: 1 };
    }
  }

  function badgeColorClass(id: string, unlocked: boolean): string {
    if (!unlocked) return "text-subtle";
    switch (id) {
      case "first-blood":
        return "text-danger";
      case "on-a-roll":
      case "night-owl":
        return "text-h3";
      case "clean-sweep":
      case "ship-it":
        return "text-h2";
      default:
        return "text-accent";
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
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="stats-modal-title"
  >
    <div
      class="modal-pop flex max-h-[86vh] w-full max-w-lg flex-col overflow-hidden rounded-lg border border-border bg-surface shadow-2xl"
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
          ✕
        </button>
      </div>

      <div class="flex-1 space-y-4 overflow-y-auto px-4 py-3.5">
        {#if statsStore.error}
          <p class="rounded border border-danger/30 bg-danger/10 px-3 py-2 text-[12px] text-danger">
            {statsStore.error}
          </p>
        {/if}

        {#if statsStore.loading && !snap}
          <p class="py-8 text-center text-[12px] text-subtle">Loading stats…</p>
        {:else if snap}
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

            <!-- Rank ladder -->
            <div class="mt-3 grid grid-cols-5 gap-1 border-t border-border/60 pt-2.5">
              {#each RANKS as r (r.level)}
                {@const reached = snap.level.level >= r.level}
                <div
                  class="flex flex-col items-center rounded px-1 py-1 text-center {reached
                    ? 'text-accent'
                    : 'text-subtle opacity-45'}"
                  title="LVL {r.level} · {r.title} ({r.minXP} XP)"
                >
                  <PixelSprite name="lvl-{r.level}" size={16} />
                  <span class="mt-0.5 font-mono text-[9px] text-muted">L{r.level}</span>
                </div>
              {/each}
            </div>
          </div>

          <!-- Counters & streaks with pixel sprites -->
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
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

          <!-- Badges grid with progress bars -->
          <div>
            <div class="mb-2 flex items-center justify-between">
              <span class="text-[12px] font-medium text-text">Badges</span>
              <span class="rounded bg-bg px-1.5 py-0.5 font-mono text-[10.5px] text-subtle">
                {snap.unlockedCount}/{badges.length}
              </span>
            </div>
            <div class="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
              {#each badges as badge (badge.id)}
                {@const prog = badgeProgress(badge.id, snap)}
                {@const bPct = Math.round((prog.cur / prog.goal) * 100)}
                <div
                  class="flex items-center gap-2.5 rounded-md border px-2.5 py-2 transition-colors {badge.unlocked
                    ? 'border-h2/35 bg-h2/10 hover:bg-h2/15'
                    : 'border-border bg-bg/30 opacity-75'}"
                >
                  <div
                    class="flex h-8 w-8 shrink-0 items-center justify-center rounded border {badge.unlocked
                      ? 'border-border/80 bg-surface'
                      : 'border-border/40 bg-bg/60'} {badgeColorClass(badge.id, badge.unlocked)}"
                  >
                    <PixelSprite name={badge.id} size={20} />
                  </div>
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center justify-between gap-1">
                      <span
                        class="truncate text-[12px] font-medium {badge.unlocked
                          ? 'text-text'
                          : 'text-muted'}"
                      >
                        {badge.name}
                      </span>
                      {#if !badge.unlocked && prog.goal > 1}
                        <span class="shrink-0 font-mono text-[9.5px] text-subtle">
                          {prog.cur}/{prog.goal}
                        </span>
                      {/if}
                    </div>
                    <div class="truncate text-[10.5px] text-subtle">{badge.description}</div>
                    {#if !badge.unlocked && prog.goal > 1}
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
          </div>

          <!-- Reset footer -->
          <div class="flex items-center justify-end gap-2 border-t border-border pt-3">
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
                class="h-7 rounded border border-border px-2.5 text-[11.5px] text-subtle hover:bg-hover hover:text-danger"
              >
                Reset stats
              </button>
            {/if}
          </div>
        {/if}
      </div>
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
