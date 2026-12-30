<script lang="ts">
  import type { VaultSource } from "../ipc";
  import { vaultStore } from "../state/vault.svelte";

  let step = $state<1 | 2>(1);
  let name = $state("");
  let parentDir = $state("");
  let templateId = $state("qa-standard");
  let protocolId = $state("");
  let sources = $state<VaultSource[]>([]);
  let sourceInput = $state("");
  let localError = $state<string | null>(null);
  let nameInput = $state<HTMLInputElement | null>(null);
  let dialogEl = $state<HTMLFormElement | null>(null);
  let previousFocus: HTMLElement | null = null;

  const selectedProtocol = $derived(
    protocolId ? (vaultStore.protocols.find((p) => p.id === protocolId) ?? null) : null,
  );
  const askSources = $derived(selectedProtocol ? selectedProtocol.askSources : false);

  const previewPath = $derived.by(() => {
    const p = parentDir.trim().replace(/[\\/]+$/, "");
    const n = name.trim();
    if (!p) return "";
    const sep = p.includes("/") && !p.includes("\\") ? "/" : "\\";
    return n ? `${p}${sep}${n}` : `${p}${sep}…`;
  });

  $effect(() => {
    if (vaultStore.newModalOpen) {
      previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      step = 1;
      name = "";
      parentDir = vaultStore.defaultParent;
      templateId = vaultStore.templates[0]?.id ?? "qa-standard";
      protocolId = "";
      sources = [];
      sourceInput = "";
      localError = null;
      queueMicrotask(() => nameInput?.focus());
    } else if (previousFocus) {
      const target = previousFocus;
      previousFocus = null;
      queueMicrotask(() => target.focus());
    }
  });

  function close(): void {
    vaultStore.newModalOpen = false;
  }

  async function browseParent(): Promise<void> {
    const picked = await vaultStore.pickFolder("Choose Parent Folder", parentDir);
    if (picked) {
      parentDir = picked;
      localError = null;
    }
  }

  function addSourcePath(rawPath: string): void {
    const trimmed = rawPath.trim();
    if (!trimmed) return;
    if (sources.some((s) => s.path.toLowerCase() === trimmed.toLowerCase())) {
      return;
    }
    const parts = trimmed.split(/[\\/]/).filter(Boolean);
    const label = parts[parts.length - 1] ?? trimmed;
    sources = [...sources, { id: "", name: label, path: trimmed }];
    sourceInput = "";
    localError = null;
  }

  async function browseSourceFolder(): Promise<void> {
    const picked = await vaultStore.pickFolder("Add Source Folder", "");
    if (picked) {
      addSourcePath(picked);
    }
  }

  async function browseSourceFile(): Promise<void> {
    const picked = await vaultStore.pickFile("Add Source File", "");
    if (picked) {
      addSourcePath(picked);
    }
  }

  function removeSourceAt(index: number): void {
    sources = sources.filter((_, i) => i !== index);
  }

  function updateSourceName(index: number, value: string): void {
    const s = sources[index];
    if (s) s.name = value;
  }

  function validateStep1(): boolean {
    localError = null;
    if (!name.trim()) {
      localError = "Name is required.";
      return false;
    }
    if (!parentDir.trim()) {
      localError = "Pick a folder.";
      return false;
    }
    return true;
  }

  function nextStep(): void {
    if (validateStep1()) {
      step = 2;
    }
  }

  async function submit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (vaultStore.busy) return;
    if (step === 1 && askSources) {
      nextStep();
      return;
    }
    if (!validateStep1()) {
      step = 1;
      return;
    }
    if (askSources && sourceInput.trim()) {
      addSourcePath(sourceInput);
    }
    const ok = await vaultStore.createVault(
      parentDir.trim(),
      name.trim(),
      templateId,
      selectedProtocol?.id ?? "",
      askSources ? sources : [],
    );
    if (!ok) {
      localError = vaultStore.error;
    }
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (!vaultStore.newModalOpen) return;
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

