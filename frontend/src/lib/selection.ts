/** The selected transaction ids and the list position the last click anchors a range on. */
export interface SelectionState {
  ids: ReadonlySet<number>;
  /** Position (row index in register order) of the last plain or toggle click, or null. */
  anchor: number | null;
}

export const emptySelection: SelectionState = { ids: new Set(), anchor: null };

/** The modifier keys of a click: shift extends from the anchor, toggle (ctrl or cmd) flips one row. */
export interface ClickMods {
  shift: boolean;
  toggle: boolean;
}

/** Modifiers of a mouse or keyboard event; Cmd counts as Ctrl so it works on macOS. */
export function modsOf(event: Pick<MouseEvent, "shiftKey" | "ctrlKey" | "metaKey">): ClickMods {
  return { shift: event.shiftKey, toggle: event.ctrlKey || event.metaKey };
}

const ROW_CONTROLS = "button, input, select, textarea, a, label, .fp-popover, [data-no-select]";

/**
 * Whether a click inside a selectable row landed on something with its own action (a control, its
 * icon, or an option of its popover), so it must not select the row.
 */
export function onRowControl(target: EventTarget | null): boolean {
  return target instanceof Element && target.closest(ROW_CONTROLS) !== null;
}

/** Inclusive, in either direction, clamped to the list. */
export function rangeIds(ordered: readonly number[], a: number, b: number): number[] {
  if (ordered.length === 0) return [];
  const from = Math.max(0, Math.min(a, b));
  const to = Math.min(ordered.length - 1, Math.max(a, b));
  return ordered.slice(from, to + 1);
}

export function toggled(ids: ReadonlySet<number>, id: number): Set<number> {
  const next = new Set(ids);
  if (!next.delete(id)) next.add(id);
  return next;
}

/**
 * The selection after a click on row `index` (transaction `id`). Shift adds the range from the
 * anchor to the row (needs `ordered`, the ids of the whole filtered list in register order; without
 * an anchor it behaves like a toggle). Anything else toggles the row and moves the anchor to it.
 */
export function clickSelection(
  state: SelectionState,
  index: number,
  id: number,
  mods: ClickMods,
  ordered: readonly number[] | null,
): SelectionState {
  if (mods.shift && state.anchor !== null && ordered) {
    const next = new Set(state.ids);
    for (const rangeId of rangeIds(ordered, state.anchor, index)) next.add(rangeId);
    return { ids: next, anchor: state.anchor };
  }
  return { ids: toggled(state.ids, id), anchor: index };
}

export function selectAll(ordered: readonly number[]): SelectionState {
  return { ids: new Set(ordered), anchor: ordered.length ? 0 : null };
}

export function clampIndex(index: number, delta: number, total: number): number {
  if (total <= 0) return 0;
  return Math.min(total - 1, Math.max(0, index + delta));
}

/**
 * Sums the amounts of the selected ids that are known (loaded rows). `unknown` lists the ids whose
 * amount is not known, so the caller can ask the backend instead of showing a partial total.
 */
export function sumKnown(
  ids: Iterable<number>,
  amounts: ReadonlyMap<number, number>,
): { total: number; unknown: number[] } {
  let total = 0;
  const unknown: number[] = [];
  for (const id of ids) {
    const amount = amounts.get(id);
    if (amount === undefined) unknown.push(id);
    else total += amount;
  }
  return { total, unknown };
}

/** Whether every id of the list is selected (an empty list never counts). */
export function allSelected(ids: ReadonlySet<number>, ordered: readonly number[]): boolean {
  return ordered.length > 0 && ids.size >= ordered.length && ordered.every((id) => ids.has(id));
}
