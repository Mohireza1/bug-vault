import type { Node as PMNode } from "@tiptap/pm/model";
import type { EditorView } from "@tiptap/pm/view";
import { moveItem } from "./reorder";

/**
 * Returns true if the ProseMirror table node is a simple rectangular grid
 * (no merged cells with colspan > 1 or rowspan > 1). Standard GFM Markdown
 * tables are always simple rectangular grids.
 */
export function isSimpleTable(tableNode: PMNode): boolean {
  if (tableNode.type.name !== "table" || tableNode.childCount === 0) return false;
  let expectedCols = -1;
  for (let r = 0; r < tableNode.childCount; r++) {
    const row = tableNode.child(r);
    if (row.type.name !== "tableRow") return false;
    if (expectedCols === -1) expectedCols = row.childCount;
    if (row.childCount !== expectedCols || expectedCols === 0) return false;
    for (let c = 0; c < row.childCount; c++) {
      const cell = row.child(c);
      const colspan = Number(cell.attrs?.colspan ?? 1);
      const rowspan = Number(cell.attrs?.rowspan ?? 1);
      if (colspan > 1 || rowspan > 1) return false;
    }
  }
  return expectedCols > 0;
}

/**
 * Builds a new table node with row `fromRow` moved to `toRow`.
 * Preserves header-row cell types (`tableHeader` on row 0, `tableCell` on body rows)
 * whenever the table has a header row so GFM serialization remains valid.
 */
export function reorderTableRowNode(
  tableNode: PMNode,
  fromRow: number,
  toRow: number,
): PMNode | null {
  if (!isSimpleTable(tableNode)) return null;
  const rowCount = tableNode.childCount;
  if (fromRow < 0 || toRow < 0 || fromRow >= rowCount || toRow >= rowCount || fromRow === toRow) {
    return null;
  }

  const schema = tableNode.type.schema;
  const headerType = schema.nodes.tableHeader;
  const cellType = schema.nodes.tableCell;
  const firstRow = tableNode.child(0);
  const hasHeaderRow = firstRow.childCount > 0 && firstRow.child(0).type.name === "tableHeader";

  const rows: PMNode[] = [];
  for (let r = 0; r < rowCount; r++) {
    rows.push(tableNode.child(r));
  }
  const reordered = moveItem(rows, fromRow, toRow);

  const normalized = reordered.map((row, rIdx) => {
    if (!hasHeaderRow || !headerType || !cellType) return row;
    const wantType = rIdx === 0 ? headerType : cellType;
    let changed = false;
    const cells: PMNode[] = [];
    for (let c = 0; c < row.childCount; c++) {
      const cell = row.child(c);
      if (cell.type !== wantType) {
        changed = true;
        cells.push(wantType.create(cell.attrs, cell.content, cell.marks));
      } else {
        cells.push(cell);
      }
    }
    return changed ? row.type.create(row.attrs, cells, row.marks) : row;
  });

  return tableNode.type.create(tableNode.attrs, normalized, tableNode.marks);
}

/**
 * Builds a new table node with column `fromCol` moved to `toCol` across all rows.
 */
export function reorderTableColumnNode(
  tableNode: PMNode,
  fromCol: number,
  toCol: number,
): PMNode | null {
  if (!isSimpleTable(tableNode)) return null;
  const colCount = tableNode.child(0).childCount;
  if (fromCol < 0 || toCol < 0 || fromCol >= colCount || toCol >= colCount || fromCol === toCol) {
    return null;
  }

  const nextRows: PMNode[] = [];
  for (let r = 0; r < tableNode.childCount; r++) {
    const row = tableNode.child(r);
    const cells: PMNode[] = [];
    for (let c = 0; c < row.childCount; c++) {
      cells.push(row.child(c));
    }
    const movedCells = moveItem(cells, fromCol, toCol);
    nextRows.push(row.type.create(row.attrs, movedCells, row.marks));
  }

  return tableNode.type.create(tableNode.attrs, nextRows, tableNode.marks);
}

/**
 * Resolves the ProseMirror `table` node and its exact document position for a DOM `<table>`.
 */
export function findTableNodeAtDOM(
  view: EditorView,
  tableDom: HTMLElement,
): { pos: number; node: PMNode } | null {
  let found: { pos: number; node: PMNode } | null = null;
  view.state.doc.descendants((node, pos) => {
    if (found) return false;
    if (node.type.name === "table") {
      const dom = view.nodeDOM(pos);
      if (dom === tableDom || (dom instanceof HTMLElement && dom.contains(tableDom))) {
        found = { pos, node };
        return false;
      }
    }
    return true;
  });
  return found;
}

/**
 * Replaces a table node in the ProseMirror document.
 * Set `addToHistory = false` for intermediate live-preview swaps during drag,
 * and `addToHistory = true` for the final commit so Ctrl+Z undoes the whole drag in 1 step.
 */
export function replaceTableNode(
  view: EditorView,
  tablePos: number,
  oldNode: PMNode,
  newNode: PMNode,
  addToHistory: boolean,
): boolean {
  const tr = view.state.tr.replaceWith(tablePos, tablePos + oldNode.nodeSize, newNode);
  if (!addToHistory) {
    tr.setMeta("addToHistory", false);
  }
  view.dispatch(tr);
  return true;
}
