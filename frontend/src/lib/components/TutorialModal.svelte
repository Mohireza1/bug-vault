<script lang="ts">
  import { onDestroy } from "svelte";
  import { uiStore } from "../state/ui.svelte";
  import { vaultStore } from "../state/vault.svelte";

  const TOTAL_STEPS = 6;

  let step = $state(0);
  let demoBugDone = $state(false);
  let demoSeverity = $state<"critical" | "high" | "medium" | "low">("high");
  let demoPriority = $state<"p0" | "p1" | "p2" | "p3">("p1");
  let demoSubA = $state(true);
  let demoSubB = $state(false);
  let demoCaseOpen = $state(true);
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

  const TITLES = [
    "Vaults & Protocols",
    "Sources (Folders & Files)",
    "Bug Tracker",
    "Test Cases (Qase)",
    "Playwright & JMeter",
    "Standards & Finish Gate",
  ] as const;
</script>

<svelte:window onkeydown={handleKeydown} />

{#if uiStore.tutorialOpen}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="tutorial-title"
  >
    <div
      bind:this={dialogEl}
      class="flex w-full max-w-lg flex-col rounded-lg border border-border bg-sidebar p-5 shadow-2xl"
    >
      <!-- Header -->
      <div class="mb-4 flex items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <span
            class="flex h-6 w-6 items-center justify-center rounded bg-accent/15 text-[12px] font-semibold text-accent tabular-nums"
          >
            {step + 1}
          </span>
          <h2 id="tutorial-title" class="text-[15px] font-semibold text-text">
            {TITLES[step]}
          </h2>
        </div>
        <button
          type="button"
          onclick={close}
          class="rounded p-1 text-subtle hover:bg-hover hover:text-text"
          aria-label="Close tutorial"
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

      <!-- Step content -->
      <div class="min-h-[210px] space-y-3 text-[12.5px] text-muted">
        {#if step === 0}
          <p>
            Each project gets its own lightweight vault. Pick a <strong class="text-text">
              template
            </strong>
            for files and a <strong class="text-text">protocol</strong> for your QA rules.
          </p>
          <div class="grid grid-cols-2 gap-2">
            <div class="rounded-md border border-accent/60 bg-surface/70 p-2.5">
              <div class="text-[12.5px] font-medium text-text">Game QA</div>
              <div class="mt-1 flex items-center gap-1.5 text-[10.5px] text-subtle">
                <span class="rounded bg-bg px-1.5 py-0.5 tabular-nums">9 standards</span>
                <span class="rounded bg-bg px-1.5 py-0.5 text-accent">sources</span>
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
            class="flex items-center justify-between rounded border border-border bg-bg/50 px-3 py-2"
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
            Link scattered <strong class="text-text">folders or single files</strong> from anywhere on
            disk without copying them into the vault.
          </p>
          <div
            class="space-y-1.5 rounded-md border border-border bg-bg/60 p-2.5 font-mono text-[11.5px]"
          >
            <div class="flex items-center gap-2 text-h2">
              <span class="h-1.5 w-1.5 rounded-full bg-h2"></span>
              <span>D:\repos\web</span>
            </div>
            <div class="flex items-center gap-2 text-accent">
              <span class="h-1.5 w-1.5 rounded-full bg-accent"></span>
              <span>D:\tests\smoke.spec.ts</span>
            </div>
          </div>
          <button
            type="button"
            onclick={() => void tryCopyDemo()}
            class="h-7 rounded border border-border bg-surface px-3 text-[11.5px] text-text hover:bg-hover"
          >
            {demoCopied ? "Copied both paths" : "Try bulk copy"}
          </button>
        {:else if step === 2}
          <p>
            Create a <code class="font-mono text-code">.bugs.md</code> file. Every entry enforces severity,
            priority, and automatic timestamps in Obsidian Tasks format.
          </p>
          <div class="rounded-md border border-border bg-bg/70 p-3">
            <div class="flex items-center gap-2">
              <input
                type="checkbox"
                bind:checked={demoBugDone}
                aria-label="Toggle demo bug"
                class="accent-accent"
              />
              <span class="text-[12.5px] {demoBugDone ? 'text-subtle line-through' : 'text-text'}">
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
            Open any <code class="font-mono text-code">.cases.json</code> or Qase JSON export
            directly. Edit suites, metadata, and steps in <strong class="text-text">Rich</strong>
            mode — or toggle <strong class="text-text">Source</strong> for raw JSON.
          </p>
          <div class="rounded-md border border-border bg-bg/70 p-2.5">
            <button
              type="button"
              onclick={() => (demoCaseOpen = !demoCaseOpen)}
              aria-expanded={demoCaseOpen}
              class="flex w-full items-center justify-between gap-2 text-left"
            >
              <span class="flex items-center gap-2">
                <span class="font-mono text-[10.5px] text-subtle">#8981</span>
                <span class="text-[12.5px] font-medium text-text">Verify checkout success</span>
              </span>
              <span class="rounded bg-danger/15 px-1.5 py-0.5 text-[10px] text-danger">high</span>
            </button>
            {#if demoCaseOpen}
              <div class="mt-2 grid grid-cols-2 gap-1.5 border-t border-border/60 pt-2 text-[11px]">
                <div class="rounded bg-surface/70 px-2 py-1 text-text">1. Click Pay</div>
                <div class="rounded bg-surface/70 px-2 py-1 text-h2">Receipt shown</div>
              </div>
            {/if}
          </div>
        {:else if step === 4}
          <p>
            Open Playwright tests or JMeter plans in a sleek <strong class="text-text">Rich</strong>
            dashboard, and switch to <strong class="text-text">Source</strong> anytime to edit code with
            scroll-synced line numbers.
          </p>
          <div class="grid grid-cols-2 gap-2 font-mono text-[11.5px]">
            <div class="rounded-md border border-border bg-bg/60 px-3 py-2 text-h1">
              .spec.ts / .test.ts
            </div>
            <div class="rounded-md border border-border bg-bg/60 px-3 py-2 text-h2">
              test_*.py / *_test.py
            </div>
            <div class="rounded-md border border-border bg-bg/60 px-3 py-2 text-h3">
              .jmx (JMeter plan)
            </div>
            <div class="rounded-md border border-border bg-bg/60 px-3 py-2 text-muted">
              .jtl (results log)
            </div>
          </div>
        {:else}
          <p>
            A project can only be marked <strong class="text-text">Done</strong> when every standard (and
            its subtasks) is checked and open bugs meet your protocol gate.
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
          <div class="flex flex-wrap gap-1.5 pt-1 font-mono text-[10.5px] text-subtle">
            <span class="rounded bg-surface px-1.5 py-0.5">Ctrl+Shift+N Vault</span>
            <span class="rounded bg-surface px-1.5 py-0.5">Ctrl+K Link</span>
            <span class="rounded bg-surface px-1.5 py-0.5">Ctrl+\ Sidebar</span>
            <span class="rounded bg-surface px-1.5 py-0.5">Ctrl+, Settings</span>
            <span class="rounded bg-surface px-1.5 py-0.5">F1 Tutorial</span>
          </div>
        {/if}
      </div>

      <!-- Footer navigation -->
      <div class="mt-5 flex items-center justify-between gap-2 border-t border-border/70 pt-3">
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
    </div>
  </div>
{/if}
