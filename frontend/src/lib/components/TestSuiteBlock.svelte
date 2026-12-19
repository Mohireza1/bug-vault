<script lang="ts">
  import type { TestCase, TestSuite } from "../ipc";
  import { TestState } from "../ipc";
  import TestSuiteBlock from "./TestSuiteBlock.svelte";

  interface Props {
    suite: TestSuite;
    depth: number;
    matches: (tc: TestCase) => boolean;
  }

  let { suite, depth, matches }: Props = $props();
  let expanded = $state(true);

  function countVisible(s: TestSuite): number {
    const own = (s.tests ?? []).filter(matches).length;
    const nested = (s.suites ?? []).reduce((sum, child) => sum + countVisible(child), 0);
    return own + nested;
  }

  const visibleCount = $derived(countVisible(suite));
  const filteredTests = $derived((suite.tests ?? []).filter(matches));
  const childSuites = $derived(suite.suites ?? []);
</script>

{#if visibleCount > 0}
  <section
    class="rounded-md border border-border bg-sidebar/50 {depth > 0 ? 'mt-2.5 ml-4' : ''}"
    aria-label="Suite {suite.name}"
  >
    <button
      type="button"
      onclick={() => (expanded = !expanded)}
      aria-expanded={expanded}
      class="flex w-full items-center justify-between gap-2 px-3 py-2 text-left transition-colors hover:bg-hover/60"
    >
      <span class="flex min-w-0 items-center gap-2">
        <svg
          class="h-3.5 w-3.5 shrink-0 text-subtle transition-transform {expanded
            ? 'rotate-90'
            : ''}"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="m9 18 6-6-6-6" />
        </svg>
        <svg
          class="h-3.5 w-3.5 shrink-0 text-accent"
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
        <span dir="auto" class="truncate text-[13px] font-semibold text-text">{suite.name}</span>
      </span>
      <span class="shrink-0 font-mono text-[11px] text-subtle">{visibleCount}</span>
    </button>

    {#if expanded}
      <div class="border-t border-border/70 px-2 pt-1.5 pb-2">
        {#each filteredTests as tc (tc.id)}
          <article class="rounded px-2.5 py-2 transition-colors hover:bg-hover/40">
            <div class="flex flex-wrap items-center gap-2">
              <span
                class="h-2 w-2 shrink-0 rounded-full {tc.state === TestState.StateSkipped
                  ? 'bg-h3'
                  : tc.state === TestState.StatePassed
                    ? 'bg-h2'
                    : tc.state === TestState.StateFailed
                      ? 'bg-danger'
                      : 'bg-subtle'}"
                title={tc.state === TestState.StateSkipped ? "Skipped" : "Not run"}
                aria-hidden="true"
              ></span>
              <span dir="auto" class="text-[13px] font-medium text-text">{tc.title}</span>
              {#if tc.only}
                <span class="rounded bg-accent/15 px-1.5 py-0.5 font-mono text-[10px] text-accent">
                  only
                </span>
              {/if}
              {#if tc.state === TestState.StateSkipped}
                <span class="rounded bg-h3/15 px-1.5 py-0.5 text-[10.5px] text-h3">
                  skipped{tc.skipReason ? `: ${tc.skipReason}` : ""}
                </span>
              {/if}
              {#each tc.tags ?? [] as tag (tag)}
                <span class="rounded bg-surface px-1.5 py-0.5 font-mono text-[10.5px] text-italic">
                  {tag}
                </span>
              {/each}
              <span class="ml-auto font-mono text-[10.5px] text-subtle">L{tc.line}</span>
            </div>

            {#if tc.description}
              <p class="mt-1 pl-4 text-[12px] text-muted">{tc.description}</p>
            {/if}

            {#if tc.steps && tc.steps.length > 0}
              <ol class="mt-1.5 space-y-0.5 pl-4 text-[12px] text-muted">
                {#each tc.steps as step, idx (idx)}
                  <li class="flex items-start gap-2">
                    <span class="w-4 shrink-0 font-mono text-[11px] text-subtle">{idx + 1}.</span>
                    <span>{step}</span>
                  </li>
                {/each}
              </ol>
            {/if}
          </article>
        {/each}

        {#each childSuites as child (child.name + ":" + child.line)}
          <TestSuiteBlock suite={child} depth={depth + 1} {matches} />
        {/each}
      </div>
    {/if}
  </section>
{/if}
