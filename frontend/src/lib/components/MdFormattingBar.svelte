<script lang="ts">
  import type { Editor } from "@tiptap/core";

  interface Props {
    editor: Editor | null;
    tick: number;
    disabled: boolean;
    outlineVisible: boolean;
    onOpenLink: () => void;
    onOpenFind: () => void;
    onToggleOutline: () => void;
    onInsertTable: () => void;
  }

  let {
    editor,
    tick,
    disabled,
    outlineVisible,
    onOpenLink,
    onOpenFind,
    onToggleOutline,
    onInsertTable,
  }: Props = $props();

  function isActive(name: string, attrs?: Record<string, unknown>): boolean {
    void tick;
    return !!editor?.isActive(name, attrs);
  }

  function btnClass(active = false): string {
    return `flex h-6 min-w-[24px] items-center justify-center rounded px-1.5 text-[11.5px] transition-colors disabled:opacity-35 ${
      active ? "bg-accent/20 text-accent" : "text-muted hover:bg-hover hover:text-text"
    }`;
  }
</script>

<div
  role="toolbar"
  tabindex="-1"
  aria-label="Markdown formatting toolbar"
  class="bv-anim-slide-down flex shrink-0 flex-wrap items-center gap-0.5 border-b border-border/70 bg-sidebar/60 px-3 py-1"
  onmousedown={(e) => e.preventDefault()}
>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().undo().run()}
    title="Undo (Ctrl+Z)"
    aria-label="Undo"
    class={btnClass()}
  >
    ↶
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().redo().run()}
    title="Redo (Ctrl+Y)"
    aria-label="Redo"
    class={btnClass()}
  >
    ↷
  </button>

  <span class="mx-1 h-3.5 w-px bg-border"></span>

  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleHeading({ level: 1 }).run()}
    title="Heading 1"
    class="{btnClass(isActive('heading', { level: 1 }))} font-mono text-[10.5px] font-semibold"
  >
    H1
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleHeading({ level: 2 }).run()}
    title="Heading 2"
    class="{btnClass(isActive('heading', { level: 2 }))} font-mono text-[10.5px] font-semibold"
  >
    H2
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleHeading({ level: 3 }).run()}
    title="Heading 3"
    class="{btnClass(isActive('heading', { level: 3 }))} font-mono text-[10.5px] font-semibold"
  >
    H3
  </button>

  <span class="mx-1 h-3.5 w-px bg-border"></span>

  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleBold().run()}
    title="Bold (Ctrl+B)"
    class="{btnClass(isActive('bold'))} font-bold"
  >
    B
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleItalic().run()}
    title="Italic (Ctrl+I)"
    class="{btnClass(isActive('italic'))} italic"
  >
    I
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleStrike().run()}
    title="Strikethrough"
    class="{btnClass(isActive('strike'))} line-through"
  >
    S
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleCode().run()}
    title="Inline code"
    class="{btnClass(isActive('code'))} font-mono text-[10.5px]"
  >
    &lt;/&gt;
  </button>

  <span class="mx-1 h-3.5 w-px bg-border"></span>

  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleBulletList().run()}
    title="Bullet list"
    class={btnClass(isActive("bulletList"))}
  >
    • List
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleOrderedList().run()}
    title="Numbered list"
    class={btnClass(isActive("orderedList"))}
  >
    1. List
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleTaskList().run()}
    title="Task list"
    class={btnClass(isActive("taskList"))}
  >
    ☑ Task
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleBlockquote().run()}
    title="Quote"
    class={btnClass(isActive("blockquote"))}
  >
    “ Quote
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().toggleCodeBlock().run()}
    title="Code block"
    class="{btnClass(isActive('codeBlock'))} font-mono text-[10.5px]"
  >
    ```
  </button>

  <span class="mx-1 h-3.5 w-px bg-border"></span>

  <button
    type="button"
    {disabled}
    onclick={onInsertTable}
    title="Insert 3×3 table"
    class={btnClass(isActive("table"))}
  >
    Table
  </button>
  <button
    type="button"
    {disabled}
    onclick={() => editor?.chain().focus().setHorizontalRule().run()}
    title="Divider"
    class={btnClass()}
  >
    —
  </button>
  <button
    type="button"
    {disabled}
    onclick={onOpenLink}
    title="Insert or edit link (Ctrl+K)"
    class={btnClass(isActive("link"))}
  >
    Link
  </button>

  <div class="ml-auto flex items-center gap-0.5">
    <button type="button" onclick={onOpenFind} title="Find & Replace (Ctrl+F)" class={btnClass()}>
      Find
    </button>
    <button
      type="button"
      onclick={onToggleOutline}
      title="Toggle document outline"
      class={btnClass(outlineVisible)}
    >
      Outline
    </button>
  </div>
</div>
