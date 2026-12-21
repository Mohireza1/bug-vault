<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { AppService, call, onFileChanged, type AppInfo, type TreeNode } from "./lib/ipc";
  import { uiStore } from "./lib/state/ui.svelte";
  import { vaultStore } from "./lib/state/vault.svelte";
  import { editorStore } from "./lib/state/editor.svelte";
  import { standardsStore } from "./lib/state/standards.svelte";
  import { pluginsStore } from "./lib/state/plugins.svelte";
  import { gitStore } from "./lib/state/git.svelte";
  import { statsStore } from "./lib/state/stats.svelte";
  import { keybindingsStore } from "./lib/state/keybindings.svelte";
  import VaultSwitcher from "./lib/components/VaultSwitcher.svelte";
  import FileTree from "./lib/components/FileTree.svelte";
  import EditorPane from "./lib/components/EditorPane.svelte";
  import StandardsView from "./lib/components/StandardsView.svelte";
  import FinishProjectModal from "./lib/components/FinishProjectModal.svelte";
  import GitPanel from "./lib/components/GitPanel.svelte";
  import StatsModal from "./lib/components/StatsModal.svelte";
  import StatsHUD from "./lib/components/StatsHUD.svelte";
  import ShipCelebration from "./lib/components/ShipCelebration.svelte";
  import PixelSprite from "./lib/components/PixelSprite.svelte";
  import NewVaultModal from "./lib/components/NewVaultModal.svelte";
  import SettingsModal from "./lib/components/SettingsModal.svelte";
  import TutorialModal from "./lib/components/TutorialModal.svelte";
  import WelcomeView from "./lib/components/WelcomeView.svelte";

  let info = $state<AppInfo | null>(null);
  let resizing = $state(false);

  function findNode(nodes: TreeNode[], relPath: string): TreeNode | null {
    for (const n of nodes) {
      if (n.relPath === relPath) return n;
      if (n.isDir && n.children) {
        const hit = findNode(n.children, relPath);
        if (hit) return hit;
      }
    }
    return null;
  }

  $effect(() => {
    const active = vaultStore.activePath;
    if (!active) {
      standardsStore.clear();
      gitStore.clear();
      return;
    }
    void standardsStore.load();
    if (pluginsStore.isEnabled("git")) {
      void gitStore.refresh();
    }
  });

  $effect(() => {
    const selected = vaultStore.selectedPath;
    if (!vaultStore.activePath || !selected) {
      untrack(() => editorStore.close());
      return;
    }
    const isFileSource = vaultStore.sources.some(
      (s) => !s.isDir && !s.missing && `@src/${s.id}` === selected,
    );
    const node =
      findNode(vaultStore.tree, selected) ??
      vaultStore.sources.reduce<TreeNode | null>(
        (hit, s) => hit ?? findNode(s.children ?? [], selected),
        null,
      );
    if (isFileSource || (node && !node.isDir)) {
      untrack(() => {
        standardsStore.viewOpen = false;
        void editorStore.open(selected);
      });
    }
  });

  onMount(() => {
    uiStore.apply();
    vaultStore.setBeforeVaultChange(() => editorStore.saveNow());
    vaultStore.setTabHandlers(
      (oldRel, newRel) => editorStore.handleRename(oldRel, newRel),
      (prefix) => editorStore.closeByPrefix(prefix),
    );
    const unsubFileChanged = onFileChanged((ev) => {
      void editorStore.handleExternalChange(ev.relPath, ev.deleted);
    });
    void Promise.all([
      vaultStore.load(),
      pluginsStore.load().then(() => {
        if (pluginsStore.isEnabled("qa-stats")) void statsStore.load();
      }),
      call(AppService.Info())
        .then((i) => (info = i))
        .catch(() => {}),
    ]);
    return () => {
      unsubFileChanged();
    };
  });

  function startResize(e: MouseEvent): void {
    if (e.button !== 0) return;
    e.preventDefault();
    resizing = true;
  }

  function handleMouseMove(e: MouseEvent): void {
    if (!resizing) return;
    if ((e.buttons & 1) === 0) {
      resizing = false;
      return;
    }
    uiStore.setSidebarWidth(e.clientX / (uiStore.scale || 1));
  }

  function stopResize(): void {
    resizing = false;
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (e.key === "F1") {
      e.preventDefault();
      uiStore.openTutorial();
      return;
    }
    if (document.querySelector("[data-recording-keybinding='true']")) return;

    if (keybindingsStore.matches("newVault", e)) {
      e.preventDefault();
      vaultStore.newModalOpen = true;
    } else if (keybindingsStore.matches("toggleSidebar", e)) {
      e.preventDefault();
      uiStore.toggleSidebar();
    } else if (keybindingsStore.matches("settings", e)) {
      e.preventDefault();
      uiStore.settingsOpen = !uiStore.settingsOpen;
    } else if (keybindingsStore.matches("save", e)) {
      e.preventDefault();
      void editorStore.saveNow();
    } else if (keybindingsStore.matches("zoomIn", e)) {
      e.preventDefault();
      uiStore.zoomIn();
    } else if (keybindingsStore.matches("zoomOut", e)) {
      e.preventDefault();
      uiStore.zoomOut();
    } else if (keybindingsStore.matches("zoomReset", e)) {
      e.preventDefault();
      uiStore.resetZoom();
    }
  }
