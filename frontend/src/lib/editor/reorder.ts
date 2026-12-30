/**
 * Pure helpers for pointer-driven live reordering across lists and tables.
 */

export function moveItem<T>(items: readonly T[], fromIndex: number, toIndex: number): T[] {
  if (
    fromIndex < 0 ||
    toIndex < 0 ||
    fromIndex >= items.length ||
    toIndex >= items.length ||
    fromIndex === toIndex
  ) {
    return [...items];
  }
  const next = [...items];
  const [moved] = next.splice(fromIndex, 1);
  next.splice(toIndex, 0, moved as T);
  return next;
}

/**
 * Computes the target index in a vertical list from a pointer Y coordinate.
 * Uses hysteresis relative to the dragging item's current index so variable-height
 * items never oscillate back and forth when crossing a boundary.
 */
export function findVerticalDropIndex(
  elements: readonly HTMLElement[],
  clientY: number,
  currentIndex: number,
): number {
  if (elements.length === 0) return -1;
  if (currentIndex < 0 || currentIndex >= elements.length) {
    for (let i = 0; i < elements.length; i++) {
      const rect = elements[i]!.getBoundingClientRect();
      if (clientY < rect.top + rect.height / 2) return i;
    }
    return elements.length - 1;
  }

  const currentRect = elements[currentIndex]!.getBoundingClientRect();
  if (clientY < currentRect.top) {
    // Moving upward: scan items above currentIndex.
    for (let i = 0; i < currentIndex; i++) {
      const rect = elements[i]!.getBoundingClientRect();
      if (clientY < rect.top + rect.height * 0.55) {
        return i;
      }
    }
  } else if (clientY > currentRect.bottom) {
    // Moving downward: scan items below currentIndex.
    for (let i = elements.length - 1; i > currentIndex; i--) {
      const rect = elements[i]!.getBoundingClientRect();
      if (clientY > rect.top + rect.height * 0.45) {
        return i;
      }
    }
  }
  return currentIndex;
}

/**
 * Computes the target index in a horizontal sequence (e.g. table columns) from
 * a pointer X coordinate, with hysteresis relative to the active index.
 * Supports both LTR (`rtl = false`) and RTL (`rtl = true`) visual order.
 */
export function findHorizontalDropIndex(
  rects: readonly DOMRect[],
  clientX: number,
  currentIndex: number,
  rtl = false,
): number {
  if (rects.length === 0) return -1;
  if (currentIndex < 0 || currentIndex >= rects.length) {
    for (let i = 0; i < rects.length; i++) {
      const r = rects[i]!;
      const mid = r.left + r.width / 2;
      if (rtl ? clientX > mid : clientX < mid) return i;
    }
    return rects.length - 1;
  }

  const currentRect = rects[currentIndex]!;
  if (!rtl) {
    if (clientX < currentRect.left) {
      for (let i = 0; i < currentIndex; i++) {
        const r = rects[i]!;
        if (clientX < r.left + r.width * 0.55) {
          return i;
        }
      }
    } else if (clientX > currentRect.right) {
      for (let i = rects.length - 1; i > currentIndex; i--) {
        const r = rects[i]!;
        if (clientX > r.left + r.width * 0.45) {
          return i;
        }
      }
    }
  } else {
    // In RTL tables, column 0 is on the RIGHT and column N-1 is on the LEFT.
    if (clientX > currentRect.right) {
      for (let i = 0; i < currentIndex; i++) {
        const r = rects[i]!;
        if (clientX > r.left + r.width * 0.45) {
          return i;
        }
      }
    } else if (clientX < currentRect.left) {
      for (let i = rects.length - 1; i > currentIndex; i--) {
        const r = rects[i]!;
        if (clientX < r.left + r.width * 0.55) {
          return i;
        }
      }
    }
  }
  return currentIndex;
}
