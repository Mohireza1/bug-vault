<script lang="ts">
  import { tick } from "svelte";
  import {
    computeCaseHash,
    deriveCaseStatusFromSteps,
    getCaseHistory,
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
  import { extractCaseRef, stripCaseRef } from "../editor/caseLinks";
  import { uiStore } from "../state/ui.svelte";
  import { getCaseHistoryAcrossRuns, type TestRun } from "../editor/runs";
  import type { NewRunMode } from "./NewRunModal.svelte";
  import QaseRunnerPanel from "./QaseRunnerPanel.svelte";

  interface Props {
    flatCases: QaseFlatCase[];
    totalCasesCount?: number;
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
    onOpenNewRun?: (initialMode?: NewRunMode) => void;
    onRenameRun?: (runId: string, name: string) => void;
    onCloneRun?: (runId: string) => void;
    onClearRun?: () => void;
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
    totalCasesCount,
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
    onRenameRun,
    onCloneRun,
    onClearRun,
    onDeleteRun,
    onRerunFailed,
    onSetStatusFilter,
    onEditCase,
    onCasePassed,
    onOpenLinkedBug,
    onLogBug,
  }: Props = $props();

  let confirmingDeleteRun = $state(false);
  let confirmingClearRun = $state(false);
  let confirmingResetModified = $state(false);
  let runMenuOpen = $state(false);
  let renamingRunId = $state<string | null>(null);
  let renameDraft = $state("");
  let renameInputEl = $state<HTMLInputElement | null>(null);
  const fullCaseTotal = $derived(totalCasesCount ?? flatCases.length);
  const activeRun = $derived(activeRunId ? (runs.find((r) => r.id === activeRunId) ?? null) : null);
  const pushedExternalRefs = $derived(
    Object.entries(activeRun?.externalRefs ?? {}).filter(([, ref]) => Boolean(ref?.pushedAt)),
  );
  const isScopedRun = $derived(
    Boolean(activeRun?.scopeCaseIds && activeRun.scopeCaseIds.length > 0),
  );

  function startRenameRun(run: TestRun): void {
    renamingRunId = run.id;
    renameDraft = run.name;
    confirmingDeleteRun = false;
    confirmingClearRun = false;
    void tick().then(() => {
      renameInputEl?.focus();
      renameInputEl?.select();
    });
  }

  function handleMenuKeydown(e: KeyboardEvent): void {
    if (!runMenuOpen || e.key !== "Escape") return;
    e.preventDefault();
    e.stopPropagation();
    if (renamingRunId) {
      renamingRunId = null;
      return;
    }
    runMenuOpen = false;
    confirmingDeleteRun = false;
    confirmingClearRun = false;
  }

  function commitRenameRun(): void {
    if (!renamingRunId || !onRenameRun) {
      renamingRunId = null;
      return;
    }
    const trimmed = renameDraft.trim();
    if (trimmed) onRenameRun(renamingRunId, trimmed);
    renamingRunId = null;
  }

  let expandedPreview = $state<Record<number, boolean>>({});
  let autoAdvance = $state(true);
  let resizingRunner = $state(false);
  let containerEl = $state<HTMLDivElement | null>(null);
  let caseListEl = $state<HTMLDivElement | null>(null);

  function scrollCaseRowIntoList(caseId: number): void {
    const list = caseListEl;
    if (!list) return;
    const row = list.querySelector<HTMLElement>(`[data-runner-case-id="${caseId}"]`);
    if (!row) return;
    const scale = uiStore.scale || 1;
    const listRect = list.getBoundingClientRect();
    const rowRect = row.getBoundingClientRect();
    const margin = 12;
    if (rowRect.top < listRect.top + margin) {
      list.scrollTop -= (listRect.top + margin - rowRect.top) / scale;
    } else if (rowRect.bottom > listRect.bottom - margin) {
      list.scrollTop += (rowRect.bottom - (listRect.bottom - margin)) / scale;
    }
  }

  let lastScrolledCaseId: number | null = null;
  $effect(() => {
    const id = runnerCaseId;
    if (id === null) {
      lastScrolledCaseId = null;
      return;
    }
    if (!caseListEl || id === lastScrolledCaseId) return;
    lastScrolledCaseId = id;
    queueMicrotask(() => scrollCaseRowIntoList(id));
  });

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
    const maxW = Math.floor((rect.width / scale) * 0.75);
    const width = Math.min((rect.right - e.clientX) / scale, maxW);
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
  const caseHashById = $derived.by(() => {
    const out: Record<number, string> = Object.create(null);
    for (const item of flatCases) {
      out[item.tc.id] = computeCaseHash(item.tc);
    }
    return out;
  });
  const staleCaseIds = $derived.by(() => {
    const out: Record<number, boolean> = Object.create(null);
    for (const item of flatCases) {
      const id = item.tc.id;
      const st = runMap[id];
      if (st && st.status !== "untested" && st.caseHash && st.caseHash !== caseHashById[id]) {
        out[id] = true;
      }
    }
    return out;
  });
  const modifiedCaseIds = $derived(
    scopeCases.filter((c) => staleCaseIds[c.tc.id]).map((c) => c.tc.id),
  );
  const modifiedCount = $derived(modifiedCaseIds.length);

  interface IndexedBugRow {
    bugs: { bug: BugEntry; stepPos?: number; displayTitle: string }[];
    openCount: number;
  }
  const bugsByCaseId = $derived.by(() => {
    const map: Record<number, IndexedBugRow> = Object.create(null);
    for (const bug of linkedBugs) {
      const ref = extractCaseRef(bug.title);
      if (!ref) continue;
      let entry = map[ref.caseId];
      if (!entry) {
        entry = { bugs: [], openCount: 0 };
        map[ref.caseId] = entry;
      }
      entry.bugs.push({
        bug,
        stepPos: ref.stepPos,
        displayTitle: stripCaseRef(bug.title) || bug.title,
      });
      if (!bug.done) entry.openCount++;
    }
    return map;
  });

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

  // Always navigate in the exact visual order rendered in groupedSuites.
  const navList = $derived(groupedSuites.flatMap((g) => g.items));

  const activeFlatCase = $derived(
    runnerCaseId !== null
      ? (navList.find((c) => c.tc.id === runnerCaseId) ??
          scopeCases.find((c) => c.tc.id === runnerCaseId) ??
          null)
      : null,
  );

  // Only auto-jump or close the runner if the open case leaves the run scope
  // (e.g. deleted or switched to a narrower run). Keep it pinned if it merely
  // drops out of a statusFilter like "untested" after the user marks its status.
  $effect(() => {
    if (runnerCaseId === null) return;
    if (scopeCases.length === 0) {
      onCloseRunner();
      return;
    }
    if (!scopeCases.some((c) => c.tc.id === runnerCaseId)) {
      if (navList.length > 0) {
        onOpenRunner(navList[0]!.tc.id);
      } else {
        onCloseRunner();
      }
    }
  });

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

  function findNextUntested(map: QaseRunMap, excludeId: number | null): QaseFlatCase | null {
    if (navList.length === 0) return null;
    let startIdx = 0;
    if (activeNavIndex >= 0) {
      startIdx = (activeNavIndex + 1) % navList.length;
    } else if (activeFlatCase) {
      const afterIdx = navList.findIndex((c) => c.index > activeFlatCase.index);
      startIdx = afterIdx >= 0 ? afterIdx : 0;
    }
    for (let offset = 0; offset < navList.length; offset++) {
      const candidate = navList[(startIdx + offset) % navList.length]!;
      const st = map[candidate.tc.id]?.status ?? "untested";
      if (st === "untested" && candidate.tc.id !== excludeId) return candidate;
    }
    return null;
  }

  const nextUntestedCase = $derived(findNextUntested(runMap, runnerCaseId));

  function togglePreview(id: number): void {
    expandedPreview[id] = !expandedPreview[id];
  }

  function startRun(): void {
    if (activeFlatCase) return;
    const first = nextUntestedCase ?? navList[0];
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
      let target = findNextUntested(nextRunMap, id);
      if (!target) {
        if (activeNavIndex >= 0 && activeNavIndex < navList.length - 1) {
          target = navList[activeNavIndex + 1] ?? null;
        } else if (activeFlatCase) {
          target = navList.find((c) => c.index > activeFlatCase.index && c.tc.id !== id) ?? null;
        }
      }
      if (target) onOpenRunner(target.tc.id);
    }
  }

  function setStepStatus(stepIndex: number, status: Exclude<QaseStepStatus, "untested">): void {
    if (!activeFlatCase) return;
    const id = activeFlatCase.tc.id;
    const stepCount = (activeFlatCase.tc.steps ?? []).length;
    const nextState = ensureCaseState(id);
    const prevStatus = nextState.status;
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
    if (derived === "passed" && prevStatus !== "passed") {
      onCasePassed?.(id);
    }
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
    if (activeNavIndex > 0) {
      const prev = navList[activeNavIndex - 1];
      if (prev) onOpenRunner(prev.tc.id);
      return;
    }
    if (activeNavIndex === -1 && activeFlatCase) {
      for (let i = navList.length - 1; i >= 0; i--) {
        if (navList[i]!.index < activeFlatCase.index) {
          onOpenRunner(navList[i]!.tc.id);
          return;
        }
      }
    }
  }

  function goNext(): void {
    if (activeNavIndex >= 0 && activeNavIndex < navList.length - 1) {
      const next = navList[activeNavIndex + 1];
      if (next) onOpenRunner(next.tc.id);
      return;
    }
    if (activeNavIndex === -1 && activeFlatCase) {
      const next = navList.find((c) => c.index > activeFlatCase.index);
      if (next) onOpenRunner(next.tc.id);
    }
  }

  function goNextUntested(): void {
    if (nextUntestedCase) onOpenRunner(nextUntestedCase.tc.id);
  }
