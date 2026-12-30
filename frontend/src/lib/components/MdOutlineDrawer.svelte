<script lang="ts">
  export interface OutlineHeading {
    level: number;
    text: string;
    pos: number;
  }

  interface Props {
    headings: OutlineHeading[];
    onJump: (pos: number) => void;
    onClose: () => void;
  }

  let { headings, onJump, onClose }: Props = $props();
</script>

<aside
  aria-label="Document outline"
  class="bv-anim-drawer-right flex w-52 shrink-0 flex-col border-l border-border/80 bg-sidebar/50 text-[12px]"
>
  <div class="flex items-center justify-between border-b border-border/60 px-3 py-2">
    <span class="text-[11px] font-semibold tracking-wide text-subtle uppercase">Outline</span>
    <button
      type="button"
      onclick={onClose}
      title="Hide outline"
      aria-label="Hide outline"
      class="flex h-5 w-5 items-center justify-center rounded text-subtle hover:bg-hover hover:text-text"
    >
      <svg
        class="h-3 w-3"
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

  <div class="min-h-0 flex-1 overflow-y-auto px-2 py-2">
    {#if headings.length === 0}
      <p class="px-2 py-4 text-[11.5px] text-subtle">No headings yet.</p>
    {:else}
      <ul class="space-y-0.5">
        {#each headings as h, i (`${h.pos}-${i}`)}
          <li>
            <button
              type="button"
              dir="auto"
              onclick={() => onJump(h.pos)}
              style="padding-inline-start: {(h.level - 1) * 10 + 8}px"
              class="block w-full truncate rounded py-1 pr-2 text-start transition-colors hover:bg-hover hover:text-text {h.level ===
              1
                ? 'font-medium text-text'
                : 'text-muted'}"
              title={h.text}
            >
              {h.text}
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</aside>
