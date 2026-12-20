<script lang="ts">
  import {
    QASE_AUTOMATIONS,
    QASE_BEHAVIORS,
    QASE_LAYERS,
    QASE_PRIORITIES,
    QASE_SEVERITIES,
    QASE_STATUSES,
    QASE_TYPES,
    countSuiteCases,
    createStep,
    priorityBadgeClass,
    renumberSteps,
    severityBadgeClass,
    type QaseCase,
    type QaseStep,
    type QaseSuite,
  } from "../editor/qase";
  import { tick } from "svelte";
  import QaseSuiteBlock from "./QaseSuiteBlock.svelte";

  interface Props {
    suite: QaseSuite;
    depth: number;
    matchesCase: (tc: QaseCase) => boolean;
    isCaseExpanded: (id: number) => boolean;
    onToggleCase: (id: number) => void;
    onAddCase: (suite: QaseSuite) => void;
    onAddSubSuite: (parent: QaseSuite) => void;
    onRemoveSuite: (suiteId: number) => void;
    onCommit: () => void;
    stepKey: (step: QaseStep) => number;
  }

  let {
    suite,
    depth,
    matchesCase,
    isCaseExpanded,
    onToggleCase,
    onAddCase,
    onAddSubSuite,
    onRemoveSuite,
    onCommit,
    stepKey,
  }: Props = $props();

  let metaEditorOpen = $state<Record<number, boolean>>({});
  let shownDetails = $state<Record<string, boolean>>({});

  function hasOrShowDetail(
    tc: QaseCase,
    field: "preconditions" | "description" | "postconditions",
  ): boolean {
    return !!tc[field] || !!shownDetails[`${tc.id}:${field}`];
  }

  function showDetail(
    tcId: number,
    field: "preconditions" | "description" | "postconditions",
  ): void {
    shownDetails[`${tcId}:${field}`] = true;
  }

  const visibleCases = $derived((suite.cases ?? []).filter(matchesCase));
  const subSuites = $derived(suite.suites ?? []);
  const totalInBranch = $derived(countSuiteCases(suite));

  function toggleMeta(id: number): void {
    metaEditorOpen[id] = !metaEditorOpen[id];
  }

  function removeCase(caseId: number): void {
    suite.cases = (suite.cases ?? []).filter((c) => c.id !== caseId);
    onCommit();
  }

  async function addStepAndFocus(tc: QaseCase, insertAt?: number): Promise<void> {
    const existing = tc.steps ?? [];
    const targetIdx = insertAt !== undefined ? insertAt : existing.length;
    const next = [...existing];
    next.splice(targetIdx, 0, createStep(targetIdx + 1));
    tc.steps = renumberSteps(next);
    onCommit();
    await tick();
    document.getElementById(`step-action-${tc.id}-${targetIdx}`)?.focus();
  }

  function handleStepKeydown(e: KeyboardEvent, tc: QaseCase, sIdx: number, isData = false): void {
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
      e.preventDefault();
      addStepAndFocus(tc, sIdx + 1);
      return;
    }
    if (isData && e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      addStepAndFocus(tc, sIdx + 1);
      return;
    }
    if (
      isData &&
      e.key === "Tab" &&
      !e.shiftKey &&
      !e.ctrlKey &&
      !e.metaKey &&
      sIdx === (tc.steps?.length ?? 0) - 1
    ) {
      const currentStep = tc.steps?.[sIdx];
      if (currentStep && (currentStep.action.trim() || currentStep.data.trim())) {
        e.preventDefault();
        addStepAndFocus(tc, sIdx + 1);
      }
    }
  }

  function removeStep(tc: QaseCase, index: number): void {
    tc.steps = renumberSteps((tc.steps ?? []).filter((_, i) => i !== index));
    onCommit();
  }

  function setField<K extends keyof QaseCase>(tc: QaseCase, key: K, value: QaseCase[K]): void {
    tc[key] = value;
    onCommit();
  }

  function updateNullableField(
    tc: QaseCase,
    key: "description" | "preconditions" | "postconditions",
    val: string,
    coerceNull = false,
  ): void {
    tc[key] = coerceNull && val.trim() === "" ? null : val;
    onCommit();
  }

  function shortAuto(v: string): string {
    if (v === "is-not-automated") return "manual";
    if (v === "to-be-automated") return "planned";
    return "auto";
  }
