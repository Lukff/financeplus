// Pure helpers of the tag UI: color classes, tree flattening and the picker's search. No Svelte
// and no bindings at runtime (types only), so they are cheap to unit test.

import type { TagGroupNode, TagNode } from "$bindings";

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

/** The group that holds categories (the seeded one). */
export function categoryGroup(groups: readonly TagGroupNode[]): TagGroupNode | undefined {
  return groups.find((g) => g.kind === "category");
}

/** The seeded group is stored under an English name; show it in PT-BR until the user renames it. */
export function groupLabel(group: Pick<TagGroupNode, "kind" | "name">, categoryLabel: string): string {
  return group.kind === "category" && group.name === "Category" ? categoryLabel : group.name;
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

/** Finds a tag (and its group) anywhere in the groups. */
export function findTag(groups: readonly TagGroupNode[], id: number): { tag: TagNode; group: TagGroupNode } | undefined {
  for (const group of groups) {
    const hit = flattenTags(group.tags).find((f) => f.tag.id === id);
    if (hit) return { tag: hit.tag, group };
  }
  return undefined;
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
  group: TagGroupNode;
  depth: number;
}

/**
 * The lines the picker shows. Without a query the groups' trees in order; with one, the tags
 * whose name or path match, flat (depth 0), keeping the tree order. Hidden tags never show.
 */
export function pickerRows(groups: readonly TagGroupNode[], query: string): PickerRow[] {
  const q = fold(query.trim());
  const rows: PickerRow[] = [];
  for (const group of groups) {
    for (const { tag, depth } of flattenTags(group.tags)) {
      if (tag.hidden) continue;
      if (!q) rows.push({ tag, group, depth });
      else if (fold(tag.path).includes(q)) rows.push({ tag, group, depth: 0 });
    }
  }
  return rows;
}

/** Whether a top-level tag named like `query` already exists in the group (ignoring case and accents). */
export function hasTopLevelNamed(group: TagGroupNode, name: string): boolean {
  const q = fold(name.trim());
  return (group.tags ?? []).some((t) => fold(t.name) === q);
}

/**
 * The selection after toggling `id` on: a tag of an exclusive group replaces the other tags of
 * that group, since the service would refuse two.
 */
/**
 * Splits the ids of one combined "tags" picker back into the category tag and the other tags, in
 * the order picked. A category tag is one that belongs to `category`.
 */
export function splitTagIds(
  category: TagGroupNode | undefined,
  ids: readonly number[],
): { categoryIds: number[]; otherIds: number[] } {
  const inCategory = new Set(category ? flattenTags(category.tags).map((f) => f.tag.id) : []);
  return {
    categoryIds: ids.filter((id) => inCategory.has(id)).slice(0, 1),
    otherIds: ids.filter((id) => !inCategory.has(id)),
  };
}

export function addToSelection(groups: readonly TagGroupNode[], selected: readonly number[], id: number): number[] {
  const hit = findTag(groups, id);
  if (!hit) return [...selected, id];
  const sameGroup = new Set(flattenTags(hit.group.tags).map((f) => f.tag.id));
  const kept = hit.group.exclusive ? selected.filter((s) => !sameGroup.has(s)) : [...selected];
  return kept.includes(id) ? kept : [...kept, id];
}
