<script lang="ts">
  import { uiStore } from "../state/ui.svelte";

  interface Props {
    value?: string;
    placeholder?: string;
    ariaLabel?: string;
    align?: "start" | "end";
    class?: string;
  }

  let {
    value = $bindable(""),
    placeholder = "Pick date",
    ariaLabel = "Date",
    align = "start",
    class: className = "",
  }: Props = $props();

  const WEEKDAYS = ["Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"] as const;
  const MONTHS = [
    "January",
    "February",
    "March",
    "April",
    "May",
    "June",
    "July",
    "August",
    "September",
    "October",
    "November",
    "December",
  ] as const;

  let open = $state(false);
  let rootEl = $state<HTMLDivElement | null>(null);
  let viewYear = $state(new Date().getFullYear());
  let viewMonth = $state(new Date().getMonth());

  function pad(n: number): string {
    return String(n).padStart(2, "0");
  }

  function toISO(y: number, m: number, d: number): string {
    return `${y}-${pad(m + 1)}-${pad(d)}`;
  }

  const todayISO = $derived.by(() => {
    const t = new Date();
    return toISO(t.getFullYear(), t.getMonth(), t.getDate());
  });

  const calendarCells = $derived.by(() => {
    const firstDay = new Date(viewYear, viewMonth, 1).getDay();
    const daysInMonth = new Date(viewYear, viewMonth + 1, 0).getDate();
    const cells: { iso: string; day: number }[] = [];
    for (let i = 0; i < firstDay; i++) {
      cells.push({ iso: "", day: 0 });
    }
    for (let d = 1; d <= daysInMonth; d++) {
      cells.push({ iso: toISO(viewYear, viewMonth, d), day: d });
    }
    return cells;
  });

  function toggleOpen(): void {
    if (!open && value) {
      const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
      if (m) {
        viewYear = Number(m[1]);
        viewMonth = Number(m[2]) - 1;
      }
    } else if (!open) {
      const t = new Date();
      viewYear = t.getFullYear();
      viewMonth = t.getMonth();
    }
    open = !open;
  }

  function prevMonth(): void {
    if (viewMonth === 0) {
      viewMonth = 11;
      viewYear -= 1;
    } else {
      viewMonth -= 1;
    }
  }

  function nextMonth(): void {
    if (viewMonth === 11) {
      viewMonth = 0;
      viewYear += 1;
    } else {
      viewMonth += 1;
    }
  }

  function pick(iso: string): void {
    value = iso;
    open = false;
  }

  function clear(e?: MouseEvent): void {
    e?.stopPropagation();
    value = "";
    open = false;
  }

  function handleWindowPointerDown(e: PointerEvent): void {
    if (!open || !rootEl) return;
    if (!rootEl.contains(e.target as Node)) {
      open = false;
    }
  }

  function handleWindowKeydown(e: KeyboardEvent): void {
    if (open && e.key === "Escape" && !e.defaultPrevented) {
      e.preventDefault();
      e.stopPropagation();
      open = false;
    }
  }
</script>

<svelte:window onpointerdown={handleWindowPointerDown} onkeydown={handleWindowKeydown} />

<div bind:this={rootEl} class="relative inline-flex {className}">
  <div
    class="inline-flex h-7 w-full min-w-[126px] items-center justify-between gap-1 rounded-md border border-border bg-bg px-2 font-mono text-[11px] transition-colors focus-within:border-accent hover:border-subtle"
  >
    <button
      type="button"
      onclick={toggleOpen}
      aria-label={value ? `${ariaLabel}: ${value}` : ariaLabel}
      aria-expanded={open}
      aria-haspopup="dialog"
      class="flex min-w-0 flex-1 items-center gap-1.5 truncate text-left focus:outline-none {value
        ? 'text-text'
        : 'text-subtle'}"
    >
      <svg
        class="h-3 w-3 shrink-0 opacity-75"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.75"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <rect x="3" y="4" width="18" height="18" rx="2" />
        <path d="M16 2v4M8 2v4M3 10h18" />
      </svg>
      <span class="truncate">{value || placeholder}</span>
    </button>
    {#if value}
      <button
        type="button"
        onclick={clear}
        title="Clear date"
        aria-label="Clear {ariaLabel}"
        class="shrink-0 rounded px-0.5 text-subtle hover:bg-hover hover:text-text"
      >
        ×
      </button>
    {/if}
  </div>

  {#if open}
    <div
      role="dialog"
      aria-label="{ariaLabel} calendar"
      class="absolute top-full z-50 mt-1.5 w-[236px] overflow-y-auto rounded-lg border border-border bg-sidebar p-2.5 shadow-2xl {align ===
      'end'
        ? 'right-0'
        : 'left-0'}"
      style="max-width: calc(100vw / {uiStore.scale} - 2rem); max-height: calc(70vh / {uiStore.scale});"
    >
      <div class="mb-2 flex items-center justify-between">
        <button
          type="button"
          onclick={prevMonth}
          aria-label="Previous month"
          class="flex h-6 w-6 items-center justify-center rounded text-muted hover:bg-hover hover:text-text"
        >
          ‹
        </button>
        <span class="text-[12px] font-semibold text-text">
          {MONTHS[viewMonth]}
          {viewYear}
        </span>
        <button
          type="button"
          onclick={nextMonth}
          aria-label="Next month"
          class="flex h-6 w-6 items-center justify-center rounded text-muted hover:bg-hover hover:text-text"
        >
          ›
        </button>
      </div>

      <div class="mb-1 grid grid-cols-7 gap-0.5 text-center text-[10px] font-medium text-subtle">
        {#each WEEKDAYS as wd (wd)}
          <div class="py-0.5">{wd}</div>
        {/each}
      </div>

      <div class="grid grid-cols-7 gap-0.5">
        {#each calendarCells as cell, idx (`${viewYear}-${viewMonth}-${idx}`)}
          {#if cell.day === 0}
            <div></div>
          {:else}
            {@const isSelected = value === cell.iso}
            {@const isToday = todayISO === cell.iso}
            <button
              type="button"
              onclick={() => pick(cell.iso)}
              aria-pressed={isSelected}
              class="flex h-7 w-7 items-center justify-center rounded text-[11px] tabular-nums transition-colors {isSelected
                ? 'bg-accent font-semibold text-bg'
                : isToday
                  ? 'border border-accent/60 text-accent hover:bg-hover'
                  : 'text-text hover:bg-hover'}"
            >
              {cell.day}
            </button>
          {/if}
        {/each}
      </div>

      <div class="mt-2 flex items-center justify-between border-t border-border/60 pt-2">
        <button
          type="button"
          onclick={() => pick(todayISO)}
          class="rounded px-2 py-0.5 text-[11px] text-accent hover:bg-accent/10"
        >
          Today
        </button>
        <button
          type="button"
          onclick={() => clear()}
          class="rounded px-2 py-0.5 text-[11px] text-subtle hover:bg-hover hover:text-text"
        >
          Clear
        </button>
      </div>
    </div>
  {/if}
</div>
