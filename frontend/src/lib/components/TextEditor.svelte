<script lang="ts">
  import { editorStore } from "../state/editor.svelte";

  let gutterEl = $state<HTMLDivElement | null>(null);
  const lineNumbers = $derived(
    Array.from({ length: Math.max(1, editorStore.draftText.split("\n").length) }, (_, i) => i + 1),
  );

  function handleInput(e: Event): void {
    const target = e.currentTarget as HTMLTextAreaElement;
    editorStore.updateText(target.value);
  }

  function handleScroll(e: Event): void {
    if (gutterEl) {
      gutterEl.scrollTop = (e.currentTarget as HTMLTextAreaElement).scrollTop;
    }
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (e.key === "Tab") {
      e.preventDefault();
      const el = e.currentTarget as HTMLTextAreaElement;
      const start = el.selectionStart;
      const end = el.selectionEnd;
      const next = el.value.slice(0, start) + "  " + el.value.slice(end);
      el.value = next;
      el.selectionStart = el.selectionEnd = start + 2;
      editorStore.updateText(next);
    }
  }
</script>

<div class="flex min-h-0 flex-1 bg-bg">
  <div
    bind:this={gutterEl}
    aria-hidden="true"
    class="w-12 shrink-0 overflow-hidden border-r border-border/60 bg-sidebar/40 py-4 pr-3 text-right font-mono text-[13px] leading-relaxed text-subtle/70 tabular-nums select-none"
  >
    {#each lineNumbers as num (num)}
      <div>{num}</div>
    {/each}
  </div>
  <textarea
    value={editorStore.draftText}
    oninput={handleInput}
    onscroll={handleScroll}
    onkeydown={handleKeydown}
    dir="ltr"
    wrap="off"
    spellcheck="false"
    aria-label="Text editor"
    class="min-h-0 min-w-0 flex-1 resize-none overflow-auto bg-bg px-5 py-4 text-left font-mono text-[13px] leading-relaxed text-text outline-none [unicode-bidi:isolate] selection:bg-accent/25"
  ></textarea>
</div>
