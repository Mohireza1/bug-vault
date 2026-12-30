<script lang="ts">
  import { standardsStore } from "../state/standards.svelte";
  import { emitPluginEvent } from "../plugins/events";
  import { editorStore } from "../state/editor.svelte";
  import { vaultStore } from "../state/vault.svelte";

  function close(): void {
    standardsStore.finishModalOpen = false;
  }

  function openBugFile(relPath: string): void {
    standardsStore.viewOpen = false;
    standardsStore.finishModalOpen = false;
    vaultStore.selectNode(relPath, false);
    void editorStore.open(relPath);
  }

  function openStandards(): void {
    standardsStore.finishModalOpen = false;
    standardsStore.viewOpen = true;
  }

  async function confirmFinish(): Promise<void> {
    const wasFinished = Boolean(standardsStore.readiness?.finishedAt);
    await standardsStore.finishProject();
    if (!wasFinished && standardsStore.readiness?.finishedAt) {
      close();
      emitPluginEvent({
        type: "release:shipped",
        title: vaultStore.activeVault?.name ?? "Release",
      });
    }
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (e.key === "Escape" && standardsStore.finishModalOpen) {
      close();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if standardsStore.finishModalOpen}
  {@const r = standardsStore.readiness}
  <div
    class="bv-anim-backdrop fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="finish-project-title"
  >
    <div
      class="bv-anim-modal max-h-[min(580px,100%)] w-full max-w-md overflow-y-auto rounded-lg border border-border bg-sidebar p-5 shadow-2xl"
    >
      <div class="mb-4 flex items-center justify-between">
        <h2 id="finish-project-title" class="text-[15px] font-semibold text-text">
          Finish project
        </h2>
        <button
          type="button"
          onclick={close}
          class="rounded p-1 text-subtle hover:bg-hover hover:text-text"
          aria-label="Close"
        >
          <svg
            class="h-4 w-4"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.75"
            stroke-linecap="round"
            aria-hidden="true"
          >
            <path d="M18 6 6 18M6 6l12 12" />
          </svg>
        </button>
      </div>

      {#if r}
        <div class="space-y-2.5">
          {#if r.finishedAt}
            <div class="rounded-md border border-h2/35 bg-h2/10 px-3 py-2 text-[12px] text-h2">
              Finished on <span class="font-mono">
                {r.finishedAt.slice(0, 16).replace("T", " ")}
              </span>
            </div>
          {/if}

          <!-- Bug gate -->
          <div class="rounded-md border border-border bg-bg/60 px-3 py-2.5">
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <span
                  class="h-2 w-2 rounded-full {r.openBugs === 0 ? 'bg-h2' : 'bg-danger'}"
                  aria-hidden="true"
                ></span>
                <span class="text-[13px] font-medium text-text">Bug trackers</span>
              </div>
              <span class="font-mono text-[11.5px] {r.openBugs === 0 ? 'text-h2' : 'text-danger'}">
                {r.openBugs === 0 ? "0 open" : `${r.openBugs} open`}
              </span>
            </div>
            {#if (r.bugFiles ?? []).some((f) => f.open > 0)}
              <div class="mt-2 space-y-1 pl-4">
                {#each (r.bugFiles ?? []).filter((f) => f.open > 0) as f (f.relPath)}
                  <button
                    type="button"
                    onclick={() => openBugFile(f.relPath)}
                    class="flex w-full items-center justify-between rounded px-1.5 py-1 font-mono text-[11px] text-muted hover:bg-hover hover:text-text"
                  >
                    <span class="truncate">{f.relPath}</span>
                    <span class="shrink-0 text-danger">{f.open} open</span>
                  </button>
                {/each}
              </div>
            {/if}
          </div>

          <!-- Standards gate -->
          <div class="rounded-md border border-border bg-bg/60 px-3 py-2.5">
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <span
                  class="h-2 w-2 rounded-full {r.standardsTotal > 0 &&
                  r.standardsDone === r.standardsTotal
                    ? 'bg-h2'
                    : 'bg-h3'}"
                  aria-hidden="true"
                ></span>
                <span class="text-[13px] font-medium text-text">Release standards</span>
              </div>
              <span
                class="font-mono text-[11.5px] {r.standardsTotal > 0 &&
                r.standardsDone === r.standardsTotal
                  ? 'text-h2'
                  : 'text-h3'}"
              >
                {r.standardsDone}/{r.standardsTotal}
              </span>
            </div>
            {#if r.standardsDone < r.standardsTotal}
              <button
                type="button"
                onclick={openStandards}
                class="mt-2 ml-4 text-[11.5px] text-accent hover:underline"
              >
                Open checklist…
              </button>
            {/if}
          </div>
        </div>
      {/if}

      {#if standardsStore.error}
        <p
          class="mt-3 rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
        >
          {standardsStore.error}
        </p>
      {/if}

      <div class="mt-5 flex justify-end gap-1.5">
        <button
          type="button"
          onclick={close}
          class="h-8 rounded border border-border px-3 text-[12.5px] text-muted transition-colors hover:bg-hover hover:text-text"
        >
          Close
        </button>
        {#if r?.finishedAt}
          <button
            type="button"
            onclick={() => void standardsStore.reopenProject()}
            disabled={standardsStore.busy}
            class="h-8 rounded border border-border bg-surface px-3.5 text-[12.5px] font-medium text-text hover:bg-hover disabled:opacity-50"
          >
            Reopen project
          </button>
        {:else}
          <button
            type="button"
            onclick={() => void confirmFinish()}
            disabled={!r?.ready || standardsStore.busy}
            class="h-8 rounded bg-h2 px-3.5 text-[12.5px] font-medium text-bg transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-40"
          >
            {standardsStore.busy ? "Finishing…" : "Finish project"}
          </button>
        {/if}
      </div>
    </div>
  </div>
{/if}
