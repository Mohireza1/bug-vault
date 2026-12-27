<script lang="ts">
  import { onFileChanged, onTreeChanged } from "../ipc";
  import { gitStore } from "../state/git.svelte";
  import { vaultStore } from "../state/vault.svelte";

  $effect(() => {
    const active = vaultStore.activePath;
    if (!active) {
      gitStore.clear();
      return;
    }
    void gitStore.refresh();

    const trigger = () => gitStore.scheduleRefresh();
    const onVisible = () => {
      if (document.visibilityState === "visible") trigger();
    };
    const unsubFile = onFileChanged(trigger);
    const unsubTree = onTreeChanged(trigger);
    window.addEventListener("bugvault:file-saved", trigger);
    window.addEventListener("focus", trigger);
    document.addEventListener("visibilitychange", onVisible);

    return () => {
      unsubFile();
      unsubTree();
      window.removeEventListener("bugvault:file-saved", trigger);
      window.removeEventListener("focus", trigger);
      document.removeEventListener("visibilitychange", onVisible);
    };
  });
</script>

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
