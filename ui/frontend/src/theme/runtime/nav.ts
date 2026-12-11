/**
 * Focus and navigation primitives.
 *
 * These are deliberately pure or DOM-thin: a theme owns its markup and layout,
 * and asks the runtime where focus goes. The grid walker reads the resolved
 * column count back from CSS so a resized window needs no extra code.
 */

/** isVisible filters elements the user cannot reach (hidden or display:none). */
export function isVisible(node: HTMLElement | null | undefined): node is HTMLElement {
  return Boolean(node && node.offsetParent !== null);
}

export function visible<T extends HTMLElement>(nodes: Iterable<T | null | undefined>): T[] {
  const list: T[] = [];
  for (const node of nodes) {
    if (node && isVisible(node)) list.push(node);
  }
  return list;
}

/** gridColumns reads how many items the stylesheet fits in one row. */
export function gridColumns(container: Element | null): number {
  if (!container) return 1;
  const columns = getComputedStyle(container).gridTemplateColumns.split(" ").filter(Boolean).length;
  return Math.max(1, columns);
}

export type Direction = "left" | "right" | "up" | "down";

/**
 * stepGrid returns the next index inside a row-major grid, or -1 when the move
 * would leave it. The caller decides whether to wrap.
 */
export function stepGrid(index: number, length: number, columns: number, direction: Direction): number {
  if (index < 0 || index >= length || length === 0) return -1;
  const row = Math.floor(index / columns);
  const column = index % columns;
  if (direction === "left") return column > 0 ? index - 1 : -1;
  if (direction === "right") return column < columns - 1 && index + 1 < length ? index + 1 : -1;
  if (direction === "up") {
    if (row === 0) return -1;
    // The last row may be short, so clamp to the end of the previous one.
    return Math.min((row - 1) * columns + column, row * columns - 1);
  }
  const nextRowStart = (row + 1) * columns;
  return nextRowStart < length ? Math.min(nextRowStart + column, length - 1) : -1;
}

export function isFirstRow(index: number, columns: number): boolean {
  return index >= 0 && index < columns;
}

/** stepRing returns index + delta wrapped inside [0, length). */
export function stepRing(index: number, length: number, delta: number): number {
  if (length <= 0) return -1;
  const base = index < 0 ? 0 : index;
  return (base + delta + length) % length;
}

/** moveFocus focuses the node `delta` places away, wrapping by default. */
export function moveFocus(
  nodes: HTMLElement[],
  delta: number,
  options: { current?: Element | null; wrap?: boolean } = {},
): HTMLElement | null {
  const list = visible(nodes);
  if (!list.length) return null;
  const current = options.current ?? document.activeElement;
  const index = list.indexOf(current as HTMLElement);
  const wrap = options.wrap !== false;
  // Nothing focused yet: enter the ring at the first item, whatever the
  // direction, so a fresh surface does not jump to the end.
  let next = 0;
  if (index >= 0) {
    next = wrap ? stepRing(index, list.length, delta) : Math.max(0, Math.min(list.length - 1, index + delta));
  }
  const target = list[next] || null;
  target?.focus({ preventScroll: true });
  return target;
}

export function focusFirst(nodes: Iterable<HTMLElement>): HTMLElement | null {
  const target = visible(nodes)[0] ?? null;
  target?.focus({ preventScroll: true });
  return target;
}

/** reveal scrolls a node into view with the theme's scroll behavior. */
export function reveal(node: Element | null | undefined, block: ScrollLogicalPosition = "nearest"): void {
  node?.scrollIntoView({ block, inline: "nearest", behavior: "smooth" });
}

/**
 * focusWithin focuses the first match inside a root, falling back to the root.
 * Useful after a list re-renders and the previously focused node is gone.
 */
export function focusWithin(root: ParentNode | null, selector: string): HTMLElement | null {
  const match = root?.querySelector<HTMLElement>(selector) ?? null;
  match?.focus({ preventScroll: true });
  return match;
}
