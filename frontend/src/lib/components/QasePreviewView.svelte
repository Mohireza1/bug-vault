<script lang="ts">
  import {
    computeCaseHash,
    deriveCaseStatusFromSteps,
    getCaseHistory,
    isCaseRunStale,
    priorityBadgeClass,
    runStatusDotClass,
    runStatusLabel,
    runStatusPillClass,
    severityBadgeClass,
    summarizeRun,
    type QaseArchivedRun,
    type QaseCaseRunState,
    type QaseFlatCase,
    type QaseRunMap,
    type QaseRunResult,
    type QaseRunStatus,
    type QaseStepStatus,
  } from "../editor/qase";
  import type { BugEntry } from "../editor/bugs";
  import { extractCaseRef, findBugsForCase, stripCaseRef } from "../editor/caseLinks";
  import { uiStore } from "../state/ui.svelte";
  import { getCaseHistoryAcrossRuns, type TestRun } from "../editor/runs";
  import QaseRunnerPanel from "./QaseRunnerPanel.svelte";

  interface Props {
    flatCases: QaseFlatCase[];
    runMap: QaseRunMap;
    runs?: TestRun[];
    activeRunId?: string | null;
    runHistory?: QaseArchivedRun[];
    statusFilter?: QaseRunStatus | "all";
    runnerCaseId: number | null;
    linkedBugFile?: string;
    linkedBugs?: BugEntry[];
    matchesCase: (item: QaseFlatCase) => boolean;
    matchesScopeCase?: (item: QaseFlatCase) => boolean;
    onOpenRunner: (caseId: number) => void;
    onCloseRunner: () => void;
    onUpdateRun: (next: QaseRunMap) => void;
    onResetRun: () => void;
    onSelectRun?: (runId: string) => void;
    onOpenNewRun?: () => void;
    onDeleteRun?: (runId: string) => void;
    onRerunFailed?: () => void;
    onSetStatusFilter?: (status: QaseRunStatus | "all") => void;
    onEditCase: (caseId: number) => void;
    onCasePassed?: (caseId: number) => void;
    onOpenLinkedBug?: (caseId: number) => void;
    onLogBug?: (
      bugKey: string,
      title: string,
      qaseSeverity: string,
      qasePriority: string,
      attachments?: string[],
    ) => Promise<{ ok: boolean; error?: string }>;
  }

  let {
    flatCases,
    runMap,
    runs = [],
    activeRunId = null,
    runHistory = [],
    statusFilter = "all",
    runnerCaseId,
    linkedBugFile = "",
    linkedBugs = [],
    matchesCase,
    matchesScopeCase,
    onOpenRunner,
    onCloseRunner,
    onUpdateRun,
    onResetRun,
    onSelectRun,
    onOpenNewRun,
    onDeleteRun,
    onRerunFailed,
    onSetStatusFilter,
    onEditCase,
    onCasePassed,
    onOpenLinkedBug,
    onLogBug,
  }: Props = $props();

  let confirmingDeleteRun = $state(false);
  const activeRun = $derived(activeRunId ? (runs.find((r) => r.id === activeRunId) ?? null) : null);
  const pushedExternalRefs = $derived(
    Object.entries(activeRun?.externalRefs ?? {}).filter(([, ref]) => Boolean(ref?.pushedAt)),
  );

  let expandedPreview = $state<Record<number, boolean>>({});
  let autoAdvance = $state(true);
  let resizingRunner = $state(false);
  let containerEl = $state<HTMLDivElement | null>(null);

  function startRunnerResize(e: MouseEvent): void {
    if (e.button !== 0) return;
    e.preventDefault();
    resizingRunner = true;
  }

  function handleRunnerMouseMove(e: MouseEvent): void {
    if (!resizingRunner || !containerEl) return;
    if ((e.buttons & 1) === 0) {
      resizingRunner = false;
      return;
    }
    const rect = containerEl.getBoundingClientRect();
    const scale = uiStore.scale || 1;
    const width = (rect.right - e.clientX) / scale;
    uiStore.setRunnerWidth(width);
  }

  function stopRunnerResize(): void {
    resizingRunner = false;
  }

  const visibleCases = $derived(flatCases.filter(matchesCase));
  const scopeCases = $derived(matchesScopeCase ? flatCases.filter(matchesScopeCase) : flatCases);
  const summary = $derived(summarizeRun(scopeCases, runMap));
  const totalSummary = $derived(summarizeRun(flatCases, runMap));
  const visibleSummary = $derived(summarizeRun(visibleCases, runMap));
  const retestableCount = $derived(
    totalSummary.failed + totalSummary.blocked + totalSummary.invalid,
  );
  const modifiedCaseIds = $derived(
    scopeCases.filter((c) => isCaseRunStale(c.tc, runMap[c.tc.id])).map((c) => c.tc.id),
  );
  const modifiedCount = $derived(modifiedCaseIds.length);

  function resetModifiedCases(): void {
    if (modifiedCaseIds.length === 0) return;
    const next = { ...runMap };
    for (const id of modifiedCaseIds) {
      delete next[id];
    }
    onUpdateRun(next);
  }

  function toggleStatusPill(status: QaseRunStatus): void {
    if (!onSetStatusFilter) return;
    onSetStatusFilter(statusFilter === status ? "all" : status);
  }

  // Group visible cases by unique suite ID path while preserving order.
  const groupedSuites = $derived.by(() => {
    const groups: { key: string; label: string; items: QaseFlatCase[] }[] = [];
    const byKey: Record<string, { key: string; label: string; items: QaseFlatCase[] }> =
      Object.create(null);
    for (const item of visibleCases) {
      const key = item.suiteKey;
      const label = item.suitePath.join(" / ");
      const existing = byKey[key];
      if (existing) {
        existing.items.push(item);
      } else {
        const group = { key, label, items: [item] };
        byKey[key] = group;
        groups.push(group);
      }
    }
    return groups;
  });

  const activeFlatCase = $derived(
    runnerCaseId !== null ? (visibleCases.find((c) => c.tc.id === runnerCaseId) ?? null) : null,
  );

  // When changing the priority/search filter while the runner is open, jump to
  // the first matching case instead of closing the runner.
  $effect(() => {
    if (runnerCaseId === null) return;
    if (visibleCases.length === 0) {
      onCloseRunner();
      return;
    }
    if (!visibleCases.some((c) => c.tc.id === runnerCaseId)) {
      onOpenRunner(visibleCases[0]!.tc.id);
    }
  });

  // Always navigate strictly within visibleCases (the active priority/search filter).
  const navList = $derived(visibleCases);

  const activeNavIndex = $derived(
    runnerCaseId !== null ? navList.findIndex((c) => c.tc.id === runnerCaseId) : -1,
  );

  const runnerFlatCase = $derived.by<QaseFlatCase | null>(() => {
    if (!activeFlatCase) return null;
    if (activeNavIndex !== -1) {
      return { ...activeFlatCase, index: activeNavIndex };
    }
    return activeFlatCase;
  });

  const activeRunState = $derived.by<QaseCaseRunState>(() => {
    if (!activeFlatCase) return { status: "untested", steps: {} };
    return runMap[activeFlatCase.tc.id] ?? { status: "untested", steps: {} };
  });

  const activeCaseHistory = $derived.by(() => {
    if (!activeFlatCase) return [];
    if (runs.length > 0) {
      return getCaseHistoryAcrossRuns(runs, activeRunId, activeFlatCase.tc.id);
    }
    return getCaseHistory(runHistory, activeFlatCase.tc.id);
  });

  const nextUntestedCase = $derived.by(() => {
    if (navList.length === 0) return null;
    const startIdx = activeNavIndex >= 0 ? activeNavIndex + 1 : 0;
    for (let offset = 0; offset < navList.length; offset++) {
      const candidate = navList[(startIdx + offset) % navList.length]!;
      const st = runMap[candidate.tc.id]?.status ?? "untested";
      if (st === "untested" && candidate.tc.id !== runnerCaseId) return candidate;
    }
    return null;
  });

  function togglePreview(id: number): void {
    expandedPreview[id] = !expandedPreview[id];
  }

  function startRun(): void {
    const first = nextUntestedCase ?? visibleCases[0];
    if (first) onOpenRunner(first.tc.id);
  }

  function ensureCaseState(caseId: number): QaseCaseRunState {
    const cur = runMap[caseId];
    if (!cur) {
      return { status: "untested", steps: {}, stepNotes: {}, stepAttachments: {}, attachments: [] };
    }
    const clonedStepAtts: Record<number, string[]> = {};
    for (const [k, v] of Object.entries(cur.stepAttachments ?? {})) {
      clonedStepAtts[Number(k)] = [...v];
    }
    return {
      status: cur.status,
      steps: { ...cur.steps },
      stepNotes: cur.stepNotes ? { ...cur.stepNotes } : {},
      stepAttachments: clonedStepAtts,
      note: cur.note,
      attachments: cur.attachments ? [...cur.attachments] : [],
      updatedAt: cur.updatedAt,
      caseHash: cur.caseHash,
    };
  }

  function setCaseStatus(status: QaseRunResult, advance = false): void {
    if (!activeFlatCase) return;
    const id = activeFlatCase.tc.id;
    const nextState = ensureCaseState(id);
    nextState.status = status;
    nextState.updatedAt = new Date().toISOString();
    nextState.caseHash = computeCaseHash(activeFlatCase.tc);
    const nextRunMap: QaseRunMap = { ...runMap, [id]: nextState };
    onUpdateRun(nextRunMap);
    if (status === "passed") {
      onCasePassed?.(id);
    }
    if (advance && navList.length > 0) {
      const startIdx = activeNavIndex >= 0 ? activeNavIndex + 1 : 0;
      let target: QaseFlatCase | null = null;
      for (let offset = 0; offset < navList.length; offset++) {
        const candidate = navList[(startIdx + offset) % navList.length]!;
        const st = nextRunMap[candidate.tc.id]?.status ?? "untested";
        if (st === "untested" && candidate.tc.id !== id) {
          target = candidate;
          break;
        }
      }
      if (!target && activeNavIndex >= 0 && activeNavIndex < navList.length - 1) {
        target = navList[activeNavIndex + 1] ?? null;
      }
      if (target) onOpenRunner(target.tc.id);
    }
  }

  function setStepStatus(stepIndex: number, status: Exclude<QaseStepStatus, "untested">): void {
    if (!activeFlatCase) return;
    const id = activeFlatCase.tc.id;
    const stepCount = (activeFlatCase.tc.steps ?? []).length;
    const nextState = ensureCaseState(id);
    nextState.steps[stepIndex] = nextState.steps[stepIndex] === status ? "untested" : status;
    const derived = deriveCaseStatusFromSteps(stepCount, nextState.steps);
    if (derived) {
      nextState.status = derived;
      nextState.caseHash = computeCaseHash(activeFlatCase.tc);
    } else if (nextState.status !== "invalid") {
      let anyMarked = false;
      for (let i = 0; i < stepCount; i++) {
        if ((nextState.steps[i] ?? "untested") !== "untested") {
          anyMarked = true;
          break;
        }
      }
      if (!anyMarked) {
        nextState.status = "untested";
        delete nextState.caseHash;
      } else {
        nextState.caseHash = computeCaseHash(activeFlatCase.tc);
      }
    }
    nextState.updatedAt = new Date().toISOString();
    onUpdateRun({ ...runMap, [id]: nextState });
  }

  function setNote(note: string): void {
    if (!activeFlatCase) return;
    const id = activeFlatCase.tc.id;
    const nextState = ensureCaseState(id);
    nextState.note = note;
    nextState.updatedAt = new Date().toISOString();
    onUpdateRun({ ...runMap, [id]: nextState });
  }

  function setStepNote(stepIndex: number, note: string): void {
    if (!activeFlatCase) return;
    const id = activeFlatCase.tc.id;
    const nextState = ensureCaseState(id);
    nextState.stepNotes = { ...(nextState.stepNotes ?? {}), [stepIndex]: note };
    nextState.updatedAt = new Date().toISOString();
    onUpdateRun({ ...runMap, [id]: nextState });
  }

  function setAttachments(attachments: string[]): void {
    if (!activeFlatCase) return;
    const id = activeFlatCase.tc.id;
    const nextState = ensureCaseState(id);
    nextState.attachments = attachments;
    nextState.updatedAt = new Date().toISOString();
    onUpdateRun({ ...runMap, [id]: nextState });
  }

  function appendAttachments(added: string[]): void {
    if (!activeFlatCase || added.length === 0) return;
    const id = activeFlatCase.tc.id;
    const nextState = ensureCaseState(id);
    const merged = [...(nextState.attachments ?? [])];
    for (const p of added) {
      if (!merged.includes(p)) merged.push(p);
    }
    nextState.attachments = merged;
    nextState.updatedAt = new Date().toISOString();
    onUpdateRun({ ...runMap, [id]: nextState });
  }

  function appendStepAttachments(stepIndex: number, added: string[]): void {
    if (!activeFlatCase || added.length === 0) return;
    const id = activeFlatCase.tc.id;
    const nextState = ensureCaseState(id);
    const merged = [...(nextState.stepAttachments?.[stepIndex] ?? [])];
    for (const p of added) {
      if (!merged.includes(p)) merged.push(p);
    }
    nextState.stepAttachments = {
      ...(nextState.stepAttachments ?? {}),
      [stepIndex]: merged,
    };
    nextState.updatedAt = new Date().toISOString();
    onUpdateRun({ ...runMap, [id]: nextState });
  }

  function setStepAttachments(stepIndex: number, attachments: string[]): void {
    if (!activeFlatCase) return;
    const id = activeFlatCase.tc.id;
    const nextState = ensureCaseState(id);
    nextState.stepAttachments = {
      ...(nextState.stepAttachments ?? {}),
      [stepIndex]: attachments,
    };
    nextState.updatedAt = new Date().toISOString();
    onUpdateRun({ ...runMap, [id]: nextState });
  }

  function resetCaseById(id: number): void {
    if (!(id in runMap)) return;
    const next = { ...runMap };
    delete next[id];
    onUpdateRun(next);
  }

  function resetActiveCase(): void {
    if (!activeFlatCase) return;
    resetCaseById(activeFlatCase.tc.id);
  }

  function goPrev(): void {
    if (activeNavIndex <= 0) return;
    const prev = navList[activeNavIndex - 1];
    if (prev) onOpenRunner(prev.tc.id);
  }

  function goNext(): void {
    if (activeNavIndex < 0 || activeNavIndex >= navList.length - 1) return;
    const next = navList[activeNavIndex + 1];
    if (next) onOpenRunner(next.tc.id);
  }

  function goNextUntested(): void {
    if (nextUntestedCase) onOpenRunner(nextUntestedCase.tc.id);
  }
