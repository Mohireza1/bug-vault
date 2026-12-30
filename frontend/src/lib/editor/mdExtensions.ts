import { Extension } from "@tiptap/core";
import { Plugin, PluginKey, TextSelection } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import type { Node as ProseMirrorNode } from "@tiptap/pm/model";

const DIR_BLOCK_TYPES = new Set([
  "paragraph",
  "heading",
  "bulletList",
  "orderedList",
  "listItem",
  "taskList",
  "taskItem",
  "blockquote",
  "table",
  "tableCell",
  "tableHeader",
]);
const STRONG_LTR_RE = /[A-Za-z\u00C0-\u024F\u0400-\u04FF]/;
const STRONG_RTL_RE = /[\u0591-\u07FF\u200F\uFB1D-\uFDFD\uFE70-\uFEFC]/;
const PLACEHOLDER_TOKEN_RE = /\{[A-Za-z0-9_.-]+\}/g;

export function detectTextDirection(text: string): "rtl" | "ltr" | null {
  const cleaned = text.replace(PLACEHOLDER_TOKEN_RE, "");
  for (let i = 0; i < cleaned.length; i++) {
    const ch = cleaned[i]!;
    if (STRONG_RTL_RE.test(ch)) return "rtl";
    if (STRONG_LTR_RE.test(ch)) return "ltr";
  }
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]!;
    if (STRONG_RTL_RE.test(ch)) return "rtl";
    if (STRONG_LTR_RE.test(ch)) return "ltr";
  }
  return null;
}

function buildDirDecorations(doc: ProseMirrorNode): DecorationSet {
  const decos: Decoration[] = [];
  doc.descendants((node, pos) => {
    if (!DIR_BLOCK_TYPES.has(node.type.name)) return true;
    const dir = detectTextDirection(node.textContent);
    if (dir) {
      decos.push(Decoration.node(pos, pos + node.nodeSize, { dir }));
    }
    return true;
  });
  return DecorationSet.create(doc, decos);
}

const autoDirPluginKey = new PluginKey<DecorationSet>("autoDir");

/**
 * Computes explicit dir="rtl" / dir="ltr" on every block node (including
 * nested ul/ol/li/taskList/blockquote/table) via ProseMirror decorations so
 * list markers, checkboxes, blockquote borders, and tables flip cleanly per
 * block without touching saved Markdown.
 */
export const AutoDir = Extension.create({
  name: "autoDir",
  addProseMirrorPlugins() {
    return [
      new Plugin<DecorationSet>({
        key: autoDirPluginKey,
        state: {
          init(_, state) {
            return buildDirDecorations(state.doc);
          },
          apply(tr, prev) {
            return tr.docChanged ? buildDirDecorations(tr.doc) : prev;
          },
        },
        props: {
          decorations(state) {
            return autoDirPluginKey.getState(state) ?? DecorationSet.empty;
          },
        },
      }),
    ];
  },
});

export interface SearchMatch {
  from: number;
  to: number;
}

export interface SearchPluginState {
  query: string;
  caseSensitive: boolean;
  activeIndex: number;
  matches: SearchMatch[];
  decorations: DecorationSet;
}

export const searchPluginKey = new PluginKey<SearchPluginState>("mdSearch");

export function findDocMatches(
  doc: ProseMirrorNode,
  query: string,
  caseSensitive: boolean,
): SearchMatch[] {
  if (!query) return [];
  const needle = caseSensitive ? query : query.toLowerCase();
  const matches: SearchMatch[] = [];
  doc.descendants((node, pos) => {
    if (!node.isText || !node.text) return;
    const hay = caseSensitive ? node.text : node.text.toLowerCase();
    let idx = 0;
    while (idx <= hay.length - needle.length) {
      const hit = hay.indexOf(needle, idx);
      if (hit === -1) break;
      matches.push({ from: pos + hit, to: pos + hit + needle.length });
      idx = hit + Math.max(1, needle.length);
    }
  });
  return matches;
}

function buildSearchDecorations(
  doc: ProseMirrorNode,
  matches: SearchMatch[],
  activeIndex: number,
): DecorationSet {
  if (matches.length === 0) return DecorationSet.empty;
  const decos = matches.map((m, i) =>
    Decoration.inline(m.from, m.to, {
      class: i === activeIndex ? "bv-find-match bv-find-active" : "bv-find-match",
    }),
  );
  return DecorationSet.create(doc, decos);
}

/**
 * Live Find & Replace match highlighting plugin for TipTap Rich mode.
 * Dispatch `tr.setMeta(searchPluginKey, { query, caseSensitive, activeIndex })`
 * to update highlights without mutating the document.
 */
