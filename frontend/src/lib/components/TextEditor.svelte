<script lang="ts">
  import { editorStore } from "../state/editor.svelte";

  function handleInput(e: Event): void {
    const target = e.currentTarget as HTMLTextAreaElement;
    editorStore.updateText(target.value);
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

<div class="flex min-h-0 flex-1 flex-col bg-bg">
  <textarea
    value={editorStore.draftText}
    oninput={handleInput}
    onkeydown={handleKeydown}
    spellcheck="false"
    aria-label="Text editor"
    class="min-h-0 flex-1 resize-none bg-bg px-6 py-4 font-mono text-[13px] leading-relaxed text-text outline-none selection:bg-accent/25"
  ></textarea>
</div>