</script>

<svelte:window
  onmousemove={handleRunnerMouseMove}
  onmouseup={stopRunnerResize}
  onblur={stopRunnerResize}
/>

<div
  bind:this={containerEl}
  class="flex min-h-0 flex-1 overflow-hidden {resizingRunner ? 'cursor-col-resize' : ''}"
>
  <!-- Left: Collapsed Cases Preview Page -->
  <div class="flex min-h-0 min-w-0 flex-1 flex-col {activeFlatCase ? 'hidden lg:flex' : 'flex'}">
    <!-- Run Progress Summary Bar -->
    <div
      class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border/80 bg-bg/90 px-5 py-2.5"
    >
      <div class="flex min-w-0 flex-1 flex-wrap items-center gap-3">
        <div class="h-1.5 w-28 overflow-hidden rounded-full bg-surface">
          {#if summary.total > 0}
            <div class="flex h-full w-full">
              {#if summary.passed > 0}
                <div
                  class="h-full bg-h2"
                  style="width: {(summary.passed / summary.total) * 100}%"
                ></div>
              {/if}
              {#if summary.failed > 0}
                <div
                  class="h-full bg-danger"
                  style="width: {(summary.failed / summary.total) * 100}%"
                ></div>
              {/if}
              {#if summary.blocked > 0}
                <div
                  class="h-full bg-h3"
                  style="width: {(summary.blocked / summary.total) * 100}%"
                ></div>
              {/if}
              {#if summary.skipped > 0}
                <div
                  class="h-full bg-subtle"
                  style="width: {(summary.skipped / summary.total) * 100}%"
                ></div>
              {/if}
              {#if summary.invalid > 0}
                <div
                  class="h-full bg-italic"
                  style="width: {(summary.invalid / summary.total) * 100}%"
                ></div>
              {/if}
            </div>
          {/if}
        </div>
        <span class="font-mono text-[11px] text-muted tabular-nums">
          {summary.executed}/{summary.total} run
        </span>
        <div class="flex flex-wrap items-center gap-1.5 text-[10.5px] tabular-nums">
          {#if summary.passed > 0}
            <button
              type="button"
              onclick={() => toggleStatusPill("passed")}
              class="rounded px-1.5 py-0.5 text-h2 transition-colors hover:bg-h2/10 {statusFilter ===
              'passed'
                ? 'bg-h2/15 ring-1 ring-h2/40'
                : ''}"
            >
              {summary.passed} passed
            </button>
          {/if}
          {#if summary.failed > 0}
            <button
              type="button"
              onclick={() => toggleStatusPill("failed")}
              class="rounded px-1.5 py-0.5 text-danger transition-colors hover:bg-danger/10 {statusFilter ===
              'failed'
                ? 'bg-danger/15 ring-1 ring-danger/40'
                : ''}"
            >
              {summary.failed} failed
            </button>
          {/if}
          {#if summary.blocked > 0}
            <button
              type="button"
              onclick={() => toggleStatusPill("blocked")}
              class="rounded px-1.5 py-0.5 text-h3 transition-colors hover:bg-h3/10 {statusFilter ===
              'blocked'
                ? 'bg-h3/15 ring-1 ring-h3/40'
                : ''}"
            >
              {summary.blocked} blocked
            </button>
          {/if}
          {#if summary.skipped > 0}
            <button
              type="button"
              onclick={() => toggleStatusPill("skipped")}
              class="rounded px-1.5 py-0.5 text-subtle transition-colors hover:bg-hover {statusFilter ===
              'skipped'
                ? 'bg-surface ring-1 ring-border'
                : ''}"
            >
              {summary.skipped} skipped
            </button>
          {/if}
          {#if summary.invalid > 0}
            <button
              type="button"
              onclick={() => toggleStatusPill("invalid")}
              class="rounded px-1.5 py-0.5 text-italic transition-colors hover:bg-italic/10 {statusFilter ===
              'invalid'
                ? 'bg-italic/15 ring-1 ring-italic/40'
                : ''}"
            >
              {summary.invalid} invalid
            </button>
          {/if}
          {#if modifiedCount > 0}
            <button
              type="button"
              onclick={resetModifiedCases}
              title="Reset {modifiedCount} modified case{modifiedCount === 1
                ? ''
                : 's'} back to untested"
              class="inline-flex items-center gap-1 rounded border border-h3/40 bg-h3/10 px-1.5 py-0.5 text-h3 transition-colors hover:bg-h3/20"
            >
              <span class="h-1.5 w-1.5 rounded-full bg-h3" aria-hidden="true"></span>
              {modifiedCount} modified · Reset
            </button>
          {/if}
          {#if statusFilter !== "all" && onSetStatusFilter}
            <button
              type="button"
              onclick={() => onSetStatusFilter("all")}
              title="Clear status filter"
              aria-label="Clear filter"
              class="inline-flex h-5 w-5 items-center justify-center rounded text-subtle hover:bg-hover hover:text-text"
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
          {/if}
        </div>
      </div>

      <div class="flex shrink-0 items-center gap-1.5">
        {#if runs.length > 0 && onSelectRun}
          <div class="flex items-center gap-1">
            <select
              value={activeRunId ?? ""}
              onchange={(e) => {
                confirmingDeleteRun = false;
                onSelectRun((e.currentTarget as HTMLSelectElement).value);
              }}
              aria-label="Active test run"
              class="h-6 max-w-[170px] rounded border border-border bg-surface pr-6 pl-2 text-[11px] font-medium text-text focus:border-accent focus:outline-none"
            >
              {#each runs as r (r.id)}
                <option value={r.id}>
                  {r.name}{r.scopeCaseIds && r.scopeCaseIds.length > 0
                    ? ` (${r.scopeCaseIds.length})`
                    : ""}
                </option>
              {/each}
            </select>
            {#each pushedExternalRefs as [provider, ref] (provider)}
              <span
                class="inline-flex h-5 items-center rounded border border-h2/35 bg-h2/10 px-1.5 text-[10px] font-medium text-h2"
                title={ref?.runId
                  ? `Pushed to ${provider} run #${ref.runId}`
                  : `Pushed to ${provider}`}
              >
                Pushed
              </span>
            {/each}
            {#if runs.length > 1 && onDeleteRun && activeRunId}
              {#if confirmingDeleteRun}
                <button
                  type="button"
                  onclick={() => {
                    confirmingDeleteRun = false;
                    onDeleteRun(activeRunId);
                  }}
                  class="h-6 rounded bg-danger/20 px-1.5 text-[10.5px] font-medium text-danger hover:bg-danger/30"
                >
                  Delete
                </button>
                <button
                  type="button"
                  onclick={() => (confirmingDeleteRun = false)}
                  class="h-6 rounded px-1 text-[10.5px] text-subtle hover:bg-hover hover:text-text"
                >
                  Cancel
                </button>
              {:else}
                <button
                  type="button"
                  onclick={() => (confirmingDeleteRun = true)}
                  title="Delete current run"
                  aria-label="Delete current run"
                  class="flex h-6 w-6 items-center justify-center rounded border border-border text-subtle hover:bg-danger/15 hover:text-danger"
                >
                  <svg
                    class="h-3 w-3"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.75"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6" />
                  </svg>
                </button>
              {/if}
            {/if}
          </div>
        {/if}
        {#if onOpenNewRun}
          <button
            type="button"
            onclick={() => {
              confirmingDeleteRun = false;
              onOpenNewRun();
            }}
            title="Create a new isolated test run (fresh, retest selected statuses, or clone)"
            aria-label="New run"
            class="flex h-6 w-6 items-center justify-center rounded border border-border bg-surface text-muted hover:bg-hover hover:text-text"
          >
            <svg
              class="h-3.5 w-3.5"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.9"
              stroke-linecap="round"
              aria-hidden="true"
            >
              <path d="M12 5v14M5 12h14" />
            </svg>
          </button>
        {:else}
          {#if retestableCount > 0 && onRerunFailed}
            <button
              type="button"
              onclick={onRerunFailed}
              title="Archive this pass and retest failed, blocked, and invalid cases"
              class="h-6 rounded border border-danger/40 bg-danger/10 px-2 text-[11px] font-medium text-danger hover:bg-danger/20"
            >
              Rerun failed ({retestableCount})
            </button>
          {/if}
          {#if summary.executed > 0}
            <button
              type="button"
              onclick={onResetRun}
              title="Archive the current run to history and start a fresh run"
              aria-label="New run"
              class="flex h-6 w-6 items-center justify-center rounded border border-border text-subtle hover:bg-hover hover:text-text"
            >
              <svg
                class="h-3.5 w-3.5"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.9"
                stroke-linecap="round"
                aria-hidden="true"
              >
                <path d="M12 5v14M5 12h14" />
              </svg>
            </button>
          {/if}
        {/if}
        <button
          type="button"
          onclick={startRun}
          disabled={visibleCases.length === 0}
          class="inline-flex h-6 items-center gap-1 rounded bg-accent px-2.5 text-[11.5px] font-medium text-bg hover:opacity-90 disabled:opacity-40"
        >
          <svg class="h-3 w-3" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
            <path d="M8 5v14l11-7z" />
          </svg>
          {visibleSummary.executed > 0 && visibleSummary.untested > 0
            ? "Continue run"
            : "Start run"}
        </button>
      </div>
    </div>

    <!-- Collapsed Case List -->
    <div class="min-h-0 flex-1 space-y-5 overflow-y-auto px-5 py-4">
      {#if groupedSuites.length === 0}
        <p class="py-12 text-center text-[12.5px] text-subtle">
          {flatCases.length === 0 ? "No test cases yet." : "No matching cases."}
        </p>
      {:else}
        {#each groupedSuites as group (group.key)}
          <section class="space-y-1.5">
            <div class="flex items-center gap-2 px-1">
              <h3 dir="auto" class="truncate text-[12px] font-semibold text-muted">
                {group.label}
              </h3>
              <span class="font-mono text-[10.5px] text-subtle tabular-nums">
                {group.items.length}
              </span>
            </div>

            <div
              class="divide-y divide-border/70 overflow-hidden rounded-lg border border-border bg-sidebar/30"
            >
              {#each group.items as item (item.tc.id)}
                {@const tc = item.tc}
                {@const st = runMap[tc.id]?.status ?? "untested"}
                {@const isExpanded = !!expandedPreview[tc.id]}
                {@const isActiveInRunner = runnerCaseId === tc.id}
                {@const steps = tc.steps ?? []}
                <div
                  class="transition-colors {isActiveInRunner
                    ? 'bg-accent/10'
                    : 'hover:bg-sidebar/70'}"
                >
                  <!-- Collapsed Row -->
                  <div class="flex items-center gap-2 px-3 py-2">
                    <button
                      type="button"
                      onclick={() => togglePreview(tc.id)}
                      aria-expanded={isExpanded}
                      class="flex min-w-0 flex-1 items-center gap-2.5 text-left"
                    >
                      <svg
                        class="h-3.5 w-3.5 shrink-0 text-subtle transition-transform {isExpanded
                          ? 'rotate-90'
                          : ''}"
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
                      <span
                        class="h-2 w-2 shrink-0 rounded-full {runStatusDotClass(st)}"
                        title={runStatusLabel(st)}
                      ></span>
                      <span class="shrink-0 font-mono text-[11px] text-subtle">#{tc.id}</span>
                      <span
                        dir="auto"
                        class="min-w-0 flex-1 truncate text-[13px] font-medium text-text"
                      >
                        {tc.title}
                      </span>
                    </button>

                    <div class="flex shrink-0 items-center gap-1.5">
                      {#if linkedBugFile}
                        {@const rowBugs = findBugsForCase(linkedBugs, tc.id)}
                        {#if rowBugs.length > 0}
                          {@const openRowBugs = rowBugs.filter((b) => !b.done).length}
                          <button
                            type="button"
                            onclick={(e) => {
                              e.stopPropagation();
                              onOpenLinkedBug?.(tc.id);
                            }}
                            title="{openRowBugs > 0
                              ? `${openRowBugs} open`
                              : `All ${rowBugs.length} closed`} linked bug{rowBugs.length === 1
                              ? ''
                              : 's'} in {linkedBugFile}"
                            aria-label="{rowBugs.length} linked bug{rowBugs.length === 1
                              ? ''
                              : 's'}"
                            class="inline-flex h-5 items-center gap-1 rounded border px-1.5 font-mono text-[10px] transition-colors {openRowBugs >
                            0
                              ? 'border-danger/40 bg-danger/10 text-danger hover:bg-danger/20'
                              : 'border-h2/35 bg-h2/10 text-h2 hover:bg-h2/20'}"
                          >
                            <span
                              class="h-1.5 w-1.5 rounded-full {openRowBugs > 0
                                ? 'bg-danger'
                                : 'bg-h2'}"
                            ></span>
                            {openRowBugs}/{rowBugs.length}
                          </button>
                        {/if}
                      {/if}
                      {#if isCaseRunStale(tc, runMap[tc.id])}
                        <span
                          class="rounded border border-h3/40 bg-h3/10 px-1.5 py-0.5 text-[10px] font-medium text-h3"
                          title="Case was modified after this result was recorded — re-run to verify"
                        >
                          Modified
                        </span>
                      {/if}
                      {#if st !== "untested"}
                        <span
                          class="hidden rounded border px-1.5 py-0.5 text-[10px] font-medium sm:inline {runStatusPillClass(
                            st,
                          )}"
                        >
                          {runStatusLabel(st)}
                        </span>
                        <button
                          type="button"
                          onclick={() => resetCaseById(tc.id)}
                          class="flex h-6 w-6 items-center justify-center rounded border border-border bg-bg/60 text-subtle hover:bg-hover hover:text-text"
                          title="Reset #{tc.id} to untested"
                          aria-label="Reset case #{tc.id}"
                        >
                          <svg
                            class="h-3 w-3"
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            stroke-width="1.8"
                            stroke-linecap="round"
                            stroke-linejoin="round"
                            aria-hidden="true"
                          >
                            <path d="M3 12a9 9 0 1 0 3-6.7L3 8" />
                            <path d="M3 3v5h5" />
                          </svg>
                        </button>
                      {/if}
                      <span
                        class="hidden rounded px-1.5 py-0.5 text-[10px] capitalize sm:inline {priorityBadgeClass(
                          tc.priority,
                        )}"
                      >
                        {tc.priority}
                      </span>
                      <span
                        class="hidden rounded px-1.5 py-0.5 text-[10px] capitalize md:inline {severityBadgeClass(
                          tc.severity,
                        )}"
                      >
                        {tc.severity}
                      </span>
                      <span class="font-mono text-[10.5px] text-subtle tabular-nums">
                        {steps.length}
                        {steps.length === 1 ? "step" : "steps"}
                      </span>
                      <button
                        type="button"
                        onclick={() => onOpenRunner(tc.id)}
                        class="inline-flex h-6 items-center gap-1 rounded border px-2 text-[11px] transition-colors {isActiveInRunner
                          ? 'border-accent bg-accent text-bg'
                          : 'border-border bg-surface text-text hover:bg-hover'}"
                        title="Run #{tc.id}"
                        aria-label="Run case #{tc.id} {tc.title}"
                      >
                        <svg
                          class="h-2.5 w-2.5"
                          viewBox="0 0 24 24"
                          fill="currentColor"
                          aria-hidden="true"
                        >
                          <path d="M8 5v14l11-7z" />
                        </svg>
                        Run
                      </button>
                    </div>
                  </div>

                  {#if linkedBugFile}
                    {@const inlineBugs = findBugsForCase(linkedBugs, tc.id)}
                    {#if inlineBugs.length > 0}
                      <ul class="space-y-1 border-t border-border/50 bg-bg/35 py-2 pr-3 pl-9">
                        {#each inlineBugs as bug (bug.id)}
                          {@const ref = extractCaseRef(bug.title)}
                          {@const displayTitle = stripCaseRef(bug.title) || bug.title}
                          <li>
                            <button
                              type="button"
                              disabled={!onOpenLinkedBug}
                              onclick={() => onOpenLinkedBug?.(tc.id)}
                              title="Open in {linkedBugFile}"
                              class="flex w-full items-center gap-2 rounded border border-border/60 bg-surface/50 px-2 py-1 text-left text-[11.5px] transition-colors enabled:hover:border-accent/40 enabled:hover:bg-hover disabled:cursor-default"
                            >
                              <span
                                class="h-1.5 w-1.5 shrink-0 rounded-full {bug.done
                                  ? 'bg-h2'
                                  : 'bg-danger'}"
                                aria-label={bug.done ? "Closed" : "Open"}
                              ></span>
                              {#if ref?.stepPos !== undefined}
                                <span
                                  class="shrink-0 rounded border border-border bg-bg px-1 py-0.5 font-mono text-[9.5px] text-muted"
                                >
                                  S{ref.stepPos}
                                </span>
                              {/if}
                              <span
                                dir="auto"
                                class="min-w-0 flex-1 truncate {bug.done
                                  ? 'text-subtle line-through'
                                  : 'text-text'}"
                              >
                                {displayTitle}
                              </span>
                              <span class="shrink-0 font-mono text-[10px] text-subtle uppercase">
                                {bug.priority}
                              </span>
                            </button>
                          </li>
                        {/each}
                      </ul>
                    {/if}
                  {/if}

                  <!-- Expanded Inline Steps Preview -->
                  {#if isExpanded}
                    <div class="space-y-2.5 border-t border-border/60 bg-bg/50 px-9 py-3">
                      {#if tc.preconditions}
                        <div
                          class="rounded border border-l-2 border-border/70 border-l-accent/60 bg-bg/60 px-2.5 py-1.5"
                        >
                          <div
                            class="mb-0.5 text-[10px] font-semibold tracking-wide text-muted uppercase"
                          >
                            Preconditions
                          </div>
                          <p
                            dir="auto"
                            class="text-[12px] leading-relaxed whitespace-pre-wrap text-text"
                          >
                            {tc.preconditions}
                          </p>
                        </div>
                      {/if}

                      {#if tc.description}
                        <p
                          dir="auto"
                          class="text-[12px] leading-relaxed whitespace-pre-wrap text-muted"
                        >
                          {tc.description}
                        </p>
                      {/if}

                      {#if steps.length === 0}
                        <p class="text-[11.5px] text-subtle italic">No steps defined.</p>
                      {:else}
                        <ol class="space-y-2">
                          {#each steps as step, sIdx (sIdx)}
                            <li class="flex gap-2.5">
                              <span
                                class="flex h-5 w-5 shrink-0 items-center justify-center rounded bg-surface font-mono text-[10.5px] font-medium text-muted tabular-nums"
                              >
                                {step.position ?? sIdx + 1}
                              </span>
                              <div class="min-w-0 flex-1 space-y-1">
                                <p
                                  dir="auto"
                                  class="text-[12.5px] leading-relaxed whitespace-pre-wrap text-text"
                                >
                                  {step.action || "—"}
                                </p>
                                {#if step.data}
                                  <div
                                    class="rounded bg-surface/60 px-2 py-0.5 font-mono text-[11px] whitespace-pre-wrap text-code"
                                  >
                                    {step.data}
                                  </div>
                                {/if}
                                {#if step.expected_result}
                                  <div
                                    class="border-l-2 border-border pl-2 text-[12px] leading-relaxed"
                                  >
                                    <span
                                      class="text-[10px] font-semibold tracking-wide text-subtle uppercase"
                                    >
                                      Expected
                                    </span>
                                    <p dir="auto" class="whitespace-pre-wrap text-muted">
                                      {step.expected_result}
                                    </p>
                                  </div>
                                {/if}
                              </div>
                            </li>
                          {/each}
                        </ol>
                      {/if}

                      {#if tc.postconditions}
                        <div
                          class="rounded border border-l-2 border-border/70 border-l-h2/60 bg-bg/60 px-2.5 py-1.5"
                        >
                          <div
                            class="mb-0.5 text-[10px] font-semibold tracking-wide text-muted uppercase"
                          >
                            Postconditions
                          </div>
                          <p
                            dir="auto"
                            class="text-[12px] leading-relaxed whitespace-pre-wrap text-muted"
                          >
                            {tc.postconditions}
                          </p>
                        </div>
                      {/if}

                      <div class="flex items-center gap-2 pt-1">
                        <button
                          type="button"
                          onclick={() => onOpenRunner(tc.id)}
                          class="inline-flex h-6 items-center gap-1 rounded bg-accent px-2.5 text-[11px] font-medium text-bg hover:opacity-90"
                        >
                          <svg
                            class="h-2.5 w-2.5"
                            viewBox="0 0 24 24"
                            fill="currentColor"
                            aria-hidden="true"
                          >
                            <path d="M8 5v14l11-7z" />
                          </svg>
                          Run this case
                        </button>
                        <button
                          type="button"
                          onclick={() => onEditCase(tc.id)}
                          class="h-6 rounded border border-border bg-surface px-2 text-[11px] text-muted hover:bg-hover hover:text-text"
                        >
                          Edit
                        </button>
                      </div>
                    </div>
                  {/if}
                </div>
              {/each}
            </div>
          </section>
        {/each}
      {/if}
    </div>
  </div>

  <!-- Right: Qase-style Runner Wizard Panel (resizable) -->
  {#if runnerFlatCase}
    <button
      type="button"
      aria-label="Resize runner panel"
      onmousedown={startRunnerResize}
      onkeydown={(e) => {
        if (e.key === "ArrowLeft") {
          e.preventDefault();
          e.stopPropagation();
          uiStore.setRunnerWidth(uiStore.runnerWidth + 24);
        } else if (e.key === "ArrowRight") {
          e.preventDefault();
          e.stopPropagation();
          uiStore.setRunnerWidth(uiStore.runnerWidth - 24);
        }
      }}
      class="hidden w-1 shrink-0 cursor-col-resize bg-transparent p-0 transition-colors hover:bg-accent/50 lg:block {resizingRunner
        ? 'bg-accent'
        : ''}"
    ></button>
    <div
      class="w-full shrink-0 lg:w-[var(--runner-w)] lg:max-w-[75%] lg:min-w-[320px]"
      style="--runner-w: {uiStore.runnerWidth}px"
    >
      <QaseRunnerPanel
        flatCase={runnerFlatCase}
        totalCount={navList.length}
        runState={activeRunState}
        history={activeCaseHistory}
        {autoAdvance}
        hasNextUntested={nextUntestedCase !== null}
        {linkedBugFile}
        {linkedBugs}
        onSetCaseStatus={setCaseStatus}
        onSetStepStatus={setStepStatus}
        onSetStepNote={setStepNote}
        onSetStepAttachments={setStepAttachments}
        onAppendStepAttachments={appendStepAttachments}
        onSetNote={setNote}
        onSetAttachments={setAttachments}
        onAppendAttachments={appendAttachments}
        {onLogBug}
        onResetCase={resetActiveCase}
        {onOpenLinkedBug}
        onToggleAutoAdvance={() => (autoAdvance = !autoAdvance)}
        onPrev={goPrev}
        onNext={goNext}
        onNextUntested={goNextUntested}
        {onEditCase}
        onClose={onCloseRunner}
      />
    </div>
  {/if}
</div>
