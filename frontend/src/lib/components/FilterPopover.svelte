<script lang="ts">
  import type { Snippet } from "svelte";
  import { uiStore } from "../state/ui.svelte";

  interface Props {
    activeCount?: number;
    align?: "start" | "end";
    onReset?: () => void;
    children: Snippet;
  }

  let { activeCount = 0, align = "start", onReset, children }: Props = $props();

  let open = $state(false);
  let rootEl = $state<HTMLDivElement | null>(null);

  function handleWindowPointerDown(e: PointerEvent): void {
    if (!open || !rootEl) return;
    if (!rootEl.contains(e.target as Node)) {
      open = false;
    }
  }

  function handleWindowKeydown(e: KeyboardEvent): void {
    if (!open || e.key !== "Escape" || e.defaultPrevented) return;
    // Let any nested popover (e.g. DatePicker calendar) close first.
    if (rootEl?.querySelector('[role="dialog"] [role="dialog"]')) return;
    e.preventDefault();
    e.stopPropagation();
    open = false;
  }
</script>

<svelte:window onpointerdown={handleWindowPointerDown} onkeydown={handleWindowKeydown} />

<div bind:this={rootEl} class="relative inline-flex shrink-0">
  <button
    type="button"
    onclick={() => (open = !open)}
    aria-expanded={open}
    aria-haspopup="dialog"
    class="inline-flex h-7 items-center gap-1.5 rounded-md border px-2.5 text-[11.5px] font-medium transition-colors {activeCount >
      0 || open
      ? 'border-accent/50 bg-accent/10 text-text'
      : 'border-border bg-surface text-muted hover:bg-hover hover:text-text'}"
  >
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.75"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3" />
    </svg>
    <span>Filters</span>
    {#if activeCount > 0}
      <span
        class="inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-accent px-1 font-mono text-[10px] font-semibold text-bg tabular-nums"
      >
        {activeCount}
      </span>
    {/if}
  </button>

  {#if open}
    <div
      role="dialog"
      aria-label="Filters"
      class="bv-anim-menu absolute top-full z-40 mt-1.5 w-[272px] space-y-3 overflow-y-auto rounded-lg border border-border bg-sidebar p-3 shadow-2xl {align ===
      'end'
        ? 'right-0'
        : 'left-0'}"
      style="max-width: calc(100vw / {uiStore.scale} - 2rem); max-height: calc(70vh / {uiStore.scale});"
    >
      <div class="flex items-center justify-between border-b border-border/70 pb-2">
        <span class="text-[11.5px] font-semibold text-text">Filters</span>
        {#if activeCount > 0 && onReset}
          <button
            type="button"
            onclick={onReset}
            class="rounded px-1.5 py-0.5 text-[11px] text-accent hover:bg-accent/10"
          >
            Reset
          </button>
        {/if}
      </div>
      <div class="space-y-3">
        {@render children()}
      </div>
    </div>
  {/if}
</div>
