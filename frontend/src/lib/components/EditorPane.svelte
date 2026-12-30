<script module lang="ts">
  type MarkdownEditorCmp = (typeof import("./MarkdownEditor.svelte"))["default"];
  type QaseCasesEditorCmp = (typeof import("./QaseCasesEditor.svelte"))["default"];
  type HtmlViewerCmp = (typeof import("./HtmlViewer.svelte"))["default"];
  type TestDashboardCmp = (typeof import("./TestDashboard.svelte"))["default"];

  let resolvedMarkdown = $state.raw<MarkdownEditorCmp | null>(null);
  let resolvedQase = $state.raw<QaseCasesEditorCmp | null>(null);
  let resolvedHtml = $state.raw<HtmlViewerCmp | null>(null);
  let resolvedTest = $state.raw<TestDashboardCmp | null>(null);

  let mdMod: Promise<MarkdownEditorCmp> | null = null;
  let qaseMod: Promise<QaseCasesEditorCmp> | null = null;
  let htmlMod: Promise<HtmlViewerCmp> | null = null;
  let testMod: Promise<TestDashboardCmp> | null = null;

  function loadMarkdown(): Promise<MarkdownEditorCmp> {
    return (mdMod ??= import("./MarkdownEditor.svelte").then((m) => {
      resolvedMarkdown = m.default;
      return m.default;
    }));
  }
  function loadQase(): Promise<QaseCasesEditorCmp> {
    return (qaseMod ??= import("./QaseCasesEditor.svelte").then((m) => {
      resolvedQase = m.default;
      return m.default;
    }));
  }
  function loadHtml(): Promise<HtmlViewerCmp> {
    return (htmlMod ??= import("./HtmlViewer.svelte").then((m) => {
      resolvedHtml = m.default;
      return m.default;
    }));
  }
  function loadTest(): Promise<TestDashboardCmp> {
    return (testMod ??= import("./TestDashboard.svelte").then((m) => {
      resolvedTest = m.default;
      return m.default;
    }));
  }

  export async function preloadLazyEditors(): Promise<void> {
    await Promise.all([loadMarkdown(), loadQase(), loadHtml(), loadTest()]);
  }
</script>

<script lang="ts">
  import { editorStore } from "../state/editor.svelte";
  import { vaultStore } from "../state/vault.svelte";
  import BugTracker from "./BugTracker.svelte";
  import ContextMenu, { type MenuItem } from "./ContextMenu.svelte";
  import FileIcon from "./FileIcon.svelte";
  import TaskTracker from "./TaskTracker.svelte";
  import TextEditor from "./TextEditor.svelte";
  import ImageViewer from "./ImageViewer.svelte";

  function formatBytes(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  }

  function selectTab(relPath: string): void {
    vaultStore.selectNode(relPath);
    void editorStore.open(relPath);
  }

  async function closeTab(relPath: string): Promise<void> {
    await editorStore.closeTab(relPath);
    vaultStore.selectedPath = editorStore.file?.relPath ?? null;
  }

  let tabCtxMenu = $state<{ x: number; y: number; relPath: string } | null>(null);

  async function closeOtherTabs(keepRelPath: string): Promise<void> {
    const others = editorStore.tabs.map((t) => t.relPath).filter((p) => p !== keepRelPath);
    for (const p of others) {
      await editorStore.closeTab(p);
    }
    vaultStore.selectedPath = editorStore.file?.relPath ?? null;
  }

  async function closeAllTabs(): Promise<void> {
    const all = editorStore.tabs.map((t) => t.relPath);
    for (const p of all) {
      await editorStore.closeTab(p);
    }
    vaultStore.selectedPath = null;
  }

  const tabCtxMenuItems = $derived.by((): MenuItem[] => {
    const m = tabCtxMenu;
    if (!m) return [];
    const relPath = m.relPath;
    const isSource = relPath.startsWith("@src/");
    return [
      {
        kind: "action",
        label: "Close",
        icon: "clear",
        shortcut: "Ctrl+W",
        onSelect: () => void closeTab(relPath),
      },
      {
        kind: "action",
        label: "Close others",
        icon: "clear",
        disabled: editorStore.tabs.length <= 1,
        onSelect: () => void closeOtherTabs(relPath),
      },
      {
        kind: "action",
        label: "Close all",
        icon: "clear",
        onSelect: () => void closeAllTabs(),
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Copy relative path",
        icon: "copy",
        onSelect: () => void navigator.clipboard.writeText(relPath).catch(() => {}),
      },
      ...(!isSource
        ? [
            {
              kind: "action" as const,
              label: "Reveal in Explorer",
              icon: "folder" as const,
              onSelect: () => void vaultStore.openInExplorer(relPath),
            },
          ]
        : []),
    ];
  });
