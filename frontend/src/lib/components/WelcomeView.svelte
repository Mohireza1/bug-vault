<script lang="ts">
  import { vaultStore } from "../state/vault.svelte";
  import { pluginsStore } from "../state/plugins.svelte";
  import { PLUGIN_UI_REGISTRY } from "../plugins/registry";
</script>

<div class="flex h-full min-h-0 flex-col items-center overflow-y-auto p-8 text-center">
  <div class="bv-anim-hero my-auto flex w-full max-w-sm flex-col items-center">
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
      {#each Object.entries(PLUGIN_UI_REGISTRY) as [id, entry] (id)}
        {#if entry.welcomeAction && pluginsStore.isEnabled(id)}
          {@const WelcomeAction = entry.welcomeAction}
          <WelcomeAction />
        {/if}
      {/each}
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
</div>
