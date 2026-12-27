<script lang="ts">
  import type { CaseSyncActionProps } from "../plugins/registry";
  import QaseSyncModal from "./QaseSyncModal.svelte";
  import QaseCaseSyncModal from "./QaseCaseSyncModal.svelte";

  let {
    relPath,
    getLocalJSON,
    canPushRun,
    pushResults,
    defaultRunTitle,
    activeRunPushed,
    onPulled,
    onPushed,
  }: CaseSyncActionProps = $props();

  let menuOpen = $state(false);
  let menuEl = $state<HTMLDivElement | null>(null);
  let syncModal = $state<"pull" | "push" | null>(null);
  let diffSyncOpen = $state(false);
  let diffLocalJSON = $state("");

  $effect(() => {
    if (!menuOpen) return;
    function onPointerDown(e: MouseEvent): void {
      if (menuEl && !menuEl.contains(e.target as Node)) {
        menuOpen = false;
      }
    }
    function onKeyDown(e: KeyboardEvent): void {
      if (e.key === "Escape") {
        menuOpen = false;
      }
    }
    window.addEventListener("mousedown", onPointerDown);
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("mousedown", onPointerDown);
      window.removeEventListener("keydown", onKeyDown);
    };
  });
</script>

<div class="relative" bind:this={menuEl}>
  <button
    type="button"
    onclick={() => (menuOpen = !menuOpen)}
    aria-expanded={menuOpen}
    aria-haspopup="menu"
    class="inline-flex h-6 items-center gap-1 rounded border border-border bg-surface px-2 text-[11.5px] text-accent hover:bg-hover"
    title="Qase sync actions"
  >
    Qase
    <svg
      class="h-3 w-3 opacity-70"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="m6 9 6 6 6-6" />
    </svg>
  </button>
  {#if menuOpen}
    <div
      role="menu"
      class="absolute right-0 z-30 mt-1 w-44 rounded-md border border-border bg-surface p-1 shadow-xl"
    >
      <button
        type="button"
        role="menuitem"
        onclick={() => {
          menuOpen = false;
          syncModal = "pull";
        }}
        class="flex w-full items-center justify-between rounded px-2.5 py-1.5 text-left text-[11.5px] text-text hover:bg-hover"
      >
        <span>Pull from Qase</span>
      </button>
      <button
        type="button"
        role="menuitem"
        onclick={() => {
          menuOpen = false;
          diffLocalJSON = getLocalJSON();
          diffSyncOpen = true;
        }}
        class="flex w-full items-center justify-between rounded px-2.5 py-1.5 text-left text-[11.5px] text-text hover:bg-hover"
      >
        <span>Sync Cases</span>
      </button>
      {#if canPushRun && pushResults.length > 0}
        <button
          type="button"
          role="menuitem"
          onclick={() => {
            menuOpen = false;
            syncModal = "push";
          }}
          class="flex w-full items-center justify-between rounded px-2.5 py-1.5 text-left text-[11.5px] text-h2 hover:bg-hover"
        >
          <span>{activeRunPushed ? "Push Run Again" : "Push Run"}</span>
          <span class="font-mono text-[10px] opacity-80">{pushResults.length}</span>
        </button>
      {/if}
    </div>
  {/if}
</div>

{#if syncModal}
  <QaseSyncModal
    mode={syncModal}
    {relPath}
    results={pushResults}
    {defaultRunTitle}
    {onPulled}
    {onPushed}
    onClose={() => (syncModal = null)}
  />
{/if}

{#if diffSyncOpen}
  <QaseCaseSyncModal
    {relPath}
    localJSON={diffLocalJSON}
    onSynced={onPulled}
    onOpenPull={() => (syncModal = "pull")}
    onClose={() => (diffSyncOpen = false)}
  />
{/if}