</script>

{#if editorStore.loading && !editorStore.file}
  <div class="flex h-full items-center justify-center text-[12.5px] text-subtle">Loading…</div>
{:else if editorStore.saveError && !editorStore.file}
  <div class="flex h-full items-center justify-center p-8 text-[12.5px] text-danger">
    {editorStore.saveError}
  </div>
{:else if editorStore.file}
  {@const file = editorStore.file}
  <div class="flex min-h-0 flex-1 flex-col">
    <!-- Top tab bar -->
    <div
      class="flex h-[38px] shrink-0 items-stretch justify-between gap-2 border-b border-border bg-sidebar/70"
    >
      <div
        class="flex min-w-0 flex-1 items-stretch overflow-x-auto"
        role="tablist"
        aria-label="Open files"
      >
        {#each editorStore.tabs as tab (tab.relPath)}
          {@const active = tab.relPath === file.relPath}
          <div
            role="presentation"
            class="group flex max-w-[200px] min-w-[96px] shrink-0 items-center border-r border-border/60 pr-1 text-[12px] transition-colors {active
              ? 'border-b-2 border-b-accent bg-bg text-text'
              : 'text-muted hover:bg-hover/50 hover:text-text'}"
            onauxclick={(e) => {
              if (e.button === 1) {
                e.preventDefault();
                void closeTab(tab.relPath);
              }
            }}
            oncontextmenu={(e) => {
              if (e.shiftKey) return;
              e.preventDefault();
              tabCtxMenu = { x: e.clientX, y: e.clientY, relPath: tab.relPath };
            }}
          >
            <button
              type="button"
              role="tab"
              aria-selected={active}
              onclick={() => selectTab(tab.relPath)}
              title={tab.relPath}
              class="flex h-full min-w-0 flex-1 items-center gap-1.5 pr-1 pl-2.5 text-left"
            >
              <FileIcon name={tab.name} class="h-3.5 w-3.5" />
              <span dir="auto" class="truncate">{tab.name}</span>
              {#if tab.dirty}
                <span
                  class="h-1.5 w-1.5 shrink-0 rounded-full bg-accent"
                  title="Unsaved changes"
                  aria-label="Unsaved changes"
                ></span>
              {/if}
            </button>
            <button
              type="button"
              onclick={() => void closeTab(tab.relPath)}
              class="flex h-5 w-5 shrink-0 items-center justify-center rounded text-subtle transition-colors hover:bg-hover hover:text-text {active
                ? 'opacity-70 hover:opacity-100'
                : 'pointer-events-none opacity-0 group-hover:pointer-events-auto group-hover:opacity-100 focus:pointer-events-auto focus:opacity-100'}"
              title="Close tab"
              aria-label="Close {tab.name}"
            >
              ×
            </button>
          </div>
        {/each}
      </div>

      <div class="flex shrink-0 items-center gap-1.5 pr-3">
        <span class="text-[11px] text-subtle">
          {#if editorStore.saving}
            Saving…
          {:else if editorStore.savedAt && !editorStore.dirty}
            Saved
          {/if}
        </span>

        <button
          type="button"
          onclick={() => editorStore.copyCurrent()}
          class="flex h-6 w-6 items-center justify-center rounded border border-border bg-surface transition-colors hover:bg-hover {editorStore.copied
            ? 'text-h2'
            : 'text-muted hover:text-text'}"
          title={file.kind === "markdown" ||
          file.kind === "bugs" ||
          file.kind === "tasks" ||
          file.kind === "cases" ||
          file.kind === "html" ||
          file.kind === "text"
            ? "Copy contents"
            : "Copy path"}
          aria-label={editorStore.copied ? "Copied" : "Copy"}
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
            {#if editorStore.copied}
              <path d="M20 6 9 17l-5-5" />
            {:else}
              <rect x="9" y="9" width="13" height="13" rx="2" />
              <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
            {/if}
          </svg>
        </button>

        {#if file.kind === "markdown" || file.kind === "bugs" || file.kind === "tasks" || file.kind === "cases" || file.kind === "html" || file.kind === "text"}
          <button
            type="button"
            onclick={() => editorStore.saveNow()}
            disabled={!editorStore.dirty || editorStore.saving}
            class="flex h-6 w-6 items-center justify-center rounded border border-border bg-surface text-muted transition-colors hover:bg-hover hover:text-text disabled:opacity-35"
            title="Save (Ctrl+S)"
            aria-label="Save"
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
              <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z" />
              <path d="M17 21v-8H7v8M7 3v5h8" />
            </svg>
          </button>
        {/if}
      </div>
    </div>

    {#if editorStore.externalConflict}
      <div
        class="flex shrink-0 items-center justify-between gap-3 border-b border-accent/30 bg-accent/10 px-4 py-1 text-[11.5px] text-text"
        role="status"
      >
        <span class="min-w-0 truncate">{editorStore.externalConflict}</span>
        <div class="flex shrink-0 items-center gap-2">
          <button
            type="button"
            onclick={() => void editorStore.reloadCurrent()}
            class="underline hover:opacity-80"
          >
            Reload
          </button>
          <button
            type="button"
            onclick={() => editorStore.dismissExternalConflict()}
            class="text-muted underline hover:text-text"
          >
            Keep
          </button>
        </div>
      </div>
    {/if}

    {#if editorStore.saveError}
      <div
        class="flex shrink-0 items-center justify-between gap-3 border-b border-danger/30 bg-danger/10 px-4 py-1 text-[11.5px] text-danger"
        role="alert"
      >
        <span class="min-w-0 truncate">{editorStore.saveError}</span>
        <div class="flex shrink-0 items-center gap-2">
          {#if editorStore.dirty}
            <button
              type="button"
              onclick={() => void editorStore.saveNow()}
              class="underline hover:opacity-80"
            >
              Retry
            </button>
          {/if}
          <button
            type="button"
            onclick={() => (editorStore.saveError = null)}
            aria-label="Dismiss error"
            class="opacity-70 hover:opacity-100"
          >
            ×
          </button>
        </div>
      </div>
    {/if}

    {#key file.relPath}
      <div class="bv-anim-editor-swap flex min-h-0 flex-1 flex-col">
        {#if file.kind === "markdown"}
          {#if resolvedMarkdown}
            {@const MarkdownEditor = resolvedMarkdown}
            <MarkdownEditor />
          {:else}
            {#await loadMarkdown()}
              <div class="flex h-full items-center justify-center text-[12.5px] text-subtle">
                Loading editor…
              </div>
            {:then MarkdownEditor}
              <MarkdownEditor />
            {/await}
          {/if}
        {:else if file.kind === "bugs"}
          <BugTracker />
        {:else if file.kind === "tasks"}
          <TaskTracker />
        {:else if file.kind === "cases"}
          {#if resolvedQase}
            {@const QaseCasesEditor = resolvedQase}
            <QaseCasesEditor />
          {:else}
            {#await loadQase()}
              <div class="flex h-full items-center justify-center text-[12.5px] text-subtle">
                Loading cases…
              </div>
            {:then QaseCasesEditor}
              <QaseCasesEditor />
            {/await}
          {/if}
        {:else if file.kind === "html"}
          {#if resolvedHtml}
            {@const HtmlViewer = resolvedHtml}
            <HtmlViewer {file} />
          {:else}
            {#await loadHtml()}
              <div class="flex h-full items-center justify-center text-[12.5px] text-subtle">
                Loading preview…
              </div>
            {:then HtmlViewer}
              <HtmlViewer {file} />
            {/await}
          {/if}
        {:else if file.kind === "text"}
          <TextEditor />
        {:else if file.kind === "image"}
          <ImageViewer {file} />
        {:else if file.kind === "test"}
          {#if resolvedTest}
            {@const TestDashboard = resolvedTest}
            <TestDashboard relPath={file.relPath} />
          {:else}
            {#await loadTest()}
              <div class="flex h-full items-center justify-center text-[12.5px] text-subtle">
                Loading dashboard…
              </div>
            {:then TestDashboard}
              <TestDashboard relPath={file.relPath} />
            {/await}
          {/if}
        {:else}
          <div class="flex h-full flex-col items-center justify-center gap-1.5 p-8 text-center">
            <div class="text-[13px] font-medium text-text">{file.name}</div>
            <div class="font-mono text-[11.5px] text-subtle">
              Binary file · {formatBytes(file.size)}
            </div>
          </div>
        {/if}
      </div>
    {/key}
  </div>
{/if}

{#if tabCtxMenu && tabCtxMenuItems.length > 0}
  <ContextMenu
    x={tabCtxMenu.x}
    y={tabCtxMenu.y}
    items={tabCtxMenuItems}
    label="Tab actions"
    onClose={() => (tabCtxMenu = null)}
  />
{/if}
