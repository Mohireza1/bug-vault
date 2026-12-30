<script lang="ts">
  import { onDestroy } from "svelte";
  import { uiStore } from "../state/ui.svelte";

  export type MenuIcon =
    | "cut"
    | "copy"
    | "paste"
    | "text"
    | "selectAll"
    | "format"
    | "plus"
    | "bold"
    | "italic"
    | "strike"
    | "code"
    | "clear"
    | "heading"
    | "list"
    | "orderedList"
    | "task"
    | "quote"
    | "codeBlock"
    | "divider"
    | "link"
    | "undo"
    | "redo"
    | "save"
    | "switch"
    | "file"
    | "folder"
    | "rename"
    | "refresh"
    | "trash"
    | "open"
    | "ignore";

  export type MenuItem =
    | { kind: "separator" }
    | {
        kind: "action";
        label: string;
        icon?: MenuIcon;
        shortcut?: string;
        danger?: boolean;
        disabled?: boolean;
        onSelect: () => void;
      }
    | {
        kind: "submenu";
        label: string;
        icon?: MenuIcon;
        items: MenuItem[];
      };

  interface Props {
    x: number;
    y: number;
    label: string;
    items: MenuItem[];
    onClose: () => void;
  }

  let { x, y, label, items, onClose }: Props = $props();

  let menuEl = $state<HTMLElement | null>(null);
  let pos = $state<{ left: number; top: number }>({ left: 0, top: 0 });
  let openSubmenu = $state<number | null>(null);
  let subPos = $state<{ left: number; top: number }>({ left: 0, top: 0 });
  let flipSubmenuLeft = $state(false);
  let closeSubTimer: ReturnType<typeof setTimeout> | null = null;

  function cancelSubClose(): void {
    if (closeSubTimer) {
      clearTimeout(closeSubTimer);
      closeSubTimer = null;
    }
  }

  function computeSubPos(anchorEl: HTMLElement | null, itemCount: number): void {
    const scale = uiStore.scale || 1;
    const vw = window.innerWidth / scale;
    const vh = window.innerHeight / scale;
    const subW = 196;
    const fontScale = (uiStore.fontSize || 13) / 13;
    const estH = Math.min(itemCount * Math.ceil(30 * fontScale) + 16, vh - 12);
    if (!anchorEl) {
      const menuW = menuEl?.offsetWidth ?? 208;
      const left = flipSubmenuLeft ? Math.max(6, pos.left - subW) : pos.left + menuW;
      subPos = { left, top: pos.top };
      return;
    }
    const r = anchorEl.getBoundingClientRect();
    const shouldFlip = flipSubmenuLeft || r.right / scale + subW + 6 > vw;
    const left = shouldFlip
      ? Math.max(6, r.left / scale - subW)
      : Math.min(vw - subW - 6, r.right / scale);
    const top = Math.max(6, Math.min(r.top / scale - 4, vh - estH - 6));
    subPos = { left, top };
  }

  function showSubmenu(idx: number, anchorEl?: HTMLElement | null): void {
    cancelSubClose();
    openSubmenu = idx;
    const it = items[idx];
    if (it && it.kind === "submenu") {
      computeSubPos(anchorEl ?? null, it.items.length);
    }
  }

  const activeSubmenuItems = $derived.by(() => {
    if (openSubmenu === null) return null;
    const it = items[openSubmenu];
    return it && it.kind === "submenu" ? it.items : null;
  });

  function scheduleSubClose(idx: number): void {
    cancelSubClose();
    closeSubTimer = setTimeout(() => {
      if (openSubmenu === idx) openSubmenu = null;
    }, 150);
  }

  $effect(() => {
    const scale = uiStore.scale || 1;
    const vw = window.innerWidth / scale;
    const vh = window.innerHeight / scale;
    const rawX = x / scale;
    const rawY = y / scale;
    const w = menuEl?.offsetWidth ?? 210;
    const h = menuEl?.offsetHeight ?? 260;

    const left = Math.max(6, Math.min(rawX, vw - w - 6));
    const top = Math.max(6, Math.min(rawY, vh - h - 6));
    pos = { left, top };
    flipSubmenuLeft = left + w + 200 > vw;
  });

  onDestroy(cancelSubClose);

  function handleWindowKey(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      onClose();
    }
  }

  function run(item: MenuItem): void {
    if (item.kind !== "action" || item.disabled) return;
    onClose();
    item.onSelect();
  }
