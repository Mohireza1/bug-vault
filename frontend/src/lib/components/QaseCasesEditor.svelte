<script lang="ts">
  import { onDestroy } from "svelte";
  import {
    QASE_AUTOMATIONS,
    QASE_BEHAVIORS,
    QASE_LAYERS,
    QASE_PRIORITIES,
    QASE_SEVERITIES,
    QASE_STATUSES,
    QASE_TYPES,
    countSuiteCases,
    createCase,
    createStep,
    createSuite,
    nextCaseId,
    nextSuiteId,
    parseQase,
    priorityBadgeClass,
    renumberSteps,
    serializeQase,
    severityBadgeClass,
    type QaseCase,
    type QaseDocument,
    type QaseSuite,
  } from "../editor/qase";
  import { editorStore } from "../state/editor.svelte";
  import TextEditor from "./TextEditor.svelte";

  const initial = parseQase(editorStore.draftText);

  let mode = $state<"rich" | "source">("rich");
  let doc = $state<QaseDocument | null>(initial.doc);
  let parseError = $state<string | null>(initial.error);
  let query = $state("");
  let priorityFilter = $state<string>("all");
  let expandedCases = $state<Record<number, boolean>>({});
  let copied = $state(false);
  let copiedTimer: ReturnType<typeof setTimeout> | null = null;

  onDestroy(() => {
    if (copiedTimer) clearTimeout(copiedTimer);
  });

  const totalCases = $derived.by(() => {
    if (!doc) return 0;
    return doc.suites.reduce((sum, s) => sum + countSuiteCases(s), 0);
  });

  function commit(): void {
    if (!doc) return;
    editorStore.updateText(serializeQase(doc));
  }

  function switchMode(next: "rich" | "source"): void {
    if (next === mode) return;
    if (next === "source") {
      if (doc) {
        editorStore.updateText(serializeQase(doc));
      }
      mode = "source";
      return;
    }
    const parsed = parseQase(editorStore.draftText);
    doc = parsed.doc;
    parseError = parsed.error;
    mode = "rich";
  }

  function toggleCase(id: number): void {
    expandedCases[id] = !expandedCases[id];
  }

  function matchesCase(tc: QaseCase): boolean {
    if (priorityFilter !== "all" && tc.priority !== priorityFilter) {
      return false;
    }
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return (
      tc.title.toLowerCase().includes(q) ||
      String(tc.id).includes(q) ||
      (tc.preconditions ?? "").toLowerCase().includes(q) ||
      (tc.description ?? "").toLowerCase().includes(q) ||
      (tc.tags ?? []).some((t) => t.toLowerCase().includes(q))
    );
  }

  function addSuite(): void {
    if (!doc) {
      doc = { suites: [] };
      parseError = null;
    }
    const id = nextSuiteId(doc.suites);
    doc.suites = [...doc.suites, createSuite(id)];
    commit();
  }

  function removeSuite(suiteId: number): void {
    if (!doc) return;
    doc.suites = doc.suites.filter((s) => s.id !== suiteId);
    commit();
  }

  function addCase(suite: QaseSuite): void {
    if (!doc) return;
    const id = nextCaseId(doc.suites);
    const created = createCase(id);
    suite.cases = [...(suite.cases ?? []), created];
    expandedCases[id] = true;
    commit();
    queueMicrotask(() => {
      document.getElementById(`case-title-${id}`)?.focus();
    });
  }

  function removeCase(suite: QaseSuite, caseId: number): void {
    suite.cases = (suite.cases ?? []).filter((c) => c.id !== caseId);
    commit();
  }

  function addStepAndFocus(tc: QaseCase, insertAt?: number): void {
    const existing = tc.steps ?? [];
    const targetIdx = insertAt !== undefined ? insertAt : existing.length;
    const next = [...existing];
    next.splice(targetIdx, 0, createStep(targetIdx + 1));
    tc.steps = renumberSteps(next);
    commit();
    queueMicrotask(() => {
      document.getElementById(`step-action-${tc.id}-${targetIdx}`)?.focus();
    });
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
    commit();
  }

  function setField<K extends keyof QaseCase>(tc: QaseCase, key: K, value: QaseCase[K]): void {
    tc[key] = value;
    commit();
  }

  function updateNullableField(
    tc: QaseCase,
    key: "description" | "preconditions" | "postconditions",
    val: string,
    coerceNull = false,
  ): void {
    tc[key] = coerceNull && val.trim() === "" ? null : val;
    commit();
  }

  async function copyJson(): Promise<void> {
    const text = doc ? serializeQase(doc) : editorStore.draftText;
    try {
      await navigator.clipboard.writeText(text);
      copied = true;
      if (copiedTimer) clearTimeout(copiedTimer);
      copiedTimer = setTimeout(() => {
        copied = false;
      }, 1500);
    } catch {
      // Clipboard may be unavailable.
    }
  }
