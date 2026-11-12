/** Where the focus goes inside an open menu after a key: arrows wrap around, Home/End jump to the ends. */
export function nextMenuIndex(key: string, current: number, count: number): number | null {
  if (count <= 0) return null;
  switch (key) {
    case "ArrowDown":
      return current < 0 ? 0 : (current + 1) % count;
    case "ArrowUp":
      return current < 0 ? count - 1 : (current - 1 + count) % count;
    case "Home":
      return 0;
    case "End":
      return count - 1;
    default:
      return null;
  }
}

/** Where a popup of `height` px opens under (or, with no room, over) a trigger box, kept inside the viewport. */
export function menuPlacement(
  trigger: { top: number; bottom: number; right: number },
  size: { width: number; height: number },
  viewport: { width: number; height: number },
  gap = 4,
): { top: number; left: number } {
  const below = trigger.bottom + gap;
  const fitsBelow = below + size.height <= viewport.height - 8;
  const top = fitsBelow ? below : Math.max(8, trigger.top - gap - size.height);
  const left = Math.min(Math.max(8, trigger.right - size.width), Math.max(8, viewport.width - size.width - 8));
  return { top, left };
}
