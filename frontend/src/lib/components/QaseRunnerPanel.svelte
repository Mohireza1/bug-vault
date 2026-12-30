<script lang="ts">
  import { onDestroy, tick } from "svelte";
  import type { BugEntry } from "../editor/bugs";
  import { extractCaseRef, findBugsForCase, stripCaseRef } from "../editor/caseLinks";
  import {
    QASE_RUN_STATUSES,
    QASE_STEP_STATUSES,
    isCaseRunStale,
    runStatusLabel,
    runStatusPillClass,
    runStatusSolidClass,
    type QaseCaseHistoryEntry,
    type QaseCaseRunState,
    type QaseFlatCase,
    type QaseRunResult,
    type QaseStepStatus,
  } from "../editor/qase";
  import { editorStore } from "../state/editor.svelte";
  import { formatComboShort, keybindingsStore } from "../state/keybindings.svelte";
  import AttachmentChips from "./AttachmentChips.svelte";

  interface Props {
    flatCase: QaseFlatCase;
    totalCount: number;
    runState: QaseCaseRunState;
    history?: QaseCaseHistoryEntry[];
    autoAdvance: boolean;
    hasNextUntested: boolean;
    linkedBugFile?: string;
    linkedBugs?: BugEntry[];
    onSetCaseStatus: (status: QaseRunResult, advance?: boolean) => void;
    onSetStepStatus: (stepIndex: number, status: Exclude<QaseStepStatus, "untested">) => void;
    onSetStepNote: (stepIndex: number, note: string) => void;
    onSetStepAttachments: (stepIndex: number, attachments: string[]) => void;
    onAppendStepAttachments: (stepIndex: number, added: string[]) => void;
    onSetNote: (note: string) => void;
    onSetAttachments: (attachments: string[]) => void;
    onAppendAttachments: (added: string[]) => void;
    onLogBug?: (
      bugKey: string,
      title: string,
      qaseSeverity: string,
      qasePriority: string,
      attachments?: string[],
    ) => Promise<{ ok: boolean; error?: string }>;
    onResetCase: () => void;
    onOpenLinkedBug?: (caseId: number) => void;
    onToggleAutoAdvance: () => void;
    onPrev: () => void;
    onNext: () => void;
    onNextUntested: () => void;
    onEditCase: (caseId: number) => void;
    onClose: () => void;
  }

  let {
    flatCase,
    totalCount,
    runState,
    history = [],
    autoAdvance,
    hasNextUntested,
    linkedBugFile = "",
    linkedBugs = [],
    onSetCaseStatus,
    onSetStepStatus,
    onSetStepNote,
    onSetStepAttachments,
    onAppendStepAttachments,
    onSetNote,
    onSetAttachments,
    onAppendAttachments,
    onLogBug,
    onResetCase,
    onOpenLinkedBug,
    onToggleAutoAdvance,
    onPrev,
    onNext,
    onNextUntested,
    onEditCase,
    onClose,
  }: Props = $props();

  let copiedRef = $state(false);
  let copyTimer: ReturnType<typeof setTimeout> | null = null;
  let scrollEl = $state<HTMLDivElement | null>(null);
  let logStatus = $state<Record<string, "saving" | "logged" | string>>({});
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const logTimers = new Set<ReturnType<typeof setTimeout>>();

  async function saveImageFiles(files: File[]): Promise<string[]> {
    const saved: string[] = [];
    for (const file of files) {
      if (!file.type.startsWith("image/")) continue;
      const res = await editorStore.savePastedImage(file);
      if (res) saved.push(res.relPath);
    }
    return saved;
  }

  async function handlePasteAttachments(
    e: ClipboardEvent,
    append: (added: string[]) => void,
  ): Promise<void> {
    const files: File[] = [];
    for (const item of Array.from(e.clipboardData?.items ?? [])) {
      if (item.type.startsWith("image/")) {
        const f = item.getAsFile();
        if (f) files.push(f);
      }
    }
    if (files.length === 0) return;
    e.preventDefault();
    const added = await saveImageFiles(files);
    if (added.length > 0) append(added);
  }

  async function handlePickAttachments(e: Event, append: (added: string[]) => void): Promise<void> {
    const input = e.currentTarget as HTMLInputElement;
    const files = Array.from(input.files ?? []);
    input.value = "";
    if (files.length === 0) return;
    const added = await saveImageFiles(files);
    if (added.length > 0) append(added);
  }

  async function submitBug(
    key: string,
    bugKey: string,
    title: string,
    attachments?: string[],
  ): Promise<boolean> {
    if (!onLogBug || !linkedBugFile) return true;
    if (logStatus[key] === "saving") return true;
    const text = title.trim();
    if (!text) return true;
    logStatus[key] = "saving";
    const res = await onLogBug(bugKey, text, tc.severity, tc.priority, attachments);
    if (!res.ok) {
      logStatus[key] = res.error ?? "Failed to log bug";
      return false;
    }
    logStatus[key] = "logged";
    const t = setTimeout(() => {
      logTimers.delete(t);
      if (logStatus[key] === "logged") {
        delete logStatus[key];
      }
    }, 2200);
    logTimers.add(t);
    return true;
  }

  let skipBlurSyncKey: string | null = null;

  async function syncAndAdvance(
    key: string,
    bugKey: string,
    note: string,
    attachments?: string[],
  ): Promise<void> {
    if (linkedBugFile && onLogBug && note.trim()) {
      const ok = await submitBug(key, bugKey, `${bugKey} ${tc.title} — ${note}`, attachments);
      if (!ok) return;
    }
    const active = document.activeElement;
    if (active instanceof HTMLTextAreaElement || active instanceof HTMLInputElement) {
      skipBlurSyncKey = key;
      try {
        active.blur();
      } finally {
        skipBlurSyncKey = null;
      }
    }
    if (canNext) {
      onNext();
    }
  }

  async function startAnotherBug(
    key: string,
    bugKey: string,
    note: string,
    attachments: string[],
    clearDraft: () => void,
    textareaId: string,
  ): Promise<void> {
    if (linkedBugFile && onLogBug && note.trim()) {
      const ok = await submitBug(key, bugKey, `${bugKey} ${tc.title} — ${note}`, attachments);
      if (!ok) return;
    }
    clearDraft();
    queueMicrotask(() => {
      const el = document.getElementById(textareaId);
      if (el instanceof HTMLTextAreaElement) el.focus();
    });
  }

  const tc = $derived(flatCase.tc);
  const caseLinkedBugs = $derived(findBugsForCase(linkedBugs, tc.id));
  const openLinkedBugCount = $derived(caseLinkedBugs.filter((b) => !b.done).length);
  const steps = $derived(tc.steps ?? []);
  const caseKey = $derived(`case-${tc.id}`);
  const caseLogState = $derived(logStatus[caseKey]);
  const caseNote = $derived(runState.note ?? "");
  const caseAttachments = $derived(runState.attachments ?? []);
  const canPrev = $derived(flatCase.index > 0);
  const canNext = $derived(flatCase.index < totalCount - 1);
  const hasCaseProgress = $derived(
    runState.status !== "untested" ||
      !!runState.note?.trim() ||
      (runState.attachments?.length ?? 0) > 0 ||
      Object.values(runState.steps).some((s) => s !== "untested") ||
      Object.values(runState.stepNotes ?? {}).some((n) => n.trim() !== "") ||
      Object.values(runState.stepAttachments ?? {}).some((a) => a.length > 0),
  );

  $effect(() => {
    // Scroll back to top whenever the active case changes.
    void tc.id;
    if (scrollEl) scrollEl.scrollTop = 0;
  });

  onDestroy(() => {
    if (copyTimer) clearTimeout(copyTimer);
    for (const t of logTimers) clearTimeout(t);
    logTimers.clear();
  });

  async function copyCaseRef(): Promise<void> {
    try {
      await navigator.clipboard.writeText(`#${tc.id} ${tc.title}`);
      copiedRef = true;
      if (copyTimer) clearTimeout(copyTimer);
      copyTimer = setTimeout(() => {
        copiedRef = false;
      }, 1400);
    } catch {
      // Clipboard may be unavailable.
    }
  }

  async function focusNoteBox(): Promise<void> {
    const targetId = tc.id;
    if (activeTab !== "execution") {
      activeTab = "execution";
    }
    await tick();
    if (tc.id !== targetId) return;
    const el = document.getElementById(`runner-note-${targetId}`);
    if (el) {
      el.scrollIntoView?.({ block: "nearest" });
      el.focus();
    }
  }

  const AUTO_ADVANCE_COOLDOWN_MS = 250;
  let lastAutoAdvanceAt = 0;

  function inAdvanceCooldown(): boolean {
    return autoAdvance && performance.now() - lastAutoAdvanceAt < AUTO_ADVANCE_COOLDOWN_MS;
  }

  function applyCaseStatus(status: QaseRunResult): void {
    if (inAdvanceCooldown()) return;
    // Never auto-advance on failed/blocked so the user can enter actual behavior,
    // attach screenshots, or log a bug before moving on.
    const shouldAdvance = autoAdvance && status !== "failed" && status !== "blocked";
    if (shouldAdvance) {
      lastAutoAdvanceAt = performance.now();
    }
    onSetCaseStatus(status, shouldAdvance);
    if (status === "failed" || status === "blocked") {
      void focusNoteBox();
    }
  }

  function handleWindowKeydown(e: KeyboardEvent): void {
    if (e.defaultPrevented) return;
    if (document.querySelector('[role="dialog"]')) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest("input, textarea, select, [contenteditable='true']")) {
      return;
    }
    if (e.key === "Escape") {
      e.preventDefault();
      onClose();
      return;
    }
    if (keybindingsStore.matches("runnerFocusNote", e)) {
      e.preventDefault();
      void focusNoteBox();
      return;
    }
    if (keybindingsStore.matches("runnerPrev", e) && canPrev) {
      e.preventDefault();
      onPrev();
      return;
    }
    if (keybindingsStore.matches("runnerNext", e) && canNext) {
      e.preventDefault();
      onNext();
      return;
    }
    if (e.repeat) return;
    if (activeTab === "history") return;
    if (keybindingsStore.matches("runnerPass", e)) {
      e.preventDefault();
      applyCaseStatus("passed");
    } else if (keybindingsStore.matches("runnerFail", e)) {
      e.preventDefault();
      applyCaseStatus("failed");
    } else if (keybindingsStore.matches("runnerBlock", e)) {
      e.preventDefault();
      applyCaseStatus("blocked");
    } else if (keybindingsStore.matches("runnerSkip", e)) {
      e.preventDefault();
      applyCaseStatus("skipped");
    } else if (keybindingsStore.matches("runnerInvalid", e)) {
      e.preventDefault();
      applyCaseStatus("invalid");
    }
  }

  let activeTab = $state<"execution" | "history">("execution");
  const isModifiedSinceRun = $derived(isCaseRunStale(tc, runState));

  function formatTimestamp(iso: string): string {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleString(undefined, {
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  }

  function stepBtnClass(active: boolean, status: Exclude<QaseStepStatus, "untested">): string {
    if (active) return runStatusSolidClass(status);
    return "border-border bg-bg/60 text-muted hover:bg-hover hover:text-text";
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<aside
  class="bv-anim-drawer-right flex h-full min-h-0 flex-col border-l border-border bg-sidebar shadow-xl"
  aria-label="Test case runner"
>
  <!-- Top header (matches Qase right runner drawer) -->
  <div class="shrink-0 border-b border-border px-4 pt-3 pb-2.5">
    <div class="flex items-start justify-between gap-2">
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-baseline gap-2">
          <h3 dir="auto" class="text-[15px] leading-snug font-semibold text-text">
            {tc.title}
          </h3>
          <span class="shrink-0 font-mono text-[11.5px] text-subtle">#{tc.id}</span>
        </div>
        {#if flatCase.suitePath.length > 0}
          <p dir="auto" class="mt-0.5 truncate text-[11.5px] text-subtle">
            {flatCase.suitePath.join(" / ")}
          </p>
        {/if}
      </div>

      <div class="flex shrink-0 items-center gap-0.5">
        <button
          type="button"
          onclick={() => void copyCaseRef()}
          class="flex h-7 w-7 items-center justify-center rounded text-muted hover:bg-hover hover:text-text"
          title="Copy case ID & title"
          aria-label="Copy case ID and title"
        >
          <svg
            class="h-3.5 w-3.5 {copiedRef ? 'text-h2' : ''}"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.7"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            {#if copiedRef}
              <path d="M20 6 9 17l-5-5" />
            {:else}
              <rect x="9" y="9" width="13" height="13" rx="2" />
              <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
            {/if}
          </svg>
        </button>
        <button
          type="button"
          onclick={onClose}
          class="flex h-7 w-7 items-center justify-center rounded text-muted hover:bg-hover hover:text-text"
          title="Close runner (Esc)"
          aria-label="Close runner"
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
    </div>

    <!-- Action row -->
    <div class="mt-2.5 flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-1.5">
        <button
          type="button"
          onclick={() => onEditCase(tc.id)}
          class="inline-flex h-6 items-center gap-1 rounded border border-border bg-surface px-2 text-[11px] text-muted hover:bg-hover hover:text-text"
        >
          <svg
            class="h-3 w-3"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.7"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M12 20h9" />
            <path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z" />
          </svg>
          Edit case
        </button>
        <button
          type="button"
          onclick={onToggleAutoAdvance}
          aria-pressed={autoAdvance}
          class="inline-flex h-6 items-center gap-1 rounded border px-2 text-[11px] transition-colors {autoAdvance
            ? 'border-accent/50 bg-accent/15 text-accent'
            : 'border-border bg-bg/60 text-subtle hover:text-text'}"
          title="Automatically advance to the next case when marking overall status"
        >
          Auto-next
        </button>
        {#if hasCaseProgress}
          <button
            type="button"
            onclick={onResetCase}
            class="inline-flex h-6 items-center gap-1 rounded border border-border bg-bg/60 px-2 text-[11px] text-subtle hover:bg-hover hover:text-text"
            title="Reset this case back to untested"
            aria-label="Reset case"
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
            Reset
          </button>
        {/if}
      </div>

      <div class="flex items-center gap-1">
        <span class="mr-1 font-mono text-[11px] text-subtle tabular-nums">
          {flatCase.index + 1} / {totalCount}
        </span>
        {#if hasNextUntested}
          <button
            type="button"
            onclick={() => {
              if (inAdvanceCooldown()) return;
              onNextUntested();
            }}
            class="h-6 rounded border border-border bg-bg/60 px-2 text-[11px] text-muted hover:bg-hover hover:text-text"
            title="Jump to next untested case"
          >
            Next untested
          </button>
        {/if}
      </div>
    </div>
  </div>

  <!-- Tabs: Execution / Run History -->
  <div
    class="flex shrink-0 items-center gap-4 border-b border-border/80 bg-sidebar/40 px-4 text-[12px]"
    role="tablist"
    aria-label="Runner view"
  >
    <button
      type="button"
      role="tab"
      aria-selected={activeTab === "execution"}
      onclick={() => (activeTab = "execution")}
      class="border-b-2 py-2 font-medium transition-colors {activeTab === 'execution'
        ? 'border-accent text-text'
        : 'border-transparent text-subtle hover:text-text'}"
    >
      Execution
    </button>
    <button
      type="button"
      role="tab"
      aria-selected={activeTab === "history"}
      onclick={() => (activeTab = "history")}
      class="inline-flex items-center gap-1.5 border-b-2 py-2 font-medium transition-colors {activeTab ===
      'history'
        ? 'border-accent text-text'
        : 'border-transparent text-subtle hover:text-text'}"
    >
      Run History
      {#if history.length > 0}
        <span class="rounded-full bg-bg px-1.5 font-mono text-[10px] text-muted tabular-nums">
          {history.length}
        </span>
      {/if}
    </button>
  </div>

  <!-- Body -->
  <div bind:this={scrollEl} class="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 py-3.5">
    {#if activeTab !== "history" && isModifiedSinceRun}
      <div
        class="flex items-center justify-between gap-2 rounded-md border border-h3/40 bg-h3/10 px-3 py-2 text-[11.5px] text-h3"
        role="status"
      >
        <span>Case was modified after you ran it. Re-run to verify.</span>
        <button
          type="button"
          onclick={onResetCase}
          class="shrink-0 rounded border border-h3/40 px-2 py-0.5 text-[11px] font-medium text-h3 hover:bg-h3/20"
        >
          Reset
        </button>
      </div>
    {/if}
    {#if activeTab === "history"}
      {#if history.length === 0}
        <div class="py-12 text-center">
          <p class="text-[12.5px] font-medium text-muted">No other runs yet</p>
          <p class="mt-1 text-[11.5px] text-subtle">
            Use <span class="text-text">Retest</span> or
            <span class="text-text">New run</span> to track separate passes over time.
          </p>
        </div>
      {:else}
        <div class="space-y-3">
          {#each history as entry (entry.runId)}
            {@const stepEntries = Object.entries(entry.state.steps ?? {}).filter(
              ([, st]) => st !== "untested",
            )}
            <div class="rounded-md border border-border/80 bg-bg/50 p-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex items-center gap-2">
                  <span
                    class="rounded border px-1.5 py-0.5 text-[10.5px] font-semibold {runStatusPillClass(
                      entry.state.status,
                    )}"
                  >
                    {runStatusLabel(entry.state.status)}
                  </span>
                  <span class="text-[12px] font-medium text-text">{entry.runLabel}</span>
                </div>
                <span class="font-mono text-[10.5px] text-subtle tabular-nums">
                  {formatTimestamp(entry.createdAt)}
                </span>
              </div>
              {#if entry.state.note?.trim()}
                <p
                  dir="auto"
                  class="mt-2 rounded bg-surface/60 px-2.5 py-1.5 text-[12px] leading-relaxed whitespace-pre-wrap text-text"
                >
                  {entry.state.note}
                </p>
              {/if}
              {#if entry.state.attachments && entry.state.attachments.length > 0}
                <div class="mt-2">
                  <AttachmentChips paths={entry.state.attachments} />
                </div>
              {/if}
              {#if stepEntries.length > 0}
                <div class="mt-2 space-y-1 border-t border-border/60 pt-2">
                  {#each stepEntries as [idxStr, st] (idxStr)}
                    {@const sIdx = Number(idxStr)}
                    {@const sNote = entry.state.stepNotes?.[sIdx]}
                    {@const sAtts = entry.state.stepAttachments?.[sIdx]}
                    <div class="space-y-1 text-[11px]">
                      <div class="flex items-center gap-1.5">
                        <span class="font-mono text-subtle">Step {sIdx + 1}</span>
                        <span
                          class="py-0.2 rounded border px-1 text-[10px] font-medium {runStatusPillClass(
                            st,
                          )}"
                        >
                          {runStatusLabel(st)}
                        </span>
                      </div>
                      {#if sNote?.trim()}
                        <p dir="auto" class="pl-2 whitespace-pre-wrap text-muted">{sNote}</p>
                      {/if}
                      {#if sAtts && sAtts.length > 0}
                        <div class="pl-2">
                          <AttachmentChips paths={sAtts} />
                        </div>
                      {/if}
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    {:else}
      <!-- Linked bugs -->
      {#if caseLinkedBugs.length > 0}
        <section
          aria-label="Linked bugs"
          class="rounded-md border border-border/80 bg-bg/50 px-3 py-2"
        >
          <div class="mb-1.5 flex items-center justify-between gap-2">
            <div class="flex items-center gap-1.5">
              <svg
                class="h-3.5 w-3.5 shrink-0 {openLinkedBugCount > 0
                  ? 'text-danger'
                  : 'text-success'}"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="m8 2 1.88 1.88M14.12 3.88 16 2" />
                <path d="M9 7.13v-1a3.003 3.003 0 1 1 6 0v1" />
                <path
                  d="M12 20c-3.3 0-6-2.7-6-6v-3a4 4 0 0 1 4-4h4a4 4 0 0 1 4 4v3c0 3.3-2.7 6-6 6"
                />
              </svg>
              <span class="text-[11px] font-semibold text-text">Linked bugs</span>
              <span
                class="rounded px-1.5 py-0.5 font-mono text-[10px] font-semibold tabular-nums {openLinkedBugCount >
                0
                  ? 'bg-danger/15 text-danger'
                  : 'bg-success/15 text-success'}"
              >
                {openLinkedBugCount}/{caseLinkedBugs.length}
              </span>
            </div>
            {#if linkedBugFile && onOpenLinkedBug}
              <button
                type="button"
                onclick={() => onOpenLinkedBug(tc.id)}
                title="Open {linkedBugFile} filtered to this case"
                class="truncate font-mono text-[10.5px] text-accent hover:underline"
              >
                {linkedBugFile}
              </button>
            {/if}
          </div>
          <ul class="space-y-1">
            {#each caseLinkedBugs as bug (bug.id)}
              {@const ref = extractCaseRef(bug.title)}
              {@const displayTitle = stripCaseRef(bug.title) || bug.title}
              <li>
                <button
                  type="button"
                  onclick={() => onOpenLinkedBug?.(tc.id)}
                  disabled={!onOpenLinkedBug || !linkedBugFile}
                  title={linkedBugFile ? `Open in ${linkedBugFile}` : displayTitle}
                  class="flex w-full items-center gap-2 rounded border border-border/60 bg-surface/60 px-2 py-1 text-left text-[11.5px] transition-colors enabled:hover:border-accent/40 enabled:hover:bg-hover disabled:cursor-default"
                >
                  <span
                    class="h-1.5 w-1.5 shrink-0 rounded-full {bug.done ? 'bg-h2' : 'bg-danger'}"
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
        </section>
      {/if}

      <!-- Overall Case Status Buttons -->
      <div class="flex flex-wrap items-center gap-1.5" role="group" aria-label="Case run status">
        {#each QASE_RUN_STATUSES as status (status)}
          {@const active = runState.status === status}
          <button
            type="button"
            onclick={() => applyCaseStatus(status)}
            aria-pressed={active}
            class="inline-flex h-8 items-center gap-1.5 rounded-md border px-3 text-[12px] font-semibold transition-all {active
              ? runStatusSolidClass(status)
              : runStatusPillClass(status) + ' opacity-80 hover:opacity-100'}"
          >
            <svg
              class="h-3.5 w-3.5 shrink-0"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2.1"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              {#if status === "passed"}
                <path d="M20 6 9 17l-5-5" />
              {:else if status === "failed"}
                <path d="M18 6 6 18M6 6l12 12" />
              {:else if status === "blocked"}
                <circle cx="12" cy="12" r="9" />
                <path d="m5.6 5.6 12.8 12.8" />
              {:else if status === "skipped"}
                <path d="M5 12h11M12 7l5 5-5 5M19 7v10" />
              {:else}
                <circle cx="12" cy="12" r="9" />
                <path d="M12 8v4M12 16h.01" />
              {/if}
            </svg>
            {runStatusLabel(status)}
          </button>
        {/each}
      </div>

      <!-- Preconditions -->
      {#if tc.preconditions}
        <div
          class="rounded-md border border-l-2 border-border/80 border-l-accent/60 bg-bg/50 px-3 py-2"
        >
          <div class="mb-1 text-[11px] font-semibold tracking-wide text-muted uppercase">
            Preconditions
          </div>
          <p dir="auto" class="text-[12.5px] leading-relaxed whitespace-pre-wrap text-text">
            {tc.preconditions}
          </p>
        </div>
      {/if}

      <!-- Description -->
      {#if tc.description}
        <div
          class="rounded-md border border-l-2 border-border/80 border-l-subtle/60 bg-bg/40 px-3 py-2"
        >
          <div class="mb-1 text-[11px] font-semibold tracking-wide text-muted uppercase">
            Description
          </div>
          <p dir="auto" class="text-[12.5px] leading-relaxed whitespace-pre-wrap text-muted">
            {tc.description}
          </p>
        </div>
      {/if}

      <!-- Step-by-step Execution List (Qase layout) -->
      <div>
        {#if steps.length === 0}
          <p
            class="rounded-md border border-dashed border-border py-5 text-center text-[12px] text-subtle"
          >
            No steps defined for this case. Use the status buttons above to mark the result.
          </p>
        {:else}
          <div class="space-y-4">
            {#each steps as step, sIdx (sIdx)}
              {@const stepStatus = runState.steps[sIdx] ?? "untested"}
              <div class="flex gap-3">
                <div class="flex flex-col items-center">
                  <span
                    class="flex h-6 w-6 shrink-0 items-center justify-center rounded font-mono text-[11px] font-semibold tabular-nums {stepStatus ===
                    'untested'
                      ? 'bg-surface text-muted'
                      : runStatusSolidClass(stepStatus)}"
                  >
                    {step.position ?? sIdx + 1}
                  </span>
                  <div class="mt-1.5 w-px flex-1 bg-border"></div>
                </div>

                <div class="min-w-0 flex-1 space-y-2 pb-1">
                  <p
                    dir="auto"
                    class="pt-0.5 text-[13px] leading-relaxed whitespace-pre-wrap text-text"
                  >
                    {step.action || "—"}
                  </p>

                  {#if step.data}
                    <div
                      class="rounded border border-border/70 bg-bg/70 px-2 py-1 font-mono text-[11.5px] whitespace-pre-wrap text-code"
                    >
                      {step.data}
                    </div>
                  {/if}

                  {#if step.expected_result}
                    <div class="rounded-md border border-border/60 bg-bg/40 px-2.5 py-2">
                      <div
                        class="mb-0.5 text-[10.5px] font-semibold tracking-wide text-subtle uppercase"
                      >
                        Expected result
                      </div>
                      <p
                        dir="auto"
                        class="text-[12.5px] leading-relaxed whitespace-pre-wrap text-muted"
                      >
                        {step.expected_result}
                      </p>
                    </div>
                  {/if}

                  <div
                    class="flex flex-wrap items-center gap-1"
                    role="group"
                    aria-label="Step {step.position ?? sIdx + 1} status"
                  >
                    {#each QASE_STEP_STATUSES as st (st)}
                      {@const isActive = stepStatus === st}
                      <button
                        type="button"
                        onclick={() => onSetStepStatus(sIdx, st)}
                        aria-pressed={isActive}
                        class="inline-flex h-6 items-center gap-1 rounded border px-2 text-[11px] font-medium transition-colors {stepBtnClass(
                          isActive,
                          st,
                        )}"
                      >
                        <svg
                          class="h-3 w-3 shrink-0"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          stroke-width="2"
                          stroke-linecap="round"
                          stroke-linejoin="round"
                          aria-hidden="true"
                        >
                          {#if st === "passed"}
                            <path d="M20 6 9 17l-5-5" />
                          {:else if st === "failed"}
                            <path d="M18 6 6 18M6 6l12 12" />
                          {:else if st === "blocked"}
                            <circle cx="12" cy="12" r="9" />
                            <path d="m5.6 5.6 12.8 12.8" />
                          {:else}
                            <path d="M5 12h11M12 7l5 5-5 5M19 7v10" />
                          {/if}
                        </svg>
                        {runStatusLabel(st)}
                      </button>
                    {/each}
                  </div>

                  {#if stepStatus === "failed" || stepStatus === "blocked" || (runState.stepNotes?.[sIdx] ?? "") !== "" || (runState.stepAttachments?.[sIdx]?.length ?? 0) > 0}
                    {@const stepNote = runState.stepNotes?.[sIdx] ?? ""}
                    {@const stepAtts = runState.stepAttachments?.[sIdx] ?? []}
                    {@const stepKey = `step-${tc.id}-${sIdx}`}
                    {@const stepLogState = logStatus[stepKey]}
                    <div
                      class="space-y-1.5 rounded-md border p-2 {stepStatus === 'failed'
                        ? 'border-danger/40 bg-danger/5'
                        : stepStatus === 'blocked'
                          ? 'border-h3/40 bg-h3/5'
                          : 'border-border bg-bg/50'}"
                    >
                      <div class="flex items-center justify-between gap-2">
                        <label
                          for="runner-step-note-{tc.id}-{sIdx}"
                          class="text-[10.5px] font-medium {stepStatus === 'failed'
                            ? 'text-danger'
                            : stepStatus === 'blocked'
                              ? 'text-h3'
                              : 'text-subtle'}"
                        >
                          Actual behavior (step {step.position ?? sIdx + 1})
                        </label>
                        <div class="flex items-center gap-1">
                          <label
                            class="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded border border-border bg-bg text-muted hover:bg-hover hover:text-text"
                            title="Attach image"
                            aria-label="Attach image to step {step.position ?? sIdx + 1}"
                          >
                            <input
                              type="file"
                              accept="image/*"
                              multiple
                              onchange={(e) =>
                                void handlePickAttachments(e, (added) =>
                                  onAppendStepAttachments(sIdx, added),
                                )}
                              class="hidden"
                            />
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
                              <path
                                d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"
                              />
                            </svg>
                          </label>
                          {#if linkedBugFile && onLogBug && (stepNote.trim() || stepAtts.length > 0)}
                            {@const stepPos = step.position ?? sIdx + 1}
                            {@const stepBugKey = `[#${tc.id}:S${stepPos}]`}
                            <button
                              type="button"
                              disabled={stepLogState === "saving" || !stepNote.trim()}
                              onclick={() =>
                                void startAnotherBug(
                                  stepKey,
                                  stepBugKey,
                                  stepNote,
                                  stepAtts,
                                  () => {
                                    onSetStepNote(sIdx, "");
                                    onSetStepAttachments(sIdx, []);
                                  },
                                  `runner-step-note-${tc.id}-${sIdx}`,
                                )}
                              title={stepNote.trim()
                                ? "Save current bug and clear box to add another bug for this step"
                                : "Describe the actual behavior before adding another bug"}
                              onmousedown={(e) => e.preventDefault()}
                              class="inline-flex h-6 shrink-0 items-center justify-center rounded border border-border bg-bg px-2 text-[10.5px] leading-none font-medium whitespace-nowrap text-accent transition-colors hover:bg-hover disabled:opacity-40"
                            >
                              Log &amp; another
                            </button>
                          {/if}
                          {#if linkedBugFile && onLogBug && stepLogState}
                            {#if stepLogState === "saving"}
                              <span class="text-[10.5px] font-medium text-muted">Syncing…</span>
                            {:else if stepLogState === "logged"}
                              <span class="text-[10.5px] font-medium text-h2">Synced</span>
                            {:else}
                              {@const stepPos = step.position ?? sIdx + 1}
                              {@const stepBugKey = `[#${tc.id}:S${stepPos}]`}
                              <button
                                type="button"
                                disabled={!stepNote.trim()}
                                onclick={() =>
                                  void submitBug(
                                    stepKey,
                                    stepBugKey,
                                    `${stepBugKey} ${tc.title} — ${stepNote}`,
                                    stepAtts,
                                  )}
                                class="inline-flex h-6 shrink-0 items-center justify-center rounded border border-danger/40 bg-danger/10 px-2 text-[10.5px] leading-none font-medium whitespace-nowrap text-danger transition-colors hover:bg-danger/20 disabled:opacity-40"
                              >
                                Retry
                              </button>
                            {/if}
                          {/if}
                        </div>
                      </div>
                      <textarea
                        id="runner-step-note-{tc.id}-{sIdx}"
                        dir="auto"
                        rows="2"
                        value={stepNote}
                        oninput={(e) =>
                          onSetStepNote(sIdx, (e.currentTarget as HTMLTextAreaElement).value)}
                        onblur={() => {
                          if (skipBlurSyncKey === stepKey) return;
                          if (
                            linkedBugFile &&
                            onLogBug &&
                            (stepStatus === "failed" || stepStatus === "blocked") &&
                            stepNote.trim()
                          ) {
                            const stepPos = step.position ?? sIdx + 1;
                            const stepBugKey = `[#${tc.id}:S${stepPos}]`;
                            void submitBug(
                              stepKey,
                              stepBugKey,
                              `${stepBugKey} ${tc.title} — ${stepNote}`,
                              stepAtts,
                            );
                          }
                        }}
                        onpaste={(e) =>
                          void handlePasteAttachments(e, (added) => {
                            onAppendStepAttachments(sIdx, added);
                            if (
                              linkedBugFile &&
                              onLogBug &&
                              (stepStatus === "failed" || stepStatus === "blocked") &&
                              stepNote.trim()
                            ) {
                              const stepPos = step.position ?? sIdx + 1;
                              const stepBugKey = `[#${tc.id}:S${stepPos}]`;
                              void submitBug(
                                stepKey,
                                stepBugKey,
                                `${stepBugKey} ${tc.title} — ${stepNote}`,
                                [...stepAtts, ...added],
                              );
                            }
                          })}
                        onkeydown={(e) => {
                          if (e.key === "Escape") {
                            e.preventDefault();
                            e.stopPropagation();
                            (e.currentTarget as HTMLTextAreaElement).blur();
                            return;
                          }
                          if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
                            e.preventDefault();
                            const stepPos = step.position ?? sIdx + 1;
                            const stepBugKey = `[#${tc.id}:S${stepPos}]`;
                            void syncAndAdvance(stepKey, stepBugKey, stepNote, stepAtts);
                          }
                        }}
                        placeholder="Describe actual behavior (paste screenshot or attach)…"
                        class="w-full resize-y rounded border border-border bg-bg px-2 py-1 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                      ></textarea>
                      {#if stepAtts.length > 0}
                        <AttachmentChips
                          paths={stepAtts}
                          onRemove={(p) =>
                            onSetStepAttachments(
                              sIdx,
                              stepAtts.filter((a) => a !== p),
                            )}
                        />
                      {/if}
                      {#if stepLogState && stepLogState !== "saving" && stepLogState !== "logged"}
                        <p class="text-[10.5px] text-danger">{stepLogState}</p>
                      {/if}
                    </div>
                  {/if}
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <!-- Postconditions -->
      {#if tc.postconditions}
        <div
          class="rounded-md border border-l-2 border-border/80 border-l-h2/60 bg-bg/40 px-3 py-2"
        >
          <div class="mb-1 text-[11px] font-semibold tracking-wide text-muted uppercase">
            Postconditions
          </div>
          <p dir="auto" class="text-[12.5px] leading-relaxed whitespace-pre-wrap text-muted">
            {tc.postconditions}
          </p>
        </div>
      {/if}

      <!-- Actual behavior / comment -->
      <div class="space-y-1.5">
        <div class="flex items-center justify-between gap-2">
          <label
            for="runner-note-{tc.id}"
            class="text-[11px] font-medium {runState.status === 'failed'
              ? 'text-danger'
              : runState.status === 'blocked'
                ? 'text-h3'
                : 'text-muted'}"
          >
            {runState.status === "failed" || runState.status === "blocked"
              ? "Actual behavior / failure note"
              : "Actual result / note"}
          </label>
          <div class="flex items-center gap-1">
            <label
              class="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded border border-border bg-bg text-muted hover:bg-hover hover:text-text"
              title="Attach image"
              aria-label="Attach image to case note"
            >
              <input
                type="file"
                accept="image/*"
                multiple
                onchange={(e) => void handlePickAttachments(e, onAppendAttachments)}
                class="hidden"
              />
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
                <path
                  d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"
                />
              </svg>
            </label>
            {#if linkedBugFile && onLogBug && (caseNote.trim() || caseAttachments.length > 0)}
              {@const caseBugKey = `[#${tc.id}]`}
              <button
                type="button"
                disabled={caseLogState === "saving" || !caseNote.trim()}
                onclick={() =>
                  void startAnotherBug(
                    caseKey,
                    caseBugKey,
                    caseNote,
                    caseAttachments,
                    () => {
                      onSetNote("");
                      onSetAttachments([]);
                    },
                    `runner-note-${tc.id}`,
                  )}
                title={caseNote.trim()
                  ? "Save current bug and clear box to add another bug for this case"
                  : "Describe the actual behavior before adding another bug"}
                onmousedown={(e) => e.preventDefault()}
                class="inline-flex h-6 shrink-0 items-center justify-center rounded border border-border bg-bg px-2 text-[10.5px] leading-none font-medium whitespace-nowrap text-accent transition-colors hover:bg-hover disabled:opacity-40"
              >
                Log &amp; another
              </button>
            {/if}
            {#if linkedBugFile && onLogBug && caseLogState}
              {#if caseLogState === "saving"}
                <span class="text-[10.5px] font-medium text-muted">Syncing…</span>
              {:else if caseLogState === "logged"}
                <span class="text-[10.5px] font-medium text-h2">Synced</span>
              {:else}
                {@const caseBugKey = `[#${tc.id}]`}
                <button
                  type="button"
                  disabled={!caseNote.trim()}
                  onclick={() =>
                    void submitBug(
                      caseKey,
                      caseBugKey,
                      `${caseBugKey} ${tc.title} — ${caseNote}`,
                      caseAttachments,
                    )}
                  class="inline-flex h-6 shrink-0 items-center justify-center rounded border border-danger/40 bg-danger/10 px-2 text-[10.5px] leading-none font-medium whitespace-nowrap text-danger transition-colors hover:bg-danger/20 disabled:opacity-40"
                >
                  Retry
                </button>
              {/if}
            {/if}
          </div>
        </div>
        <textarea
          id="runner-note-{tc.id}"
          dir="auto"
          rows="2"
          value={caseNote}
          oninput={(e) => onSetNote((e.currentTarget as HTMLTextAreaElement).value)}
          onblur={() => {
            if (skipBlurSyncKey === caseKey) return;
            if (
              linkedBugFile &&
              onLogBug &&
              (runState.status === "failed" || runState.status === "blocked") &&
              caseNote.trim()
            ) {
              const caseBugKey = `[#${tc.id}]`;
              void submitBug(
                caseKey,
                caseBugKey,
                `${caseBugKey} ${tc.title} — ${caseNote}`,
                caseAttachments,
              );
            }
          }}
          onpaste={(e) =>
            void handlePasteAttachments(e, (added) => {
              onAppendAttachments(added);
              if (
                linkedBugFile &&
                onLogBug &&
                (runState.status === "failed" || runState.status === "blocked") &&
                caseNote.trim()
              ) {
                const caseBugKey = `[#${tc.id}]`;
                void submitBug(caseKey, caseBugKey, `${caseBugKey} ${tc.title} — ${caseNote}`, [
                  ...caseAttachments,
                  ...added,
                ]);
              }
            })}
          onkeydown={(e) => {
            if (e.key === "Escape") {
              e.preventDefault();
              e.stopPropagation();
              (e.currentTarget as HTMLTextAreaElement).blur();
              return;
            }
            if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
              e.preventDefault();
              const caseBugKey = `[#${tc.id}]`;
              void syncAndAdvance(caseKey, caseBugKey, caseNote, caseAttachments);
            }
          }}
          placeholder={runState.status === "failed"
            ? "Describe actual behavior (paste screenshot or attach)…"
            : "Optional comment (paste screenshot or attach)…"}
          class="w-full resize-y rounded-md border px-2.5 py-1.5 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none {runState.status ===
          'failed'
            ? 'border-danger/50 bg-danger/5'
            : runState.status === 'blocked'
              ? 'border-h3/50 bg-h3/5'
              : 'border-border bg-bg'}"></textarea>
        {#if caseAttachments.length > 0}
          <AttachmentChips
            paths={caseAttachments}
            onRemove={(p) => onSetAttachments(caseAttachments.filter((a) => a !== p))}
          />
        {/if}
        {#if caseLogState && caseLogState !== "saving" && caseLogState !== "logged"}
          <p class="mt-1 text-[10.5px] text-danger">{caseLogState}</p>
        {/if}
      </div>
    {/if}
  </div>

  <!-- Footer Navigation -->
  <div
    class="flex shrink-0 items-center justify-between gap-2 border-t border-border bg-sidebar px-4 py-2"
  >
    <span
      class="hidden truncate font-mono text-[10px] whitespace-nowrap text-subtle xl:inline"
      title="Pass: {formatComboShort(keybindingsStore.get('runnerPass'))} · Fail: {formatComboShort(
        keybindingsStore.get('runnerFail'),
      )} · Block: {formatComboShort(keybindingsStore.get('runnerBlock'))} · Skip: {formatComboShort(
        keybindingsStore.get('runnerSkip'),
      )} · Invalid: {formatComboShort(
        keybindingsStore.get('runnerInvalid'),
      )} · Note: {formatComboShort(keybindingsStore.get('runnerFocusNote'))}"
    >
      {formatComboShort(keybindingsStore.get("runnerPass"))}/{formatComboShort(
        keybindingsStore.get("runnerFail"),
      )}/{formatComboShort(keybindingsStore.get("runnerBlock"))}/{formatComboShort(
        keybindingsStore.get("runnerSkip"),
      )}/{formatComboShort(keybindingsStore.get("runnerInvalid"))}
      · {formatComboShort(keybindingsStore.get("runnerFocusNote"))} note ·
      {formatComboShort(keybindingsStore.get("runnerPrev"))}/{formatComboShort(
        keybindingsStore.get("runnerNext"),
      )}
      · Esc
    </span>
    <div class="ml-auto flex items-center gap-1.5">
      <button
        type="button"
        disabled={!canPrev}
        onclick={onPrev}
        class="h-7 rounded border border-border bg-surface px-2.5 text-[12px] text-text hover:bg-hover disabled:opacity-40"
      >
        Prev
      </button>
      <button
        type="button"
        onclick={() => {
          if (inAdvanceCooldown()) return;
          if (canNext) {
            onNext();
          } else {
            onClose();
          }
        }}
        class="h-7 rounded bg-accent px-3 text-[12px] font-medium text-bg hover:opacity-90"
      >
        {canNext ? "Next case" : "Done"}
      </button>
    </div>
  </div>
</aside>
