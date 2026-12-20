<script lang="ts">
  import { onMount } from "svelte";
  import { TestState, VaultService, call, type TestCase, type TestFileReport } from "../ipc";
  import { editorStore } from "../state/editor.svelte";
  import FilterPopover from "./FilterPopover.svelte";
  import TestSuiteBlock from "./TestSuiteBlock.svelte";
  import TextEditor from "./TextEditor.svelte";

  interface Props {
    relPath: string;
  }

  let { relPath }: Props = $props();

  let mode = $state<"rich" | "source">("rich");
  let sourceLoaded = $state(false);
  let sourceLoading = $state(false);
  let sourceError = $state<string | null>(null);
  let report = $state<TestFileReport | null>(null);
  let loading = $state(true);
  let error = $state<string | null>(null);
  let query = $state("");
  let stateFilter = $state<"all" | "skipped">("all");
  let tagFilter = $state<string | null>(null);
  let loadSeq = 0;
  let sourceSeq = 0;
  let lastExternalVersion = editorStore.externalVersion;

  $effect(() => {
    const version = editorStore.externalVersion;
    if (version === lastExternalVersion) return;
    lastExternalVersion = version;
    if (mode === "rich") {
      void load();
    }
  });

  async function loadSource(): Promise<void> {
    const seq = ++sourceSeq;
    sourceLoading = true;
    sourceError = null;
    try {
      const raw = await call(VaultService.ReadRawText(relPath));
      if (seq !== sourceSeq || mode !== "source") return;
      editorStore.setLoadedText(relPath, raw);
      sourceLoaded = true;
    } catch (e) {
      if (seq !== sourceSeq || mode !== "source") return;
      sourceError = e instanceof Error ? e.message : String(e);
    } finally {
      if (seq === sourceSeq) sourceLoading = false;
    }
  }

  async function switchMode(next: "rich" | "source"): Promise<void> {
    if (next === mode) return;
    if (next === "source") {
      mode = "source";
      sourceError = null;
      if (!sourceLoaded) {
        await loadSource();
      }
      return;
    }

    // Cancel any in-flight source load.
    sourceSeq++;
    sourceLoading = false;
    sourceError = null;

    // Returning to Rich: save any edits first so the dashboard reflects them live.
    if (editorStore.dirty) {
      await editorStore.saveNow();
    }
    mode = "rich";
    await load();
  }

  async function load(): Promise<void> {
    const seq = ++loadSeq;
    loading = true;
    error = null;
    try {
      const next = await call(VaultService.ParseTestFile(relPath));
      if (seq !== loadSeq) return;
      report = next;
      if (mode === "rich" && !editorStore.dirty) {
        sourceLoaded = false;
      }
    } catch (e) {
      if (seq !== loadSeq) return;
      error = e instanceof Error ? e.message : String(e);
    } finally {
      if (seq === loadSeq) loading = false;
    }
  }

  onMount(() => {
    void load();
  });

  function matches(tc: TestCase): boolean {
    if (stateFilter === "skipped" && tc.state !== TestState.StateSkipped) {
      return false;
    }
    if (tagFilter && !(tc.tags ?? []).includes(tagFilter)) {
      return false;
    }
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return (
      tc.title.toLowerCase().includes(q) ||
      tc.description.toLowerCase().includes(q) ||
      (tc.tags ?? []).some((t) => t.toLowerCase().includes(q)) ||
      (tc.steps ?? []).some((s) => s.toLowerCase().includes(q))
    );
  }

  const topTests = $derived((report?.tests ?? []).filter(matches));
  const suites = $derived(report?.suites ?? []);
  const tags = $derived(report?.tags ?? []);
</script>