{#if vaultStore.newModalOpen}
  <div
    class="bv-anim-backdrop fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="new-vault-title"
  >
    <form
      bind:this={dialogEl}
      onsubmit={submit}
      class="bv-anim-modal max-h-full w-full max-w-md overflow-y-auto rounded-lg border border-border bg-sidebar p-5 shadow-2xl"
    >
      <div class="mb-4 flex items-center justify-between">
        <div>
          <h2 id="new-vault-title" class="text-[15px] font-semibold text-text">New vault</h2>
          <div class="mt-0.5 flex items-center gap-2 text-[11px] text-subtle">
            <span class={step === 1 ? "text-accent" : ""}>1. Project</span>
            {#if askSources}
              <span>·</span>
              <span class={step === 2 ? "text-accent" : ""}>2. Sources</span>
            {/if}
          </div>
        </div>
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

      {#if step === 1}
        <div class="space-y-3.5">
          <div>
            <label for="vault-name" class="mb-1 block text-[12px] font-medium text-muted">
              Name
            </label>
            <input
              id="vault-name"
              bind:this={nameInput}
              bind:value={name}
              placeholder="checkout-app"
              autocomplete="off"
              class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[13px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
            />
          </div>

          <div>
            <span class="mb-1.5 block text-[12px] font-medium text-muted">Template</span>
            <div class="grid grid-cols-2 gap-1.5">
              {#each vaultStore.templates as tpl (tpl.id)}
                <button
                  type="button"
                  onclick={() => (templateId = tpl.id)}
                  aria-pressed={templateId === tpl.id}
                  class="rounded border px-2.5 py-2 text-left transition-colors {templateId ===
                  tpl.id
                    ? 'border-accent bg-surface'
                    : 'border-border bg-bg/60 hover:border-subtle'}"
                >
                  <div class="text-[12.5px] font-medium text-text">{tpl.name}</div>
                  <div class="mt-0.5 truncate font-mono text-[10.5px] text-subtle">
                    {tpl.folders && tpl.folders.length > 0
                      ? tpl.folders.map((f) => `${f}/`).join(" ")
                      : "README.md"}
                  </div>
                </button>
              {/each}
            </div>
          </div>

          <div>
            <span class="mb-1.5 block text-[12px] font-medium text-muted">Protocol</span>
            <div class="grid grid-cols-2 gap-1.5">
              <button
                type="button"
                onclick={() => (protocolId = "")}
                aria-pressed={protocolId === ""}
                class="rounded border px-2.5 py-2 text-left transition-colors {protocolId === ''
                  ? 'border-accent bg-surface'
                  : 'border-border bg-bg/60 hover:border-subtle'}"
              >
                <div class="flex items-center justify-between gap-1.5">
                  <span class="truncate text-[12.5px] font-medium text-text">None</span>
                  <span class="text-[10.5px] text-subtle">default</span>
                </div>
              </button>
              {#each vaultStore.protocols as proto (proto.id)}
                <button
                  type="button"
                  onclick={() => (protocolId = proto.id)}
                  aria-pressed={protocolId === proto.id}
                  class="rounded border px-2.5 py-2 text-left transition-colors {protocolId ===
                  proto.id
                    ? 'border-accent bg-surface'
                    : 'border-border bg-bg/60 hover:border-subtle'}"
                >
                  <div class="flex items-center justify-between gap-1.5">
                    <span class="flex min-w-0 items-center gap-1">
                      <span class="truncate text-[12.5px] font-medium text-text">
                        {proto.name}
                      </span>
                      {#if proto.builtIn}
                        <span class="shrink-0 text-subtle" title="Built-in" aria-hidden="true">
                          <svg
                            class="h-3 w-3"
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            stroke-width="1.8"
                            stroke-linecap="round"
                            stroke-linejoin="round"
                          >
                            <rect width="18" height="11" x="3" y="11" rx="2" ry="2" />
                            <path d="M7 11V7a5 5 0 0 1 10 0v4" />
                          </svg>
                        </span>
                      {/if}
                    </span>
                    <span
                      class="flex shrink-0 items-center gap-1 text-[10.5px] text-subtle tabular-nums"
                    >
                      <span
                        class="inline-flex items-center gap-0.5"
                        title="{(proto.standards ?? []).length} standards"
                      >
                        <svg
                          class="h-3 w-3"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          stroke-width="1.8"
                          stroke-linecap="round"
                          stroke-linejoin="round"
                          aria-hidden="true"
                        >
                          <path d="m9 11 3 3L22 4" />
                          <path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11" />
                        </svg>
                        {(proto.standards ?? []).length}
                      </span>
                      {#if proto.askSources}
                        <svg
                          class="h-3 w-3 text-accent"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          stroke-width="1.8"
                          stroke-linecap="round"
                          stroke-linejoin="round"
                          aria-hidden="true"
                        >
                          <path
                            d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"
                          />
                        </svg>
                      {/if}
                      {#if proto.requireZeroOpenBugs}
                        <svg
                          class="h-3 w-3 text-h2"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          stroke-width="1.8"
                          stroke-linecap="round"
                          stroke-linejoin="round"
                          aria-hidden="true"
                        >
                          <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10" />
                          <path d="m9 12 2 2 4-4" />
                        </svg>
                      {/if}
                    </span>
                  </div>
                </button>
              {/each}
            </div>
          </div>

          <div>
            <label for="vault-parent" class="mb-1 block text-[12px] font-medium text-muted">
              Folder
            </label>
            <div class="flex gap-1.5">
              <input
                id="vault-parent"
                bind:value={parentDir}
                placeholder="C:\Projects"
                class="h-8 min-w-0 flex-1 rounded border border-border bg-bg px-2.5 font-mono text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
              />
              <button
                type="button"
                onclick={browseParent}
                class="h-8 shrink-0 rounded border border-border bg-surface px-2.5 text-[12px] text-text transition-colors hover:bg-hover"
              >
                Browse…
              </button>
            </div>
            {#if previewPath}
              <div class="mt-1 truncate font-mono text-[10.5px] text-subtle">{previewPath}</div>
            {/if}
          </div>
        </div>
      {:else}
        <div class="space-y-3">
          <div class="flex gap-1.5">
            <input
              bind:value={sourceInput}
              placeholder="Paste folder or file path…"
              aria-label="Source folder path"
              onkeydown={(e) => {
                if (e.key === "Enter" && sourceInput.trim()) {
                  e.preventDefault();
                  addSourcePath(sourceInput);
                }
              }}
              class="h-8 min-w-0 flex-1 rounded border border-border bg-bg px-2.5 font-mono text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
            />
            <button
              type="button"
              onclick={() => addSourcePath(sourceInput)}
              class="h-8 shrink-0 rounded border border-border bg-surface px-2.5 text-[12px] text-text transition-colors hover:bg-hover"
            >
              Add
            </button>
            <button
              type="button"
              onclick={browseSourceFolder}
              class="flex h-8 w-8 shrink-0 items-center justify-center rounded border border-border bg-surface text-muted transition-colors hover:bg-hover hover:text-text"
              title="Browse folder"
              aria-label="Browse folder"
            >
              <svg
                class="h-3.5 w-3.5"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.7"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path
                  d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"
                />
              </svg>
            </button>
            <button
              type="button"
              onclick={browseSourceFile}
              class="flex h-8 w-8 shrink-0 items-center justify-center rounded border border-border bg-surface text-muted transition-colors hover:bg-hover hover:text-text"
              title="Browse file"
              aria-label="Browse file"
            >
              <svg
                class="h-3.5 w-3.5"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.7"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z" />
                <path d="M14 2v4a2 2 0 0 0 2 2h4" />
              </svg>
            </button>
          </div>

          {#if sources.length === 0}
            <p
              class="rounded border border-dashed border-border py-6 text-center text-[12px] text-subtle"
            >
              No sources added. You can skip this or link folders/files later.
            </p>
          {:else}
            <div
              class="max-h-52 divide-y divide-border overflow-y-auto rounded border border-border bg-bg/50"
            >
              {#each sources as src, i (src.path)}
                <div class="flex items-center gap-2 px-2.5 py-1.5">
                  <div class="min-w-0 flex-1">
                    <input
                      value={src.name}
                      oninput={(e) =>
                        updateSourceName(i, (e.currentTarget as HTMLInputElement).value)}
                      aria-label="Source name"
                      class="w-full bg-transparent text-[12.5px] font-medium text-text focus:outline-none"
                    />
                    <div class="truncate font-mono text-[10.5px] text-subtle">{src.path}</div>
                  </div>
                  <button
                    type="button"
                    onclick={() => removeSourceAt(i)}
                    class="rounded p-1 text-subtle hover:bg-hover hover:text-danger"
                    title="Remove source"
                    aria-label="Remove {src.name}"
                  >
                    <svg
                      class="h-3.5 w-3.5"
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
          {/if}
        </div>
      {/if}

      {#if localError}
        <p
          class="mt-3 rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
        >
          {localError}
        </p>
      {/if}

      <div class="mt-5 flex items-center justify-between gap-2">
        <div>
          {#if step === 2}
            <button
              type="button"
              onclick={() => {
                localError = null;
                step = 1;
              }}
              class="h-8 rounded border border-border px-3 text-[12.5px] text-muted transition-colors hover:bg-hover hover:text-text"
            >
              Back
            </button>
          {/if}
        </div>
        <div class="flex gap-1.5">
          <button
            type="button"
            onclick={close}
            class="h-8 rounded border border-border px-3 text-[12.5px] text-muted transition-colors hover:bg-hover hover:text-text"
          >
            Cancel
          </button>
          {#if step === 1 && askSources}
            <button
              type="button"
              onclick={nextStep}
              class="h-8 rounded bg-accent px-3.5 text-[12.5px] font-medium text-bg transition-opacity hover:opacity-90"
            >
              Next
            </button>
          {:else}
            <button
              type="submit"
              disabled={vaultStore.busy}
              class="h-8 rounded bg-accent px-3.5 text-[12.5px] font-medium text-bg transition-opacity hover:opacity-90 disabled:opacity-50"
            >
              {vaultStore.busy ? "Creating…" : "Create"}
            </button>
          {/if}
        </div>
      </div>
    </form>
  </div>
{/if}
