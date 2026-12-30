<script lang="ts">
  import { statsStore } from "../state/stats.svelte";
  import PixelSprite from "./PixelSprite.svelte";
</script>

{#if statsStore.enabled}
  <!-- Floating +XP pills above the bottom-left sidebar footer -->
  {#if statsStore.xpFloats.length > 0}
    <div
      class="pointer-events-none fixed bottom-12 left-3 z-40 flex flex-col-reverse gap-1.5"
      aria-live="polite"
    >
      {#each statsStore.xpFloats as item (item.id)}
        <div
          class="xp-float inline-flex items-center gap-1.5 rounded-full border bg-surface/95 px-2.5 py-1 font-mono text-[11px] font-semibold shadow-lg backdrop-blur-sm {item.amount <
          0
            ? 'border-danger/40 text-danger'
            : 'border-accent/40 text-accent'}"
        >
          <span>{item.amount > 0 ? `+${item.amount}` : item.amount} XP</span>
          <span class="text-[10px] font-normal text-muted">{item.label}</span>
        </div>
      {/each}
    </div>
  {/if}

  <!-- Level-up, Quest & Badge Unlock slide-up toasts (bottom-right) -->
  {#if statsStore.levelUpToast || statsStore.questToast || statsStore.badgeToast}
    <div
      class="fixed right-4 bottom-4 z-50 flex flex-col items-end gap-2"
      role="status"
      aria-live="polite"
    >
      {#if statsStore.questToast}
        {@const qt = statsStore.questToast}
        <button
          type="button"
          onclick={() => {
            statsStore.dismissQuestToast();
            void statsStore.openModal();
          }}
          class="toast-slide flex items-center gap-3 rounded-lg border bg-surface px-3.5 py-2.5 text-left shadow-2xl transition-colors hover:bg-hover {qt.kind ===
          'daily'
            ? 'border-accent/45'
            : 'border-h3/50'}"
        >
          <div
            class="flex h-9 w-9 shrink-0 items-center justify-center rounded-md border {qt.kind ===
            'daily'
              ? 'border-accent/35 bg-accent/10 text-accent'
              : 'border-h3/40 bg-h3/15 text-h3'}"
          >
            <PixelSprite name={qt.kind === "chapter" ? "crown" : "spark"} size={20} />
          </div>
          <div>
            <div
              class="font-mono text-[10px] font-semibold tracking-wider uppercase {qt.kind ===
              'daily'
                ? 'text-accent'
                : 'text-h3'}"
            >
              {qt.kind === "chapter"
                ? "Chapter Complete!"
                : qt.kind === "daily"
                  ? "Daily Quest Complete"
                  : "Quest Complete"}
            </div>
            <div class="text-[12.5px] font-semibold text-text">
              {qt.title}
              {#if qt.xp > 0}
                <span class="ml-1 font-mono text-[11px] font-medium text-h2">+{qt.xp} XP</span>
              {/if}
            </div>
            <div class="text-[10.5px] text-subtle">{qt.detail}</div>
          </div>
        </button>
      {/if}
      {#if statsStore.levelUpToast}
        {@const lv = statsStore.levelUpToast}
        <button
          type="button"
          onclick={() => {
            statsStore.dismissLevelUpToast();
            void statsStore.openModal();
          }}
          class="toast-slide flex items-center gap-3 rounded-lg border border-accent/50 bg-surface px-3.5 py-2.5 text-left shadow-2xl transition-colors hover:bg-hover"
        >
          <div
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-md border border-accent/40 bg-accent/15 text-accent"
          >
            <PixelSprite name="lvl-{lv.level}" size={24} />
          </div>
          <div>
            <div class="font-mono text-[10px] font-semibold tracking-wider text-accent uppercase">
              Level Up!
            </div>
            <div class="text-[12.5px] font-semibold text-text">
              LVL {lv.level} · {lv.title}
            </div>
          </div>
        </button>
      {/if}

      {#if statsStore.badgeToast}
        {@const b = statsStore.badgeToast}
        <button
          type="button"
          onclick={() => {
            statsStore.dismissBadgeToast();
            void statsStore.openModal();
          }}
          class="toast-slide flex items-center gap-3 rounded-lg border border-h2/45 bg-surface px-3.5 py-2.5 text-left shadow-2xl transition-colors hover:bg-hover"
        >
          <div
            class="flex h-9 w-9 shrink-0 items-center justify-center rounded-md border border-h2/35 bg-h2/10 text-h2"
          >
            <PixelSprite name={b.sprite || b.badgeId} size={22} />
          </div>
          <div>
            <div class="font-mono text-[10px] font-semibold tracking-wider text-h2 uppercase">
              Badge Unlocked
            </div>
            <div class="text-[12.5px] font-semibold text-text">{b.name}</div>
            <div class="text-[10.5px] text-subtle">{b.description}</div>
          </div>
        </button>
      {/if}
    </div>
  {/if}
{/if}

<style>
  @keyframes xp-rise {
    0% {
      opacity: 0;
      transform: translateY(10px) scale(0.92);
    }
    18% {
      opacity: 1;
      transform: translateY(0) scale(1);
    }
    75% {
      opacity: 1;
      transform: translateY(-18px) scale(1);
    }
    100% {
      opacity: 0;
      transform: translateY(-32px) scale(0.96);
    }
  }
  @keyframes toast-in {
    0% {
      opacity: 0;
      transform: translateY(14px) scale(0.96);
    }
    100% {
      opacity: 1;
      transform: translateY(0) scale(1);
    }
  }
  .xp-float {
    animation: xp-rise 1.45s cubic-bezier(0.22, 1, 0.36, 1) forwards;
  }
  .toast-slide {
    animation: toast-in 0.28s cubic-bezier(0.22, 1, 0.36, 1) forwards;
  }
  @media (prefers-reduced-motion: reduce) {
    .xp-float,
    .toast-slide {
      animation: none;
    }
  }
</style>