<div class="flex min-h-0 flex-1 flex-col bg-bg">
  {#if loading}
    <div class="flex h-full items-center justify-center text-[12.5px] text-subtle">
      Reading tests…
    </div>
  {:else if error}
    <div class="flex h-full items-center justify-center p-8 text-[12.5px] text-danger">
      {error}
    </div>
  {:else if report}
    <!-- Summary & filter bar -->
    <div
      class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-sidebar/60 px-4 py-2"
    >
      <div class="flex flex-wrap items-center gap-2">
        <span
          class="inline-flex items-center gap-1.5 rounded border border-border bg-surface px-2 py-0.5 font-mono text-[11px] font-medium {report.language ===
          'py'
            ? 'text-h2'
            : report.language === 'jmx'
              ? 'text-h3'
              : 'text-h1'}"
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
            {#if report.language === "jmx"}
              <path d="M12 14l4-4" />
              <path d="M3.34 19a10 10 0 1 1 17.32 0" />
            {:else}
              <path d="M10 2v7.31L4.69 18.2A2 2 0 0 0 6.4 21h11.2a2 2 0 0 0 1.71-2.8L14 9.31V2" />
              <path d="M8.5 2h7" />
            {/if}
          </svg>
          {report.language === "py"
            ? "Playwright · Python"
            : report.language === "jmx"
              ? "JMeter · JMX"
              : "Playwright · TS"}
        </span>
        <span class="font-mono text-[11.5px] text-muted">
          {report.total}
          {report.language === "jmx"
            ? report.total === 1
              ? "sampler"
              : "samplers"
            : report.total === 1
              ? "test"
              : "tests"}
        </span>
        {#if report.skipped > 0}
          <span class="font-mono text-[11.5px] text-h3">
            · {report.skipped} skipped
          </span>
        {/if}
      </div>

      <div class="flex flex-wrap items-center gap-1.5">
        <input
          bind:value={query}
          placeholder={report.language === "jmx" ? "Filter samplers…" : "Filter tests…"}
          aria-label={report.language === "jmx" ? "Filter samplers" : "Filter tests"}
          class="h-6 w-40 rounded border border-border bg-bg px-2 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
        />

        <FilterPopover
          activeCount={(stateFilter !== "all" ? 1 : 0) + (tagFilter !== null ? 1 : 0)}
          align="end"
          onReset={() => {
            stateFilter = "all";
            tagFilter = null;
          }}
        >
          <div>
            <span class="mb-1.5 block text-[11px] font-medium text-subtle">State</span>
            <div
              class="grid grid-cols-2 gap-1 rounded-md border border-border bg-bg p-0.5 text-[11px]"
              role="group"
              aria-label="Filter test state"
            >
              <button
                type="button"
                onclick={() => (stateFilter = "all")}
                aria-pressed={stateFilter === "all"}
                class="rounded-sm px-2 py-1 {stateFilter === 'all'
                  ? 'bg-surface text-text'
                  : 'text-subtle hover:text-text'}"
              >
                All
              </button>
              <button
                type="button"
                onclick={() => (stateFilter = "skipped")}
                aria-pressed={stateFilter === "skipped"}
                class="rounded-sm px-2 py-1 {stateFilter === 'skipped'
                  ? 'bg-surface text-h3'
                  : 'text-subtle hover:text-text'}"
              >
                Skipped
              </button>
            </div>
          </div>
          {#if tagFilter}
            <div class="flex items-center justify-between text-[11px]">
              <span class="text-subtle">Tag: <span class="text-text">{tagFilter}</span></span>
              <button
                type="button"
                onclick={() => (tagFilter = null)}
                class="text-accent hover:underline"
              >
                Clear
              </button>
            </div>
          {/if}
        </FilterPopover>

        <button
          type="button"
          onclick={() => void load()}
          class="flex h-6 w-6 items-center justify-center rounded border border-border bg-surface text-muted transition-colors hover:bg-hover hover:text-text"
          title="Refresh tests"
          aria-label="Refresh tests"
        >
          <svg
            class="h-3.5 w-3.5"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.6"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M21 12a9 9 0 1 1-2.64-6.36" />
            <path d="M21 3v6h-6" />
          </svg>
        </button>

        <div
          class="flex shrink-0 items-center rounded border border-border bg-bg p-0.5 text-[11px]"
          role="group"
          aria-label="Test view mode"
        >
          <button
            type="button"
            onclick={() => void switchMode("rich")}
            aria-pressed={mode === "rich"}
            class="rounded-sm px-2 py-0.5 transition-colors {mode === 'rich'
              ? 'bg-surface text-text'
              : 'text-subtle hover:text-text'}"
          >
            Rich
          </button>
          <button
            type="button"
            onclick={() => void switchMode("source")}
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
      {#if sourceLoading}
        <div class="flex h-full items-center justify-center text-[12.5px] text-subtle">
          Loading source…
        </div>
      {:else if sourceError}
        <div class="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
          <p class="text-[12.5px] text-danger" role="alert">{sourceError}</p>
          <div class="flex gap-2">
            <button
              type="button"
              onclick={() => void loadSource()}
              class="h-7 rounded border border-border bg-surface px-3 text-[12px] text-text hover:bg-hover"
            >
              Retry
            </button>
            <button
              type="button"
              onclick={() => void switchMode("rich")}
              class="h-7 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text"
            >
              Back to Rich
            </button>
          </div>
        </div>
      {:else}
        <TextEditor />
      {/if}
    {:else}
      {#if tags.length > 0}
        <div
          class="flex shrink-0 flex-wrap items-center gap-1.5 border-b border-border/60 px-4 py-1.5"
        >
          {#each tags as tag (tag)}
            <button
              type="button"
              onclick={() => (tagFilter = tagFilter === tag ? null : tag)}
              aria-pressed={tagFilter === tag}
              class="rounded px-2 py-0.5 font-mono text-[11px] transition-colors {tagFilter === tag
                ? 'bg-italic/20 text-italic'
                : 'bg-surface text-muted hover:text-text'}"
            >
              {tag}
            </button>
          {/each}
        </div>
      {/if}

      <!-- Suites and tests -->
      <div class="min-h-0 flex-1 overflow-y-auto px-5 py-4">
        {#if report.total === 0}
          <p class="py-12 text-center text-[12.5px] text-subtle">
            No {report.language === "jmx" ? "samplers" : "tests"} detected in {report.name}.
          </p>
        {:else}
          <div class="space-y-3">
            {#if topTests.length > 0}
              <section
                class="rounded-md border border-border bg-sidebar/50 p-2"
                aria-label="Top-level tests"
              >
                {#each topTests as tc (tc.id)}
                  <article class="rounded px-2.5 py-2 transition-colors hover:bg-hover/40">
                    <div class="flex flex-wrap items-center gap-2">
                      <span
                        class="h-2 w-2 shrink-0 rounded-full {tc.state === TestState.StateSkipped
                          ? 'bg-h3'
                          : 'bg-subtle'}"
                        aria-hidden="true"
                      ></span>
                      <span class="text-[13px] font-medium text-text">{tc.title}</span>
                      {#if tc.only}
                        <span
                          class="rounded bg-accent/15 px-1.5 py-0.5 font-mono text-[10px] text-accent"
                        >
                          only
                        </span>
                      {/if}
                      {#if tc.state === TestState.StateSkipped}
                        <span class="rounded bg-h3/15 px-1.5 py-0.5 text-[10.5px] text-h3">
                          skipped{tc.skipReason ? `: ${tc.skipReason}` : ""}
                        </span>
                      {/if}
                      {#each tc.tags ?? [] as tag (tag)}
                        <span
                          class="rounded bg-surface px-1.5 py-0.5 font-mono text-[10.5px] text-italic"
                        >
                          {tag}
                        </span>
                      {/each}
                      <span class="ml-auto font-mono text-[10.5px] text-subtle">L{tc.line}</span>
                    </div>
                    {#if tc.description}
                      <p class="mt-1 pl-4 text-[12px] text-muted">{tc.description}</p>
                    {/if}
                    {#if tc.steps && tc.steps.length > 0}
                      <ol class="mt-1.5 space-y-0.5 pl-4 text-[12px] text-muted">
                        {#each tc.steps as step, idx (idx)}
                          <li class="flex items-start gap-2">
                            <span class="w-4 shrink-0 font-mono text-[11px] text-subtle">
                              {idx + 1}.
                            </span>
                            <span>{step}</span>
                          </li>
                        {/each}
                      </ol>
                    {/if}
                  </article>
                {/each}
              </section>
            {/if}

            {#each suites as suite (suite.name + ":" + suite.line)}
              <TestSuiteBlock {suite} depth={0} {matches} />
            {/each}
          </div>
        {/if}
      </div>
    {/if}
  {/if}
</div>
