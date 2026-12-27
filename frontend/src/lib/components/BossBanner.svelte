<script module lang="ts">
  import type { BugEntry, BugSeverity } from "../editor/bugs";

  const HP_WEIGHT: Record<BugSeverity, number> = {
    critical: 400,
    high: 250,
    medium: 150,
    low: 100,
  };

  export function computeBossHP(bugs: readonly BugEntry[]): { current: number; max: number } {
    let max = 0;
    let current = 0;
    for (const b of bugs) {
      const w = HP_WEIGHT[b.severity] ?? 150;
      max += w;
      if (!b.done) current += w;
    }
    return { current, max };
  }
</script>

<script lang="ts">
  import { onDestroy } from "svelte";
  import BossSprite, { pickBossForPath } from "./BossSprite.svelte";

  interface Props {
    relPath: string;
    bugs: BugEntry[];
    openCount: number;
    doneCount: number;
    donePct: number;
    statusFilter: "all" | "open" | "done";
    onToggleFilter: (status: "open" | "done") => void;
  }

  let { relPath, bugs, openCount, doneCount, donePct, statusFilter, onToggleFilter }: Props =
    $props();

  interface FloatingNum {
    id: number;
    amount: number;
    kind: "dmg" | "heal";
  }

  const boss = $derived(pickBossForPath(relPath));
  const hp = $derived(computeBossHP(bugs));
  const defeated = $derived(hp.max > 0 && hp.current === 0);
  const hpPct = $derived(hp.max > 0 ? Math.trunc((hp.current * 100) / hp.max) : 0);

  let trailPct = $state(0);
  let fx = $state<"idle" | "hit" | "heal" | "slain">("idle");
  let fxKey = $state(0);
  let floats = $state<FloatingNum[]>([]);
  let nextFloatId = 1;

  let prevPath = "";
  let prevCurrent = -1;
  let prevDefeated = false;
  let fxTimer: ReturnType<typeof setTimeout> | null = null;
  let trailTimer: ReturnType<typeof setTimeout> | null = null;
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const floatTimers = new Set<ReturnType<typeof setTimeout>>();

  function spawnFloat(amount: number, kind: "dmg" | "heal"): void {
    const id = nextFloatId++;
    floats = [...floats.slice(-4), { id, amount, kind }];
    const t = setTimeout(() => {
      floatTimers.delete(t);
      floats = floats.filter((f) => f.id !== id);
    }, 950);
    floatTimers.add(t);
  }

  function triggerFx(next: "hit" | "heal" | "slain", ms: number): void {
    fx = next;
    fxKey++;
    if (fxTimer) clearTimeout(fxTimer);
    fxTimer = setTimeout(() => {
      fx = "idle";
      fxTimer = null;
    }, ms);
  }

  $effect(() => {
    const curPath = relPath;
    const curHP = hp.current;
    const curPct = hpPct;
    const isDefeated = defeated;

    if (curPath !== prevPath) {
      prevPath = curPath;
      prevCurrent = curHP;
      prevDefeated = isDefeated;
      trailPct = curPct;
      fx = "idle";
      floats = [];
      return;
    }

    if (prevCurrent < 0) {
      prevCurrent = curHP;
      prevDefeated = isDefeated;
      trailPct = curPct;
      return;
    }

    const delta = curHP - prevCurrent;
    prevCurrent = curHP;

    if (delta < 0) {
      spawnFloat(-delta, "dmg");
      if (isDefeated && !prevDefeated) {
        triggerFx("slain", 900);
      } else {
        triggerFx("hit", 420);
      }
      if (trailTimer) clearTimeout(trailTimer);
      trailTimer = setTimeout(() => {
        trailPct = curPct;
        trailTimer = null;
      }, 280);
    } else if (delta > 0) {
      spawnFloat(delta, "heal");
      triggerFx("heal", 520);
      trailPct = curPct;
    } else if (curPct !== trailPct) {
      trailPct = curPct;
    }

    prevDefeated = isDefeated;
  });

  onDestroy(() => {
    if (fxTimer) clearTimeout(fxTimer);
    if (trailTimer) clearTimeout(trailTimer);
    for (const t of floatTimers) clearTimeout(t);
    floatTimers.clear();
  });