export const SearchHighlight = Extension.create({
  name: "searchHighlight",
  addProseMirrorPlugins() {
    return [
      new Plugin<SearchPluginState>({
        key: searchPluginKey,
        state: {
          init() {
            return {
              query: "",
              caseSensitive: false,
              activeIndex: 0,
              matches: [],
              decorations: DecorationSet.empty,
            };
          },
          apply(tr, prev, _oldState, newState) {
            const meta = tr.getMeta(searchPluginKey) as
              | Partial<Pick<SearchPluginState, "query" | "caseSensitive" | "activeIndex">>
              | undefined;
            if (!meta && !tr.docChanged) return prev;
            const query = meta?.query !== undefined ? meta.query : prev.query;
            const caseSensitive =
              meta?.caseSensitive !== undefined ? meta.caseSensitive : prev.caseSensitive;
            const matches = findDocMatches(newState.doc, query, caseSensitive);
            let activeIndex = meta?.activeIndex !== undefined ? meta.activeIndex : prev.activeIndex;
            if (matches.length === 0) {
              activeIndex = 0;
            } else {
              activeIndex = ((activeIndex % matches.length) + matches.length) % matches.length;
            }
            return {
              query,
              caseSensitive,
              activeIndex,
              matches,
              decorations: buildSearchDecorations(newState.doc, matches, activeIndex),
            };
          },
        },
        props: {
          decorations(state) {
            return searchPluginKey.getState(state)?.decorations ?? DecorationSet.empty;
          },
        },
      }),
    ];
  },
});

/**
 * Block-level editing shortcuts:
 * - Alt+ArrowUp / Alt+ArrowDown: move the current block (or list item) up/down
 * - Mod+Shift+D: duplicate the current block right below it
 */
export const LineShortcuts = Extension.create({
  name: "lineShortcuts",
  addKeyboardShortcuts() {
    const moveBlock = (dir: -1 | 1): boolean => {
      const { state, dispatch } = this.editor.view;
      const { $from } = state.selection;
      // Pick the innermost movable container: listItem/taskItem if inside a list, else top-level block.
      let depth = 1;
      for (let d = $from.depth; d >= 1; d--) {
        const name = $from.node(d).type.name;
        if (name === "listItem" || name === "taskItem") {
          depth = d;
          break;
        }
      }
      if (depth > $from.depth) return false;
      const parent = $from.node(depth - 1);
      const index = $from.index(depth - 1);
      const targetIndex = index + dir;
      if (targetIndex < 0 || targetIndex >= parent.childCount) return true;

      const node = parent.child(index);
      const sibling = parent.child(targetIndex);
      const nodePos = $from.before(depth);
      const offsetInNode = $from.pos - nodePos;

      const tr = state.tr;
      if (dir === -1) {
        const siblingPos = nodePos - sibling.nodeSize;
        tr.delete(nodePos, nodePos + node.nodeSize);
        tr.insert(siblingPos, node);
        const nextPos = Math.min(siblingPos + offsetInNode, tr.doc.content.size);
        tr.setSelection(TextSelection.near(tr.doc.resolve(nextPos)));
      } else {
        const insertAfter = nodePos + sibling.nodeSize;
        tr.delete(nodePos, nodePos + node.nodeSize);
        tr.insert(insertAfter, node);
        const nextPos = Math.min(insertAfter + offsetInNode, tr.doc.content.size);
        tr.setSelection(TextSelection.near(tr.doc.resolve(nextPos)));
      }
      dispatch(tr.scrollIntoView());
      return true;
    };

    const duplicateBlock = (): boolean => {
      const { state, dispatch } = this.editor.view;
      const { $from } = state.selection;
      let depth = 1;
      for (let d = $from.depth; d >= 1; d--) {
        const name = $from.node(d).type.name;
        if (name === "listItem" || name === "taskItem") {
          depth = d;
          break;
        }
      }
      if (depth > $from.depth) return false;
      const node = $from.node(depth);
      const insertPos = $from.after(depth);
      const tr = state.tr.insert(insertPos, node.copy(node.content));
      const nextPos = Math.min(insertPos + 1, tr.doc.content.size);
      tr.setSelection(TextSelection.near(tr.doc.resolve(nextPos)));
      dispatch(tr.scrollIntoView());
      return true;
    };

    return {
      "Alt-ArrowUp": () => moveBlock(-1),
      "Alt-ArrowDown": () => moveBlock(1),
      "Mod-Shift-d": () => duplicateBlock(),
      "Mod-Shift-D": () => duplicateBlock(),
    };
  },
});
