<script lang="ts">
  import { onMount } from "svelte";
  import {
    RETEST_STATUS_OPTIONS,
    countStatusesInRun,
    type RetestStatus,
    type TestRun,
  } from "../editor/runs";
  import { priorityBadgeClass, type QaseFlatCase } from "../editor/qase";

  export type NewRunMode = "empty" | "retest" | "clone";

  interface Props {
    flatCases: QaseFlatCase[];
    sourceRun: TestRun | null;
    runs?: TestRun[];
    initialMode?: NewRunMode;
    suggestedNumber: number;
    onCreate: (opts: {
      mode: NewRunMode;
      name: string;
      statuses: RetestStatus[];
      scopeCaseIds?: number[];
      sourceRunId?: string;
    }) => void;
    onClose: () => void;
  }

  let {
    flatCases,
    sourceRun,
    runs = [],
    initialMode,
    suggestedNumber,
    onCreate,
    onClose,
  }: Props = $props();

  const availableRuns = $derived(runs.length > 0 ? runs : sourceRun ? [sourceRun] : []);
  // Seed initial source run ID from props once; user can change it via the dropdown.
  let pickedSourceRunId = $state<string | null>(null);
  const activeSourceRun = $derived(
    (pickedSourceRunId ? availableRuns.find((r) => r.id === pickedSourceRunId) : undefined) ??
      sourceRun ??
      availableRuns[0] ??
      null,
  );

  const statusCounts = $derived(
    activeSourceRun
      ? countStatusesInRun(flatCases, activeSourceRun)
      : { failed: 0, blocked: 0, skipped: 0, invalid: 0 },
  );
  const totalRetestable = $derived(
    statusCounts.failed + statusCounts.blocked + statusCounts.invalid,
  );
  const totalAnyRetestable = $derived(
    statusCounts.failed + statusCounts.blocked + statusCounts.skipped + statusCounts.invalid,
  );

  let mode = $state<NewRunMode>("empty");
  let modeInitialized = $state(false);
  $effect(() => {
    if (modeInitialized) return;
    modeInitialized = true;
    if (initialMode && (initialMode === "empty" || activeSourceRun)) {
      if (initialMode === "retest" && totalAnyRetestable === 0) {
        mode = "empty";
      } else {
        mode = initialMode;
      }
    } else if (activeSourceRun && totalRetestable > 0) {
      mode = "retest";
    } else {
      mode = "empty";
    }
  });

  let selected = $state<Record<RetestStatus, boolean>>({
    failed: true,
    blocked: true,
    skipped: false,
    invalid: true,
  });

  // Optional custom scope picker for fresh runs (suite-grouped with checkboxes).
  let scopeMode = $state<"all" | "selected">("all");
  let scopeQuery = $state("");
  let scopePriorities = $state<Record<string, boolean>>({
    high: false,
    medium: false,
    low: false,
  });
  let selectedCaseIds = $state<Record<number, boolean>>({});

  let nameEdited = $state(false);
  let nameValue = $state("");
  let nameInput = $state<HTMLInputElement | null>(null);

  onMount(() => {
    nameInput?.focus();
    nameInput?.select();
  });

  const activePriorityFilter = $derived(Object.values(scopePriorities).some(Boolean));

  const matchingScopeCases = $derived.by(() => {
    const q = scopeQuery.trim().toLowerCase();
    return flatCases.filter((item) => {
      if (activePriorityFilter && !scopePriorities[item.tc.priority]) return false;
      if (!q) return true;
      return (
        item.tc.title.toLowerCase().includes(q) ||
        String(item.tc.id).includes(q) ||
        item.suitePath.join(" / ").toLowerCase().includes(q)
      );
    });
  });

  const groupedScopeCases = $derived.by(() => {
    const groups: { key: string; label: string; items: QaseFlatCase[] }[] = [];
    const byKey: Record<string, { key: string; label: string; items: QaseFlatCase[] }> =
      Object.create(null);
    for (const item of matchingScopeCases) {
      const existing = byKey[item.suiteKey];
      if (existing) {
        existing.items.push(item);
      } else {
        const g = { key: item.suiteKey, label: item.suitePath.join(" / "), items: [item] };
        byKey[item.suiteKey] = g;
        groups.push(g);
      }
    }
    return groups;
  });

  const chosenScopeIds = $derived(
    flatCases.filter((item) => selectedCaseIds[item.tc.id]).map((item) => item.tc.id),
  );

  function selectAllMatching(): void {
    const next = { ...selectedCaseIds };
    for (const item of matchingScopeCases) {
      next[item.tc.id] = true;
    }
    selectedCaseIds = next;
  }

  function clearMatching(): void {
    const next = { ...selectedCaseIds };
    for (const item of matchingScopeCases) {
      delete next[item.tc.id];
    }
    selectedCaseIds = next;
  }

  function toggleSuite(items: readonly QaseFlatCase[]): void {
    const allChecked = items.every((item) => !!selectedCaseIds[item.tc.id]);
    const next = { ...selectedCaseIds };
    for (const item of items) {
      if (allChecked) {
        delete next[item.tc.id];
      } else {
        next[item.tc.id] = true;
      }
    }
    selectedCaseIds = next;
  }

  function togglePriority(p: string): void {
    scopePriorities = { ...scopePriorities, [p]: !scopePriorities[p] };
  }

  const defaultName = $derived(
    mode === "retest"
      ? `Retest #${suggestedNumber}`
      : mode === "clone" && activeSourceRun
        ? `${activeSourceRun.name} (copy)`
        : `Run #${suggestedNumber}`,
  );
  const effectiveName = $derived(nameEdited ? nameValue : defaultName);

  const selectedStatuses = $derived(
    RETEST_STATUS_OPTIONS.filter((o) => selected[o.id]).map((o) => o.id),
  );
  const matchedRetestCount = $derived(
    selectedStatuses.reduce((sum, st) => sum + statusCounts[st], 0),
  );
  const canSubmit = $derived(
    mode === "retest"
      ? Boolean(activeSourceRun) && matchedRetestCount > 0
      : mode === "clone"
        ? Boolean(activeSourceRun)
        : scopeMode === "selected"
          ? chosenScopeIds.length > 0
          : true,
  );

  function submit(e: Event): void {
    e.preventDefault();
    if (!canSubmit) return;
    // Preserve explicit scopeCaseIds when user picked "Selected cases",
    // even if all current cases happen to be checked.
    const scopeCaseIds = mode === "empty" && scopeMode === "selected" ? chosenScopeIds : undefined;
    onCreate({
      mode,
      name: effectiveName.trim() || defaultName,
      statuses: selectedStatuses,
      scopeCaseIds,
      sourceRunId: activeSourceRun?.id,
    });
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
  role="presentation"
  class="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
  onclick={(e) => {
    if (e.target === e.currentTarget) onClose();
  }}
>
  <div role="dialog" aria-modal="true" aria-labelledby="new-run-title" class="w-full max-w-lg">
    <form
      onsubmit={submit}
      class="flex max-h-[min(640px,100%)] w-full flex-col overflow-hidden rounded-xl border border-border bg-sidebar p-5 shadow-2xl"
    >
      <div class="mb-4 flex shrink-0 items-start justify-between">
        <div>
          <h2 id="new-run-title" class="text-[15px] font-semibold text-text">New test run</h2>
          <p class="mt-0.5 text-[11.5px] text-subtle">
            Runs are completely isolated and never spill into each other.
          </p>
        </div>
        <button
          type="button"
          onclick={onClose}
          aria-label="Close"
          class="rounded p-1 text-subtle hover:bg-hover hover:text-text"
        >
          <svg
            class="h-4 w-4"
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

      <div class="min-h-0 flex-1 space-y-4 overflow-y-auto pr-0.5">
        <label class="block space-y-1">
          <span class="text-[11.5px] font-medium text-muted">Run name</span>
          <input
            bind:this={nameInput}
            value={effectiveName}
            dir="auto"
            oninput={(e) => {
              const val = (e.currentTarget as HTMLInputElement).value;
              if (!val.trim()) {
                nameEdited = false;
                nameValue = "";
              } else {
                nameEdited = true;
                nameValue = val;
              }
            }}
            placeholder={defaultName}
            class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[12.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
          />
        </label>

        <div class="space-y-2" role="radiogroup" aria-label="Run type">
          <!-- Fresh run -->
          <button
            type="button"
            role="radio"
            aria-checked={mode === "empty"}
            onclick={() => (mode = "empty")}
            class="flex w-full items-start gap-2.5 rounded-lg border px-3 py-2.5 text-left transition-colors {mode ===
            'empty'
              ? 'border-accent bg-accent/10'
              : 'border-border bg-bg/40 hover:border-subtle'}"
          >
            <span
              class="mt-0.5 h-3.5 w-3.5 shrink-0 rounded-full border {mode === 'empty'
                ? 'border-4 border-accent bg-bg'
                : 'border-subtle'}"
            ></span>
            <span class="min-w-0">
              <span class="block text-[12.5px] font-medium text-text">Fresh run</span>
              <span class="block text-[11px] text-subtle">
                Start clean with all cases or a custom subset.
              </span>
            </span>
          </button>

          {#if mode === "empty"}
            <div class="space-y-2.5 pl-6">
              <div
                class="inline-flex items-center rounded-md border border-border bg-bg p-0.5 text-[11px]"
                role="group"
                aria-label="Fresh run scope"
              >
                <button
                  type="button"
                  onclick={() => (scopeMode = "all")}
                  aria-pressed={scopeMode === "all"}
                  class="rounded px-2.5 py-1 transition-colors {scopeMode === 'all'
                    ? 'bg-surface font-medium text-text'
                    : 'text-subtle hover:text-text'}"
                >
                  All cases ({flatCases.length})
                </button>
                <button
                  type="button"
                  onclick={() => (scopeMode = "selected")}
                  aria-pressed={scopeMode === "selected"}
                  class="rounded px-2.5 py-1 transition-colors {scopeMode === 'selected'
                    ? 'bg-surface font-medium text-text'
                    : 'text-subtle hover:text-text'}"
                >
                  Selected cases ({chosenScopeIds.length})
                </button>
              </div>

              {#if scopeMode === "selected"}
                <div class="space-y-2 rounded-md border border-border/80 bg-bg/60 p-2.5">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="text-[11px] text-subtle">Priority:</span>
                    {#each ["high", "medium", "low"] as p (p)}
                      <button
                        type="button"
                        aria-pressed={!!scopePriorities[p]}
                        onclick={() => togglePriority(p)}
                        class="rounded border px-2 py-0.5 text-[11px] capitalize transition-colors {scopePriorities[
                          p
                        ]
                          ? priorityBadgeClass(p)
                          : 'border-border bg-sidebar text-muted hover:text-text'}"
                      >
                        {p}
                      </button>
                    {/each}
                    <div class="ml-auto flex items-center gap-1.5 text-[11px]">
                      <button
                        type="button"
                        onclick={selectAllMatching}
                        class="rounded px-1.5 py-0.5 text-accent hover:bg-hover"
                      >
                        Select all
                      </button>
                      <button
                        type="button"
                        onclick={clearMatching}
                        class="rounded px-1.5 py-0.5 text-subtle hover:bg-hover hover:text-text"
                      >
                        Clear
                      </button>
                    </div>
                  </div>

                  <input
                    bind:value={scopeQuery}
                    dir="auto"
                    placeholder="Search by title, #ID, or suite…"
                    aria-label="Filter cases for new run"
                    class="h-7 w-full rounded border border-border bg-bg px-2 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                  />

                  <div class="max-h-52 overflow-y-auto rounded border border-border bg-bg/40">
                    {#if groupedScopeCases.length === 0}
                      <p class="py-4 text-center text-[11.5px] text-subtle">No matching cases.</p>
                    {:else}
                      {#each groupedScopeCases as group (group.key)}
                        {@const groupAllChecked = group.items.every(
                          (i) => !!selectedCaseIds[i.tc.id],
                        )}
                        {@const groupCheckedCount = group.items.filter(
                          (i) => !!selectedCaseIds[i.tc.id],
                        ).length}
                        <div class="border-b border-border/50 last:border-b-0">
                          <label
                            class="sticky top-0 z-10 flex cursor-pointer items-center gap-2 bg-sidebar/95 px-2.5 py-1.5 text-[11px] font-medium text-muted backdrop-blur-sm hover:bg-hover"
                          >
                            <input
                              type="checkbox"
                              checked={groupAllChecked}
                              indeterminate={!groupAllChecked && groupCheckedCount > 0}
                              onchange={() => toggleSuite(group.items)}
                              class="shrink-0 accent-accent"
                            />
                            <span dir="auto" class="min-w-0 flex-1 truncate">{group.label}</span>
                            <span class="shrink-0 font-mono text-[10px] text-subtle tabular-nums">
                              {groupCheckedCount}/{group.items.length}
                            </span>
                          </label>
                          <div class="divide-y divide-border/40">
                            {#each group.items as item (item.tc.id)}
                              <label
                                class="flex cursor-pointer items-center gap-2 py-1.5 pr-2.5 pl-6 text-[11.5px] hover:bg-hover/60"
                              >
                                <input
                                  type="checkbox"
                                  checked={!!selectedCaseIds[item.tc.id]}
                                  onchange={() => {
                                    selectedCaseIds = {
                                      ...selectedCaseIds,
                                      [item.tc.id]: !selectedCaseIds[item.tc.id],
                                    };
                                  }}
                                  class="shrink-0 accent-accent"
                                />
                                <span class="shrink-0 font-mono text-[10px] text-subtle">
                                  #{item.tc.id}
                                </span>
                                <span dir="auto" class="min-w-0 flex-1 truncate text-text">
                                  {item.tc.title}
                                </span>
                                <span
                                  class="shrink-0 rounded px-1.5 py-0.5 text-[9.5px] capitalize {priorityBadgeClass(
                                    item.tc.priority,
                                  )}"
                                >
                                  {item.tc.priority}
                                </span>
                              </label>
                            {/each}
                          </div>
                        </div>
                      {/each}
                    {/if}
                  </div>
                </div>
              {/if}
            </div>
          {/if}

          <!-- Source-run-based options -->
          {#if activeSourceRun}
            {#if availableRuns.length > 1 && (mode === "retest" || mode === "clone")}
              <label class="flex items-center gap-2 pl-1 text-[11.5px] text-muted">
                <span class="shrink-0">From run:</span>
                <select
                  value={activeSourceRun.id}
                  onchange={(e) =>
                    (pickedSourceRunId = (e.currentTarget as HTMLSelectElement).value)}
                  aria-label="Source run"
                  class="h-7 min-w-0 flex-1 rounded border border-border bg-bg px-2 text-[11.5px] text-text focus:border-accent focus:outline-none"
                >
                  {#each availableRuns as r (r.id)}
                    <option value={r.id}>{r.name}</option>
                  {/each}
                </select>
              </label>
            {/if}

            <button
              type="button"
              role="radio"
              aria-checked={mode === "retest"}
              disabled={totalAnyRetestable === 0}
              onclick={() => (mode = "retest")}
              class="flex w-full items-start gap-2.5 rounded-lg border px-3 py-2.5 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-50 {mode ===
              'retest'
                ? 'border-accent bg-accent/10'
                : 'border-border bg-bg/40 hover:border-subtle'}"
            >
              <span
                class="mt-0.5 h-3.5 w-3.5 shrink-0 rounded-full border {mode === 'retest'
                  ? 'border-4 border-accent bg-bg'
                  : 'border-subtle'}"
              ></span>
              <span class="min-w-0 flex-1">
                <span
                  class="flex flex-wrap items-center gap-1.5 text-[12.5px] font-medium text-text"
                >
                  <span>Retest from <span class="text-accent">{activeSourceRun.name}</span></span>
                  {#if totalAnyRetestable > 0}
                    <span class="font-mono text-[10.5px] text-danger tabular-nums">
                      ({statusCounts.failed}F · {statusCounts.blocked}B · {statusCounts.invalid}I · {statusCounts.skipped}S)
                    </span>
                  {/if}
                </span>
                <span class="block text-[11px] text-subtle">
                  {#if totalAnyRetestable === 0}
                    No failed, blocked, skipped, or invalid cases in this run yet.
                  {:else}
                    Strictly scoped to matched cases — no carried-over results.
                  {/if}
                </span>
              </span>
            </button>

            {#if mode === "retest"}
              <div
                class="grid grid-cols-2 gap-1.5 rounded-md border border-border/80 bg-bg/60 p-2.5 pl-3"
              >
                {#each RETEST_STATUS_OPTIONS as opt (opt.id)}
                  <label
                    class="flex cursor-pointer items-center justify-between gap-2 rounded px-2 py-1 text-[11.5px] hover:bg-hover/70"
                  >
                    <span class="flex items-center gap-2 text-text">
                      <input
                        type="checkbox"
                        bind:checked={selected[opt.id]}
                        class="accent-accent"
                      />
                      {opt.label}
                    </span>
                    <span class="font-mono text-[10.5px] text-subtle tabular-nums">
                      {statusCounts[opt.id]}
                    </span>
                  </label>
                {/each}
                <div
                  class="col-span-2 mt-0.5 border-t border-border/60 pt-1.5 text-[11px] text-subtle tabular-nums"
                >
                  {matchedRetestCount} case{matchedRetestCount === 1 ? "" : "s"} will be included in this
                  retest run.
                </div>
              </div>
            {/if}

            <button
              type="button"
              role="radio"
              aria-checked={mode === "clone"}
              onclick={() => (mode = "clone")}
              class="flex w-full items-start gap-2.5 rounded-lg border px-3 py-2.5 text-left transition-colors {mode ===
              'clone'
                ? 'border-accent bg-accent/10'
                : 'border-border bg-bg/40 hover:border-subtle'}"
            >
              <span
                class="mt-0.5 h-3.5 w-3.5 shrink-0 rounded-full border {mode === 'clone'
                  ? 'border-4 border-accent bg-bg'
                  : 'border-subtle'}"
              ></span>
              <span class="min-w-0">
                <span class="block text-[12.5px] font-medium text-text">
                  Clone <span class="text-accent">{activeSourceRun.name}</span>
                </span>
                <span class="block text-[11px] text-subtle">
                  Independent deep copy of results, notes, and attachments.
                </span>
              </span>
            </button>
          {/if}
        </div>
      </div>

      <div
        class="mt-4 flex shrink-0 items-center justify-end gap-1.5 border-t border-border/70 pt-3"
      >
        <button
          type="button"
          onclick={onClose}
          class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text"
        >
          Cancel
        </button>
        <button
          type="submit"
          disabled={!canSubmit}
          class="h-8 rounded bg-accent px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-40"
        >
          Create run
        </button>
      </div>
    </form>
  </div>
</div>
