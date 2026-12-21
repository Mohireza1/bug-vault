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
    sourceRun: TestRun;
    suggestedNumber: number;
    onCreate: (opts: {
      mode: NewRunMode;
      name: string;
      statuses: RetestStatus[];
      scopeCaseIds?: number[];
    }) => void;
    onClose: () => void;
  }

  let { flatCases, sourceRun, suggestedNumber, onCreate, onClose }: Props = $props();

  const statusCounts = $derived(countStatusesInRun(flatCases, sourceRun));

  let mode = $state<NewRunMode>("empty");
  let selected = $state<Record<RetestStatus, boolean>>({
    failed: true,
    blocked: true,
    skipped: false,
    invalid: true,
  });

  // Optional custom scope picker for fresh runs (priority filter, search, individual checkboxes).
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

  function togglePriority(p: string): void {
    scopePriorities = { ...scopePriorities, [p]: !scopePriorities[p] };
  }

  const defaultName = $derived(
    mode === "retest"
      ? `Retest #${suggestedNumber}`
      : mode === "clone"
        ? `${sourceRun.name} (copy)`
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
      ? matchedRetestCount > 0
      : mode === "empty" && scopeMode === "selected"
        ? chosenScopeIds.length > 0
        : true,
  );

  function submit(e: Event): void {
    e.preventDefault();
    if (!canSubmit) return;
    const scopeCaseIds =
      mode === "empty" && scopeMode === "selected" && chosenScopeIds.length < flatCases.length
        ? chosenScopeIds
        : undefined;
    onCreate({
      mode,
      name: effectiveName.trim() || defaultName,
      statuses: selectedStatuses,
      scopeCaseIds,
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
  class="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
  role="dialog"
  aria-modal="true"
  aria-labelledby="new-run-title"
>
  <form
    onsubmit={submit}
    class="flex max-h-[min(620px,84vh)] w-full max-w-lg flex-col overflow-hidden rounded-xl border border-border bg-sidebar p-5 shadow-2xl"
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
        class="rounded-md p-1 text-subtle hover:bg-hover hover:text-text"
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

    <div class="min-h-0 flex-1 space-y-4 overflow-y-auto pr-0.5">
      <div>
        <label for="new-run-name" class="mb-1 block text-[12px] font-medium text-muted">
          Run name
        </label>
        <input
          bind:this={nameInput}
          id="new-run-name"
          dir="auto"
          value={effectiveName}
          oninput={(e) => {
            nameEdited = true;
            nameValue = (e.currentTarget as HTMLInputElement).value;
          }}
          placeholder={defaultName}
          class="h-8 w-full rounded-md border border-border bg-bg px-2.5 text-[12.5px] text-text focus:border-accent focus:outline-none"
        />
      </div>

      <div class="space-y-2" role="radiogroup" aria-label="New run mode">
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
              Start at 0/{scopeMode === "selected" ? chosenScopeIds.length : flatCases.length} with all
              cases or a custom selection.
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
                  <span class="text-[11px] text-subtle">Filter:</span>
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
                  <div class="ml-auto flex items-center gap-1">
                    <button
                      type="button"
                      onclick={selectAllMatching}
                      title="Select all visible"
                      aria-label="Select visible"
                      class="flex h-6 w-6 items-center justify-center rounded text-accent hover:bg-hover"
                    >
                      <svg
                        class="h-3.5 w-3.5"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="1.8"
                        stroke-linecap="round"
                        stroke-linejoin="round"
                        aria-hidden="true"
                      >
                        <rect x="3" y="3" width="14" height="14" rx="2" />
                        <path d="m7 10 2 2 4-4" />
                        <path d="M7 21h12a2 2 0 0 0 2-2V7" />
                      </svg>
                    </button>
                    <button
                      type="button"
                      onclick={clearMatching}
                      title="Clear visible selection"
                      aria-label="Clear"
                      class="flex h-6 w-6 items-center justify-center rounded text-subtle hover:bg-hover hover:text-text"
                    >
                      <svg
                        class="h-3.5 w-3.5"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="1.8"
                        stroke-linecap="round"
                        aria-hidden="true"
                      >
                        <path d="M18 6 6 18M6 6l12 12" />
                      </svg>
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

                <div
                  class="max-h-44 divide-y divide-border/50 overflow-y-auto rounded border border-border bg-bg/40"
                >
                  {#if matchingScopeCases.length === 0}
                    <p class="py-4 text-center text-[11.5px] text-subtle">No matching cases.</p>
                  {:else}
                    {#each matchingScopeCases as item (item.tc.id)}
                      <label
                        class="flex cursor-pointer items-center gap-2 px-2.5 py-1.5 text-[11.5px] hover:bg-hover/60"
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
                  {/if}
                </div>
              </div>
            {/if}
          </div>
        {/if}

        <button
          type="button"
          role="radio"
          aria-checked={mode === "retest"}
          onclick={() => (mode = "retest")}
          class="flex w-full items-start gap-2.5 rounded-lg border px-3 py-2.5 text-left transition-colors {mode ===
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
            <span class="block text-[12.5px] font-medium text-text">
              Retest selected statuses from <span class="text-accent">{sourceRun.name}</span>
            </span>
            <span class="block text-[11px] text-subtle">
              Strictly scoped to matched cases — no carried-over results.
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
                  <input type="checkbox" bind:checked={selected[opt.id]} class="accent-accent" />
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
              Clone <span class="text-accent">{sourceRun.name}</span>
            </span>
            <span class="block text-[11px] text-subtle">
              Independent deep copy of results, notes, and attachments.
            </span>
          </span>
        </button>
      </div>
    </div>

    <div class="mt-4 flex shrink-0 items-center justify-end gap-1.5 border-t border-border/70 pt-3">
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
