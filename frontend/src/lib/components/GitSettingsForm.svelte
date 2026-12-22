<script lang="ts">
  import { onMount } from "svelte";
  import { GitService, call, type GitStatus } from "../ipc";
  import { gitStore, type GitScope } from "../state/git.svelte";
  import { vaultStore } from "../state/vault.svelte";

  interface Props {
    onBack: () => void;
  }

  let { onBack }: Props = $props();

  let gitScope = $state<GitScope>("vault");
  let gitRemoteName = $state("origin");
  let gitRemoteUrl = $state("");
  let gitToken = $state("");
  let hasSavedToken = $state(false);
  let maskedToken = $state("");
  let gitRepoStatus = $state<GitStatus | null>(null);
  let gitBusy = $state(false);
  let gitError = $state<string | null>(null);
  let gitNotice = $state<string | null>(null);

  onMount(async () => {
    try {
      const cfg = await call(GitService.GetConfig());
      gitScope = cfg.defaultScope === "repo" ? "repo" : "vault";
      gitRemoteName = cfg.remoteName || "origin";
      hasSavedToken = cfg.hasToken;
      maskedToken = cfg.maskedToken;
    } catch (e) {
      gitError = e instanceof Error ? e.message : String(e);
    }
    if (vaultStore.activePath) {
      try {
        const st = await call(GitService.Status());
        gitRepoStatus = st;
        gitRemoteUrl = st.remoteUrl || "";
        if (st.remoteName) gitRemoteName = st.remoteName;
      } catch {
        gitRepoStatus = null;
      }
    }
  });

  async function saveGitSettings(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    gitBusy = true;
    gitError = null;
    gitNotice = null;
    try {
      const ok = await gitStore.saveConfig(gitScope, gitRemoteName, gitToken);
      if (!ok) {
        gitError = gitStore.error || "Could not save Git settings.";
        return;
      }
      gitToken = "";
      hasSavedToken = gitStore.config.hasToken;
      maskedToken = gitStore.config.maskedToken;
      if (gitRepoStatus?.isRepo && gitRemoteUrl.trim()) {
        const st = await call(GitService.SetRemote(gitRemoteName, gitRemoteUrl.trim()));
        gitRepoStatus = st;
        gitStore.status = st;
      }
      gitNotice = "Git settings saved.";
    } catch (err) {
      gitError = err instanceof Error ? err.message : String(err);
    } finally {
      gitBusy = false;
    }
  }

  async function clearSavedToken(): Promise<void> {
    gitBusy = true;
    gitError = null;
    try {
      const ok = await gitStore.clearToken();
      if (ok) {
        hasSavedToken = false;
        maskedToken = "";
        gitNotice = "Access token removed.";
      }
    } finally {
      gitBusy = false;
    }
  }
</script>

<form class="space-y-3.5" onsubmit={saveGitSettings}>
  <div class="flex items-center justify-between">
    <div class="flex items-center gap-2">
      <button
        type="button"
        onclick={onBack}
        title="Back to plugins"
        aria-label="Back to plugins"
        class="flex h-7 w-7 items-center justify-center rounded text-muted hover:bg-hover hover:text-text"
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="m15 18-6-6 6-6" />
        </svg>
      </button>
      <span class="text-[13px] font-semibold text-text">Git</span>
    </div>
    <span class="font-mono text-[10.5px] text-subtle">v1.0.0</span>
  </div>

  <p class="text-[11.5px] text-subtle">
    Works with both per-vault repos and a shared parent repo containing multiple vaults.
  </p>

  {#if gitError}
    <p class="rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger">
      {gitError}
    </p>
  {/if}
  {#if gitNotice}
    <p class="rounded border border-h2/30 bg-h2/10 px-2.5 py-1.5 text-[12px] text-h2">
      {gitNotice}
    </p>
  {/if}

  <div class="space-y-1">
    <span class="block text-[12px] font-medium text-text">Default commit scope</span>
    <div class="flex gap-2">
      <label
        class="flex flex-1 cursor-pointer items-center gap-2 rounded border border-border bg-bg/50 px-3 py-2 text-[12px] text-text"
      >
        <input type="radio" bind:group={gitScope} value="vault" class="accent-accent" />
        <span>This vault only</span>
      </label>
      <label
        class="flex flex-1 cursor-pointer items-center gap-2 rounded border border-border bg-bg/50 px-3 py-2 text-[12px] text-text"
      >
        <input type="radio" bind:group={gitScope} value="repo" class="accent-accent" />
        <span>Entire repo (all vaults)</span>
      </label>
    </div>
  </div>

  <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
    <label class="block space-y-1 sm:col-span-1">
      <span class="text-[12px] font-medium text-text">Remote name</span>
      <input
        type="text"
        bind:value={gitRemoteName}
        placeholder="origin"
        class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[12px] text-text focus:border-accent focus:outline-none"
      />
    </label>
    <label class="block space-y-1 sm:col-span-2">
      <span class="text-[12px] font-medium text-text">
        Remote URL {gitRepoStatus?.isRepo ? "(active repo)" : "(open a Git repo first)"}
      </span>
      <input
        type="text"
        bind:value={gitRemoteUrl}
        disabled={!gitRepoStatus?.isRepo}
        placeholder="https://github.com/you/qa-vaults.git"
        class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none disabled:opacity-50"
      />
    </label>
  </div>

  <div class="space-y-1">
    <div class="flex items-center justify-between text-[12px]">
      <label for="git-settings-token" class="font-medium text-text">
        HTTPS Personal Access Token <span class="font-normal text-subtle">(private repos)</span>
      </label>
      {#if hasSavedToken}
        <span class="flex items-center gap-2 font-mono text-[10.5px] text-h2">
          {maskedToken}
          <button
            type="button"
            disabled={gitBusy}
            onclick={() => void clearSavedToken()}
            class="font-sans text-[11px] text-danger hover:underline"
          >
            Clear
          </button>
        </span>
      {/if}
    </div>
    <input
      id="git-settings-token"
      type="password"
      bind:value={gitToken}
      autocomplete="off"
      placeholder={hasSavedToken
        ? "Leave blank to keep saved token"
        : "ghp_... (stored in git.json, never inside vaults)"}
      class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
      dir="ltr"
    />
  </div>

  {#if gitRepoStatus?.isRepo}
    <div class="rounded border border-border bg-bg/40 px-3 py-2 text-[11.5px] text-muted">
      <div>
        Detected repo:
        <span class="font-mono text-text" data-selectable>{gitRepoStatus.repoRoot}</span>
      </div>
      <div class="mt-0.5 text-subtle">
        {#if gitRepoStatus.isSharedRepo}
          Shared parent repository — active vault is
          <span class="font-mono">{gitRepoStatus.vaultRelPath}</span>.
        {:else}
          Single-vault repository.
        {/if}
      </div>
    </div>
  {/if}

  <div class="flex justify-end gap-1.5 pt-2">
    <button
      type="submit"
      disabled={gitBusy}
      class="h-8 rounded bg-accent px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-50"
    >
      {gitBusy ? "Saving…" : "Save"}
    </button>
  </div>
</form>
