<script module lang="ts">
  import { common, createLowlight } from "lowlight";

  // Hoisted singletons so switching tabs never re-registers 37 highlight grammars
  // or drops resolved image data URLs.
  const imageCache: Record<string, string> = Object.create(null);
  const lowlight = createLowlight(common);
</script>

<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import { Editor } from "@tiptap/core";
  import StarterKit from "@tiptap/starter-kit";
  import { Markdown } from "@tiptap/markdown";
  import TaskList from "@tiptap/extension-task-list";
  import TaskItem from "@tiptap/extension-task-item";
  import { TableKit } from "@tiptap/extension-table";
  import Image from "@tiptap/extension-image";
  import Placeholder from "@tiptap/extension-placeholder";
  import CodeBlockLowlight from "@tiptap/extension-code-block-lowlight";
  import type { Node as PMNode } from "@tiptap/pm/model";
  import {
    parseFrontmatter,
    serializeFrontmatter,
    type FrontmatterField,
  } from "../editor/frontmatter";
  import {
    AutoDir,
    LineShortcuts,
    SearchHighlight,
    findDocMatches,
    findStringMatches,
    searchPluginKey,
    serializeSliceToPlainText,
  } from "../editor/mdExtensions";
  import { findHorizontalDropIndex, findVerticalDropIndex } from "../editor/reorder";
  import {
    findTableNodeAtDOM,
    isSimpleTable,
    reorderTableColumnNode,
    reorderTableRowNode,
    replaceTableNode,
  } from "../editor/mdTableOps";
  import { editorStore } from "../state/editor.svelte";
  import { uiStore } from "../state/ui.svelte";
  import ContextMenu, { type MenuItem } from "./ContextMenu.svelte";
  import MdFindBar from "./MdFindBar.svelte";
  import MdSlashMenu, { type SlashCommandItem } from "./MdSlashMenu.svelte";
  import MdOutlineDrawer, { type OutlineHeading } from "./MdOutlineDrawer.svelte";
  import MdFormattingBar from "./MdFormattingBar.svelte";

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
  let lastExternalVersion = editorStore.externalVersion;
  let suppressEditorUpdate = false;

  $effect(() => {
    const version = editorStore.externalVersion;
    if (version === lastExternalVersion) return;
    lastExternalVersion = version;
    const parsed = parseFrontmatter(editorStore.draftText);
    hasFrontmatter = parsed.hasFrontmatter;
    rawFrontmatter = parsed.rawBlock;
    fields = parsed.fields;
    if (editor && mode === "rich") {
      suppressEditorUpdate = true;
      try {
        editor.commands.setContent(parsed.body, { contentType: "markdown" });
      } finally {
        suppressEditorUpdate = false;
      }
    }
  });

  let editorEl = $state<HTMLElement | null>(null);
  let sourceGutterEl = $state<HTMLDivElement | null>(null);
  let editor = $state.raw<Editor | null>(null);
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
    if (tableDrag) finishTableDrag(true);
    clearBubbleTimer();
    bubble = null;
    contextMenu = null;
    linkDialog = null;
    slashMenu = null;
    tableHover = null;
    tableBar = null;
    if (next === "source" && editor) {
      pushUpdate(editor.getMarkdown());
    } else if (next === "rich" && editor) {
      const parsed = parseFrontmatter(editorStore.draftText);
      hasFrontmatter = parsed.hasFrontmatter;
      rawFrontmatter = parsed.rawBlock;
      fields = parsed.fields;
      suppressEditorUpdate = true;
      try {
        editor.commands.setContent(parsed.body, { contentType: "markdown" });
      } finally {
        suppressEditorUpdate = false;
      }
    }
    mode = next;
    refreshOutline();
    if (findOpen) syncFind(false);
    if (next === "rich") updateTableBar();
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
    // Shift+Right-click lets the system spellcheck suggestions menu open natively.
    if (e.shiftKey) return;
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
            label: "Table (3×3)",
            icon: "list",
            onSelect: () => insertTable(),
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
      ...(editor?.isActive("table")
        ? [
            {
              kind: "submenu" as const,
              label: "Table",
              icon: "list" as const,
              items: [
                {
                  kind: "action" as const,
                  label: "Add row above",
                  icon: "plus" as const,
                  onSelect: () => runCmd((e) => e.chain().focus().addRowBefore().run()),
                },
                {
                  kind: "action" as const,
                  label: "Add row below",
                  icon: "plus" as const,
                  onSelect: () => runCmd((e) => e.chain().focus().addRowAfter().run()),
                },
                {
                  kind: "action" as const,
                  label: "Delete row",
                  icon: "trash" as const,
                  onSelect: () => runCmd((e) => e.chain().focus().deleteRow().run()),
                },
                { kind: "separator" as const },
                {
                  kind: "action" as const,
                  label: "Add column before",
                  icon: "plus" as const,
                  onSelect: () => runCmd((e) => e.chain().focus().addColumnBefore().run()),
                },
                {
                  kind: "action" as const,
                  label: "Add column after",
                  icon: "plus" as const,
                  onSelect: () => runCmd((e) => e.chain().focus().addColumnAfter().run()),
                },
                {
                  kind: "action" as const,
                  label: "Delete column",
                  icon: "trash" as const,
                  onSelect: () => runCmd((e) => e.chain().focus().deleteColumn().run()),
                },
                { kind: "separator" as const },
                {
                  kind: "action" as const,
                  label: "Toggle header row",
                  icon: "heading" as const,
                  onSelect: () => runCmd((e) => e.chain().focus().toggleHeaderRow().run()),
                },
                {
                  kind: "action" as const,
                  label: "Delete table",
                  icon: "trash" as const,
                  danger: true,
                  onSelect: () => runCmd((e) => e.chain().focus().deleteTable().run()),
                },
              ],
            },
          ]
        : []),
      { kind: "separator" },
      {
        kind: "action",
        label: "Find & Replace",
        icon: "text",
        shortcut: "Ctrl+F",
        onSelect: () => openFind(false),
      },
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
        label: uiStore.mdToolbarVisible ? "Hide formatting bar" : "Show formatting bar",
        icon: "format",
        onSelect: () => uiStore.toggleMdToolbar(),
      },
      {
        kind: "action",
        label: uiStore.mdOutlineVisible ? "Hide outline" : "Show outline",
        icon: "list",
        onSelect: () => uiStore.toggleMdOutline(),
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
        label: "Spelling",
        icon: "text",
        shortcut: "Shift+RMB",
        disabled: true,
        onSelect: () => {},
      },
      { kind: "separator" },
      {
        kind: "action",
        label: mode === "rich" ? "Switch to Source" : "Switch to Rich",
        icon: "switch",
        onSelect: () => switchMode(mode === "rich" ? "source" : "rich"),
      },
    ];
  });

  // ---- Find & Replace (Rich + Source) ---------------------------------------
  let findOpen = $state(false);
  let findQuery = $state("");
  let replaceText = $state("");
  let findCaseSensitive = $state(false);
  let findShowReplace = $state(false);
  let findActiveIndex = $state(0);
  let findMatchCount = $state(0);
  let findBarRef = $state<{ focusFind: () => void } | null>(null);
  let sourceTextareaEl = $state<HTMLTextAreaElement | null>(null);
  let sourceCursorPos = $state<{ line: number; col: number }>({ line: 1, col: 1 });

  function findSourceMatches(text: string, q: string, cs: boolean): { from: number; to: number }[] {
    return findStringMatches(text, q, cs);
  }

  function syncFind(jump = false): void {
    if (mode === "rich" && editor) {
      const matches = findDocMatches(editor.state.doc, findQuery, findCaseSensitive);
      findMatchCount = matches.length;
      const idx =
        matches.length > 0
          ? ((findActiveIndex % matches.length) + matches.length) % matches.length
          : 0;
      findActiveIndex = idx;
      const tr = editor.state.tr.setMeta(searchPluginKey, {
        query: findOpen ? findQuery : "",
        caseSensitive: findCaseSensitive,
        activeIndex: idx,
      });
      editor.view.dispatch(tr);
      if (jump && matches[idx]) {
        const m = matches[idx]!;
        editor.commands.setTextSelection({ from: m.from, to: m.to });
        const dom = editor.view.domAtPos(m.from).node;
        const el = dom instanceof HTMLElement ? dom : dom.parentElement;
        el?.scrollIntoView({ block: "center", behavior: "smooth" });
      }
      return;
    }
    if (mode === "source") {
      const matches = findSourceMatches(editorStore.draftText, findQuery, findCaseSensitive);
      findMatchCount = matches.length;
      const idx =
        matches.length > 0
          ? ((findActiveIndex % matches.length) + matches.length) % matches.length
          : 0;
      findActiveIndex = idx;
      if (jump && matches[idx] && sourceTextareaEl) {
        const m = matches[idx]!;
        sourceTextareaEl.focus();
        sourceTextareaEl.setSelectionRange(m.from, m.to);
      }
    }
  }

  function openFind(withReplace: boolean): void {
    contextMenu = null;
    findShowReplace = withReplace || findShowReplace;
    if (mode === "rich" && editor) {
      const { from, to } = editor.state.selection;
      if (from !== to) {
        const sel = editor.state.doc.textBetween(from, to, " ").trim();
        if (sel && !sel.includes("\n") && sel.length <= 120) {
          findQuery = sel;
        }
      }
    } else if (mode === "source" && sourceTextareaEl) {
      const sel = editorStore.draftText.slice(
        sourceTextareaEl.selectionStart,
        sourceTextareaEl.selectionEnd,
      );
      if (sel && !sel.includes("\n") && sel.length <= 120) {
        findQuery = sel;
      }
    }
    findOpen = true;
    findActiveIndex = 0;
    syncFind(false);
    queueMicrotask(() => findBarRef?.focusFind());
  }

  function closeFind(): void {
    findOpen = false;
    if (editor) {
      const tr = editor.state.tr.setMeta(searchPluginKey, {
        query: "",
        caseSensitive: findCaseSensitive,
        activeIndex: 0,
      });
      editor.view.dispatch(tr);
      if (mode === "rich") editor.commands.focus();
    }
    if (mode === "source") sourceTextareaEl?.focus();
  }

  function findStep(delta: -1 | 1): void {
    if (findMatchCount === 0) return;
    findActiveIndex = (findActiveIndex + delta + findMatchCount) % findMatchCount;
    syncFind(true);
  }

  function replaceOne(): void {
    if (!findQuery) return;
    if (mode === "rich" && editor) {
      const matches = findDocMatches(editor.state.doc, findQuery, findCaseSensitive);
      const m = matches[findActiveIndex];
      if (!m) return;
      editor.view.dispatch(editor.state.tr.insertText(replaceText, m.from, m.to));
      syncFind(true);
      return;
    }
    if (mode === "source") {
      const matches = findStringMatches(editorStore.draftText, findQuery, findCaseSensitive);
      const m = matches[findActiveIndex];
      if (!m) return;
      const next =
        editorStore.draftText.slice(0, m.from) + replaceText + editorStore.draftText.slice(m.to);
      editorStore.updateText(next);
      // Keep focus in the Replace input so users can click/press Enter repeatedly.
      syncFind(false);
      if (sourceTextareaEl) {
        const updated = findStringMatches(next, findQuery, findCaseSensitive);
        const cur = updated[findActiveIndex];
        if (cur) sourceTextareaEl.setSelectionRange(cur.from, cur.to);
      }
    }
  }

  function replaceAllMatches(): void {
    if (!findQuery) return;
    if (mode === "rich" && editor) {
      const matches = findDocMatches(editor.state.doc, findQuery, findCaseSensitive);
      if (matches.length === 0) return;
      const tr = editor.state.tr;
      for (let i = matches.length - 1; i >= 0; i--) {
        const m = matches[i]!;
        tr.insertText(replaceText, m.from, m.to);
      }
      editor.view.dispatch(tr);
      findActiveIndex = 0;
      syncFind(false);
      return;
    }
    if (mode === "source") {
      const matches = findSourceMatches(editorStore.draftText, findQuery, findCaseSensitive);
      if (matches.length === 0) return;
      let out = editorStore.draftText;
      for (let i = matches.length - 1; i >= 0; i--) {
        const m = matches[i]!;
        out = out.slice(0, m.from) + replaceText + out.slice(m.to);
      }
      editorStore.updateText(out);
      findActiveIndex = 0;
      syncFind(false);
    }
  }

  // ---- Table quick bar & live row/column drag reordering --------------------
  let tableBar = $state<{ left: number; top: number } | null>(null);

  interface TableHoverState {
    tableEl: HTMLTableElement;
    rowIdx: number;
    colIdx: number;
    rowCount: number;
    colCount: number;
    rowHandle: { left: number; top: number };
    colHandle: { left: number; top: number };
  }
  let tableHover = $state<TableHoverState | null>(null);
  let lastHoveredTableCell: HTMLTableCellElement | null = null;

  interface TableDragState {
    axis: "row" | "col";
    tablePos: number;
    originNode: PMNode;
    originIndex: number;
    currentIndex: number;
    label: string;
    pointer: { x: number; y: number };
    highlight: { left: number; top: number; width: number; height: number } | null;
  }
  let tableDrag = $state<TableDragState | null>(null);

  function insertTable(): void {
    runCmd((e) => e.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run());
  }

  function updateTableBar(): void {
    if (mode !== "rich" || !editor || !editor.isActive("table")) {
      tableBar = null;
      return;
    }
    try {
      const { from } = editor.state.selection;
      const dom = editor.view.domAtPos(from).node;
      const el = dom instanceof HTMLElement ? dom : dom.parentElement;
      const tableEl = el?.closest("table");
      if (!tableEl) {
        tableBar = null;
        return;
      }
      const rect = tableEl.getBoundingClientRect();
      const scale = uiStore.scale || 1;
      const vw = window.innerWidth / scale;
      const left = Math.max(12, Math.min(rect.left / scale, vw - 300));
      // If table header is near the top edge, place bar below the table so it never covers header cells.
      const aboveTop = rect.top / scale - 44;
      const top =
        aboveTop >= 52
          ? aboveTop
          : Math.min(window.innerHeight / scale - 44, rect.bottom / scale + 8);
      tableBar = { left, top };
    } catch {
      tableBar = null;
    }
  }

  function getLiveTableDomAtPos(pos: number): HTMLTableElement | null {
    if (!editor) return null;
    const dom = editor.view.nodeDOM(pos);
    if (dom instanceof HTMLTableElement) return dom;
    if (dom instanceof HTMLElement) return dom.querySelector("table");
    return null;
  }

  function measureTableTrackRect(
    tableEl: HTMLTableElement,
    axis: "row" | "col",
    index: number,
  ): { left: number; top: number; width: number; height: number } | null {
    const scale = uiStore.scale || 1;
    const tableRect = tableEl.getBoundingClientRect();
    if (axis === "row") {
      const row = tableEl.rows[index];
      if (!row) return null;
      const r = row.getBoundingClientRect();
      return {
        left: tableRect.left / scale,
        top: r.top / scale,
        width: tableRect.width / scale,
        height: r.height / scale,
      };
    }
    const firstRow = tableEl.rows[0];
    const cell = firstRow?.cells[index];
    if (!cell) return null;
    const c = cell.getBoundingClientRect();
    return {
      left: c.left / scale,
      top: tableRect.top / scale,
      width: c.width / scale,
      height: tableRect.height / scale,
    };
  }

  function handleRichMouseMove(e: MouseEvent): void {
    if (tableDrag || mode !== "rich" || !editor) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest("[data-table-handle]")) return;
    const cell = target?.closest<HTMLTableCellElement>("td, th") ?? null;
    if (cell === lastHoveredTableCell) return;
    lastHoveredTableCell = cell;
    const row = cell?.closest<HTMLTableRowElement>("tr");
    const tableEl = row?.closest<HTMLTableElement>("table");
    if (!cell || !row || !tableEl || !editorEl?.contains(tableEl)) {
      if (tableHover) tableHover = null;
      return;
    }
    const rowCount = tableEl.rows.length;
    const colCount = tableEl.rows[0]?.cells.length ?? 0;
    if (rowCount < 2 && colCount < 2) {
      if (tableHover) tableHover = null;
      return;
    }
    const scale = uiStore.scale || 1;
    const tableRect = tableEl.getBoundingClientRect();
    const rowRect = row.getBoundingClientRect();
    const cellRect = cell.getBoundingClientRect();
    tableHover = {
      tableEl,
      rowIdx: row.rowIndex,
      colIdx: cell.cellIndex,
      rowCount,
      colCount,
      rowHandle: {
        // Flush with the table left edge (zero hover gap); overlaps slightly only if table is pinned to viewport edge.
        left: Math.max(2, tableRect.left / scale - 14),
        top: (rowRect.top + rowRect.height / 2) / scale,
      },
      colHandle: {
        left: (cellRect.left + cellRect.width / 2) / scale,
        top: Math.max(48, tableRect.top / scale - 14),
      },
    };
  }

  function startTableDrag(e: PointerEvent, axis: "row" | "col"): void {
    if (e.button !== 0 || !editor || !tableHover) return;
    e.preventDefault();
    e.stopPropagation();
    const found = findTableNodeAtDOM(editor.view, tableHover.tableEl);
    if (!found || !isSimpleTable(found.node)) return;
    const idx = axis === "row" ? tableHover.rowIdx : tableHover.colIdx;
    const count = axis === "row" ? found.node.childCount : found.node.child(0).childCount;
    if (count < 2 || idx < 0 || idx >= count) return;

    const previewText =
      axis === "row"
        ? found.node.child(idx).textContent.trim()
        : found.node.child(0).child(idx).textContent.trim();
    const shortPreview = previewText.length > 26 ? `${previewText.slice(0, 26)}…` : previewText;
    const prefix = axis === "row" ? `Row ${idx + 1}` : `Col ${idx + 1}`;
    const label = shortPreview ? `${prefix} · ${shortPreview}` : prefix;

    const hoverTableEl = tableHover.tableEl;
    bubble = null;
    contextMenu = null;
    tableHover = null;
    lastHoveredTableCell = null;
    tableDrag = {
      axis,
      tablePos: found.pos,
      originNode: found.node,
      originIndex: idx,
      currentIndex: idx,
      label,
      pointer: { x: e.clientX, y: e.clientY },
      highlight: measureTableTrackRect(getLiveTableDomAtPos(found.pos) ?? hoverTableEl, axis, idx),
    };
  }

  function handleTableDragMove(e: PointerEvent): void {
    if (!tableDrag || !editor) return;
    if ((e.buttons & 1) === 0) {
      finishTableDrag(false);
      return;
    }
    const tableDom = getLiveTableDomAtPos(tableDrag.tablePos);
    const liveNode = editor.state.doc.nodeAt(tableDrag.tablePos);
    if (!tableDom || !liveNode || liveNode.type.name !== "table") {
      tableDrag = null;
      return;
    }

    const isRtl = getComputedStyle(tableDom).direction === "rtl";
    const nextIndex =
      tableDrag.axis === "row"
        ? findVerticalDropIndex(Array.from(tableDom.rows), e.clientY, tableDrag.currentIndex)
        : findHorizontalDropIndex(
            tableDom.rows[0]
              ? Array.from(tableDom.rows[0].cells).map((c) => c.getBoundingClientRect())
              : [],
            e.clientX,
            tableDrag.currentIndex,
            isRtl,
          );

    if (nextIndex !== -1 && nextIndex !== tableDrag.currentIndex) {
      const reordered =
        tableDrag.axis === "row"
          ? reorderTableRowNode(liveNode, tableDrag.currentIndex, nextIndex)
          : reorderTableColumnNode(liveNode, tableDrag.currentIndex, nextIndex);
      if (reordered) {
        suppressEditorUpdate = true;
        try {
          replaceTableNode(editor.view, tableDrag.tablePos, liveNode, reordered, false);
        } finally {
          suppressEditorUpdate = false;
        }
        const updatedDom = getLiveTableDomAtPos(tableDrag.tablePos);
        tableDrag = {
          ...tableDrag,
          currentIndex: nextIndex,
          pointer: { x: e.clientX, y: e.clientY },
          highlight: updatedDom
            ? measureTableTrackRect(updatedDom, tableDrag.axis, nextIndex)
            : tableDrag.highlight,
        };
        return;
      }
    }

    tableDrag = {
      ...tableDrag,
      pointer: { x: e.clientX, y: e.clientY },
      highlight: measureTableTrackRect(tableDom, tableDrag.axis, tableDrag.currentIndex),
    };
  }

  function finishTableDrag(cancel = false): void {
    const drag = tableDrag;
    tableDrag = null;
    if (!drag || !editor) return;
    const liveNode = editor.state.doc.nodeAt(drag.tablePos);
    if (!liveNode || liveNode.type.name !== "table") return;
    if (cancel) {
      if (drag.currentIndex !== drag.originIndex) {
        suppressEditorUpdate = true;
        try {
          replaceTableNode(editor.view, drag.tablePos, liveNode, drag.originNode, false);
        } finally {
          suppressEditorUpdate = false;
        }
      }
      return;
    }
    if (drag.currentIndex !== drag.originIndex) {
      // Restore pre-drag state without history, then commit one clean history-tracked move
      // so Ctrl+Z reverts the entire drag in a single step.
      suppressEditorUpdate = true;
      try {
        replaceTableNode(editor.view, drag.tablePos, liveNode, drag.originNode, false);
      } finally {
        suppressEditorUpdate = false;
      }
      const finalNode =
        drag.axis === "row"
          ? reorderTableRowNode(drag.originNode, drag.originIndex, drag.currentIndex)
          : reorderTableColumnNode(drag.originNode, drag.originIndex, drag.currentIndex);
      if (finalNode) {
        replaceTableNode(editor.view, drag.tablePos, drag.originNode, finalNode, true);
      }
    }
    updateTableBar();
  }

  // ---- Slash command menu (`/`) ---------------------------------------------
  let slashMenu = $state<{
    from: number;
    to: number;
    query: string;
    left: number;
    top: number;
  } | null>(null);
  let slashSelectedIndex = $state(0);

  const ALL_SLASH_COMMANDS: SlashCommandItem[] = [
    {
      id: "h1",
      label: "Heading 1",
      hint: "#",
      keywords: "heading h1 title",
      run: () => editor?.chain().focus().toggleHeading({ level: 1 }).run(),
    },
    {
      id: "h2",
      label: "Heading 2",
      hint: "##",
      keywords: "heading h2 section",
      run: () => editor?.chain().focus().toggleHeading({ level: 2 }).run(),
    },
    {
      id: "h3",
      label: "Heading 3",
      hint: "###",
      keywords: "heading h3 subheading",
      run: () => editor?.chain().focus().toggleHeading({ level: 3 }).run(),
    },
    {
      id: "bullet",
      label: "Bullet list",
      hint: "-",
      keywords: "bullet list ul",
      run: () => editor?.chain().focus().toggleBulletList().run(),
    },
    {
      id: "ordered",
      label: "Numbered list",
      hint: "1.",
      keywords: "numbered ordered list ol",
      run: () => editor?.chain().focus().toggleOrderedList().run(),
    },
    {
      id: "task",
      label: "Task list",
      hint: "- [ ]",
      keywords: "task checklist todo checkbox",
      run: () => editor?.chain().focus().toggleTaskList().run(),
    },
    {
      id: "table",
      label: "Table (3×3)",
      hint: "| |",
      keywords: "table grid columns rows",
      run: () => insertTable(),
    },
    {
      id: "code",
      label: "Code block",
      hint: "```",
      keywords: "code block fenced snippet",
      run: () => editor?.chain().focus().toggleCodeBlock().run(),
    },
    {
      id: "quote",
      label: "Blockquote",
      hint: ">",
      keywords: "quote blockquote callout",
      run: () => editor?.chain().focus().toggleBlockquote().run(),
    },
    {
      id: "hr",
      label: "Divider",
      hint: "---",
      keywords: "divider horizontal rule hr line",
      run: () => editor?.chain().focus().setHorizontalRule().run(),
    },
  ];

  const filteredSlashItems = $derived.by(() => {
    if (!slashMenu) return [];
    const q = slashMenu.query.trim().toLowerCase();
    if (!q) return ALL_SLASH_COMMANDS;
    return ALL_SLASH_COMMANDS.filter(
      (item) => item.label.toLowerCase().includes(q) || item.keywords.includes(q),
    );
  });

  function updateSlashMenu(): void {
    if (mode !== "rich" || !editor || !editor.isFocused) {
      slashMenu = null;
      return;
    }
    const { selection } = editor.state;
    if (!selection.empty || editor.isActive("codeBlock")) {
      slashMenu = null;
      return;
    }
    const resolvedFrom = selection.$from;
    const textBefore = resolvedFrom.parent.textBetween(
      0,
      resolvedFrom.parentOffset,
      undefined,
      "\ufffc",
    );
    const match = /(?:^|\s)\/([a-zA-Z0-9_-]*)$/.exec(textBefore);
    if (!match) {
      slashMenu = null;
      return;
    }
    const query = match[1] ?? "";
    const slashLen = query.length + 1;
    const from = selection.from - slashLen;
    const to = selection.from;
    try {
      const coords = editor.view.coordsAtPos(selection.from);
      const scale = uiStore.scale || 1;
      const vw = window.innerWidth / scale;
      const vh = window.innerHeight / scale;
      const left = Math.max(12, Math.min(coords.left / scale, vw - 240));
      const top = Math.min(coords.bottom / scale + 4, vh - 260);
      slashMenu = { from, to, query, left, top };
      slashSelectedIndex = 0;
    } catch {
      slashMenu = null;
    }
  }

  function executeSlashCommand(item: SlashCommandItem): void {
    const sm = slashMenu;
    slashMenu = null;
    if (!editor || !sm) return;
    editor.chain().focus().deleteRange({ from: sm.from, to: sm.to }).run();
    item.run();
  }

  // ---- Document outline & live word/char stats ------------------------------
  let outlineHeadings = $state<OutlineHeading[]>([]);

  function refreshOutline(): void {
    if (mode === "rich" && editor) {
      const out: OutlineHeading[] = [];
      editor.state.doc.descendants((node, pos) => {
        if (node.type.name === "heading") {
          const text = node.textContent.trim();
          if (text) {
            out.push({ level: Number(node.attrs.level ?? 1), text, pos });
          }
        }
      });
      outlineHeadings = out;
      return;
    }
    const lines = editorStore.draftText.split("\n");
    const out: OutlineHeading[] = [];
    let offset = 0;
    let inFence = false;
    for (const line of lines) {
      if (/^\s*(`{3,}|~{3,})/.test(line)) {
        inFence = !inFence;
      } else if (!inFence) {
        const m = /^(#{1,3})\s+(.+)$/.exec(line);
        if (m) {
          out.push({ level: m[1]!.length, text: m[2]!.trim(), pos: offset });
        }
      }
      offset += line.length + 1;
    }
    outlineHeadings = out;
  }

  function jumpToHeading(pos: number): void {
    if (mode === "rich" && editor) {
      const targetPos = Math.min(pos + 1, editor.state.doc.content.size);
      editor.chain().focus().setTextSelection(targetPos).run();
      try {
        const dom = editor.view.domAtPos(targetPos).node;
        const el = dom instanceof HTMLElement ? dom : dom.parentElement;
        el?.scrollIntoView({ block: "center", behavior: "smooth" });
      } catch {
        // Ignore scroll errors on detached nodes.
      }
      return;
    }
    if (mode === "source" && sourceTextareaEl) {
      sourceTextareaEl.focus();
      sourceTextareaEl.setSelectionRange(pos, pos);
    }
  }

  const docStats = $derived.by(() => {
    const raw = parseFrontmatter(editorStore.draftText).body;
    const stripped = raw
      .replace(/```[\s\S]*?```/g, " ")
      .replace(/[#>*`~[\]()|_-]/g, " ")
      .trim();
    const words = stripped ? stripped.split(/\s+/).length : 0;
    const chars = raw.length;
    const minutes = Math.max(1, Math.ceil(words / 200));
    return { words, chars, minutes };
  });

  function updateSourceCursor(): void {
    const el = sourceTextareaEl;
    if (!el) return;
    const pos = el.selectionStart ?? 0;
    const before = editorStore.draftText.slice(0, pos);
    const lines = before.split("\n");
    sourceCursorPos = { line: lines.length, col: (lines[lines.length - 1]?.length ?? 0) + 1 };
  }

  function closeMenus(): void {
    contextMenu = null;
  }

  function handleWindowKey(e: KeyboardEvent): void {
    if (slashMenu && mode === "rich") {
      const items = filteredSlashItems;
      if (e.key === "ArrowDown" && items.length > 0) {
        e.preventDefault();
        slashSelectedIndex = (slashSelectedIndex + 1) % items.length;
        return;
      }
      if (e.key === "ArrowUp" && items.length > 0) {
        e.preventDefault();
        slashSelectedIndex = (slashSelectedIndex - 1 + items.length) % items.length;
        return;
      }
      if (e.key === "Enter" && items.length > 0) {
        e.preventDefault();
        const chosen = items[slashSelectedIndex];
        if (chosen) executeSlashCommand(chosen);
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        slashMenu = null;
        return;
      }
    }
    if (e.key === "Escape") {
      if (tableDrag) {
        e.preventDefault();
        finishTableDrag(true);
        return;
      }
      if (findOpen) {
        e.preventDefault();
        closeFind();
        return;
      }
      if (linkDialog) {
        e.preventDefault();
        closeLinkDialog(true);
        return;
      }
      contextMenu = null;
      bubble = null;
      return;
    }
    if ((e.ctrlKey || e.metaKey) && !e.altKey) {
      const key = e.key.toLowerCase();
      if (key === "f") {
        e.preventDefault();
        openFind(false);
        return;
      }
      if (key === "h") {
        e.preventDefault();
        openFind(true);
        return;
      }
      if (key === "k" && mode === "rich") {
        if (editor?.isFocused || linkDialog) {
          e.preventDefault();
          openLinkDialog();
        }
      }
    }
  }

  async function menuCut(): Promise<void> {
    closeMenus();
    if (!editor) return;
    const { from, to } = editor.state.selection;
    if (from === to) return;
    const text = serializeSliceToPlainText(editor.state.doc.slice(from, to));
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
    const text = serializeSliceToPlainText(editor.state.doc.slice(from, to));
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
        TableKit.configure({ table: { resizable: false } }),
        VaultImage,
        AutoDir,
        SearchHighlight,
        LineShortcuts,
        Placeholder.configure({
          placeholder: "Write notes, or type / for commands…",
        }),
      ],
      content: initialParsed.body,
      contentType: "markdown",
      editorProps: {
        attributes: {
          class: "bv-editor",
          "aria-label": "Markdown editor",
          spellcheck: "true",
        },
        clipboardTextSerializer(slice) {
          return serializeSliceToPlainText(slice);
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
        if (bubble || uiStore.mdToolbarVisible) tick++;
      },
      onSelectionUpdate() {
        updateTableBar();
        updateSlashMenu();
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
        slashMenu = null;
      },
      onUpdate({ editor: e }) {
        if (suppressEditorUpdate) return;
        pushUpdate(e.getMarkdown());
        refreshOutline();
        updateSlashMenu();
        updateTableBar();
        if (tableHover && !editorEl?.contains(tableHover.tableEl)) {
          tableHover = null;
        }
        if (findOpen && findQuery) syncFind(false);
      },
    });
    refreshOutline();
  });

  onDestroy(() => {
    clearBubbleTimer();
    tableHover = null;
    tableDrag = null;
    editor?.destroy();
    editor = null;
  });
