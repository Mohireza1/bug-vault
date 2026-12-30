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
    expect(src).toEqual(["a", "b", "c", "d"]);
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
  });

  it("finds horizontal drop index for table columns", () => {
    const cols = [makeRect(0, 100), makeRect(100, 150), makeRect(250, 80)];
    expect(findHorizontalDropIndex(cols, 50, 0)).toBe(0);
    expect(findHorizontalDropIndex(cols, 180, 0)).toBe(1);
    expect(findHorizontalDropIndex(cols, 300, 0)).toBe(2);
    expect(findHorizontalDropIndex(cols, 120, 2)).toBe(1);
    expect(findHorizontalDropIndex(cols, 20, 2)).toBe(0);
  });
});