</script>

{#if bugs.length > 0}
  <!-- Single compact row replacing the default progress bar (zero extra vertical space stolen from bugs list). -->
  <div
    class="relative z-10 flex shrink-0 items-center gap-2.5 overflow-visible border-b border-border/60 bg-sidebar/55 px-5 py-1 text-[11px] transition-colors {fx ===
    'hit'
      ? 'bg-danger/10'
      : fx === 'heal'
        ? 'bg-h2/10'
        : ''}"
    style:--boss-glow={boss.glowColor}
    role="status"
    aria-label="Boss {boss.name}: {hp.current} of {hp.max} HP"
  >
    <!-- Compact Boss Sprite (scales up sharply on hover without bloating bar height) -->
    <div
      class="group/boss relative flex h-11 w-11 shrink-0 items-center justify-center overflow-visible"
      title="{boss.name} — {boss.title} ({hp.current}/{hp.max} HP)"
    >
      {#if !defeated}
        <div class="boss-aura absolute -inset-0.5 rounded-full" aria-hidden="true"></div>
      {/if}

      {#key fx === "idle" ? "idle" : fxKey}
        <div
          class="relative z-10 transition-transform duration-150 group-hover/boss:scale-125 {defeated &&
          fx !== 'slain'
            ? ''
            : fx === 'hit'
              ? 'boss-hit'
              : fx === 'heal'
                ? 'boss-heal'
                : fx === 'slain'
                  ? 'boss-slain'
                  : 'boss-idle'}"
        >
          <BossSprite {boss} size={44} {defeated} />
        </div>
      {/key}

      {#if fx === "slain"}
        <div class="boss-burst pointer-events-none absolute inset-0" aria-hidden="true"></div>
      {/if}

      {#each floats as f (f.id)}
        <span
          class="boss-float pointer-events-none absolute top-0 left-1/2 z-30 -translate-x-1/2 font-mono text-[13px] font-bold whitespace-nowrap tabular-nums drop-shadow {f.kind ===
          'dmg'
            ? 'text-danger'
            : 'text-h2'}"
          aria-hidden="true"
        >
          {f.kind === "dmg" ? `-${f.amount}` : `+${f.amount}`}
        </span>
      {/each}
    </div>

    <span
      class="hidden shrink-0 text-[11px] font-semibold tracking-tight sm:inline {defeated
        ? 'text-subtle line-through'
        : 'text-text'}"
      title="{boss.name} — {boss.title}"
    >
      {boss.name}
    </span>

    {#if defeated}
      <span
        class="shrink-0 rounded border border-h2/40 bg-h2/15 px-1 py-0.5 font-mono text-[9px] font-semibold tracking-wider text-h2"
      >
        SLAIN
      </span>
    {/if}

    <!-- Integer HP Bar -->
    <div
      class="relative h-2 min-w-0 flex-1 overflow-hidden rounded-sm border border-border/80 bg-bg"
      role="progressbar"
      aria-label="{boss.name} HP"
      aria-valuenow={hp.current}
      aria-valuemin={0}
      aria-valuemax={hp.max}
    >
      {#if trailPct > hpPct}
        <div
          class="absolute inset-y-0 left-0 bg-h3/75 transition-[width] duration-300 ease-out"
          style:width="{trailPct}%"
        ></div>
      {/if}
      <div
        class="relative h-full transition-[width] duration-150 {defeated
          ? 'bg-h2/50'
          : fx === 'heal'
            ? 'bg-h2'
            : hpPct <= 25
              ? 'bg-danger'
              : 'bg-danger/85'}"
        style:width="{hpPct}%"
      ></div>
    </div>

    <span
      class="hidden shrink-0 font-mono text-[10.5px] tabular-nums md:inline {defeated
        ? 'text-h2'
        : hpPct <= 25
          ? 'text-danger'
          : 'text-muted'}"
    >
      {hp.current}/{hp.max} HP
    </span>

    <!-- Inline Open / Closed / % filters -->
    <button
      type="button"
      onclick={() => onToggleFilter("open")}
      aria-pressed={statusFilter === "open"}
      title="Filter open bugs"
      class="inline-flex shrink-0 items-center gap-1 rounded px-1 py-0.5 font-mono tabular-nums transition-colors hover:bg-hover {statusFilter ===
      'open'
        ? 'bg-danger/15 text-danger'
        : 'text-muted'}"
    >
      <span class="h-1.5 w-1.5 rounded-full bg-danger" aria-hidden="true"></span>
      {openCount}
    </button>

    <button
      type="button"
      onclick={() => onToggleFilter("done")}
      aria-pressed={statusFilter === "done"}
      title="Filter closed bugs"
      class="inline-flex shrink-0 items-center gap-1 rounded px-1 py-0.5 font-mono tabular-nums transition-colors hover:bg-hover {statusFilter ===
      'done'
        ? 'bg-success/15 text-success'
        : 'text-muted'}"
    >
      <span class="h-1.5 w-1.5 rounded-full bg-success" aria-hidden="true"></span>
      {doneCount}
    </button>

    <span
      class="shrink-0 font-mono text-[10.5px] text-subtle tabular-nums"
      title="{doneCount} of {openCount + doneCount} bugs closed"
    >
      {donePct}%
    </span>
  </div>
{/if}

