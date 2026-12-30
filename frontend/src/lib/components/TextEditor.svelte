<script lang="ts">
  import { editorStore } from "../state/editor.svelte";
  import ContextMenu, { type MenuItem } from "./ContextMenu.svelte";

  let gutterEl = $state<HTMLDivElement | null>(null);
  let textareaEl = $state<HTMLTextAreaElement | null>(null);
  let ctxMenu = $state<{ x: number; y: number; hasSelection: boolean } | null>(null);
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

  function handleContextMenu(e: MouseEvent): void {
    if (e.shiftKey) return;
    e.preventDefault();
    const el = textareaEl;
    const hasSelection = !!el && el.selectionStart !== el.selectionEnd;
    ctxMenu = { x: e.clientX, y: e.clientY, hasSelection };
  }

  const menuItems = $derived.by((): MenuItem[] => {
    const hasSel = ctxMenu?.hasSelection ?? false;
    return [
      {
        kind: "action",
        label: "Cut",
        icon: "cut",
        shortcut: "Ctrl+X",
        disabled: !hasSel,
        onSelect: () => {
          const el = textareaEl;
          if (!el) return;
          const s = el.selectionStart;
          const end = el.selectionEnd;
          if (s === end) return;
          const selected = el.value.slice(s, end);
          void navigator.clipboard.writeText(selected).catch(() => {});
          const next = el.value.slice(0, s) + el.value.slice(end);
          editorStore.updateText(next);
          queueMicrotask(() => {
            el.focus();
            el.setSelectionRange(s, s);
          });
        },
      },
      {
        kind: "action",
        label: "Copy",
        icon: "copy",
        shortcut: "Ctrl+C",
        disabled: !hasSel,
        onSelect: () => {
          const el = textareaEl;
          if (!el || el.selectionStart === el.selectionEnd) return;
          void navigator.clipboard
            .writeText(el.value.slice(el.selectionStart, el.selectionEnd))
            .catch(() => {});
        },
      },
      {
        kind: "action",
        label: "Paste",
        icon: "paste",
        shortcut: "Ctrl+V",
        onSelect: () => {
          const el = textareaEl;
          if (!el) return;
          void navigator.clipboard
            .readText()
            .then((text) => {
              if (!text) return;
              const s = el.selectionStart;
              const end = el.selectionEnd;
              const next = el.value.slice(0, s) + text + el.value.slice(end);
              editorStore.updateText(next);
              queueMicrotask(() => {
                el.focus();
                el.setSelectionRange(s + text.length, s + text.length);
              });
            })
            .catch(() => {});
        },
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Select all",
        icon: "selectAll",
        shortcut: "Ctrl+A",
        onSelect: () => {
          textareaEl?.focus();
          textareaEl?.select();
        },
      },
    ];
  });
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
    bind:this={textareaEl}
    value={editorStore.draftText}
    oninput={handleInput}
    onscroll={handleScroll}
    onkeydown={handleKeydown}
    oncontextmenu={handleContextMenu}
    dir="ltr"
    wrap="off"
    spellcheck="false"
    aria-label="Text editor"
    class="min-h-0 min-w-0 flex-1 resize-none overflow-auto bg-bg px-5 py-4 text-left font-mono text-[13px] leading-relaxed text-text outline-none [unicode-bidi:isolate] selection:bg-accent/25"
  ></textarea>
</div>

{#if ctxMenu}
  <ContextMenu
    x={ctxMenu.x}
    y={ctxMenu.y}
    items={menuItems}
    label="Editor actions"
    onClose={() => (ctxMenu = null)}
  />
{/if}
