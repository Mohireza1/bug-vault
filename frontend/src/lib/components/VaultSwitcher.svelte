<script lang="ts">
  import { vaultStore } from "../state/vault.svelte";
  import { pluginsStore } from "../state/plugins.svelte";
  import { PLUGIN_UI_REGISTRY } from "../plugins/registry";

  let open = $state(false);
  let containerEl = $state<HTMLElement | null>(null);

  function toggle(): void {
    open = !open;
  }

  function handleWindowClick(e: MouseEvent): void {
    if (open && containerEl && !containerEl.contains(e.target as Node)) {
      open = false;
    }
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (e.key === "Escape" && open) {
      open = false;
    }
  }

  async function selectVault(path: string): Promise<void> {
    open = false;
    if (path !== vaultStore.activePath) {
      await vaultStore.switchVault(path);
    }
  }

  function openNew(): void {
    open = false;
    vaultStore.newModalOpen = true;
  }

  async function openExisting(): Promise<void> {
    open = false;
    await vaultStore.openExisting();
  }

  function shortenPath(p: string): string {
    const parts = p.split(/[\\/]/).filter(Boolean);
    if (parts.length <= 2) return p;
    return `…\\${parts.slice(-2).join("\\")}`;
  }
</script>

<svelte:window onclick={handleWindowClick} onkeydown={handleKeydown} />

<div class="relative border-b border-border px-2 py-1.5" bind:this={containerEl}>
  <button
    type="button"
    onclick={toggle}
    class="flex h-8 w-full items-center justify-between gap-2 rounded-md px-2 text-left transition-colors hover:bg-hover"
    aria-expanded={open}
    aria-haspopup="menu"
  >
    <span class="flex min-w-0 items-center gap-2">
      <svg
        class="h-3.5 w-3.5 shrink-0 text-muted"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.6"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />
      </svg>
      <span dir="auto" class="truncate text-[13px] font-medium text-text">
        {vaultStore.activeVault ? vaultStore.activeVault.name : "No vault"}
      </span>
    </span>
    <svg
      class="h-3.5 w-3.5 shrink-0 text-subtle transition-transform {open ? 'rotate-180' : ''}"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.75"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="m6 9 6 6 6-6" />
    </svg>
  </button>

  {#if open}
    <div
      class="absolute top-full right-2 left-2 z-30 mt-1 overflow-hidden rounded-md border border-border bg-surface shadow-lg"
      role="menu"
    >
      {#if vaultStore.vaults.length > 0}
        <div class="max-h-56 overflow-y-auto p-1">
          {#each vaultStore.vaults as v (v.path)}
            <div class="group flex items-center gap-0.5 rounded hover:bg-hover">
              <button
                type="button"
                onclick={() => selectVault(v.path)}
                class="flex min-w-0 flex-1 items-center gap-2 px-2 py-1.5 text-left"
                role="menuitem"
              >
                <span class="flex h-3.5 w-3.5 shrink-0 items-center justify-center text-accent">
                  {#if v.path === vaultStore.activePath}
                    <svg
                      class="h-3 w-3"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      stroke-width="2.2"
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      aria-hidden="true"
                    >
                      <path d="M20 6 9 17l-5-5" />
                    </svg>
                  {/if}
                </span>
                <span class="min-w-0 flex-1">
                  <span class="block truncate text-[12.5px] font-medium text-text">{v.name}</span>
                  <span class="block truncate font-mono text-[10.5px] text-subtle">
                    {shortenPath(v.path)}
                  </span>
                </span>
              </button>
              <button
                type="button"
                onclick={() => vaultStore.removeVault(v.path)}
                class="mr-1 rounded p-1 text-subtle opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 hover:bg-border hover:text-text focus:opacity-100"
                title="Remove from list"
                aria-label="Remove {v.name} from list"
              >
                <svg
                  class="h-3 w-3"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="1.8"
                  stroke-linecap="round"
                  aria-hidden="true"
                >
                  <path d="M18 6 6 18M6 6l12 12" />
                </svg>
              </button>
            </div>
          {/each}
        </div>
        <div class="border-t border-border"></div>
      {/if}

      <div class="p-1">
        <button
          type="button"
          onclick={openNew}
          class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[12.5px] text-text transition-colors hover:bg-hover"
          role="menuitem"
        >
          <svg
            class="h-3.5 w-3.5 text-muted"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.6"
            stroke-linecap="round"
            aria-hidden="true"
          >
            <path d="M12 5v14M5 12h14" />
          </svg>
          <span class="flex-1">New vault…</span>
          <span class="font-mono text-[10px] text-subtle">Ctrl+Shift+N</span>
        </button>
        <button
          type="button"
          onclick={openExisting}
          class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[12.5px] text-muted transition-colors hover:bg-hover hover:text-text"
          role="menuitem"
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
            <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />
          </svg>
          <span>Open folder…</span>
        </button>
        {#each Object.entries(PLUGIN_UI_REGISTRY) as [id, entry] (id)}
          {#if entry.vaultMenuAction && pluginsStore.isEnabled(id)}
            {@const VaultMenuAction = entry.vaultMenuAction}
            <VaultMenuAction onClose={() => (open = false)} />
          {/if}
        {/each}
      </div>
    </div>
  {/if}
</div>
