<script lang="ts">
  import { onMount } from "svelte";
  import {
    RETEST_STATUS_OPTIONS,
    countStatusesInRun,
    type RetestStatus,
    type TestRun,
  } from "../editor/runs";
  import type { QaseFlatCase } from "../editor/qase";

  export type NewRunMode = "empty" | "retest" | "clone";

  interface Props {
    flatCases: QaseFlatCase[];
    sourceRun: TestRun;
    suggestedNumber: number;
    onCreate: (opts: { mode: NewRunMode; name: string; statuses: RetestStatus[] }) => void;
    onClose: () => void;
  }

  let { flatCases, sourceRun, suggestedNumber, onCreate, onClose }: Props = $props();

  const statusCounts = $derived(countStatusesInRun(flatCases, sourceRun));

  let mode = $state<NewRunMode>(
    "empty",
  );
  let selected = $state<Record<RetestStatus, boolean>>({
    failed: true,
    blocked: true,
    skipped: false,
    invalid: true,
  });
  let nameEdited = $state(false);
  let nameValue = $state("");
  let nameInput = $state<HTMLInputElement | null>(null);

  onMount(() => {
    nameInput?.focus();
    nameInput?.select();
  });

  const defaultName = $derived(
    mode === "retest"
      ? `Retest #${suggestedNumber}`
      : mode === "clone"
        ? `${sourceRun.name} (copy)`
        : `Run #${suggestedNumber}`,
  );
  const effectiveName = $derived(nameEdited ? nameValue : defaultName);

  const selectedStatuses = $derived(
    RETEST_STATUS_OPTIONS.filter((o) => selected[o.id]).map((o) => o.id),
  );
  const matchedRetestCount = $derived(
    selectedStatuses.reduce((sum, st) => sum + statusCounts[st], 0),
  );
  const canSubmit = $derived(mode !== "retest" || matchedRetestCount > 0);

  function submit(e: Event): void {
    e.preventDefault();
    if (!canSubmit) return;
    onCreate({
      mode,
      name: effectiveName.trim() || defaultName,
      statuses: selectedStatuses,
    });
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      e.preventDefault();
      onClose();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

<div
  class="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
  role="dialog"
  aria-modal="true"
  aria-labelledby="new-run-title"
>
  <form
    onsubmit={submit}
    class="w-full max-w-md rounded-xl border border-border bg-sidebar p-5 shadow-2xl"
  >
    <div class="mb-4 flex items-start justify-between">
      <div>
        <h2 id="new-run-title" class="text-[15px] font-semibold text-text">New test run</h2>
        <p class="mt-0.5 text-[11.5px] text-subtle">
          Runs are completely isolated and never spill into each other.
        </p>
      </div>
      <button
        type="button"
        onclick={onClose}
        class="rounded-md p-1 text-subtle hover:bg-hover hover:text-text"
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
      <div>
        <label for="new-run-name" class="mb-1 block text-[12px] font-medium text-muted">
          Run name
        </label>
        <input
          bind:this={nameInput}
          id="new-run-name"
          dir="auto"
          value={effectiveName}
          oninput={(e) => {
            nameEdited = true;
            nameValue = (e.currentTarget as HTMLInputElement).value;
          }}
          placeholder={defaultName}
          class="h-8 w-full rounded-md border border-border bg-bg px-2.5 text-[12.5px] text-text focus:border-accent focus:outline-none"
        />
      </div>

      <div class="space-y-2" role="radiogroup" aria-label="New run mode">
        <button
          type="button"
          role="radio"
          aria-checked={mode === "empty"}
          onclick={() => (mode = "empty")}
          class="flex w-full items-start gap-2.5 rounded-lg border px-3 py-2.5 text-left transition-colors {mode ===
          'empty'
            ? 'border-accent bg-accent/10'
            : 'border-border bg-bg/40 hover:border-subtle'}"
        >
          <span
            class="mt-0.5 h-3.5 w-3.5 shrink-0 rounded-full border {mode === 'empty'
              ? 'border-4 border-accent bg-bg'
              : 'border-subtle'}"
          ></span>
          <span class="min-w-0">
            <span class="block text-[12.5px] font-medium text-text">Empty run</span>
            <span class="block text-[11px] text-subtle">
              Start fresh at 0/{flatCases.length} across all test cases.
            </span>
          </span>
        </button>

        <button
          type="button"
          role="radio"
          aria-checked={mode === "retest"}
          onclick={() => (mode = "retest")}
          class="flex w-full items-start gap-2.5 rounded-lg border px-3 py-2.5 text-left transition-colors {mode ===
          'retest'
            ? 'border-accent bg-accent/10'
            : 'border-border bg-bg/40 hover:border-subtle'}"
        >
          <span
            class="mt-0.5 h-3.5 w-3.5 shrink-0 rounded-full border {mode === 'retest'
              ? 'border-4 border-accent bg-bg'
              : 'border-subtle'}"
          ></span>
          <span class="min-w-0 flex-1">
            <span class="block text-[12.5px] font-medium text-text">
              Retest selected statuses from <span class="text-accent">{sourceRun.name}</span>
            </span>
            <span class="block text-[11px] text-subtle">
              Strictly scoped to matched cases — no carried-over results.
            </span>
          </span>
        </button>

        {#if mode === "retest"}
          <div
            class="grid grid-cols-2 gap-1.5 rounded-md border border-border/80 bg-bg/60 p-2.5 pl-3"
          >
            {#each RETEST_STATUS_OPTIONS as opt (opt.id)}
              <label
                class="flex cursor-pointer items-center justify-between gap-2 rounded px-2 py-1 text-[11.5px] hover:bg-hover/70"
              >
                <span class="flex items-center gap-2 text-text">
                  <input
                    type="checkbox"
                    bind:checked={selected[opt.id]}
                    class="accent-accent"
                  />
                  {opt.label}
                </span>
                <span class="font-mono text-[10.5px] text-subtle tabular-nums">
                  {statusCounts[opt.id]}
                </span>
              </label>
            {/each}
            <div class="col-span-2 mt-0.5 border-t border-border/60 pt-1.5 text-[11px] text-subtle tabular-nums">
              {matchedRetestCount} case{matchedRetestCount === 1 ? "" : "s"} will be included in this retest run.
            </div>
          </div>
        {/if}

        <button
          type="button"
          role="radio"
          aria-checked={mode === "clone"}
          onclick={() => (mode = "clone")}
          class="flex w-full items-start gap-2.5 rounded-lg border px-3 py-2.5 text-left transition-colors {mode ===
          'clone'
            ? 'border-accent bg-accent/10'
            : 'border-border bg-bg/40 hover:border-subtle'}"
        >
          <span
            class="mt-0.5 h-3.5 w-3.5 shrink-0 rounded-full border {mode === 'clone'
              ? 'border-4 border-accent bg-bg'
              : 'border-subtle'}"
          ></span>
          <span class="min-w-0">
            <span class="block text-[12.5px] font-medium text-text">
              Clone <span class="text-accent">{sourceRun.name}</span>
            </span>
            <span class="block text-[11px] text-subtle">
              Independent deep copy of results, notes, and attachments.
            </span>
          </span>
        </button>
      </div>
    </div>

    <div class="mt-5 flex items-center justify-end gap-1.5">
      <button
        type="button"
        onclick={onClose}
        class="h-8 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text"
      >
        Cancel
      </button>
      <button
        type="submit"
        disabled={!canSubmit}
        class="h-8 rounded bg-accent px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-40"
      >
        Create run
      </button>
    </div>
  </form>
</div>
