<script lang="ts">
  import type { QaseSuiteSummary } from "../ipc";

  interface Props {
    suites: QaseSuiteSummary[];
    loading?: boolean;
    error?: string | null;
    selectedSuiteId: number;
    rootLabel?: string;
    showTotalOnRoot?: boolean;
    note?: string;
    onSelect: (suiteId: number) => void;
    onRefresh?: () => void;
  }

  let {
    suites,
    loading = false,
    error = null,
    selectedSuiteId,
    rootLabel = "All suites",
    showTotalOnRoot = true,
    note = "(nested sub-suites preserved)",
    onSelect,
    onRefresh,
  }: Props = $props();

  let suiteQuery = $state("");
  let expandedSuites = $state<Record<number, boolean>>({});

  interface SuiteRow {
    suite: QaseSuiteSummary;
    depth: number;
    hasChildren: boolean;
    path: string[];
  }

  const suiteTreeMeta = $derived.by(() => {
    const byId: Record<number, QaseSuiteSummary> = Object.create(null);
    const childrenOf: Record<number, QaseSuiteSummary[]> = Object.create(null);
    const roots: QaseSuiteSummary[] = [];

    for (const s of suites) {
      byId[s.id] = s;
    }
    for (const s of suites) {
      const pid = s.parentId;
      if (pid !== null && pid !== undefined && byId[pid]) {
        const list = (childrenOf[pid] ??= []);
        list.push(s);
      } else {
        roots.push(s);
      }
    }

    const sortByTitle = (list: QaseSuiteSummary[]): QaseSuiteSummary[] =>
      [...list].sort((a, b) => a.title.localeCompare(b.title));

    const allRows: SuiteRow[] = [];
    const pathById: Record<number, string[]> = Object.create(null);
    const visited: Record<number, boolean> = Object.create(null);

    const walk = (list: QaseSuiteSummary[], depth: number, parentPath: string[]): void => {
      for (const s of sortByTitle(list)) {
        if (visited[s.id]) continue;
        visited[s.id] = true;
        const kids = childrenOf[s.id] ?? [];
        const path = [...parentPath, s.title];
        pathById[s.id] = path;
        allRows.push({ suite: s, depth, hasChildren: kids.length > 0, path });
        if (kids.length > 0) {
          walk(kids, depth + 1, path);
        }
      }
    };

    walk(roots, 0, []);
    // Promote any cyclic suites so nothing is hidden.
    for (const s of suites) {
      if (!visited[s.id]) {
        walk([s], 0, []);
      }
    }

    const q = suiteQuery.trim().toLowerCase();
    let visibleRows: SuiteRow[];
    if (q) {
      visibleRows = allRows.filter(
        (r) =>
          r.suite.title.toLowerCase().includes(q) || r.path.join(" / ").toLowerCase().includes(q),
      );
    } else {
      visibleRows = [];
      const hiddenParent: Record<number, boolean> = Object.create(null);
      for (const row of allRows) {
        const pid = row.suite.parentId;
        const parentHidden =
          pid !== null && pid !== undefined && (hiddenParent[pid] || !expandedSuites[pid]);
        if (row.depth > 0 && parentHidden) {
          hiddenParent[row.suite.id] = true;
          continue;
        }
        visibleRows.push(row);
      }
    }

    const hasNesting = allRows.some((r) => r.hasChildren);
    const totalCases = suites.reduce((sum, s) => sum + (s.casesCount ?? 0), 0);
    return { allRows, visibleRows, pathById, hasNesting, totalCases };
  });

  const selectedSuiteLabel = $derived.by(() => {
    if (selectedSuiteId === 0) return rootLabel;
    return suiteTreeMeta.pathById[selectedSuiteId]?.join(" / ") ?? `Suite #${selectedSuiteId}`;
  });

  function toggleSuiteExpand(id: number): void {
    expandedSuites = { ...expandedSuites, [id]: !expandedSuites[id] };
  }

  function expandAllSuites(): void {
    const next: Record<number, boolean> = {};
    for (const r of suiteTreeMeta.allRows) {
      if (r.hasChildren) next[r.suite.id] = true;
    }
    expandedSuites = next;
  }

  function collapseAllSuites(): void {
    expandedSuites = {};
  }
</script>