</script>

<section
  class={depth > 0
    ? "ml-3 border-l-2 border-border/70 pl-3"
    : "rounded-md border border-border/80 bg-sidebar/30"}
  aria-label={suite.title || `Suite ${suite.id}`}
>
  <!-- Suite header -->
  <div class="flex items-center justify-between gap-2 border-b border-border/70 px-3 py-2">
    <div class="flex min-w-0 flex-1 items-center gap-2">
      <svg
        class="h-3.5 w-3.5 shrink-0 {depth > 0 ? 'text-h1' : 'text-accent'}"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.7"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path
          d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"
        />
      </svg>
      <span class="shrink-0 font-mono text-[10.5px] text-subtle tabular-nums">#{suite.id}</span>
      <input
        bind:value={suite.title}
        oninput={onCommit}
        dir="auto"
        aria-label="Suite title"
        class="min-w-0 flex-1 bg-transparent text-[13.5px] font-semibold text-text focus:outline-none"
      />
      <span
        class="shrink-0 rounded bg-surface px-1.5 py-0.5 text-[10.5px] text-subtle tabular-nums"
        title="{totalInBranch} cases in suite"
      >
        {totalInBranch}
      </span>
    </div>
    <div class="flex shrink-0 items-center gap-1">
      <button
        type="button"
        onclick={() => onAddSubSuite(suite)}
        class="inline-flex h-6 items-center gap-1 rounded border border-border bg-bg px-2 text-[11px] text-muted hover:bg-hover hover:text-text"
        title="Add nested sub-suite"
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
        Sub
      </button>
      <button
        type="button"
        onclick={() => onAddCase(suite)}
        class="inline-flex h-6 items-center gap-1 rounded border border-border bg-surface px-2 text-[11px] text-text hover:bg-hover"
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
        Case
      </button>
      <button
        type="button"
        onclick={() => onRemoveSuite(suite.id)}
        class="flex h-6 w-6 items-center justify-center rounded text-subtle hover:bg-hover hover:text-danger"
        title="Delete suite"
        aria-label="Delete suite {suite.title}"
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.7"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M3 6h18" />
          <path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6" />
          <path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2" />
        </svg>
      </button>
    </div>
  </div>

  <!-- Cases list -->
  <div class="divide-y divide-border/60">
    {#if visibleCases.length === 0 && subSuites.length === 0}
      <p class="px-3 py-4 text-center text-[12px] text-subtle">No matching cases.</p>
    {:else}
      {#each visibleCases as tc (tc.id)}
        {@const isOpen = isCaseExpanded(tc.id)}
        {@const showMeta = !!metaEditorOpen[tc.id]}
        <article class="bg-bg/30">
          <!-- Compact case header -->
          <div class="flex items-center gap-2 px-3 py-2 transition-colors hover:bg-hover/40">
            <button
              type="button"
              onclick={() => onToggleCase(tc.id)}
              aria-expanded={isOpen}
              class="flex min-w-0 flex-1 items-center gap-2 text-left"
            >
              <svg
                class="h-3 w-3 shrink-0 text-subtle transition-transform {isOpen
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
              <span class="shrink-0 font-mono text-[10.5px] text-subtle tabular-nums">
                #{tc.id}
              </span>
              <span dir="auto" class="min-w-0 flex-1 truncate text-[12.5px] font-medium text-text">
                {tc.title || "Untitled case"}
              </span>
            </button>
            <div class="flex shrink-0 items-center gap-1">
              <span
                class="rounded px-1.5 py-0.5 text-[10px] font-medium capitalize {priorityBadgeClass(
                  tc.priority,
                )}"
                title="Priority: {tc.priority}"
              >
                {tc.priority}
              </span>
              <span
                class="rounded px-1.5 py-0.5 text-[10px] capitalize {severityBadgeClass(
                  tc.severity,
                )}"
                title="Severity: {tc.severity}"
              >
                {tc.severity}
              </span>
              {#if tc.automation === "automated"}
                <span
                  class="inline-flex rounded bg-h2/15 p-1 text-h2"
                  title="Automated"
                  aria-label="Automated"
                >
                  <svg
                    class="h-2.5 w-2.5"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M13 2 3 14h9l-1 8 10-12h-9l1-8z" />
                  </svg>
                </span>
              {/if}
              {#if tc.is_flaky === "yes"}
                <span class="h-2 w-2 rounded-full bg-h3" title="Flaky" aria-label="Flaky"></span>
              {/if}
              <span
                class="inline-flex items-center gap-0.5 rounded bg-surface px-1.5 py-0.5 text-[10px] text-subtle tabular-nums"
                title="{(tc.steps ?? []).length} steps"
              >
                <svg
                  class="h-2.5 w-2.5"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2"
                  stroke-linecap="round"
                  aria-hidden="true"
                >
                  <path d="M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01" />
                </svg>
                {(tc.steps ?? []).length}
              </span>
              <button
                type="button"
                onclick={() => removeCase(tc.id)}
                class="ml-0.5 flex h-6 w-6 items-center justify-center rounded text-subtle hover:bg-hover hover:text-danger"
                title="Delete case"
                aria-label="Delete case {tc.id}"
              >
                ×
              </button>
            </div>
          </div>

          <!-- Expanded sleek case view -->
          {#if isOpen}
            {@const showPre = hasOrShowDetail(tc, "preconditions")}
            {@const showDesc = hasOrShowDetail(tc, "description")}
            {@const showPost = hasOrShowDetail(tc, "postconditions")}
            <div class="space-y-3 border-t border-border/50 bg-bg/70 px-4 py-3">
              <!-- Title + compact metadata toggle -->
              <div class="flex items-center gap-2">
                <input
                  id="case-title-{tc.id}"
                  bind:value={tc.title}
                  oninput={onCommit}
                  dir="auto"
                  placeholder="Test case title"
                  aria-label="Title"
                  class="h-8 min-w-0 flex-1 rounded border border-transparent bg-transparent px-1.5 text-[13.5px] font-semibold text-text placeholder:text-subtle hover:border-border focus:border-accent focus:bg-bg focus:outline-none"
                />
                <button
                  type="button"
                  onclick={() => toggleMeta(tc.id)}
                  aria-expanded={showMeta}
                  class="inline-flex h-7 shrink-0 items-center gap-1 rounded border px-2 text-[11px] transition-colors {showMeta
                    ? 'border-accent bg-surface text-text'
                    : 'border-border bg-bg text-muted hover:bg-hover hover:text-text'}"
                  title="Edit metadata"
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
                    <line x1="4" x2="20" y1="6" y2="6" />
                    <line x1="4" x2="20" y1="12" y2="12" />
                    <line x1="4" x2="20" y1="18" y2="18" />
                    <circle cx="9" cy="6" r="2" />
                    <circle cx="15" cy="12" r="2" />
                    <circle cx="10" cy="18" r="2" />
                  </svg>
                  Meta
                </button>
              </div>

              <!-- Metadata editor (only shown when Meta is toggled open) -->
              {#if showMeta}
                <!-- Full one-click pill metadata editor -->
                <div class="space-y-2 rounded-md border border-border/60 bg-sidebar/40 p-2.5">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="w-16 shrink-0 text-[10.5px] font-medium text-subtle">
                      Priority
                    </span>
                    <div class="flex flex-wrap gap-1" role="group" aria-label="Priority">
                      {#each QASE_PRIORITIES as v (v)}
                        <button
                          type="button"
                          onclick={() => setField(tc, "priority", v)}
                          aria-pressed={tc.priority === v}
                          class="rounded px-2 py-0.5 text-[10.5px] capitalize transition-colors {tc.priority ===
                          v
                            ? priorityBadgeClass(v) + ' ring-1 ring-current/30'
                            : 'bg-surface text-subtle hover:text-text'}"
                        >
                          {v}
                        </button>
                      {/each}
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="w-16 shrink-0 text-[10.5px] font-medium text-subtle">
                      Severity
                    </span>
                    <div class="flex flex-wrap gap-1" role="group" aria-label="Severity">
                      {#each QASE_SEVERITIES as v (v)}
                        <button
                          type="button"
                          onclick={() => setField(tc, "severity", v)}
                          aria-pressed={tc.severity === v}
                          class="rounded px-2 py-0.5 text-[10.5px] capitalize transition-colors {tc.severity ===
                          v
                            ? severityBadgeClass(v) + ' ring-1 ring-current/30'
                            : 'bg-surface text-subtle hover:text-text'}"
                        >
                          {v}
                        </button>
                      {/each}
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="w-16 shrink-0 text-[10.5px] font-medium text-subtle">
                      Behavior
                    </span>
                    <div class="flex flex-wrap gap-1" role="group" aria-label="Behavior">
                      {#each QASE_BEHAVIORS as v (v)}
                        <button
                          type="button"
                          onclick={() => setField(tc, "behavior", v)}
                          aria-pressed={tc.behavior === v}
                          class="rounded px-2 py-0.5 text-[10.5px] capitalize transition-colors {tc.behavior ===
                          v
                            ? 'bg-accent/20 text-accent ring-1 ring-accent/30'
                            : 'bg-surface text-subtle hover:text-text'}"
                        >
                          {v}
                        </button>
                      {/each}
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="w-16 shrink-0 text-[10.5px] font-medium text-subtle">Status</span>
                    <div class="flex flex-wrap gap-1" role="group" aria-label="Status">
                      {#each QASE_STATUSES as v (v)}
                        <button
                          type="button"
                          onclick={() => setField(tc, "status", v)}
                          aria-pressed={tc.status === v}
                          class="rounded px-2 py-0.5 text-[10.5px] capitalize transition-colors {tc.status ===
                          v
                            ? 'bg-h2/20 text-h2 ring-1 ring-h2/30'
                            : 'bg-surface text-subtle hover:text-text'}"
                        >
                          {v}
                        </button>
                      {/each}
                    </div>
                    <span class="mx-1 h-3 w-px bg-border" aria-hidden="true"></span>
                    <div class="flex flex-wrap gap-1" role="group" aria-label="Layer">
                      {#each QASE_LAYERS as v (v)}
                        <button
                          type="button"
                          onclick={() => setField(tc, "layer", v)}
                          aria-pressed={tc.layer === v}
                          class="rounded px-2 py-0.5 text-[10.5px] uppercase transition-colors {tc.layer ===
                          v
                            ? 'bg-italic/20 text-italic ring-1 ring-italic/30'
                            : 'bg-surface text-subtle hover:text-text'}"
                        >
                          {v}
                        </button>
                      {/each}
                    </div>
                    <span class="mx-1 h-3 w-px bg-border" aria-hidden="true"></span>
                    <button
                      type="button"
                      onclick={() => setField(tc, "is_flaky", tc.is_flaky === "yes" ? "no" : "yes")}
                      aria-pressed={tc.is_flaky === "yes"}
                      class="rounded px-2 py-0.5 text-[10.5px] transition-colors {tc.is_flaky ===
                      'yes'
                        ? 'bg-h3/20 text-h3 ring-1 ring-h3/30'
                        : 'bg-surface text-subtle hover:text-text'}"
                    >
                      flaky
                    </button>
                  </div>
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="w-16 shrink-0 text-[10.5px] font-medium text-subtle">Auto</span>
                    <div class="flex flex-wrap gap-1" role="group" aria-label="Automation">
                      {#each QASE_AUTOMATIONS as v (v)}
                        <button
                          type="button"
                          onclick={() => setField(tc, "automation", v)}
                          aria-pressed={tc.automation === v}
                          class="rounded px-2 py-0.5 text-[10.5px] transition-colors {tc.automation ===
                          v
                            ? 'bg-h2/20 text-h2 ring-1 ring-h2/30'
                            : 'bg-surface text-subtle hover:text-text'}"
                        >
                          {shortAuto(v)}
                        </button>
                      {/each}
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="w-16 shrink-0 text-[10.5px] font-medium text-subtle">Type</span>
                    <div class="flex flex-wrap gap-1" role="group" aria-label="Type">
                      {#each QASE_TYPES as v (v)}
                        <button
                          type="button"
                          onclick={() => setField(tc, "type", v)}
                          aria-pressed={tc.type === v}
                          class="rounded px-2 py-0.5 text-[10.5px] capitalize transition-colors {tc.type ===
                          v
                            ? 'bg-accent/20 text-accent ring-1 ring-accent/30'
                            : 'bg-surface text-subtle hover:text-text'}"
                        >
                          {v}
                        </button>
                      {/each}
                    </div>
                  </div>
                </div>
              {/if}

              <!-- Preconditions / Description / Postconditions (show only filled fields, compact add chips for empty ones) -->
              {#if showPre || showDesc || showPost}
                <div class="space-y-2">
                  {#if showPre}
                    <label
                      class="block rounded-md border-l-2 border-accent/50 bg-sidebar/30 px-2.5 py-1.5"
                    >
                      <span
                        class="block text-[10px] font-medium tracking-wider text-subtle uppercase"
                      >
                        Preconditions
                      </span>
                      <textarea
                        value={tc.preconditions ?? ""}
                        oninput={(e) =>
                          updateNullableField(
                            tc,
                            "preconditions",
                            (e.currentTarget as HTMLTextAreaElement).value,
                          )}
                        onblur={(e) =>
                          updateNullableField(
                            tc,
                            "preconditions",
                            (e.currentTarget as HTMLTextAreaElement).value,
                            true,
                          )}
                        rows="2"
                        dir="auto"
                        placeholder="—"
                        class="mt-0.5 w-full resize-y bg-transparent text-[12px] text-text placeholder:text-subtle/50 focus:outline-none"
                      ></textarea>
                    </label>
                  {/if}
                  {#if showDesc}
                    <label
                      class="block rounded-md border-l-2 border-border bg-sidebar/30 px-2.5 py-1.5"
                    >
                      <span
                        class="block text-[10px] font-medium tracking-wider text-subtle uppercase"
                      >
                        Description
                      </span>
                      <textarea
                        value={tc.description ?? ""}
                        oninput={(e) =>
                          updateNullableField(
                            tc,
                            "description",
                            (e.currentTarget as HTMLTextAreaElement).value,
                          )}
                        onblur={(e) =>
                          updateNullableField(
                            tc,
                            "description",
                            (e.currentTarget as HTMLTextAreaElement).value,
                            true,
                          )}
                        rows="2"
                        dir="auto"
                        placeholder="—"
                        class="mt-0.5 w-full resize-y bg-transparent text-[12px] text-text placeholder:text-subtle/50 focus:outline-none"
                      ></textarea>
                    </label>
                  {/if}
                  {#if showPost}
                    <label
                      class="block rounded-md border-l-2 border-h2/50 bg-sidebar/30 px-2.5 py-1.5"
                    >
                      <span
                        class="block text-[10px] font-medium tracking-wider text-subtle uppercase"
                      >
                        Postconditions
                      </span>
                      <textarea
                        value={tc.postconditions ?? ""}
                        oninput={(e) =>
                          updateNullableField(
                            tc,
                            "postconditions",
                            (e.currentTarget as HTMLTextAreaElement).value,
                          )}
                        onblur={(e) =>
                          updateNullableField(
                            tc,
                            "postconditions",
                            (e.currentTarget as HTMLTextAreaElement).value,
                            true,
                          )}
                        rows="2"
                        dir="auto"
                        placeholder="—"
                        class="mt-0.5 w-full resize-y bg-transparent text-[12px] text-text placeholder:text-subtle/50 focus:outline-none"
                      ></textarea>
                    </label>
                  {/if}
                </div>
              {/if}

              {#if !showPre || !showDesc || !showPost}
                <div class="flex flex-wrap items-center gap-1.5">
                  {#if !showPre}
                    <button
                      type="button"
                      onclick={() => showDetail(tc.id, "preconditions")}
                      class="rounded border border-dashed border-border px-2 py-0.5 text-[10.5px] text-subtle hover:border-subtle hover:text-text"
                    >
                      + Preconditions
                    </button>
                  {/if}
                  {#if !showDesc}
                    <button
                      type="button"
                      onclick={() => showDetail(tc.id, "description")}
                      class="rounded border border-dashed border-border px-2 py-0.5 text-[10.5px] text-subtle hover:border-subtle hover:text-text"
                    >
                      + Description
                    </button>
                  {/if}
                  {#if !showPost}
                    <button
                      type="button"
                      onclick={() => showDetail(tc.id, "postconditions")}
                      class="rounded border border-dashed border-border px-2 py-0.5 text-[10.5px] text-subtle hover:border-subtle hover:text-text"
                    >
                      + Postconditions
                    </button>
                  {/if}
                </div>
              {/if}

              <!-- Sleek tabular Steps view (WeakMap-keyed) -->
              <div class="overflow-hidden rounded-md border border-border">
                <div
                  class="flex items-center justify-between border-b border-border bg-sidebar/70 px-3 py-1.5"
                >
                  <div class="flex items-center gap-2">
                    <span class="text-[11px] font-medium text-text">Steps</span>
                    <span
                      class="rounded bg-surface px-1.5 py-0.5 text-[10px] text-subtle tabular-nums"
                    >
                      {(tc.steps ?? []).length}
                    </span>
                    <span class="hidden text-[10px] text-subtle/70 sm:inline">
                      Ctrl+Enter · Enter/Tab in data
                    </span>
                  </div>
                  <button
                    type="button"
                    onclick={() => addStepAndFocus(tc)}
                    class="inline-flex h-6 items-center gap-1 rounded border border-border bg-surface px-2 text-[11px] text-text hover:bg-hover"
                  >
                    + Step
                  </button>
                </div>

                {#if (tc.steps ?? []).length === 0}
                  <p class="px-3 py-4 text-center text-[11.5px] text-subtle">
                    No steps yet — click + Step to start.
                  </p>
                {:else}
                  <!-- Column header -->
                  <div
                    class="hidden grid-cols-[2.25rem_1fr_1fr_0.75fr_3.25rem] gap-2 border-b border-border/60 bg-sidebar/30 px-2.5 py-1 text-[10px] font-medium tracking-wider text-subtle uppercase md:grid"
                  >
                    <span class="text-center">#</span>
                    <span>Action</span>
                    <span>Expected result</span>
                    <span>Data</span>
                    <span></span>
                  </div>

                  <div class="divide-y divide-border/50">
                    {#each tc.steps ?? [] as step, sIdx (stepKey(step))}
                      <div
                        class="group grid grid-cols-1 gap-2 px-2.5 py-2 transition-colors hover:bg-hover/25 md:grid-cols-[2.25rem_1fr_1fr_0.75fr_3.25rem] md:items-start"
                      >
                        <div class="flex items-center justify-between md:justify-center md:pt-1">
                          <span
                            class="inline-flex h-5 w-5 items-center justify-center rounded-full bg-surface font-mono text-[10.5px] font-medium text-muted tabular-nums"
                          >
                            {step.position}
                          </span>
                          <div class="flex items-center gap-0.5 md:hidden">
                            <button
                              type="button"
                              onclick={() => addStepAndFocus(tc, sIdx + 1)}
                              class="rounded px-1.5 text-[11px] text-subtle hover:bg-hover hover:text-text"
                              title="Insert step below"
                            >
                              +
                            </button>
                            <button
                              type="button"
                              onclick={() => removeStep(tc, sIdx)}
                              class="rounded px-1.5 text-[11px] text-subtle hover:bg-hover hover:text-danger"
                              aria-label="Remove step {step.position}"
                            >
                              ×
                            </button>
                          </div>
                        </div>

                        <textarea
                          id="step-action-{tc.id}-{sIdx}"
                          bind:value={step.action}
                          oninput={onCommit}
                          onkeydown={(e) => handleStepKeydown(e, tc, sIdx)}
                          rows="2"
                          dir="auto"
                          placeholder="Action"
                          aria-label="Step {step.position} action"
                          class="w-full resize-y rounded border border-transparent bg-transparent px-1.5 py-1 text-[12px] leading-snug text-text placeholder:text-subtle/50 hover:border-border/70 focus:border-accent focus:bg-bg focus:outline-none"
                        ></textarea>

                        <textarea
                          bind:value={step.expected_result}
                          oninput={onCommit}
                          onkeydown={(e) => handleStepKeydown(e, tc, sIdx)}
                          rows="2"
                          dir="auto"
                          placeholder="Expected result"
                          aria-label="Step {step.position} expected result"
                          class="w-full resize-y rounded border border-transparent bg-transparent px-1.5 py-1 text-[12px] leading-snug text-h2/90 placeholder:text-subtle/50 hover:border-border/70 focus:border-accent focus:bg-bg focus:outline-none"
                        ></textarea>

                        <input
                          bind:value={step.data}
                          oninput={onCommit}
                          onkeydown={(e) => handleStepKeydown(e, tc, sIdx, true)}
                          dir="auto"
                          placeholder="—"
                          aria-label="Step {step.position} data"
                          class="h-7 w-full rounded border border-transparent bg-transparent px-1.5 font-mono text-[11.5px] text-muted placeholder:text-subtle/50 hover:border-border/70 focus:border-accent focus:bg-bg focus:outline-none"
                        />

                        <div
                          class="hidden items-center justify-end gap-0.5 pt-0.5 opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 md:flex"
                        >
                          <button
                            type="button"
                            onclick={() => addStepAndFocus(tc, sIdx + 1)}
                            class="flex h-5 w-5 items-center justify-center rounded text-[12px] text-subtle hover:bg-hover hover:text-text"
                            title="Insert step below"
                            aria-label="Insert step after {step.position}"
                          >
                            +
                          </button>
                          <button
                            type="button"
                            onclick={() => removeStep(tc, sIdx)}
                            class="flex h-5 w-5 items-center justify-center rounded text-[12px] text-subtle hover:bg-hover hover:text-danger"
                            title="Remove step"
                            aria-label="Remove step {step.position}"
                          >
                            ×
                          </button>
                        </div>
                      </div>
                    {/each}
                  </div>
                {/if}
              </div>
            </div>
          {/if}
        </article>
      {/each}
    {/if}
  </div>

  <!-- Recursive nested sub-suites -->
  {#if subSuites.length > 0}
    <div class="space-y-2.5 p-2.5">
      {#each subSuites as child (child.id)}
        <QaseSuiteBlock
          suite={child}
          depth={depth + 1}
          {matchesCase}
          {isCaseExpanded}
          {onToggleCase}
          {onAddCase}
          {onAddSubSuite}
          {onRemoveSuite}
          {onCommit}
          {stepKey}
        />
      {/each}
    </div>
  {/if}
</section>
