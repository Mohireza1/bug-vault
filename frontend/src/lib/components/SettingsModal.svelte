<script lang="ts">
  import type { AppInfo } from "../ipc";
  import {
    AUTOSAVE_OPTIONS,
    MAX_SIDEBAR_WIDTH,
    MIN_SIDEBAR_WIDTH,
    uiStore,
  } from "../state/ui.svelte";

  interface Props {
    info: AppInfo | null;
  }

  let { info }: Props = $props();

  let dialogEl = $state<HTMLElement | null>(null);
  let previousFocus: HTMLElement | null = null;

  $effect(() => {
    if (uiStore.settingsOpen) {
      previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      queueMicrotask(() => {
        dialogEl?.querySelector<HTMLElement>("button, input")?.focus();
      });
    } else if (previousFocus) {
      const target = previousFocus;
      previousFocus = null;
      queueMicrotask(() => target.focus());
    }
  });

  function close(): void {
    uiStore.settingsOpen = false;
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (!uiStore.settingsOpen) return;
    if (e.key === "Escape") {
      e.preventDefault();
      close();
      return;
    }
    if (e.key === "Tab" && dialogEl) {
      const focusables = Array.from(
        dialogEl.querySelectorAll<HTMLElement>(
          'button:not([disabled]), input:not([disabled]), [tabindex]:not([tabindex="-1"])',
        ),
      );
      if (focusables.length === 0) return;
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last?.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first?.focus();
      }
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if uiStore.settingsOpen}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="settings-title"
  >
    <div
      bind:this={dialogEl}
      class="w-full max-w-md rounded-lg border border-border bg-sidebar p-5 shadow-2xl"
    >
      <div class="mb-4 flex items-center justify-between">
        <h2 id="settings-title" class="text-[15px] font-semibold text-text">Settings</h2>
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

      <div class="space-y-4">
        <!-- UI scale -->
        <div>
          <div class="mb-1.5 flex items-center justify-between">
            <label for="setting-scale" class="text-[12px] font-medium text-muted">UI scale</label>
            <div class="flex items-center gap-1.5">
              <span class="font-mono text-[11.5px] text-text tabular-nums">{uiStore.percent}%</span>
              <button
                type="button"
                onclick={() => uiStore.resetZoom()}
                class="rounded px-1.5 py-0.5 text-[10.5px] text-subtle hover:bg-hover hover:text-text"
              >
                Reset
              </button>
            </div>
          </div>
          <input
            id="setting-scale"
            type="range"
            min="0.8"
            max="1.6"
            step="0.1"
            value={uiStore.scale}
            oninput={(e) => uiStore.setScale(Number((e.currentTarget as HTMLInputElement).value))}
            class="w-full accent-accent"
          />
        </div>

        <!-- Sidebar width -->
        <div>
          <div class="mb-1.5 flex items-center justify-between">
            <label for="setting-sidebar" class="text-[12px] font-medium text-muted">
              Sidebar width
            </label>
            <div class="flex items-center gap-1.5">
              <span class="font-mono text-[11.5px] text-text tabular-nums">
                {uiStore.sidebarWidth}px
              </span>
              <button
                type="button"
                onclick={() => uiStore.resetSidebarWidth()}
                class="rounded px-1.5 py-0.5 text-[10.5px] text-subtle hover:bg-hover hover:text-text"
              >
                Reset
              </button>
            </div>
          </div>
          <input
            id="setting-sidebar"
            type="range"
            min={MIN_SIDEBAR_WIDTH}
            max={MAX_SIDEBAR_WIDTH}
            step="10"
            value={uiStore.sidebarWidth}
            oninput={(e) =>
              uiStore.setSidebarWidth(Number((e.currentTarget as HTMLInputElement).value))}
            class="w-full accent-accent"
          />
        </div>

        <!-- Auto-save delay -->
        <div>
          <span class="mb-1.5 block text-[12px] font-medium text-muted">Auto-save delay</span>
          <div class="grid grid-cols-4 gap-1.5" role="group" aria-label="Auto-save delay">
            {#each AUTOSAVE_OPTIONS as ms (ms)}
              <button
                type="button"
                onclick={() => uiStore.setAutosaveMs(ms)}
                aria-pressed={uiStore.autosaveMs === ms}
                class="h-7 rounded border font-mono text-[11.5px] transition-colors {uiStore.autosaveMs ===
                ms
                  ? 'border-accent bg-surface text-text'
                  : 'border-border bg-bg/60 text-muted hover:border-subtle hover:text-text'}"
              >
                {ms / 1000}s
              </button>
            {/each}
          </div>
        </div>

        <!-- About -->
        <div class="border-t border-border pt-3">
          <div class="flex items-center justify-between text-[12px]">
            <span class="text-muted">Version</span>
            <span class="font-mono text-text" data-selectable>
              {info ? `v${info.version} · ${info.os}` : "—"}
            </span>
          </div>
        </div>
      </div>

      <div class="mt-5 flex justify-end">
        <button
          type="button"
          onclick={close}
          class="h-8 rounded border border-border bg-surface px-3.5 text-[12.5px] font-medium text-text hover:bg-hover"
        >
          Done
        </button>
      </div>
    </div>
  </div>
{/if}
