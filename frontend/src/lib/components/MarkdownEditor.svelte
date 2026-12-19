<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import { Editor } from "@tiptap/core";
  import StarterKit from "@tiptap/starter-kit";
  import { Markdown } from "@tiptap/markdown";
  import TaskList from "@tiptap/extension-task-list";
  import TaskItem from "@tiptap/extension-task-item";
  import Image from "@tiptap/extension-image";
  import Placeholder from "@tiptap/extension-placeholder";
  import CodeBlockLowlight from "@tiptap/extension-code-block-lowlight";
  import { common, createLowlight } from "lowlight";
  import {
    parseFrontmatter,
    serializeFrontmatter,
    type FrontmatterField,
  } from "../editor/frontmatter";
  import { editorStore } from "../state/editor.svelte";
  import { uiStore } from "../state/ui.svelte";
  import ContextMenu, { type MenuItem } from "./ContextMenu.svelte";

  const imageCache: Record<string, string> = {};
  const lowlight = createLowlight(common);

  const VaultCodeBlock = CodeBlockLowlight.extend({
    addKeyboardShortcuts() {
      return {
        ...this.parent?.(),
        Tab: () => {
          if (!this.editor.isActive("codeBlock")) return false;
          return this.editor.commands.insertContent("  ");
        },
        "Shift-Tab": () => {
          if (!this.editor.isActive("codeBlock")) return false;
          const { state, dispatch } = this.editor.view;
          const pos = state.selection.$from;
          const blockStart = pos.start();
          const lineStart =
            pos.parentOffset > 0
              ? pos.parent.textContent.lastIndexOf("\n", pos.parentOffset - 1) + 1
              : 0;
          const lineText = pos.parent.textContent.slice(lineStart);
          const match = /^ {1,2}/.exec(lineText);
          if (!match) return true;
          const from = blockStart + lineStart;
          const tr = state.tr.delete(from, from + match[0].length);
          dispatch(tr);
          return true;
        },
      };
    },
  });

  // Renders vault-relative image paths (e.g. attachments/foo.png) via Go data URLs
  // while keeping the underlying markdown src clean and Obsidian-compatible.
  const VaultImage = Image.extend({
    addNodeView() {
      return ({ node }) => {
        const img = document.createElement("img");
        img.alt = String(node.attrs.alt ?? "");
        let latestSrc = "";

        const applySrc = (rawSrc: string): void => {
          latestSrc = rawSrc;
          if (!rawSrc) return;
          if (/^(https?:|data:|blob:)/i.test(rawSrc)) {
            img.src = rawSrc;
            return;
          }
          const cached = imageCache[rawSrc];
          if (cached) {
            img.src = cached;
            return;
          }
          void editorStore.loadImageDataUrl(rawSrc).then((url) => {
            if (url) {
              imageCache[rawSrc] = url;
              if (latestSrc === rawSrc) img.src = url;
            }
          });
        };

        applySrc(String(node.attrs.src ?? ""));

        return {
          dom: img,
          update(updated) {
            if (updated.type.name !== node.type.name) return false;
            img.alt = String(updated.attrs.alt ?? "");
            applySrc(String(updated.attrs.src ?? ""));
            return true;
          },
        };
      };
    },
  });

  const initialParsed = parseFrontmatter(editorStore.draftText);

  let editorEl = $state<HTMLElement | null>(null);
  let sourceGutterEl = $state<HTMLDivElement | null>(null);
  let editor: Editor | null = null;
  let mode = $state<"rich" | "source">("rich");
  const sourceLineNumbers = $derived(
    Array.from({ length: Math.max(1, editorStore.draftText.split("\n").length) }, (_, i) => i + 1),
  );

  function handleSourceScroll(e: Event): void {
    if (sourceGutterEl) {
      sourceGutterEl.scrollTop = (e.currentTarget as HTMLTextAreaElement).scrollTop;
    }
  }
  let hasFrontmatter = $state(initialParsed.hasFrontmatter);
  let rawFrontmatter = $state(initialParsed.rawBlock);
  let fields = $state<FrontmatterField[]>(initialParsed.fields);
  let propsOpen = $state(true);
  let tick = $state(0);

  let bubble = $state<{ x: number; y: number } | null>(null);
  let contextMenu = $state<{ x: number; y: number; hasSelection: boolean } | null>(null);
  let linkDialog = $state<{
    x: number;
    y: number;
    url: string;
    text: string;
    originalText: string;
    error: string | null;
    hasExisting: boolean;
    from: number;
    to: number;
  } | null>(null);
  let linkUrlInput = $state<HTMLInputElement | null>(null);
  let isPointerSelecting = false;
  let bubbleTimer: ReturnType<typeof setTimeout> | null = null;

  function normalizeLinkUrl(raw: string): string {
    const trimmed = raw.trim();
    if (!trimmed) return "";
    if (/^(https?:|mailto:|#|\/|\.\.?\/)/i.test(trimmed)) return trimmed;
    if (/^[a-z][a-z0-9+.-]*:/i.test(trimmed)) return ""; // block unsafe schemes like javascript:, data:, vbscript:
    if (/^[\w-]+(\.[\w-]+)+([/?#].*)?$/.test(trimmed)) return `https://${trimmed}`;
    return trimmed;
  }

  function isSafeExternalUrl(url: string): boolean {
    return /^(https?:|mailto:)/i.test(url.trim());
  }

  function openLinkDialog(): void {
    if (!editor || mode !== "rich") return;
    contextMenu = null;
    bubble = null;
    clearBubbleTimer();

    const active = editor.isActive("link");
    if (active) {
      editor.chain().focus().extendMarkRange("link").run();
    }
    const { from, to } = editor.state.selection;
    const selectedText = from !== to ? editor.state.doc.textBetween(from, to, " ") : "";
    const existingHref = active ? String(editor.getAttributes("link").href ?? "") : "";

    const scale = uiStore.scale || 1;
    let x = window.innerWidth / scale / 2;
    let y = 120;
    try {
      const start = editor.view.coordsAtPos(from);
      const end = editor.view.coordsAtPos(to);
      x = (start.left + end.right) / 2 / scale;
      y = (end.bottom + 8) / scale;
      const maxX = Math.max(165, window.innerWidth / scale - 165);
      const maxY = Math.max(56, window.innerHeight / scale - 180);
      x = Math.max(165, Math.min(x, maxX));
      y = Math.max(56, Math.min(y, maxY));
    } catch {
      // Fallback coordinates when coordsAtPos is unavailable (e.g. jsdom).
    }

    linkDialog = {
      x,
      y,
      url: existingHref,
      text: selectedText,
      originalText: selectedText,
      error: null,
      hasExisting: active,
      from,
      to,
    };
    queueMicrotask(() => {
      linkUrlInput?.focus();
      linkUrlInput?.select();
    });
  }

  function closeLinkDialog(refocusEditor = true): void {
    linkDialog = null;
    if (refocusEditor && editor && mode === "rich") {
      editor.commands.focus();
    }
  }

  function applyLink(e: SubmitEvent): void {
    e.preventDefault();
    if (!editor || !linkDialog) return;
    const raw = linkDialog.url.trim();
    const { from, to } = linkDialog;
    if (!raw) {
      if (linkDialog.hasExisting) {
        editor.chain().focus().setTextSelection({ from, to }).unsetLink().run();
      }
      linkDialog = null;
      return;
    }

    const url = normalizeLinkUrl(raw);
    if (!url) {
      linkDialog.error = "Only http, https, mailto, or relative links are allowed.";
      return;
    }

    const displayText = linkDialog.text.trim();
    const chain = editor.chain().focus().setTextSelection({ from, to });
    if (from === to) {
      chain
        .insertContent({
          type: "text",
          text: displayText || url,
          marks: [{ type: "link", attrs: { href: url } }],
        })
        .run();
    } else if (displayText && displayText !== linkDialog.originalText) {
      chain
        .insertContent({
          type: "text",
          text: displayText,
          marks: [{ type: "link", attrs: { href: url } }],
        })
        .run();
    } else {
      chain.setLink({ href: url }).run();
    }
    linkDialog = null;
  }

  function removeLink(): void {
    if (!editor || !linkDialog) return;
    const { from, to } = linkDialog;
    editor.chain().focus().setTextSelection({ from, to }).unsetLink().run();
    linkDialog = null;
  }

  function openCurrentLink(): void {
    if (!linkDialog) return;
    const url = normalizeLinkUrl(linkDialog.url);
    if (isSafeExternalUrl(url)) {
      window.open(url, "_blank", "noopener,noreferrer");
    }
  }

  function clearBubbleTimer(): void {
    if (bubbleTimer) {
      clearTimeout(bubbleTimer);
      bubbleTimer = null;
    }
  }

  function scheduleBubble(delayMs: number): void {
    clearBubbleTimer();
    bubbleTimer = setTimeout(() => {
      bubbleTimer = null;
      updateBubble();
    }, delayMs);
  }

  function handlePointerDown(): void {
    isPointerSelecting = true;
    clearBubbleTimer();
    bubble = null;
  }

  function handlePointerUp(): void {
    if (!isPointerSelecting) return;
    isPointerSelecting = false;
    requestAnimationFrame(() => updateBubble());
  }

  function pushUpdate(body: string): void {
    editorStore.updateText(serializeFrontmatter(hasFrontmatter, fields, body, rawFrontmatter));
  }

  function currentBody(): string {
    if (mode === "rich" && editor) {
      return editor.getMarkdown();
    }
    return parseFrontmatter(editorStore.draftText).body;
  }

  function updateField(index: number, value: string): void {
    const field = fields[index];
    if (!field) return;
    field.value = value;
    pushUpdate(currentBody());
  }

  function isActive(name: string, attrs?: Record<string, unknown>): boolean {
    void tick;
    return editor ? editor.isActive(name, attrs) : false;
  }

  function runCmd(fn: (e: Editor) => void): void {
    if (!editor) return;
    fn(editor);
    tick++;
  }

  function switchMode(next: "rich" | "source"): void {
    if (next === mode) return;
    clearBubbleTimer();
    bubble = null;
    contextMenu = null;
    linkDialog = null;
    if (next === "source" && editor) {
      pushUpdate(editor.getMarkdown());
    } else if (next === "rich" && editor) {
      const parsed = parseFrontmatter(editorStore.draftText);
      hasFrontmatter = parsed.hasFrontmatter;
      rawFrontmatter = parsed.rawBlock;
      fields = parsed.fields;
      editor.commands.setContent(parsed.body, { contentType: "markdown" });
    }
    mode = next;
  }

  function handleSourceInput(e: Event): void {
    const el = e.currentTarget as HTMLTextAreaElement;
    editorStore.updateText(el.value);
  }

  function updateBubble(): void {
    if (!editor || mode !== "rich" || contextMenu) {
      bubble = null;
      return;
    }
    const { selection } = editor.state;
    if (selection.empty) {
      bubble = null;
      return;
    }
    const domSel = window.getSelection();
    if (!domSel || domSel.rangeCount === 0) {
      bubble = null;
      return;
    }
    const rect = domSel.getRangeAt(0).getBoundingClientRect();
    if (rect.width === 0 && rect.height === 0) {
      bubble = null;
      return;
    }
    const scale = uiStore.scale || 1;
    const vw = window.innerWidth / scale;
    const x = Math.min(Math.max((rect.left + rect.width / 2) / scale, 130), vw - 130);
    const y = Math.max(rect.top / scale - 42, 12);
    bubble = { x, y };
  }

  function handleContextMenu(e: MouseEvent): void {
    if (mode !== "rich" || !editor) return;
    e.preventDefault();
    clearBubbleTimer();
    bubble = null;
    contextMenu = {
      x: e.clientX,
      y: e.clientY,
      hasSelection: !editor.state.selection.empty,
    };
  }

  const editorMenuItems = $derived.by((): MenuItem[] => {
    const hasSel = contextMenu?.hasSelection ?? false;
    return [
      {
        kind: "action",
        label: "Cut",
        icon: "cut",
        shortcut: "Ctrl+X",
        disabled: !hasSel,
        onSelect: () => void menuCut(),
      },
      {
        kind: "action",
        label: "Copy",
        icon: "copy",
        shortcut: "Ctrl+C",
        disabled: !hasSel,
        onSelect: () => void menuCopy(),
      },
      {
        kind: "action",
        label: "Paste",
        icon: "paste",
        shortcut: "Ctrl+V",
        onSelect: () => void menuPaste(),
      },
      {
        kind: "action",
        label: "Paste plain text",
        icon: "text",
        shortcut: "Ctrl+Shift+V",
        onSelect: () => void menuPaste(),
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Select all",
        icon: "selectAll",
        shortcut: "Ctrl+A",
        onSelect: () => runCmd((e) => e.chain().focus().selectAll().run()),
      },
      {
        kind: "submenu",
        label: "Format",
        icon: "format",
        items: [
          {
            kind: "action",
            label: "Bold",
            icon: "bold",
            shortcut: "Ctrl+B",
            onSelect: () => runCmd((e) => e.chain().focus().toggleBold().run()),
          },
          {
            kind: "action",
            label: "Italic",
            icon: "italic",
            shortcut: "Ctrl+I",
            onSelect: () => runCmd((e) => e.chain().focus().toggleItalic().run()),
          },
          {
            kind: "action",
            label: "Strikethrough",
            icon: "strike",
            onSelect: () => runCmd((e) => e.chain().focus().toggleStrike().run()),
          },
          {
            kind: "action",
            label: "Inline code",
            icon: "code",
            onSelect: () => runCmd((e) => e.chain().focus().toggleCode().run()),
          },
          { kind: "separator" },
          {
            kind: "action",
            label: "Clear formatting",
            icon: "clear",
            onSelect: () => runCmd((e) => e.chain().focus().unsetAllMarks().clearNodes().run()),
          },
        ],
      },
      {
        kind: "submenu",
        label: "Insert",
        icon: "plus",
        items: [
          {
            kind: "action",
            label: "Heading 1",
            icon: "heading",
            shortcut: "H1",
            onSelect: () => runCmd((e) => e.chain().focus().toggleHeading({ level: 1 }).run()),
          },
          {
            kind: "action",
            label: "Heading 2",
            icon: "heading",
            shortcut: "H2",
            onSelect: () => runCmd((e) => e.chain().focus().toggleHeading({ level: 2 }).run()),
          },
          {
            kind: "action",
            label: "Heading 3",
            icon: "heading",
            shortcut: "H3",
            onSelect: () => runCmd((e) => e.chain().focus().toggleHeading({ level: 3 }).run()),
          },
          { kind: "separator" },
          {
            kind: "action",
            label: "Bullet list",
            icon: "list",
            onSelect: () => runCmd((e) => e.chain().focus().toggleBulletList().run()),
          },
          {
            kind: "action",
            label: "Numbered list",
            icon: "orderedList",
            onSelect: () => runCmd((e) => e.chain().focus().toggleOrderedList().run()),
          },
          {
            kind: "action",
            label: "Task list",
            icon: "task",
            onSelect: () => runCmd((e) => e.chain().focus().toggleTaskList().run()),
          },
          { kind: "separator" },
          {
            kind: "action",
            label: "Quote",
            icon: "quote",
            onSelect: () => runCmd((e) => e.chain().focus().toggleBlockquote().run()),
          },
          {
            kind: "action",
            label: "Code block",
            icon: "codeBlock",
            onSelect: () => runCmd((e) => e.chain().focus().toggleCodeBlock().run()),
          },
          {
            kind: "action",
            label: "Divider",
            icon: "divider",
            onSelect: () => runCmd((e) => e.chain().focus().setHorizontalRule().run()),
          },
          { kind: "separator" },
          {
            kind: "action",
            label: "Link",
            icon: "link",
            shortcut: "Ctrl+K",
            onSelect: () => openLinkDialog(),
          },
        ],
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Undo",
        icon: "undo",
        shortcut: "Ctrl+Z",
        onSelect: () => runCmd((e) => e.chain().focus().undo().run()),
      },
      {
        kind: "action",
        label: "Redo",
        icon: "redo",
        shortcut: "Ctrl+Y",
        onSelect: () => runCmd((e) => e.chain().focus().redo().run()),
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Copy Markdown",
        icon: "copy",
        onSelect: () => void editorStore.copyCurrent(),
      },
      {
        kind: "action",
        label: "Save",
        icon: "save",
        shortcut: "Ctrl+S",
        disabled: !editorStore.dirty,
        onSelect: () => void editorStore.saveNow(),
      },
      {
        kind: "action",
        label: mode === "rich" ? "Switch to Source" : "Switch to Rich",
        icon: "switch",
        onSelect: () => switchMode(mode === "rich" ? "source" : "rich"),
      },
    ];
  });

  function closeMenus(): void {
    contextMenu = null;
  }

  function handleWindowKey(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      if (linkDialog) {
        e.preventDefault();
        closeLinkDialog(true);
        return;
      }
      contextMenu = null;
      bubble = null;
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k" && mode === "rich") {
      if (editor?.isFocused || linkDialog) {
        e.preventDefault();
        openLinkDialog();
      }
    }
  }

  async function menuCut(): Promise<void> {
    closeMenus();
    if (!editor) return;
    const { from, to } = editor.state.selection;
    if (from === to) return;
    const text = editor.state.doc.textBetween(from, to, "\n");
    try {
      await navigator.clipboard.writeText(text);
      editor.chain().focus().deleteSelection().run();
    } catch {
      // Clipboard may be unavailable in restricted contexts.
    }
  }

  async function menuCopy(): Promise<void> {
    closeMenus();
    if (!editor) return;
    const { from, to } = editor.state.selection;
    if (from === to) return;
    const text = editor.state.doc.textBetween(from, to, "\n");
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      // Clipboard may be unavailable in restricted contexts.
    }
  }

  async function menuPaste(): Promise<void> {
    closeMenus();
    if (!editor) return;
    try {
      const text = await navigator.clipboard.readText();
      if (text) {
        const { state, dispatch } = editor.view;
        dispatch(state.tr.insertText(text));
        editor.commands.focus();
      }
    } catch {
      // Fall back quietly if clipboard read is blocked.
    }
  }

  function focusEditorSurface(e: MouseEvent): void {
    handlePointerDown();
    if (e.target === e.currentTarget && editor) {
      editor.commands.focus("end");
    }
  }

  async function handlePaste(event: ClipboardEvent): Promise<void> {
    const items = event.clipboardData?.items;
    if (!items || !editor) return;

    for (const item of Array.from(items)) {
      if (item.type.startsWith("image/")) {
        event.preventDefault();
        const file = item.getAsFile();
        if (!file) return;
        const saved = await editorStore.savePastedImage(file);
        if (saved && editor) {
          imageCache[saved.relPath] = saved.dataUrl;
          editor.chain().focus().setImage({ src: saved.relPath, alt: "screenshot" }).run();
        }
        return;
      }
    }
  }

  onMount(() => {
    if (!editorEl) return;
    editor = new Editor({
      element: editorEl,
      extensions: [
        StarterKit.configure({
          heading: { levels: [1, 2, 3] },
          codeBlock: false,
          link: {
            openOnClick: false,
            autolink: true,
            linkOnPaste: true,
            HTMLAttributes: {
              rel: "noopener noreferrer nofollow",
            },
          },
        }),
        VaultCodeBlock.configure({ lowlight }),
        Markdown,
        TaskList,
        TaskItem.configure({ nested: true }),
        VaultImage,
        Placeholder.configure({
          placeholder: "Write bug details, steps, or notes…",
        }),
      ],
      content: initialParsed.body,
      contentType: "markdown",
      editorProps: {
        attributes: {
          class: "bv-editor",
          "aria-label": "Markdown editor",
        },
        handlePaste(_view, event) {
          const hasImage = Array.from(event.clipboardData?.items ?? []).some((i) =>
            i.type.startsWith("image/"),
          );
          if (hasImage) {
            void handlePaste(event);
            return true;
          }
          return false;
        },
      },
      onTransaction() {
        tick++;
      },
      onSelectionUpdate() {
        if (isPointerSelecting) {
          clearBubbleTimer();
          bubble = null;
          return;
        }
        if (editor?.state.selection.empty) {
          clearBubbleTimer();
          bubble = null;
          return;
        }
        scheduleBubble(250);
      },
      onBlur() {
        clearBubbleTimer();
        bubble = null;
      },
      onUpdate({ editor: e }) {
        pushUpdate(e.getMarkdown());
      },
    });
  });

  onDestroy(() => {
    clearBubbleTimer();
    editor?.destroy();
    editor = null;
  });
</script>

<svelte:window onclick={closeMenus} onkeydown={handleWindowKey} onmouseup={handlePointerUp} />

<div class="flex min-h-0 flex-1 flex-col bg-bg">
  <!-- Formatting toolbar -->
  <div
    class="flex shrink-0 items-center justify-between gap-2 border-b border-border bg-sidebar/60 px-3 py-1"
  >
    <div
      class="flex flex-wrap items-center gap-0.5 {mode === 'source'
        ? 'pointer-events-none opacity-40'
        : ''}"
      role="toolbar"
      aria-label="Formatting"
    >
      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().toggleBold().run())}
        class="flex h-6 w-6 items-center justify-center rounded text-[12px] font-bold transition-colors {isActive(
          'bold',
        )
          ? 'bg-surface text-bold'
          : 'text-muted hover:bg-hover hover:text-text'}"
        title="Bold (Ctrl+B)"
        aria-label="Bold"
        aria-pressed={isActive("bold")}
      >
        B
      </button>
      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().toggleItalic().run())}
        class="flex h-6 w-6 items-center justify-center rounded text-[12px] italic transition-colors {isActive(
          'italic',
        )
          ? 'bg-surface text-italic'
          : 'text-muted hover:bg-hover hover:text-text'}"
        title="Italic (Ctrl+I)"
        aria-label="Italic"
        aria-pressed={isActive("italic")}
      >
        I
      </button>
      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().toggleStrike().run())}
        class="flex h-6 w-6 items-center justify-center rounded text-[12px] line-through transition-colors {isActive(
          'strike',
        )
          ? 'bg-surface text-danger'
          : 'text-muted hover:bg-hover hover:text-text'}"
        title="Strikethrough"
        aria-label="Strikethrough"
        aria-pressed={isActive("strike")}
      >
        S
      </button>
      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().toggleCode().run())}
        class="flex h-6 items-center justify-center rounded px-1.5 font-mono text-[11px] transition-colors {isActive(
          'code',
        )
          ? 'bg-surface text-code'
          : 'text-muted hover:bg-hover hover:text-text'}"
        title="Inline code"
        aria-label="Inline code"
        aria-pressed={isActive("code")}
      >
        &lt;/&gt;
      </button>

      <span class="mx-1 h-3.5 w-px bg-border" aria-hidden="true"></span>

      {#each [1, 2, 3] as level (level)}
        <button
          type="button"
          onclick={() =>
            runCmd((e) =>
              e
                .chain()
                .focus()
                .toggleHeading({ level: level as 1 | 2 | 3 })
                .run(),
            )}
          class="flex h-6 items-center justify-center rounded px-1.5 font-mono text-[11px] transition-colors {isActive(
            'heading',
            { level },
          )
            ? 'bg-surface text-accent'
            : 'text-muted hover:bg-hover hover:text-text'}"
          title="Heading {level}"
          aria-label="Heading {level}"
          aria-pressed={isActive("heading", { level })}
        >
          H{level}
        </button>
      {/each}

      <span class="mx-1 h-3.5 w-px bg-border" aria-hidden="true"></span>

      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().toggleBulletList().run())}
        class="flex h-6 w-6 items-center justify-center rounded transition-colors {isActive(
          'bulletList',
        )
          ? 'bg-surface text-accent'
          : 'text-muted hover:bg-hover hover:text-text'}"
        title="Bullet list"
        aria-label="Bullet list"
        aria-pressed={isActive("bulletList")}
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
          <path d="M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01" />
        </svg>
      </button>
      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().toggleOrderedList().run())}
        class="flex h-6 w-6 items-center justify-center rounded transition-colors {isActive(
          'orderedList',
        )
          ? 'bg-surface text-accent'
          : 'text-muted hover:bg-hover hover:text-text'}"
        title="Numbered list"
        aria-label="Numbered list"
        aria-pressed={isActive("orderedList")}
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
          <path d="M10 6h10M10 12h10M10 18h10M4 6h1v4M4 10h2M4 16h2l-2 2h2" />
        </svg>
      </button>
      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().toggleTaskList().run())}
        class="flex h-6 w-6 items-center justify-center rounded transition-colors {isActive(
          'taskList',
        )
          ? 'bg-surface text-accent'
          : 'text-muted hover:bg-hover hover:text-text'}"
        title="Task list"
        aria-label="Task list"
        aria-pressed={isActive("taskList")}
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
          <rect x="3" y="5" width="6" height="6" rx="1" />
          <path d="m4.5 8 1 1 2-2M13 8h8M13 16h8" />
          <rect x="3" y="13" width="6" height="6" rx="1" />
        </svg>
      </button>
      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().toggleBlockquote().run())}
        class="flex h-6 w-6 items-center justify-center rounded transition-colors {isActive(
          'blockquote',
        )
          ? 'bg-surface text-accent'
          : 'text-muted hover:bg-hover hover:text-text'}"
        title="Quote"
        aria-label="Quote"
        aria-pressed={isActive("blockquote")}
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
          <path d="M3 21c3 0 7-1 7-8V5H4v8h4c0 2-1 4-5 4M14 21c3 0 7-1 7-8V5h-6v8h4c0 2-1 4-5 4" />
        </svg>
      </button>
      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().toggleCodeBlock().run())}
        class="flex h-6 w-6 items-center justify-center rounded transition-colors {isActive(
          'codeBlock',
        )
          ? 'bg-surface text-accent'
          : 'text-muted hover:bg-hover hover:text-text'}"
        title="Code block"
        aria-label="Code block"
        aria-pressed={isActive("codeBlock")}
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
          <path d="m8 9-4 3 4 3M16 9l4 3-4 3M14 5l-4 14" />
        </svg>
      </button>
      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().setHorizontalRule().run())}
        class="flex h-6 w-6 items-center justify-center rounded text-muted transition-colors hover:bg-hover hover:text-text"
        title="Divider"
        aria-label="Divider"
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
          <path d="M4 12h16" />
        </svg>
      </button>
      <button
        type="button"
        onclick={openLinkDialog}
        class="flex h-6 w-6 items-center justify-center rounded transition-colors {isActive('link')
          ? 'bg-surface text-accent'
          : 'text-muted hover:bg-hover hover:text-text'}"
        title="Insert or edit link (Ctrl+K)"
        aria-label="Link"
        aria-pressed={isActive("link")}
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
          <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
          <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
        </svg>
      </button>

      <span class="mx-1 h-3.5 w-px bg-border" aria-hidden="true"></span>

      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().undo().run())}
        class="flex h-6 w-6 items-center justify-center rounded text-muted transition-colors hover:bg-hover hover:text-text"
        title="Undo (Ctrl+Z)"
        aria-label="Undo"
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
          <path d="M9 14 4 9l5-5" />
          <path d="M4 9h10a6 6 0 0 1 0 12h-3" />
        </svg>
      </button>
      <button
        type="button"
        onclick={() => runCmd((e) => e.chain().focus().redo().run())}
        class="flex h-6 w-6 items-center justify-center rounded text-muted transition-colors hover:bg-hover hover:text-text"
        title="Redo (Ctrl+Y)"
        aria-label="Redo"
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
          <path d="m15 14 5-5-5-5" />
          <path d="M20 9H10a6 6 0 0 0 0 12h3" />
        </svg>
      </button>
    </div>

    <div
      class="flex shrink-0 items-center rounded border border-border bg-bg p-0.5 text-[11px]"
      role="group"
      aria-label="Editor mode"
    >
      <button
        type="button"
        onclick={() => switchMode("rich")}
        aria-pressed={mode === "rich"}
        class="rounded-sm px-2 py-0.5 transition-colors {mode === 'rich'
          ? 'bg-surface text-text'
          : 'text-subtle hover:text-text'}"
      >
        Rich
      </button>
      <button
        type="button"
        onclick={() => switchMode("source")}
        aria-pressed={mode === "source"}
        class="rounded-sm px-2 py-0.5 transition-colors {mode === 'source'
          ? 'bg-surface text-text'
          : 'text-subtle hover:text-text'}"
      >
        Source
      </button>
    </div>
  </div>

  <!-- Rich editor (full width & height) -->
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="flex min-h-0 flex-1 flex-col overflow-y-auto {mode === 'rich' ? '' : 'hidden'}"
    onscroll={() => {
      bubble = null;
      contextMenu = null;
    }}
    oncontextmenu={handleContextMenu}
  >
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="flex w-full flex-1 cursor-text flex-col px-8 py-6" onmousedown={focusEditorSurface}>
      {#if hasFrontmatter && fields.length > 0}
        <div class="mb-5 shrink-0 rounded-md border border-border bg-sidebar/50">
          <button
            type="button"
            onclick={() => (propsOpen = !propsOpen)}
            aria-expanded={propsOpen}
            class="flex w-full items-center gap-1.5 px-3 py-1.5 text-left text-[11.5px] font-medium text-subtle hover:text-text"
          >
            <svg
              class="h-3 w-3 transition-transform {propsOpen ? 'rotate-90' : ''}"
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
            <span>Properties</span>
          </button>
          {#if propsOpen}
            <div class="divide-y divide-border/60 border-t border-border/60">
              {#each fields as field, i (`${field.key}:${i}`)}
                <div class="flex items-center gap-3 px-3 py-1">
                  <label
                    for="prop-{i}-{field.key}"
                    class="w-28 shrink-0 truncate font-mono text-[11.5px] text-subtle"
                  >
                    {field.key}
                  </label>
                  <input
                    id="prop-{i}-{field.key}"
                    value={field.value}
                    oninput={(e) => updateField(i, (e.currentTarget as HTMLInputElement).value)}
                    placeholder="—"
                    class="h-6 min-w-0 flex-1 bg-transparent text-[12.5px] text-text placeholder:text-subtle/60 focus:outline-none"
                  />
                </div>
              {/each}
            </div>
          {/if}
        </div>
      {/if}

      <div bind:this={editorEl} class="flex w-full flex-1 flex-col"></div>
    </div>
  </div>

  <!-- Raw markdown source mode -->
  {#if mode === "source"}
    <div class="flex min-h-0 flex-1 bg-bg">
      <div
        bind:this={sourceGutterEl}
        aria-hidden="true"
        class="w-12 shrink-0 overflow-hidden border-r border-border/60 bg-sidebar/40 py-6 pr-3 text-right font-mono text-[13px] leading-relaxed text-subtle/70 tabular-nums select-none"
      >
        {#each sourceLineNumbers as num (num)}
          <div>{num}</div>
        {/each}
      </div>
      <textarea
        value={editorStore.draftText}
        oninput={handleSourceInput}
        onscroll={handleSourceScroll}
        wrap="off"
        spellcheck="false"
        aria-label="Markdown source"
        class="min-h-0 min-w-0 flex-1 resize-none overflow-auto bg-bg px-6 py-6 font-mono text-[13px] leading-relaxed text-text outline-none selection:bg-accent/25"
      ></textarea>
    </div>
  {/if}
</div>

<!-- Floating selection formatting menu -->
{#if bubble && mode === "rich"}
  <div
    class="fixed z-40 flex -translate-x-1/2 items-center gap-0.5 rounded-md border border-border bg-surface p-1 shadow-xl"
    style="left: {bubble.x}px; top: {bubble.y}px"
    role="toolbar"
    aria-label="Selection formatting"
    tabindex="-1"
    onmousedown={(e) => e.preventDefault()}
  >
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().toggleBold().run())}
      class="flex h-6 w-6 items-center justify-center rounded text-[12px] font-bold {isActive(
        'bold',
      )
        ? 'bg-hover text-bold'
        : 'text-muted hover:bg-hover hover:text-text'}"
      aria-label="Bold"
      title="Bold"
    >
      B
    </button>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().toggleItalic().run())}
      class="flex h-6 w-6 items-center justify-center rounded text-[12px] italic {isActive('italic')
        ? 'bg-hover text-italic'
        : 'text-muted hover:bg-hover hover:text-text'}"
      aria-label="Italic"
      title="Italic"
    >
      I
    </button>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().toggleStrike().run())}
      class="flex h-6 w-6 items-center justify-center rounded text-[12px] line-through {isActive(
        'strike',
      )
        ? 'bg-hover text-danger'
        : 'text-muted hover:bg-hover hover:text-text'}"
      aria-label="Strikethrough"
      title="Strikethrough"
    >
      S
    </button>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().toggleCode().run())}
      class="flex h-6 items-center justify-center rounded px-1.5 font-mono text-[11px] {isActive(
        'code',
      )
        ? 'bg-hover text-code'
        : 'text-muted hover:bg-hover hover:text-text'}"
      aria-label="Inline code"
      title="Inline code"
    >
      &lt;/&gt;
    </button>
    <span class="mx-0.5 h-3.5 w-px bg-border" aria-hidden="true"></span>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().toggleHeading({ level: 1 }).run())}
      class="flex h-6 items-center justify-center rounded px-1.5 font-mono text-[11px] {isActive(
        'heading',
        { level: 1 },
      )
        ? 'bg-hover text-accent'
        : 'text-muted hover:bg-hover hover:text-text'}"
      aria-label="Heading 1"
      title="Heading 1"
    >
      H1
    </button>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().toggleHeading({ level: 2 }).run())}
      class="flex h-6 items-center justify-center rounded px-1.5 font-mono text-[11px] {isActive(
        'heading',
        { level: 2 },
      )
        ? 'bg-hover text-accent'
        : 'text-muted hover:bg-hover hover:text-text'}"
      aria-label="Heading 2"
      title="Heading 2"
    >
      H2
    </button>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().toggleBlockquote().run())}
      class="flex h-6 w-6 items-center justify-center rounded {isActive('blockquote')
        ? 'bg-hover text-accent'
        : 'text-muted hover:bg-hover hover:text-text'}"
      aria-label="Quote"
      title="Quote"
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
        <path d="M3 21c3 0 7-1 7-8V5H4v8h4c0 2-1 4-5 4M14 21c3 0 7-1 7-8V5h-6v8h4c0 2-1 4-5 4" />
      </svg>
    </button>
    <button
      type="button"
      onclick={openLinkDialog}
      class="flex h-6 w-6 items-center justify-center rounded {isActive('link')
        ? 'bg-hover text-accent'
        : 'text-muted hover:bg-hover hover:text-text'}"
      aria-label="Link"
      title="Insert or edit link (Ctrl+K)"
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
        <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
        <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
      </svg>
    </button>
  </div>
{/if}

