<script lang="ts">
  import { onMount } from "svelte";
  import { AppService, call, type AppInfo, type TreeNode } from "./lib/ipc";
  import { uiStore } from "./lib/state/ui.svelte";
  import { vaultStore } from "./lib/state/vault.svelte";
  import { editorStore } from "./lib/state/editor.svelte";
  import { standardsStore } from "./lib/state/standards.svelte";
  import VaultSwitcher from "./lib/components/VaultSwitcher.svelte";
  import FileTree from "./lib/components/FileTree.svelte";
  import EditorPane from "./lib/components/EditorPane.svelte";
  import StandardsView from "./lib/components/StandardsView.svelte";
  import FinishProjectModal from "./lib/components/FinishProjectModal.svelte";
  import NewVaultModal from "./lib/components/NewVaultModal.svelte";
  import WelcomeView from "./lib/components/WelcomeView.svelte";

  let info = $state<AppInfo | null>(null);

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
      return;
    }
    void standardsStore.load();
  });

  $effect(() => {
    const selected = vaultStore.selectedPath;
    if (!vaultStore.activePath || !selected) {
      editorStore.close();
      return;
    }
    const node =
      findNode(vaultStore.tree, selected) ??
      vaultStore.sources.reduce<TreeNode | null>(
        (hit, s) => hit ?? findNode(s.children ?? [], selected),
        null,
      );
    if (node && !node.isDir) {
      standardsStore.viewOpen = false;
      void editorStore.open(selected);
    }
  });

  onMount(async () => {
    uiStore.apply();
    vaultStore.setBeforeVaultChange(() => editorStore.saveNow());
    await Promise.all([
      vaultStore.load(),
      call(AppService.Info())
        .then((i) => (info = i))
        .catch(() => {}),
    ]);
  });

  function handleKeydown(e: KeyboardEvent): void {
    const mod = e.ctrlKey || e.metaKey;
    if (!mod) return;

    if (e.shiftKey && e.key.toLowerCase() === "n") {
      e.preventDefault();
      vaultStore.newModalOpen = true;
    } else if (e.key.toLowerCase() === "s") {
      e.preventDefault();
      void editorStore.saveNow();
    } else if (e.key === "=" || e.key === "+") {
      e.preventDefault();
      uiStore.zoomIn();
    } else if (e.key === "-") {
      e.preventDefault();
      uiStore.zoomOut();
    } else if (e.key === "0") {
      e.preventDefault();
      uiStore.resetZoom();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

<div class="flex h-full bg-bg text-text">
  <aside class="flex w-60 shrink-0 flex-col border-r border-border bg-sidebar">
    <VaultSwitcher />
    <FileTree />
    {#if vaultStore.activeVault}
      <div class="flex items-center gap-1 border-t border-border px-2 py-1.5">
        <button
          type="button"
          onclick={() => (standardsStore.viewOpen = !standardsStore.viewOpen)}
          class="flex h-7 min-w-0 flex-1 items-center justify-between gap-1.5 rounded px-2 text-[11.5px] transition-colors {standardsStore.viewOpen
            ? 'bg-surface text-text'
            : 'text-muted hover:bg-hover hover:text-text'}"
        >
          <span class="truncate">Standards</span>
          <span class="shrink-0 font-mono text-[10.5px] text-subtle">
            {standardsStore.doneCount}/{standardsStore.totalCount}
          </span>
        </button>
        <button
          type="button"
          onclick={() => void standardsStore.openFinishModal()}
          class="h-7 shrink-0 rounded px-2.5 text-[11.5px] font-medium transition-colors {standardsStore
            .readiness?.finishedAt
            ? 'bg-h2/20 text-h2'
            : standardsStore.readiness?.ready
              ? 'bg-accent text-bg hover:opacity-90'
              : 'bg-surface text-muted hover:bg-hover hover:text-text'}"
        >
          {standardsStore.readiness?.finishedAt ? "Done" : "Finish"}
        </button>
      </div>
    {/if}
    <div
      class="flex items-center justify-between border-t border-border px-2.5 py-1 font-mono text-[10.5px] text-subtle"
    >
      <span>{info ? `v${info.version}` : ""}</span>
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
          class="shrink-0 opacity-80 hover:opacity-100"
        >
          Dismiss
        </button>
      </div>
    {/if}

    {#if vaultStore.loading}
      <div class="flex h-full items-center justify-center text-[12.5px] text-subtle">Loading…</div>
    {:else if !vaultStore.activeVault}
      <WelcomeView />
    {:else if standardsStore.viewOpen}
      <StandardsView />
    {:else if editorStore.file || editorStore.loading}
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
