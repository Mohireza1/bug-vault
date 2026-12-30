<script lang="ts">
  import { onDestroy } from "svelte";
  import { KEYBINDING_DEFS, formatComboParts, keybindingsStore } from "../state/keybindings.svelte";
  import { uiStore } from "../state/ui.svelte";
  import { vaultStore } from "../state/vault.svelte";

  const TITLES = [
    "Vaults & Protocols",
    "Sources (Folders & Files)",
    "Bug Tracker",
    "Test Cases & Runner",
    "Standards & Finish Gate",
    "Plugins & Git Sync",
    "Customize & Shortcuts",
  ] as const;

  const TOTAL_STEPS = TITLES.length;

  let activeTab = $state<"walkthrough" | "help">("walkthrough");
  let step = $state(0);
  let demoBugDone = $state(false);
  let demoSeverity = $state<"critical" | "high" | "medium" | "low">("high");
  let demoPriority = $state<"p0" | "p1" | "p2" | "p3">("p1");
  let demoRunStatus = $state<"untested" | "passed" | "failed" | "blocked">("passed");
  let demoSubA = $state(true);
  let demoSubB = $state(false);
  let demoCopied = $state(false);
  let demoCopiedTimer: ReturnType<typeof setTimeout> | null = null;
  let dialogEl = $state<HTMLElement | null>(null);
  let previousFocus: HTMLElement | null = null;

  onDestroy(() => {
    if (demoCopiedTimer) clearTimeout(demoCopiedTimer);
  });

  const demoParentUnlocked = $derived(demoSubA && demoSubB);
  const demoBugLine = $derived(
    `- [${demoBugDone ? "x" : " "}] **Login button** freezes on double click [severity:: ${demoSeverity}] [priority:: ${demoPriority}] [created:: 2026-12-19 10:00]${demoBugDone ? " [completed:: 2026-12-19 10:15]" : ""}`,
  );

  $effect(() => {
    if (uiStore.tutorialOpen) {
      previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      activeTab = "walkthrough";
      step = 0;
      demoCopied = false;
      queueMicrotask(() => dialogEl?.querySelector<HTMLElement>("button")?.focus());
    } else if (previousFocus) {
      const target = previousFocus;
      previousFocus = null;
      queueMicrotask(() => target.focus());
    }
  });

  function close(): void {
    uiStore.tutorialOpen = false;
  }

  function next(): void {
    if (step < TOTAL_STEPS - 1) {
      step++;
    } else {
      uiStore.markTutorialDone();
    }
  }

  function prev(): void {
    if (step > 0) step--;
  }

  function openNewVault(): void {
    uiStore.tutorialOpen = false;
    vaultStore.newModalOpen = true;
  }

  function openSettings(): void {
    uiStore.tutorialOpen = false;
    uiStore.settingsOpen = true;
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (!uiStore.tutorialOpen) return;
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
      return;
    }
    if (activeTab !== "walkthrough") return;
    const target = e.target as HTMLElement | null;
    if (target?.closest("input, textarea, select")) return;
    if (e.key === "ArrowRight") {
      e.preventDefault();
      next();
    } else if (e.key === "ArrowLeft") {
      e.preventDefault();
      prev();
    }
  }

  async function tryCopyDemo(): Promise<void> {
    try {
      await navigator.clipboard.writeText("D:\\repos\\web\nD:\\tests\\smoke.spec.ts");
    } catch {
      // Clipboard may be unavailable in tests.
    }
    demoCopied = true;
    if (demoCopiedTimer) clearTimeout(demoCopiedTimer);
    demoCopiedTimer = setTimeout(() => {
      demoCopied = false;
    }, 1400);
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if uiStore.tutorialOpen}
  <div
    class="bv-anim-backdrop fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="tutorial-title"
  >
    <div
      bind:this={dialogEl}
      class="bv-anim-modal @container flex h-[min(520px,100%)] w-full max-w-lg flex-col overflow-hidden rounded-lg border border-border bg-sidebar shadow-2xl"
    >
      <!-- Header -->
      <div
        class="flex shrink-0 items-center justify-between gap-3 border-b border-border px-4 py-3"
      >
        <div class="flex min-w-0 items-center gap-2">
          {#if activeTab === "walkthrough"}
            <span
              class="flex h-6 w-6 shrink-0 items-center justify-center rounded bg-accent/15 font-mono text-[11.5px] font-semibold text-accent tabular-nums"
            >
              {step + 1}
            </span>
          {/if}
          <h2 id="tutorial-title" class="truncate text-[14px] font-semibold text-text">
            {activeTab === "walkthrough" ? TITLES[step] : "Shortcuts & Reference"}
          </h2>
        </div>
        <div class="flex shrink-0 items-center gap-1.5">
          <div
            class="flex items-center rounded-md border border-border bg-bg p-0.5 text-[11px]"
            role="tablist"
            aria-label="Help sections"
          >
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "walkthrough"}
              onclick={() => (activeTab = "walkthrough")}
              class="rounded-sm px-2 py-0.5 transition-colors {activeTab === 'walkthrough'
                ? 'bg-surface font-medium text-text'
                : 'text-subtle hover:text-text'}"
            >
              Guide
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "help"}
              onclick={() => (activeTab = "help")}
              class="rounded-sm px-2 py-0.5 transition-colors {activeTab === 'help'
                ? 'bg-surface font-medium text-text'
                : 'text-subtle hover:text-text'}"
            >
              Help
            </button>
          </div>
          <button
            type="button"
            onclick={close}
            class="flex h-7 w-7 items-center justify-center rounded text-subtle hover:bg-hover hover:text-text"
            title="Close (Esc)"
            aria-label="Close tutorial"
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

      <!-- Body -->
      <div class="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-3.5 text-[12.5px] text-muted">
        {#if activeTab === "walkthrough"}
          {#if step === 0}
            <p>
              Every project lives in its own plain folder on disk. Pick a
              <strong class="text-text">template</strong> for starter files and a
              <strong class="text-text">protocol</strong> for your QA rules.
            </p>
            <div class="grid grid-cols-2 gap-2">
              <div class="rounded-md border border-accent/60 bg-surface/70 p-2.5">
                <div class="text-[12.5px] font-medium text-text">None</div>
                <div class="mt-1 flex items-center gap-1.5 text-[10.5px] text-subtle">
                  <span class="rounded bg-bg px-1.5 py-0.5">default</span>
                </div>
              </div>
              <div class="rounded-md border border-border bg-bg/60 p-2.5">
                <div class="text-[12.5px] font-medium text-text">Example</div>
                <div class="mt-1 flex items-center gap-1.5 text-[10.5px] text-subtle">
                  <span class="rounded bg-surface px-1.5 py-0.5 tabular-nums">2 standards</span>
                </div>
              </div>
            </div>
            <div
              class="flex flex-wrap items-center justify-between gap-2 rounded border border-border bg-bg/50 px-3 py-2"
            >
              <span class="text-[11.5px] text-subtle">
                Create or duplicate protocols in Settings → Protocols
              </span>
              <button
                type="button"
                onclick={openNewVault}
                class="h-7 shrink-0 rounded bg-accent px-2.5 text-[11.5px] font-medium text-bg hover:opacity-90"
              >
                New vault
              </button>
            </div>
          {:else if step === 1}
            <p>
              Link external <strong class="text-text">folders or single files</strong> from anywhere on
              disk without copying them into your vault. Changes reload live.
            </p>
            <div
              class="space-y-1.5 rounded-md border border-border bg-bg/60 p-2.5 font-mono text-[11.5px]"
            >
              <div class="flex items-center gap-2 text-h2">
                <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-h2"></span>
                <span class="truncate">D:\repos\web</span>
              </div>
              <div class="flex items-center gap-2 text-accent">
                <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-accent"></span>
                <span class="truncate">D:\tests\smoke.spec.ts</span>
              </div>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <button
                type="button"
                onclick={() => void tryCopyDemo()}
                class="h-7 rounded border border-border bg-surface px-3 text-[11.5px] text-text hover:bg-hover"
              >
                {demoCopied ? "Copied both paths" : "Try bulk copy"}
              </button>
              <span class="text-[11px] text-subtle">
                Playwright (<code class="font-mono text-code">.spec.ts</code>,
                <code class="font-mono text-code">test_*.py</code>) &amp; JMeter (<code
                  class="font-mono text-code"
                >
                  .jmx
                </code>) open in Rich dashboards.
              </span>
            </div>
          {:else if step === 2}
            <p>
              Track bugs in <code class="font-mono text-code">.bugs.md</code> with severity,
              priority, pasted screenshots (<code class="font-mono text-code">Ctrl+V</code>),
              drag-reorder, and self-contained Base64 Markdown export.
            </p>
            <div class="rounded-md border border-border bg-bg/70 p-3">
              <div class="flex items-center gap-2">
                <input
                  type="checkbox"
                  bind:checked={demoBugDone}
                  aria-label="Toggle demo bug"
                  class="accent-accent"
                />
                <span
                  class="text-[12.5px] {demoBugDone ? 'text-subtle line-through' : 'text-text'}"
                >
                  <strong>Login button</strong> freezes on double click
                </span>
              </div>
              <div class="mt-2 flex flex-wrap items-center gap-1 pl-5">
                {#each ["critical", "high", "medium", "low"] as sev (sev)}
                  <button
                    type="button"
                    onclick={() => (demoSeverity = sev as typeof demoSeverity)}
                    aria-pressed={demoSeverity === sev}
                    class="rounded px-1.5 py-0.5 text-[10.5px] capitalize {demoSeverity === sev
                      ? 'bg-danger/20 text-danger'
                      : 'bg-surface text-subtle hover:text-text'}"
                  >
                    {sev}
                  </button>
                {/each}
                <span class="mx-1 h-3 w-px bg-border"></span>
                {#each ["p0", "p1", "p2", "p3"] as prio (prio)}
                  <button
                    type="button"
                    onclick={() => (demoPriority = prio as typeof demoPriority)}
                    aria-pressed={demoPriority === prio}
                    class="rounded px-1.5 py-0.5 font-mono text-[10.5px] uppercase {demoPriority ===
                    prio
                      ? 'bg-accent/20 text-accent'
                      : 'bg-surface text-subtle hover:text-text'}"
                  >
                    {prio}
                  </button>
                {/each}
              </div>
              <pre
                class="mt-2.5 overflow-x-auto rounded bg-sidebar px-2 py-1.5 font-mono text-[10.5px] text-subtle">{demoBugLine}</pre>
            </div>
          {:else if step === 3}
            <p>
              Open <code class="font-mono text-code">.cases.json</code> to switch between
              <strong class="text-text">Run</strong>, <strong class="text-text">Cases</strong>, and
              <strong class="text-text">JSON</strong>. Log failures straight into a linked
              <code class="font-mono text-code">.bugs.md</code> with two-way status sync.
            </p>
            <div class="rounded-md border border-border bg-bg/70 p-3">
              <div class="flex items-center justify-between gap-2">
                <span class="flex min-w-0 items-center gap-2">
                  <span class="font-mono text-[10.5px] text-subtle">#8981</span>
                  <span class="truncate text-[12.5px] font-medium text-text">
                    Verify checkout success
                  </span>
                </span>
                <span
                  class="shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] uppercase {demoRunStatus ===
                  'passed'
                    ? 'bg-h2/20 text-h2'
                    : demoRunStatus === 'failed'
                      ? 'bg-danger/20 text-danger'
                      : demoRunStatus === 'blocked'
                        ? 'bg-h3/20 text-h3'
                        : 'bg-surface text-subtle'}"
                >
                  {demoRunStatus}
                </span>
              </div>
              <div class="mt-2.5 flex flex-wrap items-center gap-1">
                {#each [{ id: "passed", key: "P", cls: "text-h2" }, { id: "failed", key: "F", cls: "text-danger" }, { id: "blocked", key: "B", cls: "text-h3" }, { id: "untested", key: "U", cls: "text-muted" }] as st (st.id)}
                  <button
                    type="button"
                    onclick={() => (demoRunStatus = st.id as typeof demoRunStatus)}
                    aria-pressed={demoRunStatus === st.id}
                    class="inline-flex items-center gap-1 rounded border px-2 py-0.5 text-[11px] capitalize transition-colors {demoRunStatus ===
                    st.id
                      ? 'border-accent/60 bg-surface text-text'
                      : 'border-border bg-bg text-subtle hover:text-text'}"
                  >
                    <kbd class="font-mono text-[9.5px] {st.cls}">{st.key}</kbd>
                    <span>{st.id}</span>
                  </button>
                {/each}
              </div>
            </div>
          {:else if step === 4}
            <p>
              Mark a project <strong class="text-text">Done</strong> only when every standard (and its
              subtasks) is checked and open bugs pass your protocol gate.
            </p>
            <div class="space-y-1.5 rounded-md border border-border bg-bg/70 p-3">
              <div class="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={demoParentUnlocked}
                  disabled={!demoParentUnlocked}
                  aria-label="Header and Footer"
                  class="accent-accent"
                />
                <span class="font-medium {demoParentUnlocked ? 'text-h2' : 'text-text'}">
                  Header and Footer
                </span>
                {#if !demoParentUnlocked}
                  <span class="rounded bg-surface px-1.5 py-0.5 text-[10px] text-subtle">
                    locked
                  </span>
                {/if}
              </div>
              <div class="space-y-1 pl-6 text-[12px]">
                <label class="flex cursor-pointer items-center gap-2">
                  <input type="checkbox" bind:checked={demoSubA} class="accent-accent" />
                  <span>Microphone icon</span>
                </label>
                <label class="flex cursor-pointer items-center gap-2">
                  <input type="checkbox" bind:checked={demoSubB} class="accent-accent" />
                  <span>Responsive footer</span>
                </label>
              </div>
            </div>
          {:else if step === 5}
            <p>
              Extend Bug Vault with optional first-party plugins—all toggleable in
              <strong class="text-text">Settings → Plugins</strong>.
            </p>
            <div class="grid grid-cols-1 gap-2 @[380px]:grid-cols-2">
              <div class="rounded-md border border-border bg-bg/60 p-2.5">
                <div class="text-[12px] font-medium text-text">Test Runner</div>
                <div class="mt-0.5 text-[11px] text-subtle">
                  Isolated runs, retest failed, step notes &amp; history.
                </div>
              </div>
              <div class="rounded-md border border-border bg-bg/60 p-2.5">
                <div class="text-[12px] font-medium text-text">Qase Sync</div>
                <div class="mt-0.5 text-[11px] text-subtle">
                  Pull suites, diff-sync cases, push run results.
                </div>
              </div>
              <div class="rounded-md border border-border bg-bg/60 p-2.5">
                <div class="text-[12px] font-medium text-text">Git Sync</div>
                <div class="mt-0.5 text-[11px] text-subtle">
                  Back up a vault or shared parent folder; clone on a new PC.
                </div>
              </div>
              <div class="rounded-md border border-border bg-bg/60 p-2.5">
                <div class="text-[12px] font-medium text-text">QA Stats &amp; Badges</div>
                <div class="mt-0.5 text-[11px] text-subtle">
                  15 ranks, 29 badges, 8-chapter Story Campaign &amp; Wrapped.
                </div>
              </div>
            </div>
          {:else}
            <p>
              Tune <strong class="text-text">UI scale (80–200%)</strong>, proportional
              <strong class="text-text">font size (11–18px)</strong>,
              <strong class="text-text">Vazirmatn / RTL</strong>, and remap any hotkey in Settings.
            </p>
            <div class="flex flex-wrap gap-1.5 font-mono text-[10.5px] text-subtle">
              {#each KEYBINDING_DEFS.slice(0, 6) as def (def.id)}
                <span class="rounded bg-surface px-1.5 py-0.5">
                  <strong class="text-text">
                    {formatComboParts(keybindingsStore.get(def.id)).join("+")}
                  </strong>
                  {def.label}
                </span>
              {/each}
            </div>
            <div
              class="flex flex-wrap items-center justify-between gap-2 rounded border border-border bg-bg/50 px-3 py-2"
            >
              <span class="text-[11.5px] text-subtle">
                Switch to the <strong class="text-text">Help</strong> tab anytime for the full shortcut
                &amp; file reference.
              </span>
              <button
                type="button"
                onclick={openSettings}
                class="h-7 shrink-0 rounded border border-border bg-surface px-2.5 text-[11.5px] text-text hover:bg-hover"
              >
                Open Settings
              </button>
            </div>
          {/if}
        {:else}
          <!-- Help & Shortcuts Reference Tab -->
          <div class="space-y-3">
            <div>
              <div class="mb-1.5 flex items-center justify-between">
                <span class="text-[11.5px] font-semibold text-text">Global Shortcuts</span>
                <button
                  type="button"
                  onclick={openSettings}
                  class="text-[11px] text-accent hover:underline"
                >
                  Remap in Settings
                </button>
              </div>
              <div class="divide-y divide-border/60 rounded-md border border-border bg-bg/50">
                {#each KEYBINDING_DEFS as def (def.id)}
                  <div class="flex items-center justify-between gap-2 px-2.5 py-1.5 text-[11.5px]">
                    <span class="truncate text-muted">{def.label}</span>
                    <span class="flex shrink-0 items-center gap-0.5 font-mono text-[10px]">
                      {#each formatComboParts(keybindingsStore.get(def.id)) as part, idx (idx)}
                        <kbd
                          class="rounded border border-border bg-surface px-1.5 py-0.5 text-text"
                        >
                          {part}
                        </kbd>
                      {/each}
                    </span>
                  </div>
                {/each}
              </div>
            </div>

            <div>
              <div class="mb-1.5 text-[11.5px] font-semibold text-text">Test Runner Shortcuts</div>
              <div class="grid grid-cols-2 gap-1.5 font-mono text-[10.5px]">
                <div class="flex justify-between rounded border border-border bg-bg/50 px-2 py-1">
                  <span class="text-subtle">Status</span>
                  <span class="text-text">P · F · B · S · I</span>
                </div>
                <div class="flex justify-between rounded border border-border bg-bg/50 px-2 py-1">
                  <span class="text-subtle">Note / Next</span>
                  <span class="text-text">/ · Ctrl+Enter</span>
                </div>
                <div class="flex justify-between rounded border border-border bg-bg/50 px-2 py-1">
                  <span class="text-subtle">Prev / Next</span>
                  <span class="text-text">← · →</span>
                </div>
                <div class="flex justify-between rounded border border-border bg-bg/50 px-2 py-1">
                  <span class="text-subtle">Close panel</span>
                  <span class="text-text">Esc</span>
                </div>
              </div>
            </div>

            <div>
              <div class="mb-1.5 text-[11.5px] font-semibold text-text">File Formats</div>
              <div class="grid grid-cols-2 gap-1.5 text-[11px]">
                <div class="rounded border border-border bg-bg/50 px-2.5 py-1.5">
                  <code class="font-mono text-danger">*.bugs.md</code>
                  <span class="ml-1.5 text-subtle">Bug tracker</span>
                </div>
                <div class="rounded border border-border bg-bg/50 px-2.5 py-1.5">
                  <code class="font-mono text-accent">*.cases.json</code>
                  <span class="ml-1.5 text-subtle">Test cases &amp; runs</span>
                </div>
                <div class="rounded border border-border bg-bg/50 px-2.5 py-1.5">
                  <code class="font-mono text-h1">.spec.ts / test_*.py</code>
                  <span class="ml-1.5 text-subtle">Playwright</span>
                </div>
                <div class="rounded border border-border bg-bg/50 px-2.5 py-1.5">
                  <code class="font-mono text-h3">*.jmx / *.jtl</code>
                  <span class="ml-1.5 text-subtle">JMeter plans</span>
                </div>
              </div>
            </div>
          </div>
        {/if}
      </div>

      <!-- Footer navigation (walkthrough only) -->
      {#if activeTab === "walkthrough"}
        <div
          class="flex shrink-0 items-center justify-between gap-2 border-t border-border/70 px-4 py-3"
        >
          <div class="flex items-center gap-1.5" role="group" aria-label="Tutorial steps">
            {#each TITLES as title, i (title)}
              <button
                type="button"
                onclick={() => (step = i)}
                aria-label="Step {i + 1}: {title}"
                aria-current={step === i ? "step" : undefined}
                class="h-1.5 rounded-full transition-all {step === i
                  ? 'w-5 bg-accent'
                  : i < step
                    ? 'w-1.5 bg-accent/50'
                    : 'w-1.5 bg-border hover:bg-subtle'}"
              ></button>
            {/each}
          </div>
          <div class="flex items-center gap-1.5">
            {#if step > 0}
              <button
                type="button"
                onclick={prev}
                class="h-7 rounded border border-border px-2.5 text-[12px] text-muted hover:bg-hover hover:text-text"
              >
                Back
              </button>
            {/if}
            <button
              type="button"
              onclick={next}
              class="h-7 rounded bg-accent px-3 text-[12px] font-medium text-bg hover:opacity-90"
            >
              {step === TOTAL_STEPS - 1 ? "Done" : "Next"}
            </button>
          </div>
        </div>
      {/if}
    </div>
  </div>
{/if}
