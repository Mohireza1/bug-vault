<script lang="ts">
  import { gitStore } from "../state/git.svelte";
  import { vaultStore } from "../state/vault.svelte";
  import { editorStore } from "../state/editor.svelte";

  let message = $state("");
  let createGitignore = $state(true);

  // Setup: Back up tab state
  let backupTarget = $state<"parent" | "vault">("parent");
  let backupRemoteUrl = $state("");
  let backupToken = $state("");

  // Setup: Restore / Clone tab state
  let cloneUrl = $state("");
  let cloneDir = $state("");
  let cloneToken = $state("");

  // Connected: Inline remote editor & history toggle
  let editingRemote = $state(false);
  let inlineRemoteUrl = $state("");
  let showHistory = $state(false);

  let status = $derived(gitStore.status);
  let hasActiveVault = $derived(Boolean(vaultStore.activeVault));
  let isConnectedRepo = $derived(Boolean(hasActiveVault && status?.isRepo));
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
  function normPath(p: string): string {
    return p.replaceAll("\\", "/").replace(/\/+$/, "").toLowerCase();
  }

  let unregisteredRepoVaults = $derived.by(() => {
    if (!status?.isSharedRepo || !status.repoVaults?.length) return [];
    const known = new Set(vaultStore.vaults.map((v) => normPath(v.path)));
    return status.repoVaults.filter((v) => !known.has(normPath(v.path)));
  });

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

  function close(): void {
    editingRemote = false;
    backupToken = "";
    cloneToken = "";
    gitStore.closePanel();
  }

  async function pickCloneDir(): Promise<void> {
    let startDir = status?.parentDir ?? "";
    if (status?.isSharedRepo && status.repoRoot) {
      const cleaned = status.repoRoot.replace(/[\\/]+$/, "");
      const idx = Math.max(cleaned.lastIndexOf("/"), cleaned.lastIndexOf("\\"));
      startDir = idx > 0 ? cleaned.slice(0, idx) : "";
    }
    const picked = await vaultStore.pickFolder("Choose folder for cloned repo", startDir);
    if (picked) cloneDir = picked;
  }

  async function handleConnect(): Promise<void> {
    await editorStore.saveNow();
    const url = backupRemoteUrl.trim();
    const ok = await gitStore.connect(
      backupTarget,
      url,
      createGitignore,
      Boolean(url),
      backupToken.trim(),
    );
    if (ok) {
      backupRemoteUrl = "";
      backupToken = "";
      await vaultStore.refreshTree();
    }
  }

  async function handleClone(): Promise<void> {
    if (!cloneUrl.trim() || !cloneDir.trim()) return;
    const ok = await gitStore.clone(cloneUrl.trim(), cloneDir.trim(), cloneToken.trim());
    if (ok) {
      cloneUrl = "";
      cloneDir = "";
      cloneToken = "";
    }
  }

  async function openClonedVault(path: string): Promise<void> {
    const ok = await vaultStore.switchVault(path);
    if (ok) {
      gitStore.closePanel();
    } else if (vaultStore.error) {
      gitStore.error = vaultStore.error;
    }
  }

  function toggleRemoteEditor(): void {
    if (!editingRemote) {
      inlineRemoteUrl = status?.remoteUrl ?? "";
    }
    editingRemote = !editingRemote;
  }

  async function saveInlineRemote(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!inlineRemoteUrl.trim()) return;
    const ok = await gitStore.setRemote(
      status?.remoteName || gitStore.config.remoteName || "origin",
      inlineRemoteUrl.trim(),
    );
    if (ok) editingRemote = false;
  }

  const suggestedMsg = $derived(
    status
      ? gitStore.scope === "vault"
        ? status.suggestedVaultMsg || `Sync ${vaultStore.activeVault?.name ?? "vault"}`
        : status.suggestedRepoMsg || `Sync ${status.repoName}`
      : "",
  );

  async function handleCommit(): Promise<void> {
    await editorStore.saveNow();
    const ok = await gitStore.commit(message.trim() || suggestedMsg);
    if (ok) message = "";
  }

  async function handleSync(): Promise<void> {
    await editorStore.saveNow();
    const ok = await gitStore.sync(message);
    if (ok) {
      message = "";
      editorStore.clearClosedCache();
      await vaultStore.refreshTree();
    }
  }

  async function handlePull(): Promise<void> {
    await editorStore.saveNow();
    const ok = await gitStore.pull();
    if (ok) {
      editorStore.clearClosedCache();
      await vaultStore.refreshTree();
    }
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (gitStore.panelOpen && e.key === "Escape") {
      e.preventDefault();
      close();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if gitStore.panelOpen}
  <div
    class="bv-anim-backdrop fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="git-panel-title"
  >
    <div
      class="bv-anim-modal flex max-h-[min(600px,100%)] w-full max-w-lg flex-col overflow-hidden rounded-lg border border-border bg-surface shadow-2xl"
    >
      <!-- Header -->
      <div class="flex items-center justify-between border-b border-border px-4 py-3">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-1.5">
            <h2 id="git-panel-title" class="text-[13.5px] font-semibold text-text">Git Sync</h2>
            {#if isConnectedRepo && status}
              <span
                class="rounded bg-bg px-1.5 py-0.5 font-mono text-[10px] text-muted"
                title="Current branch"
              >
                {status.branch || "HEAD"}
              </span>
              {#if status.isSharedRepo}
                <span
                  class="rounded bg-accent/15 px-1.5 py-0.5 text-[10px] font-medium text-accent"
                  title="Shared repo root: {status.repoRoot}"
                >
                  Shared: {status.repoName}
                </span>
              {/if}
              {#if status.hasUpstream}
                <span
                  class="rounded bg-bg px-1.5 py-0.5 font-mono text-[10px] text-subtle"
                  title="{status.ahead} ahead, {status.behind} behind remote"
                >
                  ↑{status.ahead} ↓{status.behind}
                </span>
              {/if}
            {/if}
          </div>
          {#if isConnectedRepo && status?.remoteUrl}
            <p class="mt-0.5 truncate font-mono text-[10px] text-subtle" data-selectable>
              {status.remoteUrl}
            </p>
          {/if}
        </div>
        <div class="flex items-center gap-1">
          {#if isConnectedRepo}
            {#if gitStore.setupTab === "restore"}
              <button
                type="button"
                onclick={() => {
                  gitStore.error = null;
                  gitStore.notice = null;
                  gitStore.setupTab = "backup";
                }}
                class="flex h-7 w-7 items-center justify-center rounded text-subtle transition-colors hover:bg-hover hover:text-text"
                title="Back to active repo"
                aria-label="Back to active repo"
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
                  <path d="m15 18-6-6 6-6" />
                </svg>
              </button>
            {:else}
              <button
                type="button"
                onclick={() => {
                  gitStore.cloneResult = null;
                  gitStore.error = null;
                  gitStore.notice = null;
                  gitStore.setupTab = "restore";
                }}
                class="flex h-7 w-7 items-center justify-center rounded text-subtle transition-colors hover:bg-hover hover:text-text"
                title="Clone another repository…"
                aria-label="Clone another repository"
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
                  <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
                  <path d="m7 10 5 5 5-5M12 15V3" />
                </svg>
              </button>
              <button
                type="button"
                onclick={toggleRemoteEditor}
                class="flex h-7 w-7 items-center justify-center rounded transition-colors {editingRemote
                  ? 'bg-accent/15 text-accent'
                  : 'text-subtle hover:bg-hover hover:text-text'}"
                title="Edit remote URL"
                aria-label="Edit remote URL"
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
                  <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
                  <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
                </svg>
              </button>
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
            {/if}
          {/if}
          <button
            type="button"
            onclick={close}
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

      <div class="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-3">
        {#if gitStore.error}
          <div
            class="rounded border border-danger/30 bg-danger/10 px-3 py-2 text-[12px] text-danger"
            role="alert"
          >
            {gitStore.error}
          </div>
        {/if}
        {#if gitStore.notice}
          <div
            class="rounded border border-h2/30 bg-h2/10 px-3 py-2 text-[12px] text-h2"
            role="status"
          >
            {gitStore.notice}
          </div>
        {/if}
        {#if isConnectedRepo && status && (status.hasConflicts || status.inRebaseOrMerge)}
          <div
            class="rounded border border-danger/40 bg-danger/10 px-3 py-2 text-[12px] text-danger"
            role="alert"
          >
            Merge or rebase conflict in progress. Resolve conflicts in a terminal before committing
            or syncing.
          </div>
        {:else if isConnectedRepo && status?.detached}
          <div
            class="rounded border border-h3/40 bg-h3/10 px-3 py-2 text-[12px] text-h3"
            role="status"
          >
            Detached HEAD ({status.branch || "commit"}). Switch to a branch before pulling or
            pushing.
          </div>
        {/if}

        {#if gitStore.loading && !status && hasActiveVault}
          <p class="py-8 text-center text-[12px] text-subtle">Checking Git status…</p>
        {:else if status && !status.available}
          <p
            class="rounded border border-dashed border-border py-6 text-center text-[12px] text-subtle"
          >
            Git is not installed or not on your PATH.
          </p>
        {:else if !isConnectedRepo || gitStore.setupTab === "restore"}
          <!-- Self-contained setup: Back up OR Restore / Clone -->
          {#if hasActiveVault && !isConnectedRepo}
            <div
              class="grid grid-cols-2 gap-1 rounded-md border border-border bg-bg p-0.5 text-[11.5px]"
              role="tablist"
              aria-label="Git setup mode"
            >
              <button
                type="button"
                role="tab"
                aria-selected={gitStore.setupTab === "backup"}
                onclick={() => (gitStore.setupTab = "backup")}
                class="rounded-sm px-2.5 py-1 transition-colors {gitStore.setupTab === 'backup'
                  ? 'bg-surface font-medium text-text'
                  : 'text-subtle hover:text-text'}"
              >
                Back up
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={gitStore.setupTab === "restore"}
                onclick={() => (gitStore.setupTab = "restore")}
                class="rounded-sm px-2.5 py-1 transition-colors {gitStore.setupTab === 'restore'
                  ? 'bg-surface font-medium text-text'
                  : 'text-subtle hover:text-text'}"
              >
                Restore / Clone
              </button>
            </div>
          {/if}

          {#if hasActiveVault && gitStore.setupTab === "backup"}
            <div class="space-y-3">
              <div class="grid grid-cols-2 gap-2" role="radiogroup" aria-label="Repository scope">
                <button
                  type="button"
                  onclick={() => (backupTarget = "parent")}
                  class="flex flex-col items-start rounded-md border px-3 py-2 text-left transition-colors {backupTarget ===
                  'parent'
                    ? 'border-accent/60 bg-accent/10'
                    : 'border-border bg-bg/50 hover:bg-hover'}"
                >
                  <span class="text-[12px] font-medium text-text">Parent folder</span>
                  <span class="mt-0.5 w-full truncate font-mono text-[10px] text-subtle">
                    {parentFolderName || status?.parentDir} (all vaults)
                  </span>
                </button>
                <button
                  type="button"
                  onclick={() => (backupTarget = "vault")}
                  class="flex flex-col items-start rounded-md border px-3 py-2 text-left transition-colors {backupTarget ===
                  'vault'
                    ? 'border-accent/60 bg-accent/10'
                    : 'border-border bg-bg/50 hover:bg-hover'}"
                >
                  <span class="text-[12px] font-medium text-text">This vault only</span>
                  <span class="mt-0.5 w-full truncate font-mono text-[10px] text-subtle">
                    {vaultStore.activeVault?.name}
                  </span>
                </button>
              </div>

              <div class="space-y-1">
                <label for="git-backup-url" class="block text-[11.5px] text-muted">
                  GitHub / Git URL <span class="text-subtle">(optional)</span>
                </label>
                <input
                  id="git-backup-url"
                  type="text"
                  bind:value={backupRemoteUrl}
                  placeholder="git@github.com:you/qa-vaults.git or https://..."
                  class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[11.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                  dir="ltr"
                />
              </div>

              {#if backupRemoteUrl.trim().toLowerCase().startsWith("https://")}
                <div class="space-y-1">
                  <div class="flex items-center justify-between text-[11px] text-muted">
                    <label for="git-backup-token">
                      Personal Access Token <span class="text-subtle">(for private repos)</span>
                    </label>
                    {#if gitStore.config.hasToken}
                      <span class="font-mono text-[10px] text-h2">
                        Saved ({gitStore.config.maskedToken})
                      </span>
                    {/if}
                  </div>
                  <input
                    id="git-backup-token"
                    type="password"
                    bind:value={backupToken}
                    placeholder={gitStore.config.hasToken
                      ? "Leave blank to use saved token"
                      : "ghp_... (optional for public repos)"}
                    autocomplete="off"
                    class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[11.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                    dir="ltr"
                  />
                </div>
              {/if}

              <div class="flex items-center justify-between pt-1">
                <label class="flex items-center gap-2 text-[11.5px] text-muted">
                  <input type="checkbox" bind:checked={createGitignore} class="accent-accent" />
                  Default <code>.gitignore</code>
                </label>
                <button
                  type="button"
                  disabled={gitStore.busy}
                  onclick={() => void handleConnect()}
                  class="h-8 rounded bg-accent px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-50"
                >
                  {#if gitStore.busy}
                    Connecting…
                  {:else if backupRemoteUrl.trim()}
                    Connect &amp; Sync
                  {:else}
                    Initialize Repo
                  {/if}
                </button>
              </div>
            </div>
          {:else}
            <!-- Restore / Clone tab -->
            <div class="space-y-3">
              <div class="space-y-1">
                <label for="git-clone-url" class="block text-[11.5px] text-muted">
                  Repository URL
                </label>
                <input
                  id="git-clone-url"
                  type="text"
                  bind:value={cloneUrl}
                  placeholder="git@github.com:you/qa-vaults.git or https://..."
                  class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[11.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                  dir="ltr"
                />
              </div>

              {#if cloneUrl.trim().toLowerCase().startsWith("https://")}
                <div class="space-y-1">
                  <div class="flex items-center justify-between text-[11px] text-muted">
                    <label for="git-clone-token">
                      Personal Access Token <span class="text-subtle">(for private repos)</span>
                    </label>
                    {#if gitStore.config.hasToken}
                      <span class="font-mono text-[10px] text-h2">
                        Saved ({gitStore.config.maskedToken})
                      </span>
                    {/if}
                  </div>
                  <input
                    id="git-clone-token"
                    type="password"
                    bind:value={cloneToken}
                    placeholder={gitStore.config.hasToken
                      ? "Leave blank to use saved token"
                      : "ghp_... (or use git@github.com:... SSH URL)"}
                    autocomplete="off"
                    class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[11.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                    dir="ltr"
                  />
                </div>
              {/if}

              <div class="space-y-1">
                <label for="git-clone-dir" class="block text-[11.5px] text-muted">
                  Save into folder
                </label>
                <div class="flex items-center gap-1.5">
                  <input
                    id="git-clone-dir"
                    type="text"
                    bind:value={cloneDir}
                    placeholder="Pick a folder (creates subfolder if needed)"
                    class="h-8 min-w-0 flex-1 rounded border border-border bg-bg px-2.5 font-mono text-[11.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                    dir="ltr"
                  />
                  <button
                    type="button"
                    onclick={() => void pickCloneDir()}
                    title="Choose destination folder"
                    aria-label="Choose destination folder"
                    class="flex h-8 w-8 shrink-0 items-center justify-center rounded border border-border bg-bg text-muted hover:bg-hover hover:text-text"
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
                      <path
                        d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"
                      />
                    </svg>
                  </button>
                  <button
                    type="button"
                    disabled={gitStore.busy || !cloneUrl.trim() || !cloneDir.trim()}
                    onclick={() => void handleClone()}
                    class="h-8 shrink-0 rounded bg-accent px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-40"
                  >
                    {gitStore.busy ? "Cloning…" : "Clone"}
                  </button>
                </div>
              </div>

              {#if gitStore.cloneResult && (gitStore.cloneResult.vaults?.length ?? 0) > 0}
                <div class="rounded-md border border-h2/30 bg-bg/50">
                  <div
                    class="border-b border-border px-3 py-1.5 text-[11px] font-medium text-muted"
                  >
                    Open a cloned vault
                  </div>
                  <div class="divide-y divide-border/60">
                    {#each gitStore.cloneResult.vaults ?? [] as v (v.path)}
                      <button
                        type="button"
                        onclick={() => void openClonedVault(v.path)}
                        class="flex w-full items-center justify-between gap-2 px-3 py-2 text-left transition-colors hover:bg-hover"
                      >
                        <div class="min-w-0">
                          <div class="truncate text-[12px] font-medium text-text">{v.name}</div>
                          <div class="truncate font-mono text-[10px] text-subtle">{v.path}</div>
                        </div>
                        <span class="shrink-0 text-[11px] font-medium text-accent">Open →</span>
                      </button>
                    {/each}
                  </div>
                </div>
              {/if}
            </div>
          {/if}
        {:else if status}
          <!-- Connected everyday screen -->
          {#if editingRemote}
            <form
              onsubmit={saveInlineRemote}
              class="flex items-center gap-1.5 rounded-md border border-accent/35 bg-bg/70 p-2"
            >
              <input
                type="text"
                bind:value={inlineRemoteUrl}
                placeholder="https://github.com/you/qa-vaults.git"
                class="h-7 min-w-0 flex-1 rounded border border-border bg-surface px-2 font-mono text-[11.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                dir="ltr"
              />
              <button
                type="submit"
                disabled={gitStore.busy || !inlineRemoteUrl.trim()}
                class="h-7 rounded bg-accent px-2.5 text-[11.5px] font-medium text-bg hover:opacity-90 disabled:opacity-40"
              >
                Save
              </button>
            </form>
          {/if}

          {#if status.isSharedRepo}
            <div class="flex items-center justify-between gap-2">
              <span class="text-[11px] text-subtle">Scope</span>
              <div
                class="flex rounded border border-border bg-bg p-0.5"
                role="group"
                aria-label="Commit scope"
              >
                <button
                  type="button"
                  onclick={() => (gitStore.scope = "vault")}
                  class="rounded px-2.5 py-0.5 text-[11px] transition-colors {gitStore.scope ===
                  'vault'
                    ? 'bg-surface font-medium text-text'
                    : 'text-muted hover:text-text'}"
                >
                  This vault ({status.vaultChangeCount})
                </button>
                <button
                  type="button"
                  onclick={() => (gitStore.scope = "repo")}
                  class="rounded px-2.5 py-0.5 text-[11px] transition-colors {gitStore.scope ===
                  'repo'
                    ? 'bg-surface font-medium text-text'
                    : 'text-muted hover:text-text'}"
                >
                  All vaults ({status.repoChangeCount})
                </button>
              </div>
            </div>
          {/if}

          {#if unregisteredRepoVaults.length > 0}
            <div class="rounded-md border border-accent/40 bg-accent/10">
              <div
                class="flex items-center justify-between border-b border-accent/25 px-3 py-1.5 text-[11px] font-medium text-accent"
              >
                <span>New vaults in {status.repoName}</span>
                <span class="font-mono">{unregisteredRepoVaults.length}</span>
              </div>
              <ul class="max-h-36 divide-y divide-accent/20 overflow-y-auto">
                {#each unregisteredRepoVaults as v (v.path)}
                  <li class="flex items-center justify-between gap-2 px-3 py-1.5 text-[12px]">
                    <span class="min-w-0 flex-1 truncate font-medium text-text" dir="auto">
                      {v.name}
                    </span>
                    <button
                      type="button"
                      onclick={() => void openClonedVault(v.path)}
                      class="shrink-0 rounded bg-accent px-2.5 py-0.5 text-[11px] font-medium text-bg hover:opacity-90"
                    >
                      Open
                    </button>
                  </li>
                {/each}
              </ul>
            </div>
          {/if}

          <!-- Changes list -->
          <div class="rounded-md border border-border bg-bg/50">
            <div
              class="flex items-center justify-between border-b border-border px-3 py-1.5 text-[11px] text-subtle"
            >
              <span>Changes</span>
              <span class="font-mono">{visibleChanges.length}</span>
            </div>
            {#if visibleChanges.length === 0}
              <p class="px-3 py-4 text-center text-[12px] text-subtle">
                Up to date{status.isSharedRepo && gitStore.scope === "vault"
                  ? " in this vault"
                  : ""}.
              </p>
            {:else}
              <ul class="max-h-44 divide-y divide-border/60 overflow-y-auto">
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

          <!-- Commit message + Sync controls -->
          <div class="space-y-2">
            <input
              type="text"
              bind:value={message}
              placeholder={suggestedMsg}
              class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
              dir="auto"
            />
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={gitStore.busy || !status.hasUpstream}
                  onclick={() => void handlePull()}
                  class="flex h-8 w-8 items-center justify-center rounded border border-border text-muted hover:bg-hover hover:text-text disabled:opacity-40"
                  aria-label="Pull"
                  title={status.hasUpstream ? "Pull latest changes" : "No upstream branch yet"}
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
                  title={status.remoteName ? `Push to ${status.remoteName}` : "Add a remote first"}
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
                <button
                  type="button"
                  disabled={gitStore.busy || scopedCount === 0}
                  onclick={() => void handleCommit()}
                  title={message.trim() ? "Commit only" : `Commit as "${suggestedMsg}"`}
                  aria-label="Commit"
                  class="flex h-8 w-8 items-center justify-center rounded border border-border text-muted hover:bg-hover hover:text-text disabled:opacity-40"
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
              </div>
              <button
                type="button"
                disabled={gitStore.busy}
                onclick={() => void handleSync()}
                class="inline-flex h-8 items-center gap-1.5 rounded bg-accent px-4 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-50"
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
            {#if !status.remoteName && !editingRemote}
              <button
                type="button"
                onclick={toggleRemoteEditor}
                class="text-[11px] text-accent hover:underline"
              >
                + Connect a GitHub / remote URL to back up online
              </button>
            {/if}
          </div>

          <!-- Recent commits accordion -->
          {#if gitStore.commits.length > 0}
            <div class="border-t border-border pt-2">
              <button
                type="button"
                onclick={() => (showHistory = !showHistory)}
                class="flex w-full items-center justify-between text-[11px] text-subtle hover:text-text"
              >
                <span>Recent syncs ({gitStore.commits.length})</span>
                <span>{showHistory ? "▾" : "▸"}</span>
              </button>
              {#if showHistory}
                <ul class="mt-1.5 space-y-1">
                  {#each gitStore.commits as c (c.hash)}
                    <li class="flex items-center justify-between gap-2 text-[11px]">
                      <span class="min-w-0 truncate text-muted" dir="auto">
                        <span class="mr-1.5 font-mono text-[10px] text-subtle">{c.hash}</span>
                        {c.subject}
                      </span>
                      <span class="shrink-0 font-mono text-[10px] text-subtle">{c.when}</span>
                    </li>
                  {/each}
                </ul>
              {/if}
            </div>
          {/if}
        {/if}
      </div>
    </div>
  </div>
{/if}
