import { describe, expect, it } from "vitest";
import { findHorizontalDropIndex, findVerticalDropIndex, moveItem } from "./reorder";

function makeEl(top: number, height: number): HTMLElement {
  return {
    getBoundingClientRect: () => ({
      top,
      bottom: top + height,
      left: 0,
      right: 200,
      width: 200,
      height,
      x: 0,
      y: top,
      toJSON: () => ({}),
    }),
  } as unknown as HTMLElement;
}

function makeRect(left: number, width: number): DOMRect {
  return {
    top: 0,
    bottom: 40,
    left,
    right: left + width,
    width,
    height: 40,
    x: left,
    y: 0,
    toJSON: () => ({}),
  } as DOMRect;
}

describe("reorder helpers", () => {
  it("moves items cleanly without mutating the source array", () => {
    const src = ["a", "b", "c", "d"];
    expect(moveItem(src, 0, 2)).toEqual(["b", "c", "a", "d"]);
    expect(moveItem(src, 3, 1)).toEqual(["a", "d", "b", "c"]);
    expect(moveItem(src, 1, 1)).toEqual(["a", "b", "c", "d"]);
    expect(moveItem(src, 0, 3)).toEqual(["b", "c", "d", "a"]);
    expect(moveItem(src, 3, 0)).toEqual(["d", "a", "b", "c"]);
    expect(src).toEqual(["a", "b", "c", "d"]);
  });

  it("handles empty, single, invalid indices, and undefined values in moveItem", () => {
    expect(moveItem([], 0, 0)).toEqual([]);
    expect(moveItem(["only"], 0, 0)).toEqual(["only"]);
    expect(moveItem(["a", "b"], -1, 1)).toEqual(["a", "b"]);
    expect(moveItem(["a", "b"], 0, 5)).toEqual(["a", "b"]);
    expect(moveItem(["a", undefined, "c"], 1, 0)).toEqual([undefined, "a", "c"]);
  });

  it("finds vertical drop index with hysteresis for variable-height rows", () => {
    const els = [makeEl(0, 40), makeEl(44, 80), makeEl(128, 40)];
    // Dragging index 0 downward: stays 0 inside own bounds, swaps to 1 past 45% of item 1
    expect(findVerticalDropIndex(els, 20, 0)).toBe(0);
    expect(findVerticalDropIndex(els, 85, 0)).toBe(1);
    expect(findVerticalDropIndex(els, 155, 0)).toBe(2);
    // Dragging index 2 upward: swaps to 1 when above 55% of item 1
    expect(findVerticalDropIndex(els, 70, 2)).toBe(1);
    expect(findVerticalDropIndex(els, 10, 2)).toBe(0);
    // Deadzone / out of bounds / empty / fallback
    expect(findVerticalDropIndex([], 50, 0)).toBe(-1);
    expect(findVerticalDropIndex([makeEl(0, 40)], 999, 0)).toBe(0);
    expect(findVerticalDropIndex(els, -20, -1)).toBe(0);
    expect(findVerticalDropIndex(els, 300, -1)).toBe(2);
    expect(findVerticalDropIndex(els, 60, 0)).toBe(0); // inside top 45% hysteresis of item 1
  });

  it("finds horizontal drop index for LTR and RTL table columns", () => {
    const ltr = [makeRect(0, 100), makeRect(100, 150), makeRect(250, 80)];
    expect(findHorizontalDropIndex(ltr, 50, 0, false)).toBe(0);
    expect(findHorizontalDropIndex(ltr, 180, 0, false)).toBe(1);
    expect(findHorizontalDropIndex(ltr, 300, 0, false)).toBe(2);
    expect(findHorizontalDropIndex(ltr, 120, 2, false)).toBe(1);
    expect(findHorizontalDropIndex(ltr, 20, 2, false)).toBe(0);
    expect(findHorizontalDropIndex([], 50, 0, false)).toBe(-1);

    // RTL: col 0 is rightmost (230..330), col 1 is middle (80..230), col 2 is leftmost (0..80)
    const rtl = [makeRect(230, 100), makeRect(80, 150), makeRect(0, 80)];
    expect(findHorizontalDropIndex(rtl, 280, 0, true)).toBe(0);
    expect(findHorizontalDropIndex(rtl, 150, 0, true)).toBe(1);
    expect(findHorizontalDropIndex(rtl, 30, 0, true)).toBe(2);
    expect(findHorizontalDropIndex(rtl, 180, 2, true)).toBe(1);
    expect(findHorizontalDropIndex(rtl, 300, 2, true)).toBe(0);
    expect(findHorizontalDropIndex(rtl, 300, -1, true)).toBe(0);
    expect(findHorizontalDropIndex(rtl, 10, -1, true)).toBe(2);
  });
});
