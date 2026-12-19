<script lang="ts">
  import type { AppInfo, StandardItem, VaultProtocol } from "../ipc";
  import {
    AUTOSAVE_OPTIONS,
    MAX_SIDEBAR_WIDTH,
    MIN_SIDEBAR_WIDTH,
    uiStore,
  } from "../state/ui.svelte";
  import { vaultStore } from "../state/vault.svelte";

  interface Props {
    info: AppInfo | null;
  }

  let { info }: Props = $props();

  interface DraftSubtask {
    id: string;
    title: string;
  }

  interface DraftStandard {
    id: string;
    title: string;
    subtasks: DraftSubtask[];
  }

  let activeTab = $state<"general" | "protocols">("general");
  let editing = $state(false);
  let draftId = $state("");
  let draftName = $state("");
  let draftDescription = $state("");
  let draftAskSources = $state(false);
  let draftRequireZero = $state(true);
  let draftStandards = $state<DraftStandard[]>([]);
  let protoError = $state<string | null>(null);
  let savingProto = $state(false);

  let dialogEl = $state<HTMLElement | null>(null);
  let previousFocus: HTMLElement | null = null;

  $effect(() => {
    if (uiStore.settingsOpen) {
      previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      activeTab = "general";
      editing = false;
      protoError = null;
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

  function toDraftStandards(items: StandardItem[] | null): DraftStandard[] {
    return (items ?? []).map((s) => ({
      id: s.id,
      title: s.title,
      subtasks: (s.subtasks ?? []).map((st) => ({ id: st.id, title: st.title })),
    }));
  }

  function startNewProtocol(): void {
    draftId = "";
    draftName = "";
    draftDescription = "";
    draftAskSources = false;
    draftRequireZero = true;
    draftStandards = [{ id: "", title: "", subtasks: [] }];
    protoError = null;
    editing = true;
  }

  function startEditProtocol(p: VaultProtocol): void {
    draftId = p.id;
    draftName = p.name;
    draftDescription = p.description;
    draftAskSources = p.askSources;
    draftRequireZero = p.requireZeroOpenBugs;
    draftStandards = toDraftStandards(p.standards);
    protoError = null;
    editing = true;
  }

  function startDuplicateProtocol(p: VaultProtocol): void {
    draftId = "";
    draftName = `${p.name} Copy`;
    draftDescription = p.description;
    draftAskSources = p.askSources;
    draftRequireZero = p.requireZeroOpenBugs;
    draftStandards = toDraftStandards(p.standards);
    protoError = null;
    editing = true;
  }

  function addStandard(): void {
    draftStandards = [...draftStandards, { id: "", title: "", subtasks: [] }];
  }

  function removeStandard(index: number): void {
    draftStandards = draftStandards.filter((_, i) => i !== index);
  }

  function updateStandardTitle(index: number, value: string): void {
    const item = draftStandards[index];
    if (item) item.title = value;
  }

  function addSubtask(stdIndex: number): void {
    const item = draftStandards[stdIndex];
    if (item) {
      item.subtasks = [...item.subtasks, { id: "", title: "" }];
    }
  }

  function removeSubtask(stdIndex: number, subIndex: number): void {
    const item = draftStandards[stdIndex];
    if (item) {
      item.subtasks = item.subtasks.filter((_, i) => i !== subIndex);
    }
  }

  function updateSubtaskTitle(stdIndex: number, subIndex: number, value: string): void {
    const sub = draftStandards[stdIndex]?.subtasks[subIndex];
    if (sub) sub.title = value;
  }

  async function saveDraft(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const trimmedName = draftName.trim();
    if (!trimmedName) {
      protoError = "Protocol name is required.";
      return;
    }

    const standards: StandardItem[] = draftStandards
      .map((s) => ({
        id: s.id,
        title: s.title.trim(),
        done: false,
        subtasks: s.subtasks
          .map((st) => ({ id: st.id, title: st.title.trim(), done: false }))
          .filter((st) => st.title.length > 0),
      }))
      .filter((s) => s.title.length > 0);

    savingProto = true;
    protoError = null;
    const ok = await vaultStore.saveProtocol({
      id: draftId,
      name: trimmedName,
      description: draftDescription.trim(),
      builtIn: false,
      askSources: draftAskSources,
      requireZeroOpenBugs: draftRequireZero,
      standards,
    });
    savingProto = false;

    if (!ok) {
      protoError = vaultStore.error ?? "Could not save protocol.";
      return;
    }
    editing = false;
  }

  async function removeProtocol(id: string): Promise<void> {
    protoError = null;
    const ok = await vaultStore.deleteProtocol(id);
    if (!ok) {
      protoError = vaultStore.error ?? "Could not delete protocol.";
    }
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (!uiStore.settingsOpen) return;
    if (e.key === "Escape") {
      e.preventDefault();
      if (editing) {
        editing = false;
        protoError = null;
      } else {
        close();
      }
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
      class="flex max-h-[85vh] w-full flex-col rounded-lg border border-border bg-sidebar p-5 shadow-2xl {activeTab ===
      'protocols'
        ? 'max-w-lg'
        : 'max-w-md'}"
    >
      <div class="mb-3 flex items-center justify-between">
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

      <!-- Tabs -->
      <div
        class="mb-4 flex gap-1 border-b border-border"
        role="tablist"
        aria-label="Settings sections"
      >
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === "general"}
          onclick={() => {
            activeTab = "general";
            editing = false;
            protoError = null;
          }}
          class="-mb-px border-b-2 px-3 py-1.5 text-[12.5px] font-medium transition-colors {activeTab ===
          'general'
            ? 'border-accent text-text'
            : 'border-transparent text-subtle hover:text-text'}"
        >
          General
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === "protocols"}
          onclick={() => {
            activeTab = "protocols";
            protoError = null;
          }}
          class="-mb-px border-b-2 px-3 py-1.5 text-[12.5px] font-medium transition-colors {activeTab ===
          'protocols'
            ? 'border-accent text-text'
            : 'border-transparent text-subtle hover:text-text'}"
        >
          Protocols
        </button>
      </div>

      {#if activeTab === "general"}
        <div class="space-y-4">
          <!-- UI scale -->
          <div>
            <div class="mb-1.5 flex items-center justify-between">
              <label for="setting-scale" class="text-[12px] font-medium text-muted">UI scale</label>
              <div class="flex items-center gap-1.5">
                <span class="font-mono text-[11.5px] text-text tabular-nums">
                  {uiStore.percent}%
                </span>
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
      {:else if !editing}
        <div class="min-h-0 flex-1 space-y-2 overflow-y-auto pr-0.5">
          {#each vaultStore.protocols as proto (proto.id)}
            <div
              class="flex items-start justify-between gap-3 rounded border border-border bg-bg/50 px-3 py-2.5"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <span class="truncate text-[13px] font-medium text-text">{proto.name}</span>
                  {#if proto.builtIn}
                    <span
                      class="shrink-0 rounded bg-surface px-1.5 py-0.5 text-[9.5px] tracking-wider text-subtle uppercase"
                    >
                      built-in
                    </span>
                  {/if}
                </div>
                {#if proto.description}
                  <p class="mt-0.5 text-[11.5px] text-subtle">{proto.description}</p>
                {/if}
                <div
                  class="mt-1 flex flex-wrap items-center gap-2 font-mono text-[10.5px] text-muted"
                >
                  <span>{(proto.standards ?? []).length} standards</span>
                  <span>·</span>
                  <span>{proto.askSources ? "sources step" : "no sources step"}</span>
                  <span>·</span>
                  <span>{proto.requireZeroOpenBugs ? "0 open bugs gate" : "no bug gate"}</span>
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-1">
                {#if !proto.builtIn}
                  <button
                    type="button"
                    onclick={() => startEditProtocol(proto)}
                    class="rounded border border-border bg-surface px-2 py-1 text-[11.5px] text-text hover:bg-hover"
                  >
                    Edit
                  </button>
                {/if}
                <button
                  type="button"
                  onclick={() => startDuplicateProtocol(proto)}
                  class="rounded border border-border bg-surface px-2 py-1 text-[11.5px] text-text hover:bg-hover"
                >
                  Duplicate
                </button>
                {#if !proto.builtIn}
                  <button
                    type="button"
                    onclick={() => removeProtocol(proto.id)}
                    class="rounded border border-border px-2 py-1 text-[11.5px] text-subtle hover:bg-hover hover:text-danger"
                    aria-label="Delete {proto.name}"
                  >
                    Delete
                  </button>
                {/if}
              </div>
            </div>
          {/each}
        </div>

        {#if protoError}
          <p
            class="mt-3 rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
          >
            {protoError}
          </p>
        {/if}

        <div class="mt-4 flex items-center justify-between">
          <button
            type="button"
            onclick={startNewProtocol}
            class="h-8 rounded bg-accent px-3 text-[12.5px] font-medium text-bg transition-opacity hover:opacity-90"
          >
            New protocol
          </button>
          <button
            type="button"
            onclick={close}
            class="h-8 rounded border border-border bg-surface px-3.5 text-[12.5px] font-medium text-text hover:bg-hover"
          >
            Done
          </button>
        </div>
      {:else}
        <form onsubmit={saveDraft} class="flex min-h-0 flex-1 flex-col">
          <div class="min-h-0 flex-1 space-y-3 overflow-y-auto pr-1">
            <div>
              <label for="proto-name" class="mb-1 block text-[12px] font-medium text-muted">
                Protocol name
              </label>
              <input
                id="proto-name"
                bind:value={draftName}
                placeholder="Web QA"
                autocomplete="off"
                class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[13px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
              />
            </div>

            <div>
              <label for="proto-desc" class="mb-1 block text-[12px] font-medium text-muted">
                Description
              </label>
              <input
                id="proto-desc"
                bind:value={draftDescription}
                placeholder="Optional short note"
                autocomplete="off"
                class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[12.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
              />
            </div>

            <div class="space-y-1.5 rounded border border-border bg-bg/40 p-2.5">
              <label class="flex cursor-pointer items-center gap-2 text-[12.5px] text-text">
                <input type="checkbox" bind:checked={draftAskSources} class="accent-accent" />
                Ask for source folders
              </label>
              <label class="flex cursor-pointer items-center gap-2 text-[12.5px] text-text">
                <input type="checkbox" bind:checked={draftRequireZero} class="accent-accent" />
                Require 0 open bugs to finish
              </label>
            </div>

            <div>
              <div class="mb-1.5 flex items-center justify-between">
                <span class="text-[12px] font-medium text-muted">Standards</span>
                <button
                  type="button"
                  onclick={addStandard}
                  class="rounded border border-border bg-surface px-2 py-0.5 text-[11px] text-text hover:bg-hover"
                >
                  + Standard
                </button>
              </div>
              {#if draftStandards.length === 0}
                <p
                  class="rounded border border-dashed border-border py-3 text-center text-[11.5px] text-subtle"
                >
                  No standards yet.
                </p>
              {:else}
                <div class="space-y-2">
                  {#each draftStandards as std, sIdx (sIdx)}
                    <div class="rounded border border-border bg-bg/50 p-2">
                      <div class="flex items-center gap-1.5">
                        <input
                          value={std.title}
                          oninput={(e) =>
                            updateStandardTitle(sIdx, (e.currentTarget as HTMLInputElement).value)}
                          placeholder="Standard title"
                          aria-label="Standard {sIdx + 1} title"
                          class="h-7 min-w-0 flex-1 rounded border border-border bg-bg px-2 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                        />
                        <button
                          type="button"
                          onclick={() => addSubtask(sIdx)}
                          class="shrink-0 rounded px-1.5 py-1 text-[11px] text-muted hover:bg-hover hover:text-text"
                          title="Add subtask"
                        >
                          + Subtask
                        </button>
                        <button
                          type="button"
                          onclick={() => removeStandard(sIdx)}
                          class="shrink-0 rounded px-1.5 py-1 text-[11px] text-subtle hover:bg-hover hover:text-danger"
                          aria-label="Remove standard {sIdx + 1}"
                        >
                          ×
                        </button>
                      </div>
                      {#if std.subtasks.length > 0}
                        <div class="mt-1.5 space-y-1 pl-4">
                          {#each std.subtasks as sub, subIdx (subIdx)}
                            <div class="flex items-center gap-1.5">
                              <input
                                value={sub.title}
                                oninput={(e) =>
                                  updateSubtaskTitle(
                                    sIdx,
                                    subIdx,
                                    (e.currentTarget as HTMLInputElement).value,
                                  )}
                                placeholder="Subtask title"
                                aria-label="Standard {sIdx + 1} subtask {subIdx + 1}"
                                class="h-6 min-w-0 flex-1 rounded border border-border bg-bg px-2 text-[11.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                              />
                              <button
                                type="button"
                                onclick={() => removeSubtask(sIdx, subIdx)}
                                class="shrink-0 rounded px-1.5 py-0.5 text-[11px] text-subtle hover:bg-hover hover:text-danger"
                                aria-label="Remove subtask {subIdx + 1}"
                              >
                                ×
                              </button>
                            </div>
                          {/each}
                        </div>
                      {/if}
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          </div>

          {#if protoError}
            <p
              class="mt-3 rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
            >
              {protoError}
            </p>
          {/if}

          <div class="mt-4 flex items-center justify-end gap-1.5">
            <button
              type="button"
              onclick={() => {
                editing = false;
                protoError = null;
              }}
              class="h-8 rounded border border-border px-3 text-[12.5px] text-muted hover:bg-hover hover:text-text"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={savingProto}
              class="h-8 rounded bg-accent px-3.5 text-[12.5px] font-medium text-bg transition-opacity hover:opacity-90 disabled:opacity-50"
            >
              {savingProto ? "Saving…" : "Save protocol"}
            </button>
          </div>
        </form>
      {/if}
    </div>
  </div>
{/if}