</script>

<svelte:window
  onkeydown={handleMenuKeydown}
  onmousemove={handleRunnerMouseMove}
  onmouseup={stopRunnerResize}
  onblur={stopRunnerResize}
/>

<div
  bind:this={containerEl}
  class="@container flex min-h-0 flex-1 overflow-hidden {resizingRunner ? 'cursor-col-resize' : ''}"
>
  <!-- Left: Collapsed Cases Preview Page -->
  <div
    class="flex min-h-0 min-w-0 flex-1 flex-col {activeFlatCase ? 'hidden @[760px]:flex' : 'flex'}"
  >
    <!-- Run Progress Summary Bar -->
    <div
      class="flex shrink-0 flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b border-border/80 bg-bg/90 px-5 py-2.5"
    >
      <div class="flex min-w-[260px] flex-1 flex-wrap items-center gap-x-3 gap-y-1.5">
        <div class="h-1.5 w-28 shrink-0 overflow-hidden rounded-full bg-surface">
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
        <span class="shrink-0 font-mono text-[11px] whitespace-nowrap text-muted tabular-nums">
          {summary.executed}/{summary.total} run
        </span>
        <div class="flex flex-wrap items-center gap-1.5 text-[10.5px] tabular-nums">
          {#if summary.passed > 0}
            <button
              type="button"
              onclick={() => toggleStatusPill("passed")}
              class="rounded px-1.5 py-0.5 whitespace-nowrap text-h2 transition-colors hover:bg-h2/10 {statusFilter ===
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
              class="rounded px-1.5 py-0.5 whitespace-nowrap text-danger transition-colors hover:bg-danger/10 {statusFilter ===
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
              class="rounded px-1.5 py-0.5 whitespace-nowrap text-h3 transition-colors hover:bg-h3/10 {statusFilter ===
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
              class="rounded px-1.5 py-0.5 whitespace-nowrap text-subtle transition-colors hover:bg-hover {statusFilter ===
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
              class="rounded px-1.5 py-0.5 whitespace-nowrap text-italic transition-colors hover:bg-italic/10 {statusFilter ===
              'invalid'
                ? 'bg-italic/15 ring-1 ring-italic/40'
                : ''}"
            >
              {summary.invalid} invalid
            </button>
          {/if}
          {#if summary.total - summary.executed > 0}
            <button
              type="button"
              onclick={() => toggleStatusPill("untested")}
              class="rounded px-1.5 py-0.5 whitespace-nowrap text-subtle transition-colors hover:bg-hover hover:text-text {statusFilter ===
              'untested'
                ? 'bg-surface ring-1 ring-border'
                : ''}"
            >
              {summary.total - summary.executed} untested
            </button>
          {/if}
          {#if modifiedCount > 0}
            {#if confirmingResetModified}
              <span
                class="inline-flex items-center gap-1 rounded border border-h3/50 bg-h3/15 px-1.5 py-0.5 whitespace-nowrap text-h3"
              >
                Reset {modifiedCount}?
                <button
                  type="button"
                  onclick={() => {
                    confirmingResetModified = false;
                    resetModifiedCases();
                  }}
                  class="py-0.2 rounded bg-h3 px-1.5 font-medium text-bg hover:opacity-90"
                >
                  Yes
                </button>
                <button
                  type="button"
                  onclick={() => (confirmingResetModified = false)}
                  class="rounded px-1 text-subtle hover:text-text"
                >
                  No
                </button>
              </span>
            {:else}
              <button
                type="button"
                onclick={() => (confirmingResetModified = true)}
                title="Reset {modifiedCount} modified case{modifiedCount === 1
                  ? ''
                  : 's'} back to untested"
                class="inline-flex items-center gap-1 rounded border border-h3/40 bg-h3/10 px-1.5 py-0.5 whitespace-nowrap text-h3 transition-colors hover:bg-h3/20"
              >
                <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-h3" aria-hidden="true"></span>
                {modifiedCount} modified · Reset
              </button>
            {/if}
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
        {#if runs.length > 0 && onSelectRun && activeRun}
          <div class="relative flex items-center gap-1.5">
            {#if isScopedRun}
              <span
                class="rounded border border-accent/35 bg-accent/10 px-1.5 py-0.5 text-[10px] font-medium text-accent tabular-nums"
                title="Scoped run: showing {summary.total} of {fullCaseTotal} cases"
              >
                {summary.total}/{fullCaseTotal}
              </span>
            {/if}

            <button
              type="button"
              onclick={() => {
                runMenuOpen = !runMenuOpen;
                confirmingDeleteRun = false;
                confirmingClearRun = false;
                renamingRunId = null;
              }}
              aria-haspopup="menu"
              aria-expanded={runMenuOpen}
              class="inline-flex h-6 max-w-[200px] items-center gap-1.5 rounded border border-border bg-surface px-2 text-[11px] font-medium text-text hover:bg-hover focus:border-accent focus:outline-none"
            >
              <span class="truncate">{activeRun.name}</span>
              {#each pushedExternalRefs as [provider, ref] (provider)}
                <span
                  class="shrink-0 rounded bg-h2/15 px-1 text-[9.5px] font-medium text-h2"
                  title={ref?.runId
                    ? `Pushed to ${provider} run #${ref.runId}`
                    : `Pushed to ${provider}`}
                >
                  Pushed
                </span>
              {/each}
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
                <path d="m6 9 6 6 6-6" />
              </svg>
            </button>

            {#if runMenuOpen}
              <div
                role="presentation"
                class="fixed inset-0 z-30"
                onclick={() => {
                  runMenuOpen = false;
                  renamingRunId = null;
                  confirmingDeleteRun = false;
                  confirmingClearRun = false;
                }}
              ></div>
              <div
                class="absolute top-full right-0 z-40 mt-1 w-64 rounded-lg border border-border bg-sidebar p-1.5 shadow-2xl"
                role="menu"
                aria-label="Test runs"
              >
                <div class="max-h-56 space-y-0.5 overflow-y-auto">
                  {#each runs as r (r.id)}
                    {@const rDone = Object.values(r.results).filter(
                      (x) => x.status !== "untested",
                    ).length}
                    {@const rTotal =
                      r.scopeCaseIds && r.scopeCaseIds.length > 0
                        ? r.scopeCaseIds.length
                        : fullCaseTotal}
                    {@const isCur = r.id === activeRunId}
                    {#if renamingRunId === r.id}
                      <form
                        onsubmit={(e) => {
                          e.preventDefault();
                          commitRenameRun();
                        }}
                        class="flex items-center gap-1 px-1.5 py-1"
                      >
                        <input
                          bind:this={renameInputEl}
                          bind:value={renameDraft}
                          dir="auto"
                          aria-label="Run name"
                          class="h-6 min-w-0 flex-1 rounded border border-accent bg-bg px-1.5 text-[11.5px] text-text focus:outline-none"
                          onkeydown={(e) => {
                            if (e.key === "Escape") {
                              e.stopPropagation();
                              renamingRunId = null;
                            }
                          }}
                        />
                        <button
                          type="submit"
                          class="h-6 shrink-0 rounded bg-accent px-1.5 text-[10.5px] font-medium text-bg"
                        >
                          Save
                        </button>
                      </form>
                    {:else}
                      <button
                        type="button"
                        role="menuitem"
                        onclick={() => {
                          onSelectRun(r.id);
                          runMenuOpen = false;
                          confirmingDeleteRun = false;
                          confirmingClearRun = false;
                        }}
                        class="flex w-full items-center justify-between gap-2 rounded px-2 py-1.5 text-left text-[11.5px] transition-colors {isCur
                          ? 'bg-accent/15 font-medium text-text'
                          : 'text-muted hover:bg-hover hover:text-text'}"
                      >
                        <span class="min-w-0 flex-1 truncate">{r.name}</span>
                        <span class="shrink-0 font-mono text-[10px] text-subtle tabular-nums">
                          {rDone}/{rTotal}
                        </span>
                      </button>
                    {/if}
                  {/each}
                </div>

                <div class="my-1 border-t border-border/70"></div>

                <div class="space-y-0.5 text-[11.5px]">
                  {#if onRenameRun}
                    <button
                      type="button"
                      onclick={() => startRenameRun(activeRun)}
                      class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-muted hover:bg-hover hover:text-text"
                    >
                      Rename “{activeRun.name}”
                    </button>
                  {/if}
                  {#if onCloneRun}
                    <button
                      type="button"
                      onclick={() => {
                        onCloneRun(activeRun.id);
                        runMenuOpen = false;
                      }}
                      class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-muted hover:bg-hover hover:text-text"
                    >
                      Duplicate run
                    </button>
                  {/if}
                  {#if onClearRun && summary.executed > 0}
                    {#if confirmingClearRun}
                      <div
                        class="flex items-center justify-between gap-2 rounded bg-h3/10 px-2 py-1"
                      >
                        <span class="text-[11px] text-h3">Clear all results?</span>
                        <div class="flex items-center gap-1">
                          <button
                            type="button"
                            onclick={() => {
                              confirmingClearRun = false;
                              runMenuOpen = false;
                              onClearRun();
                            }}
                            class="rounded bg-h3 px-1.5 py-0.5 text-[10.5px] font-medium text-bg"
                          >
                            Clear
                          </button>
                          <button
                            type="button"
                            onclick={() => (confirmingClearRun = false)}
                            class="rounded px-1 py-0.5 text-[10.5px] text-subtle hover:text-text"
                          >
                            No
                          </button>
                        </div>
                      </div>
                    {:else}
                      <button
                        type="button"
                        onclick={() => (confirmingClearRun = true)}
                        class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-muted hover:bg-h3/15 hover:text-h3"
                      >
                        Clear results
                      </button>
                    {/if}
                  {/if}
                  {#if onDeleteRun}
                    {#if confirmingDeleteRun}
                      <div
                        class="flex items-center justify-between gap-2 rounded bg-danger/10 px-2 py-1"
                      >
                        <span class="text-[11px] text-danger">Delete this run?</span>
                        <div class="flex items-center gap-1">
                          <button
                            type="button"
                            onclick={() => {
                              confirmingDeleteRun = false;
                              runMenuOpen = false;
                              onDeleteRun(activeRun.id);
                            }}
                            class="rounded bg-danger px-1.5 py-0.5 text-[10.5px] font-medium text-bg"
                          >
                            Delete
                          </button>
                          <button
                            type="button"
                            onclick={() => (confirmingDeleteRun = false)}
                            class="rounded px-1 py-0.5 text-[10.5px] text-subtle hover:text-text"
                          >
                            No
                          </button>
                        </div>
                      </div>
                    {:else}
                      <button
                        type="button"
                        onclick={() => (confirmingDeleteRun = true)}
                        class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-danger/90 hover:bg-danger/15 hover:text-danger"
                      >
                        Delete run
                      </button>
                    {/if}
                  {/if}
                </div>
              </div>
            {/if}
          </div>
        {:else if runs.length === 0 && onOpenNewRun}
          <span class="text-[11px] text-subtle">No active run</span>
        {/if}

        {#if onOpenNewRun}
          {#if retestableCount > 0 && activeRun}
            <button
              type="button"
              onclick={() => {
                runMenuOpen = false;
                onOpenNewRun("retest");
              }}
              title="Create a scoped retest run for failed, blocked, and invalid cases"
              class="h-6 rounded border border-danger/40 bg-danger/10 px-2 text-[11px] font-medium text-danger hover:bg-danger/20"
            >
              Retest ({retestableCount})
            </button>
          {/if}
          <button
            type="button"
            onclick={() => {
              runMenuOpen = false;
              onOpenNewRun("empty");
            }}
            title="Create a new isolated test run"
            class="inline-flex h-6 items-center gap-1 rounded border border-border bg-surface px-2 text-[11px] font-medium text-text hover:bg-hover"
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
              <path d="M12 5v14M5 12h14" />
            </svg>
            New run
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
          disabled={visibleCases.length === 0 || activeFlatCase !== null}
          title={activeFlatCase !== null ? "Runner panel is already open" : undefined}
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
    <div bind:this={caseListEl} class="min-h-0 flex-1 space-y-5 overflow-y-auto px-5 py-4">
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
                {@const rowBugData = linkedBugFile ? bugsByCaseId[tc.id] : undefined}
                <div
                  data-runner-case-id={tc.id}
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
                      {#if rowBugData && rowBugData.bugs.length > 0}
                        <button
                          type="button"
                          onclick={(e) => {
                            e.stopPropagation();
                            onOpenLinkedBug?.(tc.id);
                          }}
                          title="{rowBugData.openCount > 0
                            ? `${rowBugData.openCount} open`
                            : `All ${rowBugData.bugs.length} closed`} linked bug{rowBugData.bugs
                            .length === 1
                            ? ''
                            : 's'} in {linkedBugFile}"
                          aria-label="{rowBugData.bugs.length} linked bug{rowBugData.bugs.length ===
                          1
                            ? ''
                            : 's'}"
                          class="inline-flex h-5 items-center gap-1 rounded border px-1.5 font-mono text-[10px] transition-colors {rowBugData.openCount >
                          0
                            ? 'border-danger/40 bg-danger/10 text-danger hover:bg-danger/20'
                            : 'border-h2/35 bg-h2/10 text-h2 hover:bg-h2/20'}"
                        >
                          <span
                            class="h-1.5 w-1.5 rounded-full {rowBugData.openCount > 0
                              ? 'bg-danger'
                              : 'bg-h2'}"
                          ></span>
                          {rowBugData.openCount}/{rowBugData.bugs.length}
                        </button>
                      {/if}
                      {#if staleCaseIds[tc.id]}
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

                  {#if rowBugData && rowBugData.bugs.length > 0}
                    <ul class="space-y-1 border-t border-border/50 bg-bg/35 py-2 pr-3 pl-9">
                      {#each rowBugData.bugs as entry (entry.bug.id)}
                        {@const bug = entry.bug}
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
                            {#if entry.stepPos !== undefined}
                              <span
                                class="shrink-0 rounded border border-border bg-bg px-1 py-0.5 font-mono text-[9.5px] text-muted"
                              >
                                S{entry.stepPos}
                              </span>
                            {/if}
                            <span
                              dir="auto"
                              class="min-w-0 flex-1 truncate {bug.done
                                ? 'text-subtle line-through'
                                : 'text-text'}"
                            >
                              {entry.displayTitle}
                            </span>
                            <span class="shrink-0 font-mono text-[10px] text-subtle uppercase">
                              {bug.priority}
                            </span>
                          </button>
                        </li>
                      {/each}
                    </ul>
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
      class="hidden w-1 shrink-0 cursor-col-resize bg-transparent p-0 transition-colors hover:bg-accent/50 @[760px]:block {resizingRunner
        ? 'bg-accent'
        : ''}"
    ></button>
    <div
      class="w-full shrink-0 @[760px]:w-[var(--runner-w)] @[760px]:max-w-[75%] @[760px]:min-w-[min(320px,100%)]"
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