<style>
  .boss-aura {
    background: radial-gradient(circle, var(--boss-glow) 0%, transparent 72%);
    opacity: 0.28;
    animation: boss-pulse 2.8s ease-in-out infinite;
  }

  .boss-idle {
    animation: boss-bob 2.6s ease-in-out infinite;
  }

  .boss-hit {
    animation: boss-shake 0.36s cubic-bezier(0.36, 0.07, 0.19, 0.97) both;
    filter: brightness(1.8) saturate(1.4) drop-shadow(0 0 6px var(--color-danger));
  }

  .boss-heal {
    animation: boss-bounce 0.45s ease-out both;
    filter: brightness(1.35) drop-shadow(0 0 8px var(--color-h2));
  }

  .boss-slain {
    animation: boss-defeat 0.85s ease-out both;
  }

  .boss-burst {
    border: 2px solid var(--color-h2);
    border-radius: 9999px;
    animation: boss-ring 0.65s ease-out forwards;
  }

  .boss-float {
    animation: boss-float-up 0.95s ease-out forwards;
  }

  @keyframes boss-bob {
    0%,
    100% {
      transform: translateY(0);
    }
    50% {
      transform: translateY(-1.5px);
    }
  }

  @keyframes boss-pulse {
    0%,
    100% {
      opacity: 0.18;
      transform: scale(0.9);
    }
    50% {
      opacity: 0.38;
      transform: scale(1.18);
    }
  }

  @keyframes boss-shake {
    0%,
    100% {
      transform: translateX(0);
    }
    20% {
      transform: translateX(-3px) rotate(-4deg);
    }
    40% {
      transform: translateX(3px) rotate(4deg);
    }
    60% {
      transform: translateX(-2px) rotate(-2deg);
    }
    80% {
      transform: translateX(1.5px) rotate(1deg);
    }
  }

  @keyframes boss-bounce {
    0% {
      transform: scale(1);
    }
    35% {
      transform: scale(1.18) translateY(-2px);
    }
    100% {
      transform: scale(1);
    }
  }

  @keyframes boss-defeat {
    0% {
      transform: scale(1);
      filter: brightness(2.2);
      opacity: 1;
    }
    35% {
      transform: scale(1.22) rotate(6deg);
      filter: brightness(1.8);
      opacity: 0.9;
    }
    100% {
      transform: scale(0.92);
      filter: grayscale(1);
      opacity: 0.42;
    }
  }

  @keyframes boss-ring {
    0% {
      transform: scale(0.45);
      opacity: 0.95;
    }
    100% {
      transform: scale(1.65);
      opacity: 0;
    }
  }

  @keyframes boss-float-up {
    0% {
      opacity: 0;
      transform: translate(-50%, 6px) scale(0.85);
    }
    18% {
      opacity: 1;
      transform: translate(-50%, -4px) scale(1.12);
    }
    100% {
      opacity: 0;
      transform: translate(-50%, -22px) scale(1);
    }
  }
</style>
