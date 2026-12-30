<script lang="ts">
  interface Props {
    query: string;
    replaceText: string;
    caseSensitive: boolean;
    showReplace: boolean;
    matchCount: number;
    activeIndex: number;
    onQueryChange: (q: string) => void;
    onReplaceTextChange: (r: string) => void;
    onToggleCase: () => void;
    onToggleReplace: () => void;
    onPrev: () => void;
    onNext: () => void;
    onReplaceOne: () => void;
    onReplaceAll: () => void;
    onClose: () => void;
  }

  let {
    query,
    replaceText,
    caseSensitive,
    showReplace,
    matchCount,
    activeIndex,
    onQueryChange,
    onReplaceTextChange,
    onToggleCase,
    onToggleReplace,
    onPrev,
    onNext,
    onReplaceOne,
    onReplaceAll,
    onClose,
  }: Props = $props();

  let findInputEl = $state<HTMLInputElement | null>(null);

  export function focusFind(): void {
    findInputEl?.focus();
    findInputEl?.select();
  }

  $effect(() => {
    findInputEl?.focus();
    findInputEl?.select();
  });
</script>

<div
  role="search"
  aria-label="Find and replace"
  class="bv-anim-slide-down fixed top-12 right-5 z-40 flex flex-col gap-1.5 rounded-lg border border-border bg-surface/95 p-2 text-[12px] shadow-2xl backdrop-blur-sm"
>
  <div class="flex items-center gap-1">
    <button
      type="button"
      onclick={onToggleReplace}
      title={showReplace ? "Hide replace" : "Show replace (Ctrl+H)"}
      aria-label={showReplace ? "Hide replace" : "Show replace"}
      aria-expanded={showReplace}
      class="flex h-6 w-5 shrink-0 items-center justify-center rounded text-subtle hover:bg-hover hover:text-text"
    >
      <svg
        class="h-3 w-3 transition-transform {showReplace ? 'rotate-90' : ''}"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="m9 18 6-6-6-6" />
      </svg>
    </button>

    <input
      bind:this={findInputEl}
      type="text"
      dir="auto"
      value={query}
      oninput={(e) => onQueryChange((e.currentTarget as HTMLInputElement).value)}
      onkeydown={(e) => {
        if (e.key === "Escape") {
          e.preventDefault();
          e.stopPropagation();
          onClose();
        } else if (e.key === "Enter") {
          e.preventDefault();
          if (e.shiftKey) onPrev();
          else onNext();
        }
      }}
      placeholder="Find…"
      aria-label="Find text"
      class="h-6 w-48 rounded border border-border bg-bg px-2 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
    />

    <button
      type="button"
      onclick={onToggleCase}
      aria-pressed={caseSensitive}
      title="Match case"
      aria-label="Match case"
      class="flex h-6 w-6 shrink-0 items-center justify-center rounded border font-mono text-[11px] font-semibold transition-colors {caseSensitive
        ? 'border-accent/50 bg-accent/15 text-accent'
        : 'border-transparent text-subtle hover:bg-hover hover:text-text'}"
    >
      Aa
    </button>

    <span class="min-w-[44px] text-center font-mono text-[10.5px] text-subtle tabular-nums">
      {#if !query}
        0/0
      {:else if matchCount === 0}
        No match
      {:else}
        {activeIndex + 1}/{matchCount}
      {/if}
    </span>

    <button
      type="button"
      onclick={onPrev}
      disabled={matchCount === 0}
      title="Previous match (Shift+Enter)"
      aria-label="Previous match"
      class="flex h-6 w-6 shrink-0 items-center justify-center rounded text-muted hover:bg-hover hover:text-text disabled:opacity-35"
    >
      <svg
        class="h-3.5 w-3.5"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="m18 15-6-6-6 6" />
      </svg>
    </button>

    <button
      type="button"
      onclick={onNext}
      disabled={matchCount === 0}
      title="Next match (Enter)"
      aria-label="Next match"
      class="flex h-6 w-6 shrink-0 items-center justify-center rounded text-muted hover:bg-hover hover:text-text disabled:opacity-35"
    >
      <svg
        class="h-3.5 w-3.5"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="m6 9 6 6 6-6" />
      </svg>
    </button>

    <button
      type="button"
      onclick={onClose}
      title="Close (Esc)"
      aria-label="Close find bar"
      class="flex h-6 w-6 shrink-0 items-center justify-center rounded text-subtle hover:bg-hover hover:text-text"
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

  {#if showReplace}
    <div class="flex items-center gap-1 pl-6">
      <input
        type="text"
        dir="auto"
        value={replaceText}
        oninput={(e) => onReplaceTextChange((e.currentTarget as HTMLInputElement).value)}
        onkeydown={(e) => {
          if (e.key === "Escape") {
            e.preventDefault();
            e.stopPropagation();
            onClose();
          } else if (e.key === "Enter") {
            e.preventDefault();
            onReplaceOne();
          }
        }}
        placeholder="Replace with…"
        aria-label="Replace text"
        class="h-6 w-48 rounded border border-border bg-bg px-2 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
      />
      <button
        type="button"
        onclick={onReplaceOne}
        disabled={matchCount === 0}
        class="h-6 rounded border border-border bg-bg px-2 text-[11px] text-text hover:bg-hover disabled:opacity-35"
      >
        Replace
      </button>
      <button
        type="button"
        onclick={onReplaceAll}
        disabled={matchCount === 0}
        class="h-6 rounded border border-border bg-bg px-2 text-[11px] text-text hover:bg-hover disabled:opacity-35"
      >
        All
      </button>
    </div>
  {/if}
</div>