<!-- Inline link insert/edit popover -->
{#if linkDialog && mode === "rich"}
  <div
    role="dialog"
    aria-label={linkDialog.hasExisting ? "Edit link" : "Insert link"}
    class="fixed z-50 w-80 -translate-x-1/2 rounded-md border border-border bg-sidebar p-3 shadow-2xl"
    style="left: {linkDialog.x}px; top: {linkDialog.y}px"
  >
    <form onsubmit={applyLink}>
      <div class="space-y-2">
        <div>
          <label for="link-url-input" class="mb-0.5 block text-[11px] font-medium text-muted">
            URL
          </label>
          <input
            id="link-url-input"
            bind:this={linkUrlInput}
            bind:value={linkDialog.url}
            placeholder="https://example.com"
            autocomplete="off"
            class="h-7 w-full rounded border border-border bg-bg px-2 font-mono text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
          />
        </div>
        <div>
          <label for="link-text-input" class="mb-0.5 block text-[11px] font-medium text-muted">
            Text
          </label>
          <input
            id="link-text-input"
            bind:value={linkDialog.text}
            placeholder="Display text (optional)"
            autocomplete="off"
            class="h-7 w-full rounded border border-border bg-bg px-2 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
          />
        </div>
        {#if linkDialog.error}
          <p role="alert" class="text-[11px] text-danger">{linkDialog.error}</p>
        {/if}
      </div>
      <div class="mt-2.5 flex items-center justify-between gap-1.5">
        <div class="flex items-center gap-1">
          {#if linkDialog.hasExisting}
            <button
              type="button"
              onclick={removeLink}
              class="h-7 rounded border border-border px-2 text-[11.5px] text-subtle hover:bg-hover hover:text-danger"
            >
              Unlink
            </button>
            {#if isSafeExternalUrl(normalizeLinkUrl(linkDialog.url))}
              <button
                type="button"
                onclick={openCurrentLink}
                class="h-7 rounded border border-border px-2 text-[11.5px] text-muted hover:bg-hover hover:text-text"
              >
                Open
              </button>
            {/if}
          {/if}
        </div>
        <div class="flex items-center gap-1">
          <button
            type="button"
            onclick={() => closeLinkDialog(true)}
            class="h-7 rounded border border-border px-2 text-[11.5px] text-muted hover:bg-hover hover:text-text"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="h-7 rounded bg-accent px-2.5 text-[11.5px] font-medium text-bg hover:opacity-90"
          >
            {linkDialog.hasExisting ? "Save" : "Insert"}
          </button>
        </div>
      </div>
    </form>
  </div>
{/if}

<!-- Custom right-click context menu -->
{#if contextMenu}
  <ContextMenu
    x={contextMenu.x}
    y={contextMenu.y}
    label="Editor actions"
    items={editorMenuItems}
    onClose={closeMenus}
  />
{/if}