</script>

<div class="flex min-h-0 flex-1 flex-col bg-bg">
  <!-- Compact iconized toolbar -->
  <div
    class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-sidebar/60 px-4 py-1.5"
  >
    <div class="flex flex-wrap items-center gap-2">
      <span
        class="inline-flex items-center gap-1.5 rounded border border-border bg-surface px-2 py-0.5 text-[11px] font-medium text-h1 tabular-nums"
      >
        <svg
          class="h-3 w-3 shrink-0"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="m9 11 3 3L22 4" />
          <path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11" />
        </svg>
        Qase · {totalCases}
      </span>
      {#if mode === "rich"}
        <div class="relative flex items-center">
          <svg
            class="pointer-events-none absolute left-2 h-3 w-3 text-subtle"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <circle cx="11" cy="11" r="8" />
            <path d="m21 21-4.3-4.3" />
          </svg>
          <input
            bind:value={query}
            placeholder="Filter…"
            aria-label="Filter test cases"
            class="h-6 w-36 rounded border border-border bg-bg pr-2 pl-6 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
          />
        </div>
        <div
          class="flex items-center rounded border border-border bg-bg p-0.5 text-[10.5px]"
          role="group"
          aria-label="Filter by priority"
        >
          {#each ["all", "high", "medium", "low"] as p (p)}
            <button
              type="button"
              onclick={() => (priorityFilter = p)}
              aria-pressed={priorityFilter === p}
              class="rounded-sm px-1.5 py-0.5 capitalize transition-colors {priorityFilter === p
                ? p === 'all'
                  ? 'bg-surface text-text'
                  : priorityBadgeClass(p)
                : 'text-subtle hover:text-text'}"
            >
              {p}
            </button>
          {/each}
        </div>
      {/if}
    </div>

    <div class="flex shrink-0 items-center gap-1.5">
      {#if mode === "rich"}
        <button
          type="button"
          onclick={addSuite}
          class="inline-flex h-6 items-center gap-1 rounded border border-border bg-surface px-2 text-[11.5px] text-text hover:bg-hover"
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
          Suite
        </button>
      {/if}
      <button
        type="button"
        onclick={() => void copyJson()}
        class="inline-flex h-6 items-center gap-1 rounded border border-border bg-surface px-2 text-[11.5px] hover:bg-hover {copied
          ? 'text-h2'
          : 'text-muted hover:text-text'}"
        title="Copy Qase JSON"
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
          {#if copied}
            <path d="M20 6 9 17l-5-5" />
          {:else}
            <rect x="9" y="9" width="13" height="13" rx="2" />
            <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
          {/if}
        </svg>
        {copied ? "Copied" : "JSON"}
      </button>
      <div
        class="flex shrink-0 items-center rounded border border-border bg-bg p-0.5 text-[11px]"
        role="group"
        aria-label="Test cases view mode"
      >
        <button
          type="button"
          onclick={() => switchMode("rich")}
          aria-pressed={mode === "rich"}
          class="inline-flex items-center gap-1 rounded-sm px-2 py-0.5 transition-colors {mode ===
          'rich'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
        >
          <svg
            class="h-3 w-3"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.7"
            stroke-linecap="round"
            aria-hidden="true"
          >
            <rect x="3" y="3" width="7" height="7" rx="1" />
            <rect x="14" y="3" width="7" height="7" rx="1" />
            <rect x="3" y="14" width="7" height="7" rx="1" />
            <rect x="14" y="14" width="7" height="7" rx="1" />
          </svg>
          Rich
        </button>
        <button
          type="button"
          onclick={() => switchMode("source")}
          aria-pressed={mode === "source"}
          class="inline-flex items-center gap-1 rounded-sm px-2 py-0.5 transition-colors {mode ===
          'source'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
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
            <path d="m8 9-4 3 4 3M16 9l4 3-4 3M14 5l-4 14" />
          </svg>
          Source
        </button>
      </div>
    </div>
  </div>

  {#if mode === "source"}
    <TextEditor />
  {:else if parseError}
    <div class="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
      <p class="text-[12.5px] text-danger" role="alert">{parseError}</p>
      <button
        type="button"
        onclick={() => switchMode("source")}
        class="h-7 rounded border border-border bg-surface px-3 text-[12px] text-text hover:bg-hover"
      >
        Edit JSON source
      </button>
    </div>
  {:else if !doc || doc.suites.length === 0}
    <div class="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
      <p class="text-[12.5px] text-subtle">No test suites yet.</p>
      <button
        type="button"
        onclick={addSuite}
        class="h-8 rounded bg-accent px-3.5 text-[12.5px] font-medium text-bg hover:opacity-90"
      >
        New suite
      </button>
    </div>
  {:else}
    <div class="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
      {#each doc.suites as suite (suite.id)}
        {@const visibleCases = (suite.cases ?? []).filter(matchesCase)}
        <section class="rounded-md border border-border bg-sidebar/50">
          <!-- Suite header -->
          <div class="flex items-center justify-between gap-2 border-b border-border/70 px-3 py-2">
            <div class="flex min-w-0 flex-1 items-center gap-2">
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
                  d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"
                />
              </svg>
              <span class="shrink-0 font-mono text-[10.5px] text-subtle tabular-nums">
                #{suite.id}
              </span>
              <input
                bind:value={suite.title}
                oninput={commit}
                dir="auto"
                aria-label="Suite title"
                class="min-w-0 flex-1 bg-transparent text-[13.5px] font-semibold text-text focus:outline-none"
              />
              <span
                class="shrink-0 rounded bg-surface px-1.5 py-0.5 text-[10.5px] text-subtle tabular-nums"
              >
                {(suite.cases ?? []).length}
              </span>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <button
                type="button"
                onclick={() => addCase(suite)}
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
                onclick={() => removeSuite(suite.id)}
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
            {#if visibleCases.length === 0}
              <p class="px-3 py-4 text-center text-[12px] text-subtle">No matching cases.</p>
            {:else}
              {#each visibleCases as tc (tc.id)}
                {@const isOpen = !!expandedCases[tc.id]}
                <article class="bg-bg/30">
                  <!-- Compact case header -->
                  <div
                    class="flex items-center gap-2 px-3 py-2 transition-colors hover:bg-hover/40"
                  >
                    <button
                      type="button"
                      onclick={() => toggleCase(tc.id)}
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
                      <span
                        dir="auto"
                        class="min-w-0 flex-1 truncate text-[12.5px] font-medium text-text"
                      >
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
                        onclick={() => removeCase(suite, tc.id)}
                        class="ml-0.5 flex h-6 w-6 items-center justify-center rounded text-subtle hover:bg-hover hover:text-danger"
                        title="Delete case"
                        aria-label="Delete case {tc.id}"
                      >
                        ×
                      </button>
                    </div>
                  </div>

                  <!-- Expanded Qase case editor (pill selectors — zero dropdowns) -->
                  {#if isOpen}
                    <div class="space-y-3 border-t border-border/50 bg-bg/60 px-4 py-3">
                      <input
                        id="case-title-{tc.id}"
                        bind:value={tc.title}
                        oninput={commit}
                        dir="auto"
                        placeholder="Test case title"
                        aria-label="Title"
                        class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[13px] font-medium text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                      />

                      <!-- One-click pill metadata rows (no dropdowns) -->
                      <div class="space-y-2 rounded-md border border-border/60 bg-sidebar/30 p-2.5">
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
                          <span class="w-16 shrink-0 text-[10.5px] font-medium text-subtle">
                            Status
                          </span>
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
                            onclick={() =>
                              setField(tc, "is_flaky", tc.is_flaky === "yes" ? "no" : "yes")}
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
                          <span class="w-16 shrink-0 text-[10.5px] font-medium text-subtle">
                            Auto
                          </span>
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
                                {v === "is-not-automated"
                                  ? "manual"
                                  : v === "to-be-automated"
                                    ? "planned"
                                    : "automated"}
                              </button>
                            {/each}
                          </div>
                        </div>

                        <div class="flex flex-wrap items-center gap-1.5">
                          <span class="w-16 shrink-0 text-[10.5px] font-medium text-subtle">
                            Type
                          </span>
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

                      <!-- Preconditions / Description / Postconditions -->
                      <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
                        <label class="block text-[10.5px] font-medium text-subtle">
                          Preconditions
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
                            class="mt-0.5 w-full resize-y rounded border border-border bg-bg px-2 py-1 text-[12px] text-text focus:border-accent focus:outline-none"
                          ></textarea>
                        </label>
                        <label class="block text-[10.5px] font-medium text-subtle">
                          Description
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
                            class="mt-0.5 w-full resize-y rounded border border-border bg-bg px-2 py-1 text-[12px] text-text focus:border-accent focus:outline-none"
                          ></textarea>
                        </label>
                        <label class="block text-[10.5px] font-medium text-subtle">
                          Postconditions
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
                            class="mt-0.5 w-full resize-y rounded border border-border bg-bg px-2 py-1 text-[12px] text-text focus:border-accent focus:outline-none"
                          ></textarea>
                        </label>
                      </div>

                      <!-- Keyboard-first Steps -->
                      <div>
                        <div class="mb-1.5 flex items-center justify-between gap-2">
                          <div class="flex items-center gap-2">
                            <span class="text-[11px] font-medium text-subtle">Steps</span>
                            <span class="text-[10px] text-subtle/70">
                              Ctrl+Enter or Tab from data → next step
                            </span>
                          </div>
                          <button
                            type="button"
                            onclick={() => addStepAndFocus(tc)}
                            class="rounded border border-border bg-surface px-2 py-0.5 text-[11px] text-text hover:bg-hover"
                          >
                            + Step
                          </button>
                        </div>
                        <div class="space-y-2">
                          {#each tc.steps ?? [] as step, sIdx (sIdx)}
                            <div class="rounded border border-border bg-sidebar/50 p-2">
                              <div class="mb-1.5 flex items-center justify-between">
                                <span
                                  class="inline-flex h-4 min-w-[20px] items-center justify-center rounded bg-surface px-1 font-mono text-[10px] text-subtle tabular-nums"
                                >
                                  {step.position}
                                </span>
                                <button
                                  type="button"
                                  onclick={() => removeStep(tc, sIdx)}
                                  class="rounded px-1.5 text-[11px] text-subtle hover:bg-hover hover:text-danger"
                                  aria-label="Remove step {step.position}"
                                >
                                  ×
                                </button>
                              </div>
                              <div class="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                                <textarea
                                  id="step-action-{tc.id}-{sIdx}"
                                  bind:value={step.action}
                                  oninput={commit}
                                  onkeydown={(e) => handleStepKeydown(e, tc, sIdx)}
                                  rows="2"
                                  dir="auto"
                                  placeholder="Action"
                                  aria-label="Step {step.position} action"
                                  class="w-full resize-y rounded border border-border bg-bg px-2 py-1 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                                ></textarea>
                                <textarea
                                  bind:value={step.expected_result}
                                  oninput={commit}
                                  onkeydown={(e) => handleStepKeydown(e, tc, sIdx)}
                                  rows="2"
                                  dir="auto"
                                  placeholder="Expected result"
                                  aria-label="Step {step.position} expected result"
                                  class="w-full resize-y rounded border border-border bg-bg px-2 py-1 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                                ></textarea>
                              </div>
                              <input
                                bind:value={step.data}
                                oninput={commit}
                                onkeydown={(e) => handleStepKeydown(e, tc, sIdx, true)}
                                dir="auto"
                                placeholder="Input data (Enter / Tab → next step)"
                                aria-label="Step {step.position} data"
                                class="mt-1.5 h-7 w-full rounded border border-border bg-bg px-2 text-[11.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                              />
                            </div>
                          {/each}
                        </div>
                      </div>
                    </div>
                  {/if}
                </article>
              {/each}
            {/if}
          </div>
        </section>
      {/each}
    </div>
  {/if}
</div>
