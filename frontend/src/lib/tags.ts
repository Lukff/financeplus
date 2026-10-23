// Pure helpers of the tag UI: color classes, tree flattening and the picker's search. No Svelte
// and no bindings at runtime (types only), so they are cheap to unit test.

import type { TagNode } from "$bindings";

/** Tag color slots of the design system (tag-1 to tag-8). */
export const COLOR_SLOTS = [1, 2, 3, 4, 5, 6, 7, 8] as const;

/** The chip class for an effective color slot; tags without one use the outlined "free" chip. */
export function chipClass(slot: number): string {
  return slot >= 1 && slot <= 8 ? `fp-chip--t${slot}` : "fp-chip--free";
}

/** The CSS color of a slot (the dot of a swatch), or the neutral tag color. */
export function slotColor(slot: number): string {
  return slot >= 1 && slot <= 8 ? `var(--tag-${slot})` : "var(--tag-none)";
}

/** A tag in depth-first order with its depth in the group's tree. */
export interface FlatTag {
  tag: TagNode;
  depth: number;
}

/** The tags of a group depth-first (children already come sorted by name). */
export function flattenTags(tags: readonly TagNode[] | null | undefined, depth = 0, out: FlatTag[] = []): FlatTag[] {
  for (const tag of tags ?? []) {
    out.push({ tag, depth });
    flattenTags(tag.children, depth + 1, out);
  }
  return out;
}

/** Finds a tag anywhere in the trees. */
export function findTag(tree: readonly TagNode[], id: number): TagNode | undefined {
  return flattenTags(tree).find((f) => f.tag.id === id)?.tag;
}

/** The ids of a tag and all its descendants. */
export function subtreeIds(tag: TagNode): number[] {
  return flattenTags([tag]).map((f) => f.tag.id);
}

/** The parent part and the own name of a tag path ("Casa > Mercado" → "Casa", "Mercado"). */
export function splitPath(path: string, name: string): { parent: string; name: string } {
  const at = path.lastIndexOf(" > ");
  return at < 0 ? { parent: "", name } : { parent: path.slice(0, at), name };
}

/** Lowercase and accent-free, one output character per input code point so indexes line up. */
export function fold(text: string): string {
  let out = "";
  for (const ch of text) {
    const f = ch.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
    out += f.length === ch.length ? f : ch;
  }
  return out;
}

/** Splits `text` around the first match of `query` (accent and case insensitive). */
export function highlight(text: string, query: string): { before: string; match: string; after: string } {
  const q = fold(query.trim());
  const at = q ? fold(text).indexOf(q) : -1;
  if (at < 0) return { before: text, match: "", after: "" };
  return { before: text.slice(0, at), match: text.slice(at, at + q.length), after: text.slice(at + q.length) };
}

/** One selectable line of the picker. */
export interface PickerRow {
  tag: TagNode;
  depth: number;
}

/**
 * The lines the picker shows. Without a query the whole tree in order; with one, the tags whose
 * name or path match, flat (depth 0), keeping the tree order. Hidden tags never show.
 */
export function pickerRows(tree: readonly TagNode[], query: string): PickerRow[] {
  const q = fold(query.trim());
  const rows: PickerRow[] = [];
  for (const { tag, depth } of flattenTags(tree)) {
    if (tag.hidden) continue;
    if (!q) rows.push({ tag, depth });
    else if (fold(tag.path).includes(q)) rows.push({ tag, depth: 0 });
  }
  return rows;
}

/** Whether a top-level tag named `name` already exists (ignoring case and accents). */
export function hasTopLevelNamed(tree: readonly TagNode[], name: string): boolean {
  const q = fold(name.trim());
  return tree.some((t) => fold(t.name) === q);
}

/**
 * The already selected tag that keeps `id` from being added: a different tag of the same tree
 * (same root, so a parent, a child, a sibling or a cousin all count). The core refuses two tags
 * of one tree on a split with `tag_same_tree`; the pickers block it before asking.
 */
export function treeConflict(tree: readonly TagNode[], selected: readonly number[], id: number): TagNode | undefined {
  const flat = flattenTags(tree);
  const root = flat.find((f) => f.tag.id === id)?.tag.rootId;
  if (root === undefined) return undefined;
  return flat.find((f) => f.tag.id !== id && f.tag.rootId === root && selected.includes(f.tag.id))?.tag;
}

/** The selection with `id` added, or unchanged when it is already there or conflicts by tree. */
export function addToSelection(tree: readonly TagNode[], selected: readonly number[], id: number): number[] {
  if (selected.includes(id) || treeConflict(tree, selected, id)) return [...selected];
  return [...selected, id];
}

/** The selection with `id` taking the place of the tag of its tree that is already chosen, if any. */
export function swapInSelection(tree: readonly TagNode[], selected: readonly number[], id: number): number[] {
  const other = treeConflict(tree, selected, id);
  return addToSelection(tree, other ? selected.filter((s) => s !== other.id) : selected, id);
}

/** The first tree that two or more of `ids` share, as the pair of tags; used before saving a list. */
export function firstTreeClash(tree: readonly TagNode[], ids: readonly number[]): [TagNode, TagNode] | undefined {
  const kept: number[] = [];
  for (const id of ids) {
    const other = treeConflict(tree, kept, id);
    if (other) return [other, findTag(tree, id)!];
    kept.push(id);
  }
  return undefined;
}
