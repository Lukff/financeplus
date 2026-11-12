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
  const q = fold(searchText(query));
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

// ---------- creating a tag inside a tree, from the picker ----------

/** The separator of a tag path as the core builds it ("Casa > Mercado"). */
export const PATH_SEP = " > ";

/** A typed path split into its names: "Casa > Mercado", "Casa › Mercado" or "Casa>Mercado". */
export interface TypedPath {
  /** The trimmed names, in order; empty names are kept so the caller can tell the path is unfinished. */
  names: string[];
  /** Two or more names, none of them empty: something the picker can create. */
  complete: boolean;
}

/** Splits the typed text on `>` or `›`. A text without a separator is a single name. */
export function parseTypedPath(text: string): TypedPath {
  const names = text.split(/[>›]/u).map((n) => n.trim().replace(/\s+/g, " "));
  return { names, complete: names.length >= 2 && names.every((n) => n !== "") };
}

/**
 * The search text with its separators written the way paths are stored, so typing "casa>mer" or
 * "casa › " finds "Casa > Mercado" and its children.
 */
export function searchText(query: string): string {
  const typed = parseTypedPath(query);
  if (typed.names.length < 2) return query.trim();
  return typed.names.join(PATH_SEP).trimStart();
}

/** The child of `parent` (or the top-level tag when `parent` is undefined) named `name`, ignoring case and accents. */
export function childNamed(tree: readonly TagNode[], parent: TagNode | undefined, name: string): TagNode | undefined {
  const q = fold(name.trim());
  return (parent ? (parent.children ?? []) : tree).find((t) => fold(t.name) === q);
}

/** What typing a path would do: the deepest tag that exists already and the names still to create below it. */
export interface PathPlan {
  /** The existing tag the new ones go inside; undefined when the first name is itself new (a new tree). */
  parent: TagNode | undefined;
  /** Names to create, in order, each inside the previous one. Empty when the whole path exists. */
  create: string[];
  /** The tag at the end of the path when it exists already. */
  existing: TagNode | undefined;
}

/** Walks `names` down the trees as far as they exist (ignoring case and accents). */
export function planPath(tree: readonly TagNode[], names: readonly string[]): PathPlan {
  let parent: TagNode | undefined;
  for (let i = 0; i < names.length; i++) {
    const hit = childNamed(tree, parent, names[i]);
    if (!hit) return { parent, create: names.slice(i), existing: undefined };
    parent = hit;
  }
  return { parent: undefined, create: [], existing: parent };
}

/** The tag a new tag goes inside, if the selection already has a tag of that tree: it will be replaced. */
export interface CreationSwap {
  /** The chosen tag that leaves the selection. */
  old: TagNode;
  /** True when the new tag is inside `old` (or `old` is its parent): the new one is just more specific. */
  moreSpecific: boolean;
}

/**
 * A new tag inside `parent` joins the tree of `parent`, and a split holds one tag per tree, so a
 * chosen tag of that tree has to make room. No parent means a new tree: nothing to replace.
 */
export function creationSwap(tree: readonly TagNode[], selected: readonly number[], parent: TagNode | undefined): CreationSwap | undefined {
  if (!parent) return undefined;
  const old = flattenTags(tree).find((f) => f.tag.rootId === parent.rootId && selected.includes(f.tag.id))?.tag;
  if (!old) return undefined;
  return { old, moreSpecific: parent.path === old.path || parent.path.startsWith(old.path + PATH_SEP) };
}

/** The path the new tags will have. */
export function newPath(parent: TagNode | undefined, names: readonly string[]): string {
  return [...(parent ? [parent.path] : []), ...names].join(PATH_SEP);
}

/** Where a tag sits in its tree: the root's id and the effective color slot. */
export interface TagTreeInfo {
  rootId: number;
  slot: number;
}

/** A lookup from tag id to its tree (root id) and color slot; unknown ids give null. */
export function treeInfoLookup(tree: readonly TagNode[] | null | undefined): (id: number) => TagTreeInfo | null {
  const map = new Map<number, TagTreeInfo>();
  const walk = (nodes: readonly TagNode[] | null | undefined, rootId: number | null) => {
    for (const t of nodes ?? []) {
      const root = rootId ?? t.id;
      map.set(t.id, { rootId: root, slot: t.colorSlot });
      walk(t.children, root);
    }
  };
  walk(tree, null);
  return (id) => map.get(id) ?? null;
}