<div class="space-y-2">
  <div class="flex items-center justify-between gap-2">
    <span class="text-[12px] font-medium text-muted">Suites</span>
    <div class="flex items-center gap-1.5 text-[10.5px]">
      {#if suiteTreeMeta.hasNesting && !suiteQuery.trim()}
        <button
          type="button"
          onclick={expandAllSuites}
          class="rounded px-1.5 py-0.5 text-subtle hover:bg-hover hover:text-text"
        >
          Expand all
        </button>
        <button
          type="button"
          onclick={collapseAllSuites}
          class="rounded px-1.5 py-0.5 text-subtle hover:bg-hover hover:text-text"
        >
          Collapse all
        </button>
      {/if}
      {#if onRefresh}
        <button
          type="button"
          disabled={loading}
          onclick={onRefresh}
          title="Refresh suites from Qase"
          aria-label="Refresh suites from Qase"
          class="flex h-5 w-5 items-center justify-center rounded text-subtle hover:bg-hover hover:text-text disabled:opacity-40"
        >
          <svg
            class="h-3 w-3 {loading ? 'animate-spin' : ''}"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M21 12a9 9 0 1 1-3-6.7L21 8" />
            <path d="M21 3v5h-5" />
          </svg>
        </button>
      {/if}
    </div>
  </div>

  {#if suites.length > 5}
    <input
      bind:value={suiteQuery}
      dir="auto"
      placeholder="Filter suites…"
      aria-label="Filter Qase suites"
      class="h-7 w-full rounded border border-border bg-bg px-2.5 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
    />
  {/if}

  <div class="max-h-60 overflow-y-auto rounded-md border border-border bg-bg/40 p-1">
    <button
      type="button"
      onclick={() => onSelect(0)}
      aria-pressed={selectedSuiteId === 0}
      class="flex w-full items-center justify-between gap-2 rounded px-2 py-1.5 text-left text-[12px] transition-colors {selectedSuiteId ===
      0
        ? 'bg-surface font-medium text-text'
        : 'text-muted hover:bg-hover/60 hover:text-text'}"
    >
      <span class="flex items-center gap-1.5">
        <svg
          class="h-3.5 w-3.5 shrink-0 text-accent"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.7"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />
        </svg>
        {rootLabel}
      </span>
      {#if showTotalOnRoot && suiteTreeMeta.totalCases > 0}
        <span class="font-mono text-[10.5px] text-subtle tabular-nums">
          {suiteTreeMeta.totalCases}
        </span>
      {/if}
    </button>

    {#if loading}
      <p class="px-2 py-3 text-center text-[11.5px] text-subtle">Loading suites…</p>
    {:else if error}
      <p class="px-2 py-3 text-center text-[11.5px] text-danger">{error}</p>
    {:else if suites.length === 0}
      <p class="px-2 py-3 text-center text-[11.5px] text-subtle">No suites in this project yet.</p>
    {:else if suiteTreeMeta.visibleRows.length === 0}
      <p class="px-2 py-3 text-center text-[11.5px] text-subtle">No matching suites.</p>
    {:else}
      {#each suiteTreeMeta.visibleRows as row (row.suite.id)}
        {@const s = row.suite}
        {@const isSelected = selectedSuiteId === s.id}
        {@const isExpanded = !!expandedSuites[s.id]}
        <div
          class="flex items-center rounded transition-colors {isSelected
            ? 'bg-surface text-text'
            : 'text-muted hover:bg-hover/60 hover:text-text'}"
          style="padding-left: {suiteQuery.trim() ? 4 : Math.min(row.depth, 8) * 14 + 4}px"
        >
          {#if row.hasChildren && !suiteQuery.trim()}
            <button
              type="button"
              onclick={() => toggleSuiteExpand(s.id)}
              aria-label="{isExpanded ? 'Collapse' : 'Expand'} {s.title}"
              aria-expanded={isExpanded}
              class="flex h-5 w-5 shrink-0 items-center justify-center rounded text-subtle hover:bg-hover hover:text-text"
            >
              <svg
                class="h-3 w-3 transition-transform {isExpanded ? 'rotate-90' : ''}"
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
          {:else}
            <span class="w-5 shrink-0"></span>
          {/if}
          <button
            type="button"
            onclick={() => onSelect(s.id)}
            aria-pressed={isSelected}
            class="flex min-w-0 flex-1 items-center justify-between gap-2 py-1 pr-2 text-left text-[12px]"
          >
            <span class="flex min-w-0 flex-1 items-center gap-1.5">
              <svg
                class="h-3.5 w-3.5 shrink-0 {isSelected ? 'text-accent' : 'text-subtle'}"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.6"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path
                  d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z"
                />
              </svg>
              <span dir="auto" class="truncate {isSelected ? 'font-medium' : ''}">
                {suiteQuery.trim() ? row.path.join(" / ") : s.title}
              </span>
            </span>
            {#if s.casesCount > 0}
              <span class="shrink-0 font-mono text-[10.5px] text-subtle tabular-nums">
                {s.casesCount}
              </span>
            {/if}
          </button>
        </div>
      {/each}
    {/if}
  </div>

  <p dir="auto" class="truncate text-[11px] text-subtle">
    Selected: <span class="font-medium text-text">{selectedSuiteLabel}</span>
    {#if note}
      <span class="text-subtle"> {note}</span>
    {/if}
  </p>
</div>
