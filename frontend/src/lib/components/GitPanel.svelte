<script lang="ts">
  import { gitStore } from "../state/git.svelte";
  import { vaultStore } from "../state/vault.svelte";
  import { editorStore } from "../state/editor.svelte";

  let message = $state("");
  let createGitignore = $state(true);

  let status = $derived(gitStore.status);
  let allChanges = $derived(status?.changes ?? []);
  let visibleChanges = $derived(
    status?.isSharedRepo && gitStore.scope === "vault"
      ? allChanges.filter((c) => c.inVault)
      : allChanges,
  );
  let scopedCount = $derived(
    status?.isSharedRepo && gitStore.scope === "vault"
      ? (status.vaultChangeCount ?? 0)
      : (status?.repoChangeCount ?? 0),
  );
  let parentFolderName = $derived.by(() => {
    const p = status?.parentDir ?? "";
    const parts = p.split(/[\\/]/).filter(Boolean);
    return parts[parts.length - 1] ?? p;
  });

  function statusBadgeClass(code: string): string {
    if (code.includes("D")) return "bg-danger/15 text-danger";
    if (code.includes("A") || code === "??") return "bg-h2/15 text-h2";
    return "bg-accent/15 text-accent";
  }

  async function handleCommit(): Promise<void> {
    await editorStore.saveNow();
    const ok = await gitStore.commit(message);
    if (ok) message = "";
  }

  async function handleSync(): Promise<void> {
    await editorStore.saveNow();
    const ok = await gitStore.sync(message);
    if (ok) {
      message = "";
      await vaultStore.refreshTree();
    }
  }

  async function handlePull(): Promise<void> {
    await editorStore.saveNow();
    const ok = await gitStore.pull();
    if (ok) await vaultStore.refreshTree();
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (gitStore.panelOpen && e.key === "Escape") {
      e.preventDefault();
      gitStore.closePanel();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if gitStore.panelOpen}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="git-panel-title"
  >
    <div
      class="flex max-h-[min(580px,82vh)] w-full max-w-lg flex-col overflow-hidden rounded-lg border border-border bg-surface shadow-2xl"
    >
      <div class="flex items-center justify-between border-b border-border px-4 py-3">
        <div class="min-w-0">
          <div class="flex items-center gap-2">
            <h2 id="git-panel-title" class="text-[13.5px] font-semibold text-text">Git Sync</h2>
            {#if status?.isRepo && status.isSharedRepo}
              <span
                class="rounded bg-accent/15 px-1.5 py-0.5 text-[10px] font-medium text-accent"
                title="Repository root: {status.repoRoot}"
              >
                Shared repo: {status.repoName}
              </span>
            {/if}
          </div>
          {#if status?.isRepo}
            <p class="mt-0.5 truncate font-mono text-[10.5px] text-subtle" data-selectable>
              {status.branch || "HEAD"}
              {#if status.isSharedRepo && status.vaultRelPath}
                · /{status.vaultRelPath}
              {/if}
              {#if status.hasUpstream}
                · ↑{status.ahead} ↓{status.behind}
              {/if}
            </p>
          {/if}
        </div>
        <div class="flex items-center gap-1">
          <button
            type="button"
            disabled={gitStore.loading || gitStore.busy}
            onclick={() => void gitStore.refresh()}
            class="flex h-7 w-7 items-center justify-center rounded text-subtle transition-colors hover:bg-hover hover:text-text disabled:opacity-50"
            title="Refresh Git status"
            aria-label="Refresh Git status"
          >
            <svg
              class="h-3.5 w-3.5 {gitStore.loading ? 'animate-spin' : ''}"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M21 12a9 9 0 1 1-3-6.7L21 8" />
              <path d="M21 3v5h-5" />
            </svg>
          </button>
          <button
            type="button"
            onclick={() => gitStore.closePanel()}
            class="flex h-7 w-7 items-center justify-center rounded text-subtle transition-colors hover:bg-hover hover:text-text"
            title="Close (Esc)"
            aria-label="Close Git panel"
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
      </div>

      <div class="min-h-0 flex-1 overflow-y-auto px-4 py-3">
        {#if gitStore.error}
          <div
            class="mb-3 rounded border border-danger/30 bg-danger/10 px-3 py-2 text-[12px] text-danger"
            role="alert"
          >
            {gitStore.error}
          </div>
        {/if}
        {#if gitStore.notice}
          <div
            class="mb-3 rounded border border-h2/30 bg-h2/10 px-3 py-2 text-[12px] text-h2"
            role="status"
          >
            {gitStore.notice}
          </div>
        {/if}

        {#if gitStore.loading && !status}
          <p class="py-8 text-center text-[12px] text-subtle">Checking Git status…</p>
        {:else if status && !status.available}
          <p
            class="rounded border border-dashed border-border py-6 text-center text-[12px] text-subtle"
          >
            Git is not installed or not available on your PATH.
          </p>
        {:else if status && !status.isRepo}
          <div class="space-y-3">
            <p class="text-[12.5px] leading-relaxed text-muted">
              This vault isn't inside a Git repository yet. You can create a repo just for this
              vault, or initialize one shared repo in the parent folder to sync multiple vaults
              together.
            </p>
            <label class="flex items-center gap-2 text-[12px] text-muted">
              <input type="checkbox" bind:checked={createGitignore} class="accent-accent" />
              Create a default <code>.gitignore</code> if missing
            </label>
            <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <button
                type="button"
                disabled={gitStore.busy}
                onclick={() => void gitStore.init("parent", createGitignore)}
                class="flex flex-col items-start rounded-md border border-accent/40 bg-accent/10 px-3 py-2.5 text-left transition-colors hover:bg-accent/15 disabled:opacity-50"
              >
                <span class="text-[12.5px] font-medium text-text">Init in parent folder</span>
                <span class="mt-0.5 truncate font-mono text-[10.5px] text-subtle">
                  {parentFolderName || status.parentDir} (shared repo)
                </span>
              </button>
              <button
                type="button"
                disabled={gitStore.busy}
                onclick={() => void gitStore.init("vault", createGitignore)}
                class="flex flex-col items-start rounded-md border border-border bg-bg/60 px-3 py-2.5 text-left transition-colors hover:bg-hover disabled:opacity-50"
              >
                <span class="text-[12.5px] font-medium text-text">Init in this vault</span>
                <span class="mt-0.5 truncate font-mono text-[10.5px] text-subtle">
                  {vaultStore.activeVault?.name ?? "current vault"} only
                </span>
              </button>
            </div>
          </div>
        {:else if status?.isRepo}
          <div class="space-y-3">
            {#if status.isSharedRepo}
              <div class="flex items-center justify-between gap-2">
                <span class="text-[11.5px] text-subtle">Commit scope</span>
                <div
                  class="flex rounded border border-border bg-bg p-0.5"
                  role="group"
                  aria-label="Commit scope"
                >
                  <button
                    type="button"
                    onclick={() => (gitStore.scope = "vault")}
                    class="rounded px-2.5 py-1 text-[11.5px] transition-colors {gitStore.scope ===
                    'vault'
                      ? 'bg-surface font-medium text-text'
                      : 'text-muted hover:text-text'}"
                  >
                    This vault ({status.vaultChangeCount})
                  </button>
                  <button
                    type="button"
                    onclick={() => (gitStore.scope = "repo")}
                    class="rounded px-2.5 py-1 text-[11.5px] transition-colors {gitStore.scope ===
                    'repo'
                      ? 'bg-surface font-medium text-text'
                      : 'text-muted hover:text-text'}"
                  >
                    All vaults ({status.repoChangeCount})
                  </button>
                </div>
              </div>
            {/if}

            <div class="rounded-md border border-border bg-bg/50">
              <div
                class="flex items-center justify-between border-b border-border px-3 py-1.5 text-[11px] text-subtle"
              >
                <span>Changes</span>
                <span class="font-mono">{visibleChanges.length}</span>
              </div>
              {#if visibleChanges.length === 0}
                <p class="px-3 py-4 text-center text-[12px] text-subtle">
                  Working tree clean{status.isSharedRepo && gitStore.scope === "vault"
                    ? " in this vault"
                    : ""}.
                </p>
              {:else}
                <ul class="max-h-48 divide-y divide-border/60 overflow-y-auto">
                  {#each visibleChanges as ch (ch.path)}
                    <li class="flex items-center gap-2 px-3 py-1.5 text-[11.5px]">
                      <span
                        class="w-7 shrink-0 rounded px-1 py-0.5 text-center font-mono text-[10px] font-medium {statusBadgeClass(
                          ch.status,
                        )}"
                      >
                        {ch.status}
                      </span>
                      <span class="min-w-0 flex-1 truncate font-mono text-text" dir="auto">
                        {gitStore.scope === "vault" && ch.vaultPath ? ch.vaultPath : ch.path}
                      </span>
                    </li>
                  {/each}
                </ul>
              {/if}
            </div>

            <div class="space-y-2">
              <input
                type="text"
                bind:value={message}
                placeholder={status.isSharedRepo && gitStore.scope === "vault"
                  ? `Sync ${vaultStore.activeVault?.name ?? "vault"}`
                  : `Sync ${status.repoName}`}
                class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                dir="auto"
              />
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={gitStore.busy || !status.hasUpstream}
                    onclick={() => void handlePull()}
                    class="flex h-8 w-8 items-center justify-center rounded border border-border text-muted hover:bg-hover hover:text-text disabled:opacity-40"
                    aria-label="Pull"
                    title={status.hasUpstream
                      ? "Pull latest changes (rebase)"
                      : "No upstream branch configured yet"}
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
                      <path d="M12 5v14M5 12l7 7 7-7" />
                    </svg>
                  </button>
                  <button
                    type="button"
                    disabled={gitStore.busy || !status.remoteName}
                    onclick={() => void gitStore.push()}
                    class="flex h-8 w-8 items-center justify-center rounded border border-border text-muted hover:bg-hover hover:text-text disabled:opacity-40"
                    aria-label="Push"
                    title={status.remoteName
                      ? `Push to ${status.remoteName}`
                      : "Configure a remote in Settings → Plugins → Git"}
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
                      <path d="M12 19V5M5 12l7-7 7 7" />
                    </svg>
                  </button>
                </div>
                <div class="flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={gitStore.busy || scopedCount === 0 || !message.trim()}
                    onclick={() => void handleCommit()}
                    title="Commit staged changes"
                    aria-label="Commit"
                    class="flex h-8 w-8 items-center justify-center rounded border border-border text-text hover:bg-hover disabled:opacity-40"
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
                      <circle cx="12" cy="12" r="3" />
                      <path d="M3 12h6M15 12h6" />
                    </svg>
                  </button>
                  <button
                    type="button"
                    disabled={gitStore.busy}
                    onclick={() => void handleSync()}
                    class="inline-flex h-8 items-center gap-1.5 rounded bg-accent px-3 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-50"
                  >
                    <svg
                      class="h-3.5 w-3.5 {gitStore.busy ? 'animate-spin' : ''}"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      stroke-width="2"
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      aria-hidden="true"
                    >
                      <path d="M21 12a9 9 0 1 1-3-6.7L21 8" />
                      <path d="M21 3v5h-5" />
                    </svg>
                    {gitStore.busy ? "Syncing…" : "Sync"}
                  </button>
                </div>
              </div>
              {#if !status.remoteName}
                <p class="text-[11px] text-subtle">
                  No remote configured yet — Sync commits locally. Add a remote URL in Settings →
                  Plugins → Git to push/pull.
                </p>
              {/if}
            </div>
          </div>
        {/if}
      </div>
    </div>
  </div>
{/if}