</script>

<svelte:window
  onkeydown={handleKeydown}
  onmousemove={handleMouseMove}
  onmouseup={stopResize}
  onblur={stopResize}
/>

<div class="flex h-full bg-bg text-text {resizing ? 'cursor-col-resize' : ''}">
  {#if !uiStore.sidebarHidden}
    <aside
      class="flex shrink-0 flex-col border-r border-border bg-sidebar"
      style="width: {uiStore.sidebarWidth}px"
    >
      <div class="flex items-center">
        <div class="min-w-0 flex-1">
          <VaultSwitcher />
        </div>
        <button
          type="button"
          onclick={() => uiStore.toggleSidebar()}
          class="mr-1.5 flex h-7 w-7 shrink-0 items-center justify-center rounded text-subtle transition-colors hover:bg-hover hover:text-text"
          title="Hide sidebar (Ctrl+\)"
          aria-label="Hide sidebar"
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
            <rect x="3" y="4" width="18" height="16" rx="2" />
            <path d="M9 4v16" />
          </svg>
        </button>
      </div>
      <FileTree />
      {#if vaultStore.activeVault}
        <div class="flex items-center gap-1 border-t border-border px-2 py-1.5">
          <button
            type="button"
            onclick={() => (standardsStore.viewOpen = !standardsStore.viewOpen)}
            title="Standards ({standardsStore.doneCount}/{standardsStore.totalCount})"
            aria-label="Standards ({standardsStore.doneCount}/{standardsStore.totalCount})"
            class="flex h-7 min-w-0 flex-1 items-center justify-center gap-1.5 rounded px-2 text-[11.5px] transition-colors {standardsStore.viewOpen
              ? 'bg-surface text-text'
              : 'text-muted hover:bg-hover hover:text-text'}"
          >
            <svg
              class="h-3.5 w-3.5 shrink-0"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.75"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M9 11l3 3L22 4" />
              <path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11" />
            </svg>
            <span class="shrink-0 font-mono text-[10.5px] text-subtle">
              {standardsStore.doneCount}/{standardsStore.totalCount}
            </span>
          </button>
          {#if pluginsStore.isEnabled("git")}
            <button
              type="button"
              onclick={() => void gitStore.openPanel()}
              class="flex h-7 shrink-0 items-center gap-1 rounded bg-surface px-2 text-[11.5px] text-muted transition-colors hover:bg-hover hover:text-text"
              title={gitStore.status?.isRepo
                ? `Git (${gitStore.status.branch || "HEAD"}${gitStore.status.isSharedRepo ? `, shared: ${gitStore.status.repoName}` : ""})`
                : "Git Sync"}
              aria-label="Open Git Sync"
            >
              <svg
                class="h-3.5 w-3.5"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <circle cx="6" cy="6" r="3" />
                <circle cx="6" cy="18" r="3" />
                <circle cx="18" cy="12" r="3" />
                <path d="M6 9v6M9 6h2a4 4 0 0 1 4 4" />
              </svg>
              {#if gitStore.status?.isRepo && gitStore.status.vaultChangeCount > 0}
                <span class="rounded bg-accent/20 px-1 font-mono text-[10px] text-accent">
                  {gitStore.status.vaultChangeCount}
                </span>
              {/if}
            </button>
          {/if}
          <button
            type="button"
            onclick={() => void standardsStore.openFinishModal()}
            title={standardsStore.readiness?.finishedAt ? "Project finished" : "Finish project"}
            aria-label={standardsStore.readiness?.finishedAt
              ? "Project finished"
              : "Finish project"}
            class="flex h-7 w-7 shrink-0 items-center justify-center rounded transition-colors {standardsStore
              .readiness?.finishedAt
              ? 'bg-h2/20 text-h2'
              : standardsStore.readiness?.ready
                ? 'bg-accent text-bg hover:opacity-90'
                : 'bg-surface text-muted hover:bg-hover hover:text-text'}"
          >
            <svg
              class="h-3.5 w-3.5"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              {#if standardsStore.readiness?.finishedAt}
                <path d="M20 6 9 17l-5-5" />
              {:else}
                <path d="M4 15s1-1 4-1 5 2 8 2 4-1 4-1V3s-1 1-4 1-5-2-8-2-4 1-4 1z" />
                <path d="M4 22v-7" />
              {/if}
            </svg>
          </button>
        </div>
      {/if}
      <div
        class="flex items-center justify-between border-t border-border px-2.5 py-1 font-mono text-[10.5px] text-subtle"
      >
        <div class="flex items-center gap-1">
          <button
            type="button"
            onclick={() => (uiStore.settingsOpen = true)}
            class="rounded p-1 text-subtle transition-colors hover:bg-hover hover:text-text"
            title="Settings (Ctrl+,)"
            aria-label="Open settings"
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
              <circle cx="12" cy="12" r="3" />
              <path
                d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"
              />
            </svg>
          </button>
          <button
            type="button"
            onclick={() => uiStore.openTutorial()}
            class="rounded p-1 hover:bg-hover hover:text-text"
            title="Tutorial (F1)"
            aria-label="Open tutorial"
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
              <circle cx="12" cy="12" r="10" />
              <path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3" />
              <path d="M12 17h.01" />
            </svg>
          </button>
          {#if pluginsStore.isEnabled("qa-stats")}
            <button
              type="button"
              onclick={() => void statsStore.openModal()}
              class="relative inline-flex items-center gap-1 rounded px-1 py-0.5 hover:bg-hover hover:text-text"
              title="QA Stats & Badges"
              aria-label="Open QA Stats and Badges"
            >
              <PixelSprite name="trophy" size={14} class="text-accent" />
              {#if statsStore.snapshot && statsStore.snapshot.currentStreak > 0}
                <span class="inline-flex items-center gap-0.5 font-mono text-[10px] text-h3">
                  <PixelSprite name="on-a-roll" size={10} />
                  {statsStore.snapshot.currentStreak}d
                </span>
              {/if}
              {#if statsStore.hasUnreadBadge}
                <span
                  class="absolute top-0.5 right-0.5 h-1.5 w-1.5 rounded-full bg-h2"
                  aria-hidden="true"
                ></span>
              {/if}
            </button>
          {/if}
          <span>{info ? `v${info.version}` : ""}</span>
        </div>
        <div class="flex items-center gap-0.5" role="group" aria-label="UI scale">
          <button
            type="button"
            onclick={() => uiStore.zoomOut()}
            class="rounded px-1 py-0.5 hover:bg-hover hover:text-text"
            title="Zoom out (Ctrl+-)"
            aria-label="Zoom out"
          >
            −
          </button>
          <button
            type="button"
            onclick={() => uiStore.resetZoom()}
            class="rounded px-1 py-0.5 tabular-nums hover:bg-hover hover:text-text"
            title="Reset zoom (Ctrl+0)"
            aria-label="Reset zoom, currently {uiStore.percent}%"
          >
            {uiStore.percent}%
          </button>
          <button
            type="button"
            onclick={() => uiStore.zoomIn()}
            class="rounded px-1 py-0.5 hover:bg-hover hover:text-text"
            title="Zoom in (Ctrl++)"
            aria-label="Zoom in"
          >
            +
          </button>
        </div>
      </div>
    </aside>

    <!-- Draggable & keyboard-accessible panel resize handle -->
    <button
      type="button"
      aria-label="Resize sidebar"
      onmousedown={startResize}
      onkeydown={(e) => {
        if (e.key === "ArrowLeft") {
          e.preventDefault();
          uiStore.setSidebarWidth(uiStore.sidebarWidth - 16);
        } else if (e.key === "ArrowRight") {
          e.preventDefault();
          uiStore.setSidebarWidth(uiStore.sidebarWidth + 16);
        }
      }}
      class="group relative w-1 shrink-0 cursor-col-resize bg-transparent p-0 transition-colors hover:bg-accent/50 {resizing
        ? 'bg-accent'
        : ''}"
    ></button>
  {/if}

  {#if uiStore.sidebarHidden}
    <div class="flex w-9 shrink-0 flex-col items-center border-r border-border bg-sidebar py-1.5">
      <button
        type="button"
        onclick={() => uiStore.toggleSidebar()}
        class="flex h-7 w-7 items-center justify-center rounded text-muted transition-colors hover:bg-hover hover:text-text"
        title="Show sidebar (Ctrl+\)"
        aria-label="Show sidebar"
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
          <rect x="3" y="4" width="18" height="16" rx="2" />
          <path d="M9 4v16" />
        </svg>
      </button>
    </div>
  {/if}

  <main class="relative flex min-w-0 flex-1 flex-col bg-bg">
    {#if vaultStore.error}
      <div
        class="flex items-center justify-between gap-3 border-b border-danger/25 bg-danger/10 px-4 py-1.5 text-[12px] text-danger"
        role="alert"
      >
        <span class="truncate">{vaultStore.error}</span>
        <button
          type="button"
          onclick={() => vaultStore.clearError()}
          title="Dismiss"
          aria-label="Dismiss error"
          class="flex h-5 w-5 shrink-0 items-center justify-center rounded opacity-80 hover:bg-danger/15 hover:opacity-100"
        >
          <svg
            class="h-3.5 w-3.5"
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
      </div>
    {/if}

    {#if vaultStore.loading}
      <div class="flex h-full items-center justify-center text-[12.5px] text-subtle">Loading…</div>
    {:else if !vaultStore.activeVault}
      <WelcomeView />
    {:else if standardsStore.viewOpen}
      <StandardsView />
    {:else if editorStore.file || editorStore.loading || editorStore.saveError}
      <EditorPane />
    {:else}
      <div class="flex h-full flex-col items-center justify-center gap-1 p-8 text-center">
        <div class="text-[13px] font-medium text-muted">{vaultStore.activeVault.name}</div>
        <div class="font-mono text-[11px] text-subtle" data-selectable>
          {vaultStore.activeVault.path}
        </div>
      </div>
    {/if}
  </main>
</div>

<NewVaultModal />
<FinishProjectModal />
<GitPanel />
<StatsHUD />
<StatsModal />
<ShipCelebration />
<SettingsModal {info} />
<TutorialModal />
