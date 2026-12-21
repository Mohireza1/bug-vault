<script lang="ts">
  import { untrack } from "svelte";
  import {
    QaseService,
    call,
    type QaseProject,
    type QaseResultInput,
    type QaseSuiteSummary,
  } from "../ipc";
  import { editorStore } from "../state/editor.svelte";
  import { uiStore } from "../state/ui.svelte";

  interface Props {
    mode: "pull" | "push";
    relPath: string;
    results?: QaseResultInput[];
    defaultRunTitle?: string;
    onPulled?: (jsonText: string) => void;
    onPushed?: (runId: number, pushedAt: string) => void;
    onClose: () => void;
  }

  let {
    mode,
    relPath,
    results = [],
    defaultRunTitle = "",
    onPulled,
    onPushed,
    onClose,
  }: Props = $props();

  let projectCode = $state("");
  let hasToken = $state(false);
  let connected = $state(false);
  let loading = $state(true);
  let suitesLoading = $state(false);
  let confirmingOverwrite = $state(false);
  let busy = $state(false);
  let error = $state<string | null>(null);
  let statusMsg = $state<string | null>(null);

  let projects = $state<QaseProject[]>([]);
  let suites = $state<QaseSuiteSummary[]>([]);
  let selectedSuiteId = $state(0);
  let suiteQuery = $state("");
  let expandedSuites = $state<Record<number, boolean>>({});
  let suiteSeq = 0;
  let runTitle = $state(
    untrack(() => defaultRunTitle.trim()) ||
      `Bug Vault Run — ${new Date().toISOString().slice(0, 10)}`,
  );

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
    if (selectedSuiteId === 0) return "All suites";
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

  $effect(() => {
    void init();
  });

  async function init(): Promise<void> {
    loading = true;
    error = null;
    try {
      const cfg = await call(QaseService.GetConfig());
      hasToken = cfg.hasToken;
      projectCode = cfg.defaultProject;
      if (hasToken) {
        projects = (await call(QaseService.ListProjects())) ?? [];
        connected = true;
        if (!projectCode && projects[0]) {
          projectCode = projects[0].code;
        }
        if (mode === "pull" && projectCode) {
          await loadSuites(projectCode);
        }
      }
    } catch (e) {
      connected = false;
      error = e instanceof Error ? e.message : String(e);
    } finally {
      loading = false;
    }
  }

  async function loadSuites(code: string): Promise<void> {
    if (!code) return;
    const seq = ++suiteSeq;
    suitesLoading = true;
    confirmingOverwrite = false;
    suites = [];
    selectedSuiteId = 0;
    suiteQuery = "";
    expandedSuites = {};
    try {
      const list = (await call(QaseService.ListSuites(code))) ?? [];
      if (seq === suiteSeq) suites = list;
    } catch (e) {
      if (seq === suiteSeq) error = e instanceof Error ? e.message : String(e);
    } finally {
      if (seq === suiteSeq) suitesLoading = false;
    }
  }

  async function selectProject(code: string): Promise<void> {
    projectCode = code;
    confirmingOverwrite = false;
    error = null;
    if (mode === "pull") {
      await loadSuites(code);
    }
  }

  async function doPull(): Promise<void> {
    if (!projectCode.trim()) {
      error = "Select a Qase project.";
      return;
    }
    busy = true;
    error = null;
    statusMsg = null;
    try {
      const text = await call(QaseService.PullCases(projectCode.trim(), selectedSuiteId, relPath));
      onPulled?.(text);
      onClose();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  async function doPush(): Promise<void> {
    if (!projectCode.trim()) {
      error = "Select a Qase project.";
      return;
    }
    if (!runTitle.trim()) {
      error = "Run title is required.";
      return;
    }
    busy = true;
    error = null;
    statusMsg = null;
    try {
      const res = await call(QaseService.PushRun(projectCode.trim(), runTitle.trim(), 0, results));
      onPushed?.(res.runId, new Date().toISOString());
      statusMsg = `Pushed ${res.pushed} result${res.pushed === 1 ? "" : "s"} to Qase run #${res.runId}.`;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  function openSettings(): void {
    onClose();
    uiStore.settingsOpen = true;
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      e.preventDefault();
      onClose();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

<div
  class="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
  role="dialog"
  aria-modal="true"
  aria-labelledby="qase-sync-title"
>
  <div
    class="max-h-[min(640px,84vh)] w-full overflow-y-auto rounded-lg border border-border bg-sidebar p-5 shadow-2xl {mode ===
    'pull'
      ? 'max-w-lg'
      : 'max-w-md'}"
  >
    <div class="mb-3 flex items-center justify-between">
      <h2 id="qase-sync-title" class="text-[15px] font-semibold text-text">
        {mode === "pull" ? "Pull from Qase" : "Push run to Qase"}
      </h2>
      <button
        type="button"
        onclick={onClose}
        class="rounded p-1 text-subtle hover:bg-hover hover:text-text"
        aria-label="Close"
      >
        <svg
          class="h-4 w-4"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.75"
          stroke-linecap="round"
          aria-hidden="true"
        >
          <path d="M18 6 6 18M6 6l12 12" />
        </svg>
      </button>
    </div>

    {#if loading}
      <p class="py-6 text-center text-[12px] text-subtle">Connecting to Qase…</p>
    {:else if !hasToken}
      <div class="space-y-3 py-2">
        <p class="text-[12.5px] text-muted">
          Add your Qase API token in
          <strong class="text-text">Settings → Plugins → Qase</strong> to pull suites and push test run
          results.
        </p>
        <div class="flex justify-end gap-1.5">
          <button
            type="button"
            onclick={onClose}
            class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text"
          >
            Cancel
          </button>
          <button
            type="button"
            onclick={openSettings}
            class="h-8 rounded bg-accent px-3 text-[12px] font-medium text-bg hover:opacity-90"
          >
            Open Settings
          </button>
        </div>
      </div>
    {:else if !connected}
      <div class="space-y-3 py-2">
        <p class="rounded border border-danger/30 bg-danger/10 px-2.5 py-2 text-[12px] text-danger">
          {error ?? "Could not connect to Qase."}
        </p>
        <div class="flex justify-end gap-1.5">
          <button
            type="button"
            onclick={onClose}
            class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text"
          >
            Close
          </button>
          <button
            type="button"
            onclick={openSettings}
            class="h-8 rounded bg-accent px-3 text-[12px] font-medium text-bg hover:opacity-90"
          >
            Open Settings
          </button>
        </div>
      </div>
    {:else}
      <div class="space-y-3.5">
        <!-- Project selector pills -->
        <div>
          <span class="mb-1.5 block text-[12px] font-medium text-muted">Project</span>
          {#if projects.length > 0}
            <div class="flex flex-wrap gap-1.5">
              {#each projects as p (p.code)}
                <button
                  type="button"
                  onclick={() => void selectProject(p.code)}
                  aria-pressed={projectCode === p.code}
                  class="rounded border px-2 py-1 text-[11.5px] transition-colors {projectCode ===
                  p.code
                    ? 'border-accent bg-surface text-text'
                    : 'border-border bg-bg/60 text-muted hover:text-text'}"
                >
                  <span class="font-mono text-[10.5px] text-accent">{p.code}</span>
                  <span class="ml-1">{p.title}</span>
                </button>
              {/each}
            </div>
          {:else}
            <input
              bind:value={projectCode}
              placeholder="S52"
              class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[12.5px] text-text uppercase focus:border-accent focus:outline-none"
            />
          {/if}
        </div>

        {#if mode === "pull"}
          <div class="space-y-2">
            <div class="flex items-center justify-between gap-2">
              <span class="text-[12px] font-medium text-muted">Suites</span>
              {#if suiteTreeMeta.hasNesting && !suiteQuery.trim()}
                <div class="flex items-center gap-1.5 text-[10.5px]">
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
                </div>
              {/if}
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
              <!-- All suites option -->
              <button
                type="button"
                onclick={() => {
                  selectedSuiteId = 0;
                  confirmingOverwrite = false;
                }}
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
                    <path
                      d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z"
                    />
                  </svg>
                  All suites
                </span>
                {#if suiteTreeMeta.totalCases > 0}
                  <span class="font-mono text-[10.5px] text-subtle tabular-nums">
                    {suiteTreeMeta.totalCases}
                  </span>
                {/if}
              </button>

              {#if suitesLoading}
                <p class="px-2 py-3 text-center text-[11.5px] text-subtle">Loading suites…</p>
              {:else if suites.length === 0}
                <p class="px-2 py-3 text-center text-[11.5px] text-subtle">
                  No suites in this project yet.
                </p>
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
                    style="padding-left: {suiteQuery.trim()
                      ? 4
                      : Math.min(row.depth, 8) * 14 + 4}px"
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
                      onclick={() => {
                        selectedSuiteId = s.id;
                        confirmingOverwrite = false;
                      }}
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

            <div class="space-y-0.5 text-[11px] text-subtle">
              <p dir="auto" class="truncate">
                Selected: <span class="font-medium text-text">{selectedSuiteLabel}</span>
                <span class="text-subtle"> (nested sub-suites preserved)</span>
              </p>
              <p>
                Replaces <span class="font-mono text-muted">{relPath}</span> with the pulled Qase
                JSON.
                {#if editorStore.dirty}
                  <span class="text-danger"> Unsaved local edits will be discarded.</span>
                {/if}
              </p>
            </div>
          </div>
        {:else}
          <div>
            <label for="qase-run-title" class="mb-1 block text-[12px] font-medium text-muted">
              Run title
            </label>
            <input
              id="qase-run-title"
              dir="auto"
              bind:value={runTitle}
              class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[12.5px] text-text focus:border-accent focus:outline-none"
            />
            <p class="mt-1 text-[11px] text-subtle tabular-nums">
              Will create a new Qase run and upload {results.length} executed result{results.length ===
              1
                ? ""
                : "s"}.
            </p>
          </div>
        {/if}

        {#if error}
          <p
            class="rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
          >
            {error}
          </p>
        {/if}
        {#if statusMsg}
          <p class="rounded border border-h2/30 bg-h2/10 px-2.5 py-1.5 text-[12px] text-h2">
            {statusMsg}
          </p>
        {/if}

        <div class="flex justify-end gap-1.5 pt-1">
          <button
            type="button"
            onclick={onClose}
            class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text"
          >
            {statusMsg ? "Done" : "Cancel"}
          </button>
          {#if !statusMsg}
            {#if mode === "pull" && confirmingOverwrite}
              <button
                type="button"
                disabled={busy || suitesLoading}
                onclick={() => void doPull()}
                class="h-8 rounded bg-danger px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-50"
              >
                {busy ? "Pulling…" : "Overwrite file"}
              </button>
            {:else}
              <button
                type="button"
                disabled={busy || suitesLoading}
                onclick={() => {
                  if (mode === "pull") {
                    confirmingOverwrite = true;
                  } else {
                    void doPush();
                  }
                }}
                class="h-8 rounded bg-accent px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-50"
              >
                {#if busy}
                  {mode === "pull" ? "Pulling…" : "Pushing…"}
                {:else}
                  {mode === "pull" ? "Pull cases" : "Push run"}
                {/if}
              </button>
            {/if}
          {/if}
        </div>
      </div>
    {/if}
  </div>
</div>
