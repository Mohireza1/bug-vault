<script lang="ts">
  import { vaultStore } from "../state/vault.svelte";
  import { pluginsStore } from "../state/plugins.svelte";
  import { gitStore } from "../state/git.svelte";
</script>

<div class="flex h-full flex-col items-center justify-center p-8 text-center">
  <h1 class="text-lg font-semibold tracking-tight text-text">Bug Vault</h1>

  <div class="mt-4 flex items-center gap-2">
    <button
      type="button"
      onclick={() => (vaultStore.newModalOpen = true)}
      class="h-8 rounded bg-accent px-3.5 text-[12.5px] font-medium text-bg transition-opacity hover:opacity-90"
    >
      New vault
    </button>
    <button
      type="button"
      onclick={() => vaultStore.openExisting()}
      class="h-8 rounded border border-border bg-surface px-3.5 text-[12.5px] text-text transition-colors hover:bg-hover"
    >
      Open folder…
    </button>
    {#if pluginsStore.isEnabled("git")}
      <button
        type="button"
        onclick={() => void gitStore.openPanel("restore")}
        class="inline-flex h-8 items-center gap-1.5 rounded border border-border bg-surface px-3 text-[12.5px] text-accent transition-colors hover:bg-hover"
        title="Clone an existing Git backup repository"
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
        Clone
      </button>
    {/if}
  </div>

  {#if vaultStore.vaults.length > 0}
    <div class="mt-8 w-full max-w-xs text-left">
      <div class="mb-1.5 px-1 text-[11px] text-subtle">Recent</div>
      <div
        class="divide-y divide-border overflow-hidden rounded-md border border-border bg-sidebar"
      >
        {#each vaultStore.vaults as v (v.path)}
          <button
            type="button"
            onclick={() => vaultStore.switchVault(v.path)}
            class="flex w-full flex-col gap-0.5 px-3 py-2 text-left transition-colors hover:bg-hover"
          >
            <span class="truncate text-[12.5px] font-medium text-text">{v.name}</span>
            <span class="truncate font-mono text-[10.5px] text-subtle">{v.path}</span>
          </button>
        {/each}
      </div>
    </div>
  {/if}
</div>
