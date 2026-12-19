<script lang="ts">
  import {
    QASE_AUTOMATIONS,
    QASE_BEHAVIORS,
    QASE_LAYERS,
    QASE_PRIORITIES,
    QASE_SEVERITIES,
    QASE_STATUSES,
    QASE_TYPES,
    QASE_YES_NO,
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
  }

  function removeCase(suite: QaseSuite, caseId: number): void {
    suite.cases = (suite.cases ?? []).filter((c) => c.id !== caseId);
    commit();
  }

  function addStep(tc: QaseCase): void {
    tc.steps = [...(tc.steps ?? []), createStep((tc.steps?.length ?? 0) + 1)];
    commit();
  }

  function removeStep(tc: QaseCase, index: number): void {
    tc.steps = renumberSteps((tc.steps ?? []).filter((_, i) => i !== index));
    commit();
  }

  function updateNullableField(
    tc: QaseCase,
    key: "description" | "preconditions" | "postconditions",
    val: string,
  ): void {
    tc[key] = val.trim() === "" ? null : val;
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
  <!-- Compact toolbar -->
  <div
    class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-sidebar/60 px-4 py-1.5"
  >
    <div class="flex flex-wrap items-center gap-2">
      <span
        class="rounded border border-border bg-surface px-2 py-0.5 text-[11px] font-medium text-h1 tabular-nums"
      >
        Qase · {totalCases}
      </span>
      {#if mode === "rich"}
        <input
          bind:value={query}
          placeholder="Filter…"
          aria-label="Filter test cases"
          class="h-6 w-36 rounded border border-border bg-bg px-2 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
        />
        <select
          bind:value={priorityFilter}
          aria-label="Filter by priority"
          class="h-6 rounded border border-border bg-bg px-1.5 text-[11.5px] text-muted focus:border-accent focus:outline-none"
        >
          <option value="all">All priorities</option>
          {#each QASE_PRIORITIES as p (p)}
            <option value={p}>{p}</option>
          {/each}
        </select>
      {/if}
    </div>

    <div class="flex shrink-0 items-center gap-1.5">
      {#if mode === "rich"}
        <button
          type="button"
          onclick={addSuite}
          class="h-6 rounded border border-border bg-surface px-2 text-[11.5px] text-text hover:bg-hover"
        >
          + Suite
        </button>
      {/if}
      <button
        type="button"
        onclick={() => void copyJson()}
        class="h-6 rounded border border-border bg-surface px-2 text-[11.5px] text-muted hover:bg-hover hover:text-text"
        title="Copy Qase JSON"
      >
        {copied ? "Copied" : "Copy JSON"}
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
          class="rounded-sm px-2 py-0.5 transition-colors {mode === 'rich'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
        >
          Rich
        </button>
        <button
          type="button"
          onclick={() => switchMode("source")}
          aria-pressed={mode === "source"}
          class="rounded-sm px-2 py-0.5 transition-colors {mode === 'source'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
        >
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
                class="h-6 rounded border border-border bg-surface px-2 text-[11px] text-text hover:bg-hover"
              >
                + Case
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
                      <span
                        class="rounded bg-surface px-1.5 py-0.5 text-[10px] text-subtle tabular-nums"
                        title="{(tc.steps ?? []).length} steps"
                      >
                        {(tc.steps ?? []).length}s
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

                  <!-- Expanded Qase case editor -->
                  {#if isOpen}
                    <div class="space-y-3 border-t border-border/50 bg-bg/60 px-4 py-3">
                      <div>
                        <label
                          for="case-title-{tc.id}"
                          class="mb-1 block text-[11px] font-medium text-subtle"
                        >
                          Title
                        </label>
                        <input
                          id="case-title-{tc.id}"
                          bind:value={tc.title}
                          oninput={commit}
                          dir="auto"
                          class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[12.5px] text-text focus:border-accent focus:outline-none"
                        />
                      </div>

                      <!-- Metadata grid -->
                      <div class="grid grid-cols-4 gap-2">
                        <label class="text-[10.5px] text-subtle">
                          Priority
                          <select
                            bind:value={tc.priority}
                            onchange={commit}
                            class="mt-0.5 h-7 w-full rounded border border-border bg-bg px-1.5 text-[11.5px] text-text focus:border-accent focus:outline-none"
                          >
                            {#each QASE_PRIORITIES as v (v)}<option value={v}>{v}</option>{/each}
                          </select>
                        </label>
                        <label class="text-[10.5px] text-subtle">
                          Severity
                          <select
                            bind:value={tc.severity}
                            onchange={commit}
                            class="mt-0.5 h-7 w-full rounded border border-border bg-bg px-1.5 text-[11.5px] text-text focus:border-accent focus:outline-none"
                          >
                            {#each QASE_SEVERITIES as v (v)}<option value={v}>{v}</option>{/each}
                          </select>
                        </label>
                        <label class="text-[10.5px] text-subtle">
                          Type
                          <select
                            bind:value={tc.type}
                            onchange={commit}
                            class="mt-0.5 h-7 w-full rounded border border-border bg-bg px-1.5 text-[11.5px] text-text focus:border-accent focus:outline-none"
                          >
                            {#each QASE_TYPES as v (v)}<option value={v}>{v}</option>{/each}
                          </select>
                        </label>
                        <label class="text-[10.5px] text-subtle">
                          Behavior
                          <select
                            bind:value={tc.behavior}
                            onchange={commit}
                            class="mt-0.5 h-7 w-full rounded border border-border bg-bg px-1.5 text-[11.5px] text-text focus:border-accent focus:outline-none"
                          >
                            {#each QASE_BEHAVIORS as v (v)}<option value={v}>{v}</option>{/each}
                          </select>
                        </label>
                        <label class="text-[10.5px] text-subtle">
                          Automation
                          <select
                            bind:value={tc.automation}
                            onchange={commit}
                            class="mt-0.5 h-7 w-full rounded border border-border bg-bg px-1.5 text-[11.5px] text-text focus:border-accent focus:outline-none"
                          >
                            {#each QASE_AUTOMATIONS as v (v)}<option value={v}>{v}</option>{/each}
                          </select>
                        </label>
                        <label class="text-[10.5px] text-subtle">
                          Status
                          <select
                            bind:value={tc.status}
                            onchange={commit}
                            class="mt-0.5 h-7 w-full rounded border border-border bg-bg px-1.5 text-[11.5px] text-text focus:border-accent focus:outline-none"
                          >
                            {#each QASE_STATUSES as v (v)}<option value={v}>{v}</option>{/each}
                          </select>
                        </label>
                        <label class="text-[10.5px] text-subtle">
                          Layer
                          <select
                            bind:value={tc.layer}
                            onchange={commit}
                            class="mt-0.5 h-7 w-full rounded border border-border bg-bg px-1.5 text-[11.5px] text-text focus:border-accent focus:outline-none"
                          >
                            {#each QASE_LAYERS as v (v)}<option value={v}>{v}</option>{/each}
                          </select>
                        </label>
                        <label class="text-[10.5px] text-subtle">
                          Flaky
                          <select
                            bind:value={tc.is_flaky}
                            onchange={commit}
                            class="mt-0.5 h-7 w-full rounded border border-border bg-bg px-1.5 text-[11.5px] text-text focus:border-accent focus:outline-none"
                          >
                            {#each QASE_YES_NO as v (v)}<option value={v}>{v}</option>{/each}
                          </select>
                        </label>
                      </div>

                      <!-- Preconditions / Description / Postconditions -->
                      <div class="space-y-2">
                        <label class="block text-[11px] font-medium text-subtle">
                          Preconditions
                          <textarea
                            value={tc.preconditions ?? ""}
                            oninput={(e) =>
                              updateNullableField(
                                tc,
                                "preconditions",
                                (e.currentTarget as HTMLTextAreaElement).value,
                              )}
                            rows="2"
                            dir="auto"
                            class="mt-0.5 w-full resize-y rounded border border-border bg-bg px-2.5 py-1.5 text-[12px] text-text focus:border-accent focus:outline-none"
                          ></textarea>
                        </label>
                        <label class="block text-[11px] font-medium text-subtle">
                          Description
                          <textarea
                            value={tc.description ?? ""}
                            oninput={(e) =>
                              updateNullableField(
                                tc,
                                "description",
                                (e.currentTarget as HTMLTextAreaElement).value,
                              )}
                            rows="2"
                            dir="auto"
                            class="mt-0.5 w-full resize-y rounded border border-border bg-bg px-2.5 py-1.5 text-[12px] text-text focus:border-accent focus:outline-none"
                          ></textarea>
                        </label>
                        <label class="block text-[11px] font-medium text-subtle">
                          Postconditions
                          <textarea
                            value={tc.postconditions ?? ""}
                            oninput={(e) =>
                              updateNullableField(
                                tc,
                                "postconditions",
                                (e.currentTarget as HTMLTextAreaElement).value,
                              )}
                            rows="2"
                            dir="auto"
                            class="mt-0.5 w-full resize-y rounded border border-border bg-bg px-2.5 py-1.5 text-[12px] text-text focus:border-accent focus:outline-none"
                          ></textarea>
                        </label>
                      </div>

                      <!-- Steps -->
                      <div>
                        <div class="mb-1.5 flex items-center justify-between">
                          <span class="text-[11px] font-medium text-subtle">Steps</span>
                          <button
                            type="button"
                            onclick={() => addStep(tc)}
                            class="rounded border border-border bg-surface px-2 py-0.5 text-[11px] text-text hover:bg-hover"
                          >
                            + Step
                          </button>
                        </div>
                        <div class="space-y-2">
                          {#each tc.steps ?? [] as step, sIdx (sIdx)}
                            <div class="rounded border border-border bg-sidebar/50 p-2">
                              <div class="mb-1.5 flex items-center justify-between">
                                <span class="font-mono text-[10.5px] text-subtle tabular-nums">
                                  Step {step.position}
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
                                  bind:value={step.action}
                                  oninput={commit}
                                  rows="2"
                                  dir="auto"
                                  placeholder="Action"
                                  aria-label="Step {step.position} action"
                                  class="w-full resize-y rounded border border-border bg-bg px-2 py-1 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                                ></textarea>
                                <textarea
                                  bind:value={step.expected_result}
                                  oninput={commit}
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
                                dir="auto"
                                placeholder="Input data (optional)"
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
