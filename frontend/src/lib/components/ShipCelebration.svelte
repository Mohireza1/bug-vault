<script lang="ts">
  import { statsStore } from "../state/stats.svelte";
  import PixelSprite from "./PixelSprite.svelte";

  const pieces = Array.from({ length: 22 }, (_, i) => ({
    id: i,
    left: 4 + ((i * 4.4) % 92),
    delay: (i % 7) * 0.08,
    duration: 1.45 + (i % 4) * 0.25,
    color: i % 3 === 0 ? "bg-accent" : i % 3 === 1 ? "bg-h2" : "bg-h3",
  }));

  function handleKeydown(e: KeyboardEvent): void {
    if (statsStore.celebrating && e.key === "Escape") {
      e.preventDefault();
      statsStore.closeCelebration();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if statsStore.celebrating && statsStore.enabled}
  <div
    class="fixed inset-0 z-[60] flex items-center justify-center bg-black/55 p-4"
    role="dialog"
    aria-modal="true"
    aria-label="Release shipped celebration"
  >
    <div class="pointer-events-none fixed inset-0 overflow-hidden" aria-hidden="true">
      {#each pieces as p (p.id)}
        <span
          class="confetti-piece absolute -top-3 h-2 w-2 rounded-[1px] {p.color}"
          style="left: {p.left}%; animation-delay: {p.delay}s; animation-duration: {p.duration}s;"
        ></span>
      {/each}
    </div>

    <div
      class="relative z-10 w-full max-w-sm rounded-lg border border-h2/40 bg-surface p-5 text-center shadow-2xl"
    >
      <div
        class="rocket-bob mx-auto flex h-14 w-14 items-center justify-center rounded-lg border border-h2/40 bg-h2/10 text-h2"
      >
        <PixelSprite name="ship-it" size={34} />
      </div>
      <h2 class="mt-3 text-[15px] font-semibold text-text">
        {statsStore.celebrationTitle} shipped!
      </h2>
      <p class="mt-1 text-[12px] text-muted">
        All release standards passed. <span class="font-mono text-h2">+100 XP</span> earned.
      </p>
      {#if statsStore.snapshot}
        <div
          class="mt-3 inline-flex items-center gap-1.5 rounded border border-border bg-bg/60 px-2.5 py-1 font-mono text-[11px] text-muted"
        >
          <PixelSprite name="lvl-{statsStore.snapshot.level.level}" size={14} class="text-accent" />
          <span>
            LVL {statsStore.snapshot.level.level} · {statsStore.snapshot.level.title} ({statsStore
              .snapshot.xp} XP)
          </span>
        </div>
      {/if}
      <div class="mt-4 flex justify-center gap-2">
        <button
          type="button"
          onclick={() => {
            statsStore.closeCelebration();
            void statsStore.openModal();
          }}
          class="h-8 rounded border border-border px-3 text-[12px] text-text hover:bg-hover"
        >
          View Stats
        </button>
        <button
          type="button"
          onclick={() => statsStore.closeCelebration()}
          class="h-8 rounded bg-h2 px-4 text-[12px] font-medium text-bg hover:opacity-90"
        >
          Nice!
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  @keyframes confetti-fall {
    0% {
      transform: translateY(0) rotate(0deg);
      opacity: 1;
    }
    100% {
      transform: translateY(105vh) rotate(540deg);
      opacity: 0;
    }
  }
  @keyframes rocket-bob {
    0%,
    100% {
      transform: translateY(0);
    }
    50% {
      transform: translateY(-4px);
    }
  }
  .confetti-piece {
    animation-name: confetti-fall;
    animation-timing-function: ease-in;
    animation-fill-mode: forwards;
  }
  .rocket-bob {
    animation: rocket-bob 1.2s steps(3, end) infinite;
  }
  @media (prefers-reduced-motion: reduce) {
    .confetti-piece,
    .rocket-bob {
      animation: none;
    }
  }
</style>
