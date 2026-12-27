<script lang="ts">
  import { untrack } from "svelte";
  import {
    QaseService,
    call,
    type QaseProject,
    type QaseResultInput,
    type QaseSuiteSummary,
  } from "../ipc";
  import { editorStore } from "../state/editor.svelte";
  import { uiStore } from "../state/ui.svelte";
  import QaseSuitePicker from "./QaseSuitePicker.svelte";

  interface Props {
    mode: "pull" | "push";
    relPath: string;
    results?: QaseResultInput[];
    defaultRunTitle?: string;
    onPulled?: (jsonText: string) => void;
    onPushed?: (runId: number, pushedAt: string) => void;
    onClose: () => void;
  }

  let {
    mode,
    relPath,
    results = [],
    defaultRunTitle = "",
    onPulled,
    onPushed,
    onClose,
  }: Props = $props();

  let projectCode = $state("");
  let hasToken = $state(false);
  let connected = $state(false);
  let loading = $state(true);
  let suitesLoading = $state(false);
  let confirmingOverwrite = $state(false);
  let busy = $state(false);
  let error = $state<string | null>(null);
  let statusMsg = $state<string | null>(null);

  let projects = $state<QaseProject[]>([]);
  let suites = $state<QaseSuiteSummary[]>([]);
  let selectedSuiteId = $state(0);
  let suiteSeq = 0;
  let runTitle = $state(
    untrack(() => defaultRunTitle.trim()) ||
      `Bug Vault Run — ${new Date().toISOString().slice(0, 10)}`,
  );

  $effect(() => {
    void init();
  });

  async function init(): Promise<void> {
    loading = true;
    error = null;
    try {
      const cfg = await call(QaseService.GetConfig());
      hasToken = cfg.hasToken;
      projectCode = cfg.defaultProject;
      if (hasToken) {
        projects = (await call(QaseService.ListProjects())) ?? [];
        connected = true;
        if (!projectCode && projects[0]) {
          projectCode = projects[0].code;
        }
        if (mode === "pull" && projectCode) {
          await loadSuites(projectCode);
        }
      }
    } catch (e) {
      connected = false;
      error = e instanceof Error ? e.message : String(e);
    } finally {
      loading = false;
    }
  }

  async function loadSuites(code: string, forceRefresh = false): Promise<void> {
    if (!code) return;
    const seq = ++suiteSeq;
    suitesLoading = true;
    confirmingOverwrite = false;
    error = null;
    suites = [];
    selectedSuiteId = 0;
    try {
      if (forceRefresh) {
        await call(QaseService.InvalidateCache());
      }
      const list = (await call(QaseService.ListSuites(code))) ?? [];
      if (seq === suiteSeq) suites = list;
    } catch (e) {
      if (seq === suiteSeq) error = e instanceof Error ? e.message : String(e);
    } finally {
      if (seq === suiteSeq) suitesLoading = false;
    }
  }

  async function selectProject(code: string): Promise<void> {
    projectCode = code;
    confirmingOverwrite = false;
    error = null;
    if (mode === "pull") {
      await loadSuites(code);
    }
  }

  async function doPull(): Promise<void> {
    if (!projectCode.trim()) {
      error = "Select a Qase project.";
      return;
    }
    busy = true;
    error = null;
    statusMsg = null;
    try {
      const text = await call(QaseService.PullCases(projectCode.trim(), selectedSuiteId, relPath));
      onPulled?.(text);
      try {
        const parsed = JSON.parse(text) as { suites?: { cases?: unknown[]; suites?: unknown[] }[] };
        const countTree = (
          list: { cases?: unknown[]; suites?: unknown[] }[] = [],
        ): [number, number] => {
          let sc = 0;
          let cc = 0;
          for (const s of list) {
            sc++;
            cc += s.cases?.length ?? 0;
            if (Array.isArray(s.suites)) {
              const [cs, ccc] = countTree(s.suites as { cases?: unknown[]; suites?: unknown[] }[]);
              sc += cs;
              cc += ccc;
            }
          }
          return [sc, cc];
        };
        const [suiteCount, caseCount] = countTree(parsed.suites ?? []);
        statusMsg = `Pulled ${caseCount} case${caseCount === 1 ? "" : "s"} across ${suiteCount} suite${suiteCount === 1 ? "" : "s"}.`;
      } catch {
        onClose();
      }
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  async function doPush(): Promise<void> {
    if (!projectCode.trim()) {
      error = "Select a Qase project.";
      return;
    }
    if (!runTitle.trim()) {
      error = "Run title is required.";
      return;
    }
    busy = true;
    error = null;
    statusMsg = null;
    try {
      const res = await call(QaseService.PushRun(projectCode.trim(), runTitle.trim(), 0, results));
      onPushed?.(res.runId, new Date().toISOString());
      statusMsg = `Pushed ${res.pushed} result${res.pushed === 1 ? "" : "s"} to Qase run #${res.runId}.`;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  function openSettings(): void {
    onClose();
    uiStore.settingsOpen = true;
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      e.preventDefault();
      if (!busy) onClose();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

<div
  class="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
  role="dialog"
  aria-modal="true"
  aria-labelledby="qase-sync-title"
>
  <div
    class="max-h-[min(640px,100%)] w-full overflow-y-auto rounded-lg border border-border bg-sidebar p-5 shadow-2xl {mode ===
    'pull'
      ? 'max-w-lg'
      : 'max-w-md'}"
  >
    <div class="mb-3 flex items-center justify-between">
      <h2 id="qase-sync-title" class="text-[15px] font-semibold text-text">
        {mode === "pull" ? "Pull from Qase" : "Push run to Qase"}
      </h2>
      <button
        type="button"
        onclick={onClose}
        class="rounded p-1 text-subtle hover:bg-hover hover:text-text"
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

    {#if loading}
      <p class="py-6 text-center text-[12px] text-subtle">Connecting to Qase…</p>
    {:else if !hasToken}
      <div class="space-y-3 py-2">
        <p class="text-[12.5px] text-muted">
          Add your Qase API token in
          <strong class="text-text">Settings → Plugins → Qase</strong> to pull suites and push test run
          results.
        </p>
        <div class="flex justify-end gap-1.5">
          <button
            type="button"
            onclick={onClose}
            class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text"
          >
            Cancel
          </button>
          <button
            type="button"
            onclick={openSettings}
            class="h-8 rounded bg-accent px-3 text-[12px] font-medium text-bg hover:opacity-90"
          >
            Open Settings
          </button>
        </div>
      </div>
    {:else if !connected}
      <div class="space-y-3 py-2">
        <p class="rounded border border-danger/30 bg-danger/10 px-2.5 py-2 text-[12px] text-danger">
          {error ?? "Could not connect to Qase."}
        </p>
        <div class="flex justify-end gap-1.5">
          <button
            type="button"
            onclick={onClose}
            class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text"
          >
            Close
          </button>
          <button
            type="button"
            onclick={openSettings}
            class="h-8 rounded bg-accent px-3 text-[12px] font-medium text-bg hover:opacity-90"
          >
            Open Settings
          </button>
        </div>
      </div>
    {:else}
      <div class="space-y-3.5">
        <!-- Project selector pills -->
        <div>
          <span class="mb-1.5 block text-[12px] font-medium text-muted">Project</span>
          {#if projects.length > 0}
            <div class="flex flex-wrap gap-1.5">
              {#each projects as p (p.code)}
                <button
                  type="button"
                  onclick={() => void selectProject(p.code)}
                  aria-pressed={projectCode === p.code}
                  class="rounded border px-2 py-1 text-[11.5px] transition-colors {projectCode ===
                  p.code
                    ? 'border-accent bg-surface text-text'
                    : 'border-border bg-bg/60 text-muted hover:text-text'}"
                >
                  <span class="font-mono text-[10.5px] text-accent">{p.code}</span>
                  <span class="ml-1">{p.title}</span>
                </button>
              {/each}
            </div>
          {:else}
            <input
              bind:value={projectCode}
              placeholder="S52"
              onblur={() => {
                if (mode === "pull" && projectCode.trim()) void loadSuites(projectCode.trim());
              }}
              onkeydown={(e) => {
                if (e.key === "Enter" && mode === "pull" && projectCode.trim()) {
                  e.preventDefault();
                  void loadSuites(projectCode.trim());
                }
              }}
              class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[12.5px] text-text uppercase focus:border-accent focus:outline-none"
            />
          {/if}
        </div>

        {#if mode === "pull"}
          <div class="space-y-2">
            <QaseSuitePicker
              {suites}
              loading={suitesLoading}
              {error}
              {selectedSuiteId}
              onSelect={(id) => {
                selectedSuiteId = id;
                confirmingOverwrite = false;
              }}
              onRefresh={() => void loadSuites(projectCode.trim(), true)}
            />
            <p class="text-[11px] text-subtle">
              Replaces <span class="font-mono text-muted">{relPath}</span> with the pulled Qase
              JSON.
              {#if editorStore.dirty}
                <span class="text-danger"> Unsaved local edits will be discarded.</span>
              {/if}
            </p>
          </div>
        {:else}
          <div>
            <label for="qase-run-title" class="mb-1 block text-[12px] font-medium text-muted">
              Run title
            </label>
            <input
              id="qase-run-title"
              dir="auto"
              bind:value={runTitle}
              class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[12.5px] text-text focus:border-accent focus:outline-none"
            />
            <p class="mt-1 text-[11px] text-subtle tabular-nums">
              Will create a new Qase run and upload {results.length} executed result{results.length ===
              1
                ? ""
                : "s"}.
            </p>
          </div>
        {/if}

        {#if error}
          <p
            class="rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
          >
            {error}
          </p>
        {/if}
        {#if statusMsg}
          <p class="rounded border border-h2/30 bg-h2/10 px-2.5 py-1.5 text-[12px] text-h2">
            {statusMsg}
          </p>
        {/if}

        <div class="flex justify-end gap-1.5 pt-1">
          <button
            type="button"
            onclick={onClose}
            class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text"
          >
            {statusMsg ? "Done" : "Cancel"}
          </button>
          {#if !statusMsg}
            {#if mode === "pull" && confirmingOverwrite}
              <button
                type="button"
                disabled={busy || suitesLoading}
                onclick={() => void doPull()}
                class="h-8 rounded bg-danger px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-50"
              >
                {busy ? "Pulling…" : "Overwrite file"}
              </button>
            {:else}
              <button
                type="button"
                disabled={busy || suitesLoading}
                onclick={() => {
                  if (mode === "pull") {
                    confirmingOverwrite = true;
                  } else {
                    void doPush();
                  }
                }}
                class="h-8 rounded bg-accent px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-50"
              >
                {#if busy}
                  {mode === "pull" ? "Pulling…" : "Pushing…"}
                {:else}
                  {mode === "pull" ? "Pull cases" : "Push run"}
                {/if}
              </button>
            {/if}
          {/if}
        </div>
      </div>
    {/if}
  </div>
</div>
