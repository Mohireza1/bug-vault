<script lang="ts">
  export interface SlashCommandItem {
    id: string;
    label: string;
    hint: string;
    keywords: string;
    run: () => void;
  }

  interface Props {
    left: number;
    top: number;
    items: SlashCommandItem[];
    selectedIndex: number;
    onSelect: (item: SlashCommandItem) => void;
    onHover: (idx: number) => void;
  }

  let { left, top, items, selectedIndex, onSelect, onHover }: Props = $props();
  let listEl = $state<HTMLDivElement | null>(null);

  $effect(() => {
    const idx = selectedIndex;
    const container = listEl;
    if (!container) return;
    const btn = container.querySelector<HTMLElement>(`[data-slash-idx="${idx}"]`);
    btn?.scrollIntoView?.({ block: "nearest" });
  });
</script>

<div
  bind:this={listEl}
  role="listbox"
  tabindex="-1"
  aria-label="Insert block"
  class="bv-anim-menu fixed z-50 max-h-64 w-56 overflow-y-auto rounded-lg border border-border bg-surface/95 p-1 text-[12px] shadow-2xl backdrop-blur-sm"
  style="left: {left}px; top: {top}px"
  onmousedown={(e) => e.preventDefault()}
>
  {#if items.length === 0}
    <div class="px-2.5 py-2 text-[11.5px] text-subtle">No matching blocks</div>
  {:else}
    {#each items as item, idx (item.id)}
      <button
        type="button"
        role="option"
        data-slash-idx={idx}
        aria-selected={idx === selectedIndex}
        onmouseenter={() => onHover(idx)}
        onclick={() => onSelect(item)}
        class="flex w-full items-center justify-between gap-2 rounded px-2.5 py-1.5 text-left transition-colors {idx ===
        selectedIndex
          ? 'bg-accent/15 text-text'
          : 'text-muted hover:bg-hover hover:text-text'}"
      >
        <span class="font-medium">{item.label}</span>
        <span class="font-mono text-[10px] text-subtle">{item.hint}</span>
      </button>
    {/each}
  {/if}
</div>
