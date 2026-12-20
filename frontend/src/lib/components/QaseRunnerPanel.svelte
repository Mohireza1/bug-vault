<script lang="ts">
  import { onDestroy } from "svelte";
  import {
    QASE_RUN_STATUSES,
    QASE_STEP_STATUSES,
    runStatusLabel,
    runStatusPillClass,
    runStatusSolidClass,
    type QaseCaseRunState,
    type QaseFlatCase,
    type QaseRunResult,
    type QaseStepStatus,
  } from "../editor/qase";

  interface Props {
    flatCase: QaseFlatCase;
    totalCount: number;
    runState: QaseCaseRunState;
    autoAdvance: boolean;
    hasNextUntested: boolean;
    onSetCaseStatus: (status: QaseRunResult, advance?: boolean) => void;
    onSetStepStatus: (stepIndex: number, status: Exclude<QaseStepStatus, "untested">) => void;
    onSetNote: (note: string) => void;
    onResetCase: () => void;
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
    autoAdvance,
    hasNextUntested,
    onSetCaseStatus,
    onSetStepStatus,
    onSetNote,
    onResetCase,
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

  const tc = $derived(flatCase.tc);
  const steps = $derived(tc.steps ?? []);
  const canPrev = $derived(flatCase.index > 0);
  const canNext = $derived(flatCase.index < totalCount - 1);
  const hasCaseProgress = $derived(
    runState.status !== "untested" ||
      !!runState.note?.trim() ||
      Object.values(runState.steps).some((s) => s !== "untested"),
  );

  $effect(() => {
    // Scroll back to top whenever the active case changes.
    void tc.id;
    if (scrollEl) scrollEl.scrollTop = 0;
  });

  onDestroy(() => {
    if (copyTimer) clearTimeout(copyTimer);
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

  function handleWindowKeydown(e: KeyboardEvent): void {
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
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === "ArrowLeft" && canPrev) {
      e.preventDefault();
      onPrev();
      return;
    }
    if (e.key === "ArrowRight" && canNext) {
      e.preventDefault();
      onNext();
      return;
    }
    if (e.repeat) return;
    switch (e.key.toLowerCase()) {
      case "p":
        e.preventDefault();
        onSetCaseStatus("passed", autoAdvance);
        break;
      case "f":
        e.preventDefault();
        onSetCaseStatus("failed", autoAdvance);
        break;
      case "b":
        e.preventDefault();
        onSetCaseStatus("blocked", autoAdvance);
        break;
      case "s":
        e.preventDefault();
        onSetCaseStatus("skipped", autoAdvance);
        break;
      case "i":
        e.preventDefault();
        onSetCaseStatus("invalid", autoAdvance);
        break;
    }
  }

  function stepBtnClass(active: boolean, status: Exclude<QaseStepStatus, "untested">): string {
    if (active) return runStatusSolidClass(status);
    return "border-border bg-bg/60 text-muted hover:bg-hover hover:text-text";
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<aside
  class="flex h-full min-h-0 flex-col border-l border-border bg-sidebar shadow-xl"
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
            onclick={onNextUntested}
            class="h-6 rounded border border-border bg-bg/60 px-2 text-[11px] text-muted hover:bg-hover hover:text-text"
            title="Jump to next untested case"
          >
            Next untested
          </button>
        {/if}
      </div>
    </div>
  </div>

  <!-- Body -->
  <div bind:this={scrollEl} class="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 py-3.5">
    <!-- Overall Case Status Buttons -->
    <div class="flex flex-wrap items-center gap-1.5" role="group" aria-label="Case run status">
      {#each QASE_RUN_STATUSES as status (status)}
        {@const active = runState.status === status}
        <button
          type="button"
          onclick={() => onSetCaseStatus(status, autoAdvance)}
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
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Postconditions -->
    {#if tc.postconditions}
      <div class="rounded-md border border-l-2 border-border/80 border-l-h2/60 bg-bg/40 px-3 py-2">
        <div class="mb-1 text-[11px] font-semibold tracking-wide text-muted uppercase">
          Postconditions
        </div>
        <p dir="auto" class="text-[12.5px] leading-relaxed whitespace-pre-wrap text-muted">
          {tc.postconditions}
        </p>
      </div>
    {/if}

    <!-- Optional actual result / comment -->
    <div>
      <label for="runner-note-{tc.id}" class="mb-1 block text-[11px] font-medium text-muted">
        Actual result / note
      </label>
      <textarea
        id="runner-note-{tc.id}"
        dir="auto"
        rows="2"
        value={runState.note ?? ""}
        oninput={(e) => onSetNote((e.currentTarget as HTMLTextAreaElement).value)}
        placeholder="Optional comment or observed behavior…"
        class="w-full resize-y rounded-md border border-border bg-bg px-2.5 py-1.5 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
      ></textarea>
    </div>
  </div>

  <!-- Footer Navigation -->
  <div
    class="flex shrink-0 items-center justify-between gap-2 border-t border-border bg-sidebar px-4 py-2"
  >
    <span class="hidden font-mono text-[10px] text-subtle xl:inline"> P/F/B/S/I · ←/→ · Esc </span>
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
        onclick={canNext ? onNext : onClose}
        class="h-7 rounded bg-accent px-3 text-[12px] font-medium text-bg hover:opacity-90"
      >
        {canNext ? "Next case" : "Done"}
      </button>
    </div>
  </div>
</aside>