</script>

<svelte:window
  onclick={closeMenus}
  onkeydown={handleWindowKey}
  onmouseup={handlePointerUp}
  onpointermove={handleTableDragMove}
  onpointerup={() => finishTableDrag(false)}
  onpointercancel={() => finishTableDrag(true)}
  onblur={() => finishTableDrag(true)}
/>

<div class="relative flex min-h-0 flex-1 flex-col bg-bg">
  {#if uiStore.mdToolbarVisible}
    <MdFormattingBar
      {editor}
      {tick}
      disabled={mode !== "rich"}
      outlineVisible={uiStore.mdOutlineVisible}
      onOpenLink={openLinkDialog}
      onOpenFind={() => openFind(false)}
      onToggleOutline={() => uiStore.toggleMdOutline()}
      onInsertTable={insertTable}
    />
  {/if}

  <!-- Compact floating Rich / Source toggle -->
  <div
    class="absolute right-5 z-20 flex shrink-0 items-center rounded border border-border bg-sidebar p-0.5 text-[11px] shadow-sm {uiStore.mdToolbarVisible
      ? 'top-10'
      : 'top-2'}"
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

  <div class="flex min-h-0 flex-1">
    <!-- Rich editor (full width & height) -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div
      class="flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto {mode === 'rich'
        ? ''
        : 'hidden'} {tableDrag ? 'cursor-grabbing select-none' : ''}"
      onscroll={() => {
        bubble = null;
        contextMenu = null;
        slashMenu = null;
        tableHover = null;
        lastHoveredTableCell = null;
        updateTableBar();
      }}
      onmousemove={handleRichMouseMove}
      onmouseleave={() => {
        if (!tableDrag) {
          tableHover = null;
          lastHoveredTableCell = null;
        }
      }}
      oncontextmenu={handleContextMenu}
    >
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div
        class="flex w-full flex-1 cursor-text flex-col px-8 pt-12 pb-40"
        onmousedown={focusEditorSurface}
      >
        <div class="mx-auto flex w-full max-w-[740px] flex-1 flex-col">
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
    </div>

    <!-- Raw markdown source mode -->
    {#if mode === "source"}
      <div class="flex min-h-0 min-w-0 flex-1 bg-bg">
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
          bind:this={sourceTextareaEl}
          value={editorStore.draftText}
          oninput={(e) => {
            handleSourceInput(e);
            refreshOutline();
            updateSourceCursor();
            if (findOpen && findQuery) syncFind(false);
          }}
          onclick={updateSourceCursor}
          onkeyup={updateSourceCursor}
          onscroll={handleSourceScroll}
          wrap="off"
          spellcheck="false"
          aria-label="Markdown source"
          class="min-h-0 min-w-0 flex-1 resize-none overflow-auto bg-bg px-6 py-6 font-mono text-[13px] leading-relaxed text-text outline-none selection:bg-accent/25"
        ></textarea>
      </div>
    {/if}

    {#if uiStore.mdOutlineVisible}
      <MdOutlineDrawer
        headings={outlineHeadings}
        onJump={jumpToHeading}
        onClose={() => uiStore.setMdOutlineVisible(false)}
      />
    {/if}
  </div>

  <!-- Subtle status footer -->
  <div
    class="flex h-6 shrink-0 items-center justify-between border-t border-border/50 bg-sidebar/40 px-4 font-mono text-[10.5px] text-subtle tabular-nums select-none"
  >
    <div class="flex items-center gap-3">
      <span>{docStats.words} {docStats.words === 1 ? "word" : "words"}</span>
      <span>{docStats.chars} chars</span>
      <span>~{docStats.minutes} min read</span>
      {#if mode === "source"}
        <span>Ln {sourceCursorPos.line}, Col {sourceCursorPos.col}</span>
      {/if}
    </div>
    <div class="flex items-center gap-2">
      <button
        type="button"
        onclick={() => openFind(false)}
        class="hover:text-text"
        title="Find & Replace (Ctrl+F)"
      >
        Find
      </button>
      <button
        type="button"
        onclick={() => uiStore.toggleMdToolbar()}
        class="hover:text-text {uiStore.mdToolbarVisible ? 'text-accent' : ''}"
        title="Toggle formatting bar"
      >
        Toolbar
      </button>
      <button
        type="button"
        onclick={() => uiStore.toggleMdOutline()}
        class="hover:text-text {uiStore.mdOutlineVisible ? 'text-accent' : ''}"
        title="Toggle document outline"
      >
        Outline
      </button>
    </div>
  </div>
</div>

{#if findOpen}
  <MdFindBar
    bind:this={findBarRef}
    query={findQuery}
    {replaceText}
    caseSensitive={findCaseSensitive}
    showReplace={findShowReplace}
    matchCount={findMatchCount}
    activeIndex={findActiveIndex}
    onQueryChange={(q) => {
      findQuery = q;
      findActiveIndex = 0;
      syncFind(false);
    }}
    onReplaceTextChange={(r) => (replaceText = r)}
    onToggleCase={() => {
      findCaseSensitive = !findCaseSensitive;
      findActiveIndex = 0;
      syncFind(false);
    }}
    onToggleReplace={() => (findShowReplace = !findShowReplace)}
    onPrev={() => findStep(-1)}
    onNext={() => findStep(1)}
    onReplaceOne={replaceOne}
    onReplaceAll={replaceAllMatches}
    onClose={closeFind}
  />
{/if}

{#if slashMenu && mode === "rich"}
  <MdSlashMenu
    left={slashMenu.left}
    top={slashMenu.top}
    items={filteredSlashItems}
    selectedIndex={slashSelectedIndex}
    onSelect={executeSlashCommand}
    onHover={(idx) => (slashSelectedIndex = idx)}
  />
{/if}

{#if tableHover && !tableDrag && mode === "rich"}
  {#if tableHover.rowCount > 1}
    <button
      type="button"
      data-table-handle
      title="Drag to reorder row"
      aria-label="Drag to reorder row {tableHover.rowIdx + 1}"
      onpointerdown={(e) => startTableDrag(e, "row")}
      class="bv-anim-menu fixed z-30 flex h-5 w-3.5 -translate-y-1/2 cursor-grab items-center justify-center rounded border border-border/90 bg-surface/95 text-subtle shadow-sm transition-colors hover:border-accent hover:text-accent active:cursor-grabbing"
      style="left: {tableHover.rowHandle.left}px; top: {tableHover.rowHandle.top}px"
    >
      <svg class="h-3 w-3" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
        <circle cx="5.5" cy="3.5" r="1.2" />
        <circle cx="10.5" cy="3.5" r="1.2" />
        <circle cx="5.5" cy="8" r="1.2" />
        <circle cx="10.5" cy="8" r="1.2" />
        <circle cx="5.5" cy="12.5" r="1.2" />
        <circle cx="10.5" cy="12.5" r="1.2" />
      </svg>
    </button>
  {/if}
  {#if tableHover.colCount > 1}
    <button
      type="button"
      data-table-handle
      title="Drag to reorder column"
      aria-label="Drag to reorder column {tableHover.colIdx + 1}"
      onpointerdown={(e) => startTableDrag(e, "col")}
      class="bv-anim-menu fixed z-30 flex h-3.5 w-6 -translate-x-1/2 cursor-grab items-center justify-center rounded border border-border/90 bg-surface/95 text-subtle shadow-sm transition-colors hover:border-accent hover:text-accent active:cursor-grabbing"
      style="left: {tableHover.colHandle.left}px; top: {tableHover.colHandle.top}px"
    >
      <svg class="h-3 w-3" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
        <circle cx="3.5" cy="5.5" r="1.2" />
        <circle cx="8" cy="5.5" r="1.2" />
        <circle cx="12.5" cy="5.5" r="1.2" />
        <circle cx="3.5" cy="10.5" r="1.2" />
        <circle cx="8" cy="10.5" r="1.2" />
        <circle cx="12.5" cy="10.5" r="1.2" />
      </svg>
    </button>
  {/if}
{/if}

{#if tableDrag && mode === "rich"}
  {#if tableDrag.highlight}
    <div
      class="pointer-events-none fixed z-30 rounded border border-accent/80 bg-accent/12 transition-[left,top,width,height] duration-75"
      style="left: {tableDrag.highlight.left}px; top: {tableDrag.highlight.top}px; width: {tableDrag
        .highlight.width}px; height: {tableDrag.highlight.height}px"
      aria-hidden="true"
    ></div>
  {/if}
  {@const scale = uiStore.scale || 1}
  <div
    class="pointer-events-none fixed z-50 flex items-center gap-1.5 rounded-md border border-accent/75 bg-surface px-2.5 py-1 text-[11.5px] font-medium text-text shadow-xl ring-1 ring-accent/35"
    style="left: {Math.max(8, tableDrag.pointer.x / scale + 12)}px; top: {Math.max(
      8,
      tableDrag.pointer.y / scale - 28,
    )}px"
    aria-hidden="true"
  >
    <svg class="h-3 w-3 shrink-0 text-accent" viewBox="0 0 16 16" fill="currentColor">
      <circle cx="5.5" cy="3.5" r="1.2" />
      <circle cx="10.5" cy="3.5" r="1.2" />
      <circle cx="5.5" cy="8" r="1.2" />
      <circle cx="10.5" cy="8" r="1.2" />
      <circle cx="5.5" cy="12.5" r="1.2" />
      <circle cx="10.5" cy="12.5" r="1.2" />
    </svg>
    <span class="whitespace-nowrap">{tableDrag.label}</span>
  </div>
{/if}

{#if tableBar && !tableDrag && mode === "rich"}
  <div
    role="toolbar"
    tabindex="-1"
    aria-label="Table actions"
    class="bv-anim-slide-down fixed z-30 flex items-center gap-0.5 rounded-md border border-border bg-surface px-1.5 py-0.5 text-[11px] shadow-lg"
    style="left: {tableBar.left}px; top: {tableBar.top}px"
    onmousedown={(e) => e.preventDefault()}
  >
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().addRowAfter().run())}
      title="Add row below"
      class="rounded px-1.5 py-0.5 text-muted hover:bg-hover hover:text-text"
    >
      + Row
    </button>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().deleteRow().run())}
      title="Delete current row"
      class="rounded px-1.5 py-0.5 text-muted hover:bg-hover hover:text-text"
    >
      − Row
    </button>
    <span class="mx-0.5 h-3 w-px bg-border"></span>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().addColumnAfter().run())}
      title="Add column right"
      class="rounded px-1.5 py-0.5 text-muted hover:bg-hover hover:text-text"
    >
      + Col
    </button>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().deleteColumn().run())}
      title="Delete current column"
      class="rounded px-1.5 py-0.5 text-muted hover:bg-hover hover:text-text"
    >
      − Col
    </button>
    <span class="mx-0.5 h-3 w-px bg-border"></span>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().toggleHeaderRow().run())}
      title="Toggle header row"
      class="rounded px-1.5 py-0.5 text-muted hover:bg-hover hover:text-text"
    >
      Header
    </button>
    <button
      type="button"
      onclick={() => runCmd((e) => e.chain().focus().deleteTable().run())}
      title="Delete table"
      class="rounded px-1.5 py-0.5 text-danger/85 hover:bg-danger/15 hover:text-danger"
    >
      Delete
    </button>
  </div>
{/if}

<!-- Floating selection formatting menu -->
{#if bubble && mode === "rich"}
  <div
    class="bv-anim-menu fixed z-40 flex -translate-x-1/2 items-center gap-0.5 rounded-md border border-border bg-surface p-1 shadow-xl"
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