</script>

<svelte:window onclick={onClose} onkeydown={handleWindowKey} />

{#snippet iconSvg(name: MenuIcon | undefined)}
  {#if name === "cut"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <circle cx="6" cy="6" r="3" />
      <circle cx="6" cy="18" r="3" />
      <path d="M20 4 8.12 15.88M14.47 14.48 20 20M8.12 8.12 12 12" />
    </svg>
  {:else if name === "copy"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <rect x="9" y="9" width="13" height="13" rx="2" />
      <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
    </svg>
  {:else if name === "paste"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <rect x="8" y="2" width="8" height="4" rx="1" />
      <path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2" />
    </svg>
  {:else if name === "text" || name === "selectAll"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M4 7V4h16v3M9 20h6M12 4v16" />
    </svg>
  {:else if name === "format"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M6 19 12 5l6 14M8.5 14h7" />
    </svg>
  {:else if name === "plus"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      aria-hidden="true"
    >
      <path d="M12 5v14M5 12h14" />
    </svg>
  {:else if name === "bold"}
    <span class="flex h-3.5 w-3.5 shrink-0 items-center justify-center text-[11px] font-bold">
      B
    </span>
  {:else if name === "italic"}
    <span class="flex h-3.5 w-3.5 shrink-0 items-center justify-center text-[11px] italic">I</span>
  {:else if name === "strike"}
    <span class="flex h-3.5 w-3.5 shrink-0 items-center justify-center text-[11px] line-through">
      S
    </span>
  {:else if name === "code"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="m8 9-4 3 4 3M16 9l4 3-4 3" />
    </svg>
  {:else if name === "clear"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M4 7V4h16v3M12 4v6M3 21 21 3" />
    </svg>
  {:else if name === "ignore"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="9" />
      <path d="m5.6 5.6 12.8 12.8" />
    </svg>
  {:else if name === "heading"}
    <span
      class="flex h-3.5 w-3.5 shrink-0 items-center justify-center font-mono text-[10px] font-semibold"
    >
      H
    </span>
  {:else if name === "list"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      aria-hidden="true"
    >
      <path d="M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01" />
    </svg>
  {:else if name === "orderedList"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      aria-hidden="true"
    >
      <path d="M10 6h10M10 12h10M10 18h10M4 6h1v4M4 10h2M4 16h2l-2 2h2" />
    </svg>
  {:else if name === "task"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <rect x="3" y="5" width="6" height="6" rx="1" />
      <path d="m4.5 8 1 1 2-2M13 8h8M13 16h8" />
      <rect x="3" y="13" width="6" height="6" rx="1" />
    </svg>
  {:else if name === "quote"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M3 21c3 0 7-1 7-8V5H4v8h4c0 2-1 4-5 4M14 21c3 0 7-1 7-8V5h-6v8h4c0 2-1 4-5 4" />
    </svg>
  {:else if name === "codeBlock"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="m8 9-4 3 4 3M16 9l4 3-4 3M14 5l-4 14" />
    </svg>
  {:else if name === "divider"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.8"
      stroke-linecap="round"
      aria-hidden="true"
    >
      <path d="M4 12h16" />
    </svg>
  {:else if name === "link"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
      <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
    </svg>
  {:else if name === "undo"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M9 14 4 9l5-5" />
      <path d="M4 9h10a6 6 0 0 1 0 12h-3" />
    </svg>
  {:else if name === "redo"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="m15 14 5-5-5-5" />
      <path d="M20 9H10a6 6 0 0 0 0 12h3" />
    </svg>
  {:else if name === "save"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2Z" />
      <path d="M17 21v-8H7v8M7 3v5h8" />
    </svg>
  {:else if name === "switch"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="m16 3 4 4-4 4M20 7H4M8 21l-4-4 4-4M4 17h16" />
    </svg>
  {:else if name === "file" || name === "open"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z" />
      <path d="M14 2v6h6" />
    </svg>
  {:else if name === "folder"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />
    </svg>
  {:else if name === "rename"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M12 20h9" />
      <path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" />
    </svg>
  {:else if name === "refresh"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M21 12a9 9 0 1 1-2.64-6.36" />
      <path d="M21 3v6h-6" />
    </svg>
  {:else if name === "trash"}
    <svg
      class="h-3.5 w-3.5 shrink-0"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6" />
    </svg>
  {:else}
    <span class="h-3.5 w-3.5 shrink-0"></span>
  {/if}
{/snippet}

<!-- svelte-ignore a11y_interactive_supports_focus -->
<div
  bind:this={menuEl}
  class="bv-anim-menu fixed z-50 max-h-[calc(100%-12px)] w-52 overflow-y-auto rounded-md border border-border bg-surface py-1 text-[12.5px] shadow-2xl"
  style="left: {pos.left}px; top: {pos.top}px"
  role="menu"
  aria-label={label}
  onmousedown={(e) => e.preventDefault()}
  onclick={(e) => e.stopPropagation()}
  oncontextmenu={(e) => e.preventDefault()}
  onkeydown={handleWindowKey}
>
  {#each items as item, idx (idx)}
    {#if item.kind === "separator"}
      <div class="my-1 border-t border-border"></div>
    {:else if item.kind === "action"}
      <button
        type="button"
        role="menuitem"
        disabled={item.disabled}
        onmouseenter={() => {
          cancelSubClose();
          openSubmenu = null;
        }}
        onclick={() => run(item)}
        class="flex w-full items-center gap-2.5 px-2.5 py-1.5 text-left transition-colors hover:bg-hover disabled:opacity-40 {item.danger
          ? 'text-danger'
          : 'text-text'}"
      >
        <span class={item.danger ? "text-danger" : "text-muted"}>
          {@render iconSvg(item.icon)}
        </span>
        <span class="flex-1 truncate">{item.label}</span>
        {#if item.shortcut}
          <span class="shrink-0 font-mono text-[10px] text-subtle">{item.shortcut}</span>
        {/if}
      </button>
    {:else}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div
        class="relative"
        onmouseenter={(e) => showSubmenu(idx, e.currentTarget)}
        onmouseleave={() => scheduleSubClose(idx)}
      >
        <button
          type="button"
          role="menuitem"
          aria-haspopup="menu"
          aria-expanded={openSubmenu === idx}
          onclick={(e) => {
            if (openSubmenu === idx) {
              openSubmenu = null;
            } else {
              showSubmenu(idx, e.currentTarget.parentElement);
            }
          }}
          class="flex w-full items-center gap-2.5 px-2.5 py-1.5 text-left text-text transition-colors hover:bg-hover {openSubmenu ===
          idx
            ? 'bg-hover'
            : ''}"
        >
          <span class="text-muted">
            {@render iconSvg(item.icon)}
          </span>
          <span class="flex-1 truncate">{item.label}</span>
          <svg
            class="h-3 w-3 shrink-0 text-subtle"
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
      </div>
    {/if}
  {/each}
</div>

{#if openSubmenu !== null && activeSubmenuItems}
  <div
    class="bv-anim-menu fixed z-50 max-h-[calc(100%-12px)] w-48 overflow-y-auto rounded-md border border-border bg-surface py-1 text-[12.5px] shadow-2xl"
    style="left: {subPos.left}px; top: {subPos.top}px"
    role="menu"
    tabindex="-1"
    onmousedown={(e) => e.preventDefault()}
    onclick={(e) => e.stopPropagation()}
    oncontextmenu={(e) => e.preventDefault()}
    onkeydown={handleWindowKey}
    onmouseenter={() => cancelSubClose()}
    onmouseleave={() => {
      if (openSubmenu !== null) scheduleSubClose(openSubmenu);
    }}
  >
    {#each activeSubmenuItems as sub, sidx (sidx)}
      {#if sub.kind === "separator"}
        <div class="my-1 border-t border-border"></div>
      {:else if sub.kind === "action"}
        <button
          type="button"
          role="menuitem"
          disabled={sub.disabled}
          onclick={() => run(sub)}
          class="flex w-full items-center gap-2.5 px-2.5 py-1.5 text-left transition-colors hover:bg-hover disabled:opacity-40 {sub.danger
            ? 'text-danger'
            : 'text-text'}"
        >
          <span class={sub.danger ? "text-danger" : "text-muted"}>
            {@render iconSvg(sub.icon)}
          </span>
          <span class="flex-1 truncate">{sub.label}</span>
          {#if sub.shortcut}
            <span class="shrink-0 font-mono text-[10px] text-subtle">{sub.shortcut}</span>
          {/if}
        </button>
      {/if}
    {/each}
  </div>
{/if}
