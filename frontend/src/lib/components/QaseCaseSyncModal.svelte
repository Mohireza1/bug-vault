<script lang="ts">
  import {
    QaseService,
    call,
    type QaseProject,
    type QaseSuiteSummary,
    type QaseSyncApplyResult,
    type QaseSyncPlan,
  } from "../ipc";

  interface Props {
    relPath: string;
    localJSON: string;
    onSynced: (updatedText: string) => void;
    onOpenPull: () => void;
    onClose: () => void;
  }

  let { relPath, localJSON, onSynced, onOpenPull, onClose }: Props = $props();

  let plan = $state<QaseSyncPlan | null>(null);
  let loading = $state(true);
  let busy = $state(false);
  let includeDeletes = $state(false);
  let error = $state<string | null>(null);
  let result = $state<QaseSyncApplyResult | null>(null);

  // Target picker for unlinked files or when changing target suite/project
  let pickingTarget = $state(false);
  let projects = $state<QaseProject[]>([]);
  let projectsLoading = $state(false);
  let selectedProject = $state("");
  let suites = $state<QaseSuiteSummary[]>([]);
  let suitesLoading = $state(false);
  let selectedSuiteId = $state(0);
  let suiteQuery = $state("");
  let linking = $state(false);

  const indentedSuites = $derived.by(() => {
    const byParent: Record<number, QaseSuiteSummary[]> = {};
    const ids: Record<number, boolean> = {};
    for (const s of suites) ids[s.id] = true;
    for (const s of suites) {
      const p = s.parentId && ids[s.parentId] ? s.parentId : 0;
      const arr = byParent[p] ?? (byParent[p] = []);
      arr.push(s);
    }
    const out: { suite: QaseSuiteSummary; depth: number }[] = [];
    const seen: Record<number, boolean> = {};
    function walk(parentId: number, depth: number): void {
      for (const s of byParent[parentId] ?? []) {
        if (seen[s.id]) continue;
        seen[s.id] = true;
        out.push({ suite: s, depth });
        walk(s.id, depth + 1);
      }
    }
    walk(0, 0);
    return out;
  });

  const filteredSuites = $derived.by(() => {
    const q = suiteQuery.trim().toLowerCase();
    if (!q) return indentedSuites;
    return indentedSuites.filter(
      (entry) => entry.suite.title.toLowerCase().includes(q) || String(entry.suite.id).includes(q),
    );
  });

  const suitesToCreate = $derived(plan?.suitesToCreate ?? []);
  const suitesToUpdate = $derived(plan?.suitesToUpdate ?? []);
  const suitesToDelete = $derived(plan?.suitesToDelete ?? []);
  const casesToCreate = $derived(plan?.casesToCreate ?? []);
  const casesToUpdate = $derived(plan?.casesToUpdate ?? []);
  const casesToDelete = $derived(plan?.casesToDelete ?? []);

  const createCount = $derived(suitesToCreate.length + casesToCreate.length);
  const updateCount = $derived(suitesToUpdate.length + casesToUpdate.length);
  const deleteCount = $derived(suitesToDelete.length + casesToDelete.length);
  const actionCount = $derived(createCount + updateCount + (includeDeletes ? deleteCount : 0));

  $effect(() => {
    void loadPlan();
  });

  async function loadPlan(): Promise<void> {
    if (result) return;
    loading = true;
    error = null;
    try {
      plan = await call(QaseService.SyncPreview(relPath, localJSON));
      if (plan && !plan.hasBaseline) {
        void loadProjects();
      }
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      loading = false;
    }
  }

  async function openTargetPicker(): Promise<void> {
    pickingTarget = true;
    error = null;
    suiteQuery = "";
    const prefProject = plan?.projectCode || selectedProject;
    const prefSuite = plan?.rootSuiteId ?? selectedSuiteId;
    await loadProjects(prefProject, prefSuite);
  }

  async function loadProjects(preferredCode = "", preferredSuiteId = 0): Promise<void> {
    if (projectsLoading) return;
    if (projects.length > 0) {
      const code =
        (preferredCode &&
          projects.find((p) => p.code.toUpperCase() === preferredCode.toUpperCase())?.code) ||
        selectedProject ||
        projects[0]?.code ||
        "";
      selectedProject = code;
      if (code) await loadSuites(code, preferredSuiteId);
      return;
    }
    projectsLoading = true;
    try {
      const [cfg, list] = await Promise.all([
        call(QaseService.GetConfig()).catch(() => null),
        call(QaseService.ListProjects()),
      ]);
      projects = list ?? [];
      const def = (preferredCode || cfg?.defaultProject || "").toUpperCase();
      const initial =
        (def && projects.find((p) => p.code.toUpperCase() === def)?.code) ||
        projects[0]?.code ||
        "";
      selectedProject = initial;
      if (initial) {
        void loadSuites(initial, preferredSuiteId);
      }
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      projectsLoading = false;
    }
  }

  async function loadSuites(code: string, keepSuiteId = 0): Promise<void> {
    suites = [];
    selectedSuiteId = keepSuiteId;
    if (!code) return;
    suitesLoading = true;
    try {
      suites = (await call(QaseService.ListSuites(code))) ?? [];
      if (keepSuiteId > 0 && !suites.some((s) => s.id === keepSuiteId)) {
        selectedSuiteId = 0;
      }
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      suitesLoading = false;
    }
  }

  async function linkAndPreview(): Promise<void> {
    if (!selectedProject || linking) return;
    linking = true;
    error = null;
    try {
      await call(QaseService.LinkSyncTarget(relPath, selectedProject, selectedSuiteId));
      pickingTarget = false;
      await loadPlan();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      linking = false;
    }
  }

  async function apply(): Promise<void> {
    busy = true;
    error = null;
    try {
      const res = await call(QaseService.ApplySync(relPath, localJSON, includeDeletes));
      if (res.updatedText) {
        onSynced(res.updatedText);
      }
      if (res.partialError) {
        error = `Partial sync (completed progress saved): ${res.partialError}`;
        plan = await call(QaseService.SyncPreview(relPath, res.updatedText || localJSON));
        return;
      }
      result = res;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (e.key === "Escape" && !busy) {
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
  aria-labelledby="qase-diff-title"
>
  <div
    class="flex max-h-[min(640px,100%)] w-full max-w-lg flex-col overflow-hidden rounded-xl border border-border bg-sidebar p-5 shadow-2xl"
  >
    <div class="mb-3 flex shrink-0 items-center justify-between">
      <div>
        <h2 id="qase-diff-title" class="text-[15px] font-semibold text-text">
          Sync changes to Qase
        </h2>
        {#if plan?.hasBaseline && !pickingTarget}
          <div class="mt-0.5 flex items-center gap-2">
            <p class="font-mono text-[10.5px] text-subtle">
              {plan.projectCode}{plan.rootSuiteId > 0
                ? ` · parent suite #${plan.rootSuiteId}`
                : " · project root"}
            </p>
            <button
              type="button"
              disabled={busy}
              onclick={() => void openTargetPicker()}
              class="rounded px-1.5 py-0.5 text-[10.5px] text-accent hover:bg-hover disabled:opacity-40"
            >
              Change target
            </button>
          </div>
        {/if}
      </div>
      <button
        type="button"
        disabled={busy}
        onclick={onClose}
        class="rounded p-1 text-subtle hover:bg-hover hover:text-text disabled:opacity-40"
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
      <p class="py-8 text-center text-[12px] text-subtle">Computing local diff…</p>
    {:else if result}
      <div class="min-h-0 flex-1 space-y-3 overflow-y-auto py-2 pr-1">
        <div class="rounded-md border border-h2/30 bg-h2/10 px-3 py-2.5 text-[12.5px] text-h2">
          Synced cleanly — +{result.suitesCreated} suite(s), ~{result.suitesUpdated} updated, -{result.suitesDeleted}
          deleted · +{result.casesCreated} case(s), ~{result.casesUpdated}
          updated, -{result.casesDeleted} deleted.
        </div>
        <p class="text-[11.5px] text-subtle">
          Local <span class="font-mono text-muted">{relPath}</span> updated with assigned Qase IDs
          and new sync baseline saved in <span class="font-mono text-muted">.bugvault/</span>.
        </p>
        <div class="flex justify-end">
          <button
            type="button"
            onclick={onClose}
            class="h-8 rounded bg-accent px-3.5 text-[12px] font-medium text-bg hover:opacity-90"
          >
            Done
          </button>
        </div>
      </div>
    {:else if !plan?.hasBaseline || pickingTarget}
      <div class="min-h-0 flex-1 space-y-3 overflow-y-auto py-2 pr-1">
        <p class="text-[12.5px] text-muted">
          {#if pickingTarget && plan?.hasBaseline}
            Choose a different Qase project or target parent suite/subsuite to push
            <span class="font-mono text-text">{relPath}</span> into.
          {:else}
            <span class="font-mono text-text">{relPath}</span> is not linked to Qase yet. Choose a Qase
            project and target suite/subsuite to push your local cases, or pull from Qase instead.
          {/if}
        </p>

        {#if error}
          <p
            class="rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
          >
            {error}
          </p>
        {/if}

        <div class="space-y-2.5">
          <label class="block space-y-1">
            <span class="text-[11.5px] font-medium text-muted">Project</span>
            <select
              bind:value={selectedProject}
              disabled={projectsLoading || linking || projects.length === 0}
              onchange={() => void loadSuites(selectedProject)}
              class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[12px] text-text focus:border-accent focus:outline-none disabled:opacity-50"
            >
              {#if projectsLoading}
                <option value="">Loading projects…</option>
              {:else if projects.length === 0}
                <option value="">No Qase projects found (check token in Settings)</option>
              {:else}
                {#each projects as p (p.code)}
                  <option value={p.code}>{p.title} ({p.code})</option>
                {/each}
              {/if}
            </select>
          </label>

          <div class="space-y-1.5">
            <span class="block text-[11.5px] font-medium text-muted">
              Target parent suite / subsuite
            </span>
            {#if suites.length > 5}
              <input
                bind:value={suiteQuery}
                dir="auto"
                placeholder="Filter suites by name or ID…"
                aria-label="Filter Qase suites"
                class="h-7 w-full rounded border border-border bg-bg px-2.5 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
              />
            {/if}
            <div class="max-h-48 overflow-y-auto rounded-md border border-border bg-bg/40 p-1">
              <button
                type="button"
                onclick={() => (selectedSuiteId = 0)}
                aria-pressed={selectedSuiteId === 0}
                class="flex w-full items-center justify-between gap-2 rounded px-2 py-1.5 text-left text-[12px] transition-colors {selectedSuiteId ===
                0
                  ? 'bg-surface font-medium text-accent'
                  : 'text-muted hover:bg-hover/60 hover:text-text'}"
              >
                <span>Project root (create as top-level suites)</span>
              </button>
              {#if suitesLoading}
                <p class="px-2 py-3 text-center text-[11.5px] text-subtle">Loading suites…</p>
              {:else}
                {#each filteredSuites as entry (entry.suite.id)}
                  <button
                    type="button"
                    onclick={() => (selectedSuiteId = entry.suite.id)}
                    aria-pressed={selectedSuiteId === entry.suite.id}
                    style="padding-left: {8 + entry.depth * 14}px"
                    class="flex w-full items-center justify-between gap-2 rounded py-1.5 pr-2 text-left text-[12px] transition-colors {selectedSuiteId ===
                    entry.suite.id
                      ? 'bg-surface font-medium text-accent'
                      : 'text-text hover:bg-hover/60'}"
                  >
                    <span dir="auto" class="min-w-0 truncate">
                      {entry.depth > 0 ? "↳ " : ""}{entry.suite.title}
                    </span>
                    <span class="shrink-0 font-mono text-[10px] text-subtle tabular-nums">
                      #{entry.suite.id}
                    </span>
                  </button>
                {/each}
              {/if}
            </div>
          </div>
        </div>

        <div class="flex items-center justify-between gap-2 pt-1">
          {#if !pickingTarget}
            <button
              type="button"
              disabled={linking}
              onclick={() => {
                onClose();
                onOpenPull();
              }}
              class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text disabled:opacity-40"
            >
              Pull from Qase instead
            </button>
          {:else}
            <span></span>
          {/if}
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              disabled={linking}
              onclick={() => {
                if (pickingTarget && plan?.hasBaseline) {
                  pickingTarget = false;
                } else {
                  onClose();
                }
              }}
              class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text disabled:opacity-40"
            >
              Cancel
            </button>
            <button
              type="button"
              disabled={linking || !selectedProject || suitesLoading}
              onclick={() => void linkAndPreview()}
              class="h-8 rounded bg-accent px-3 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-40"
            >
              {linking ? "Linking…" : "Link & Preview Push"}
            </button>
          </div>
        </div>
      </div>
    {:else}
      <div class="min-h-0 flex-1 space-y-3 overflow-y-auto pr-1">
        <!-- Summary pills -->
        <div class="flex flex-wrap items-center gap-1.5 text-[11px] font-medium tabular-nums">
          <span class="rounded bg-h2/15 px-2 py-0.5 text-h2">+{createCount} new</span>
          <span class="rounded bg-h3/15 px-2 py-0.5 text-h3">~{updateCount} modified</span>
          <span class="rounded bg-danger/15 px-2 py-0.5 text-danger">−{deleteCount} removed</span>
          <span class="rounded bg-surface px-2 py-0.5 text-subtle">
            {plan.unchangedSuites + plan.unchangedCases} unchanged (skipped)
          </span>
        </div>

        {#if createCount === 0 && updateCount === 0 && deleteCount === 0}
          <p class="rounded border border-border bg-bg/50 py-6 text-center text-[12px] text-muted">
            Everything matches Qase. Nothing to push.
          </p>
        {:else}
          {#if createCount > 0}
            <div class="space-y-1">
              <div class="text-[11px] font-semibold text-h2 uppercase">New</div>
              <div
                class="max-h-52 divide-y divide-border/60 overflow-y-auto rounded border border-border bg-bg/40"
              >
                {#each suitesToCreate as item, idx (item.id + ":" + item.title + ":" + idx)}
                  <div class="flex items-center justify-between gap-2 px-2.5 py-1.5 text-[12px]">
                    <span dir="auto" class="min-w-0 truncate text-text">
                      <span class="mr-1.5 font-mono text-[10px] text-h2">SUITE</span>
                      {item.title}
                    </span>
                    {#if item.parentId > 0}
                      <span class="shrink-0 font-mono text-[10px] text-subtle">
                        → #{item.parentId}
                      </span>
                    {/if}
                  </div>
                {/each}
                {#each casesToCreate as item, idx (item.id + ":" + item.title + ":" + idx)}
                  <div class="flex items-center justify-between gap-2 px-2.5 py-1.5 text-[12px]">
                    <span dir="auto" class="min-w-0 truncate text-text">
                      <span class="mr-1.5 font-mono text-[10px] text-h2">CASE</span>
                      {item.title}
                    </span>
                    {#if item.parentId > 0}
                      <span class="shrink-0 font-mono text-[10px] text-subtle">
                        → suite #{item.parentId}
                      </span>
                    {/if}
                  </div>
                {/each}
              </div>
            </div>
          {/if}

          {#if updateCount > 0}
            <div class="space-y-1">
              <div class="text-[11px] font-semibold text-h3 uppercase">Modified</div>
              <div
                class="max-h-52 divide-y divide-border/60 overflow-y-auto rounded border border-border bg-bg/40"
              >
                {#each suitesToUpdate as item (item.id)}
                  <div class="flex items-center gap-2 px-2.5 py-1.5 text-[12px]">
                    <span class="shrink-0 font-mono text-[10px] text-h3">SUITE #{item.id}</span>
                    <span dir="auto" class="min-w-0 truncate text-text">{item.title}</span>
                  </div>
                {/each}
                {#each casesToUpdate as item (item.id)}
                  <div class="flex items-center gap-2 px-2.5 py-1.5 text-[12px]">
                    <span class="shrink-0 font-mono text-[10px] text-h3">#{item.id}</span>
                    <span dir="auto" class="min-w-0 truncate text-text">{item.title}</span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}

          {#if deleteCount > 0}
            <div class="space-y-1">
              <label
                class="flex cursor-pointer items-center gap-2 text-[11px] font-semibold text-danger uppercase"
              >
                <input type="checkbox" bind:checked={includeDeletes} class="accent-danger" />
                Include deletions ({deleteCount})
              </label>
              <div
                class="max-h-52 divide-y divide-border/60 overflow-y-auto rounded border border-border bg-bg/40 {includeDeletes
                  ? ''
                  : 'opacity-50'}"
              >
                {#each suitesToDelete as item (item.id)}
                  <div class="flex items-center gap-2 px-2.5 py-1.5 text-[12px]">
                    <span class="shrink-0 font-mono text-[10px] text-danger">SUITE #{item.id}</span>
                    <span dir="auto" class="min-w-0 truncate text-muted line-through">
                      {item.title}
                    </span>
                  </div>
                {/each}
                {#each casesToDelete as item (item.id)}
                  <div class="flex items-center gap-2 px-2.5 py-1.5 text-[12px]">
                    <span class="shrink-0 font-mono text-[10px] text-danger">#{item.id}</span>
                    <span dir="auto" class="min-w-0 truncate text-muted line-through">
                      {item.title}
                    </span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}
        {/if}

        {#if error}
          <p
            class="rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
          >
            {error}
          </p>
        {/if}
      </div>

      <div class="mt-4 flex shrink-0 items-center justify-end gap-1.5">
        <button
          type="button"
          disabled={busy}
          onclick={onClose}
          class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text disabled:opacity-40"
        >
          Cancel
        </button>
        <button
          type="button"
          disabled={busy || actionCount === 0}
          onclick={() => void apply()}
          class="h-8 rounded bg-accent px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-40"
        >
          {busy ? "Syncing…" : `Apply ${actionCount} change${actionCount === 1 ? "" : "s"}`}
        </button>
      </div>
    {/if}
  </div>
</div>
