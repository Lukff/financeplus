// A small in-memory port of the Go tag rules (internal/bookkeeping/tags.go), enough to run the
// Tags screen, the pickers and the register filters in a plain browser. One forest of tags per
// ledger, at most one tag per tree on a split (tag_same_tree), like the real thing. The account backend (./accounts.ts) owns the
// transactions; it hands this module the splits it needs to count usage and detach tags.

import { budgetsUsingTag } from "./budgets";
import { filterSetsUsingTag } from "./reportSets";

export interface MockTag {
  id: number;
  /** 0 for a top-level tag. */
  parentId: number;
  name: string;
  /** The stored slot (top-level tags only); 0 = none. */
  colorSlot: number;
  hidden: boolean;
}

/** What the tag rules need of a split: the tags it carries (mutable, shared with the transaction). */
export interface TaggedSplit {
  tagIds: number[];
}

export interface TagRef {
  id: number;
  rootId: number;
  name: string;
  path: string;
  colorSlot: number;
}

interface NewTagInput {
  parentId: number;
  name: string;
  colorSlot: number;
}

interface Store {
  tags: MockTag[];
  seq: number;
}

/** A rejected call as Wails delivers it: an Error whose `cause` is the {code, params} payload. */
function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));
const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
const byName = (a: { name: string }, b: { name: string }) => a.name.toLowerCase().localeCompare(b.name.toLowerCase());

/** The lowest unused slot among the top-level tags; the least used one (lowest on ties) when all eight are. */
export function nextColorSlot(topLevel: MockTag[]): number {
  const count = Array<number>(9).fill(0);
  for (const t of topLevel) if (t.parentId === 0 && t.colorSlot >= 1 && t.colorSlot <= 8) count[t.colorSlot]++;
  let best = 1;
  for (let s = 1; s <= 8; s++) if (count[s] < count[best]) best = s;
  return best;
}

export function createTagBackend(ledgerId: () => string | null, allSplits: () => TaggedSplit[]) {
  const stores = new Map<string, Store>();

  function store(): Store {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    let s = stores.get(id);
    if (!s) {
      s = { tags: [], seq: 1 };
      stores.set(id, s);
    }
    return s;
  }

  const tag = (s: Store, id: number) => s.tags.find((t) => t.id === id) ?? fail("tag_not_found", { tag_id: id });

  function root(s: Store, t: MockTag): MockTag {
    let cur = t;
    while (cur.parentId) cur = tag(s, cur.parentId);
    return cur;
  }

  function path(s: Store, t: MockTag): string {
    const names = [t.name];
    for (let cur = t; cur.parentId; ) {
      cur = tag(s, cur.parentId);
      names.unshift(cur.name);
    }
    return names.join(" > ");
  }

  const usage = (id: number) => allSplits().filter((sp) => sp.tagIds.includes(id)).length;

  /** The tag and all its descendants. */
  function subtree(s: Store, id: number): number[] {
    const out = [id];
    for (const t of s.tags) if (out.includes(t.parentId) && !out.includes(t.id)) out.push(t.id);
    return out;
  }

  function ref(id: number): TagRef {
    const s = store();
    const t = tag(s, id);
    const r = root(s, t);
    return { id: t.id, rootId: r.id, name: t.name, path: path(s, t), colorSlot: r.colorSlot };
  }

  const siblingTaken = (s: Store, parentId: number, name: string, exceptId = 0) =>
    s.tags.some((t) => t.id !== exceptId && t.parentId === parentId && same(t.name, name));

  const clean = (name: string, code: string) => name.trim() || fail(code);

  /**
   * Validates a tag set like checkTagSet in Go: every tag exists, repeats are dropped and no two
   * tags share a tree (same root), failing with tag_same_tree. Returns the ids sorted.
   */
  function checkSet(ids: readonly number[]): number[] {
    const s = store();
    const byRoot = new Map<number, number>();
    const out: number[] = [];
    for (const id of ids) {
      const t = tag(s, id);
      if (out.includes(id)) continue;
      const r = root(s, t).id;
      const other = byRoot.get(r);
      if (other !== undefined) fail("tag_same_tree", { tag_id: id, other_tag_id: other, root_tag_id: r });
      byRoot.set(r, id);
      out.push(id);
    }
    return out.sort((a, b) => a - b);
  }

  /** The tags as TagRefs ordered by path. */
  const refs = (ids: readonly number[]): TagRef[] => ids.map(ref).sort((a, b) => a.path.localeCompare(b.path));

  /** The tag and its descendants, for the register's tag filter. */
  const descendants = (id: number): number[] => subtree(store(), tag(store(), id).id);

  /**
   * The set `base` with `add` merged in, an earlier tag of a tree winning over a later one (the
   * rules' "earlier wins"). Unknown ids are dropped.
   */
  function mergeFirstWins(base: readonly number[], add: readonly number[]): number[] {
    const s = store();
    const roots = new Set<number>();
    const out: number[] = [];
    for (const id of [...base, ...add]) {
      const t = s.tags.find((x) => x.id === id);
      if (!t || out.includes(id)) continue;
      const r = root(s, t).id;
      if (roots.has(r)) continue;
      roots.add(r);
      out.push(id);
    }
    return out;
  }

  const service = {
    List: () => {
      const s = store();
      const build = (parentId: number): unknown[] =>
        s.tags
          .filter((t) => t.parentId === parentId)
          .sort(byName)
          .map((t) => {
            const children = build(t.id) as { totalUsage: number }[];
            const own = usage(t.id);
            return {
              id: t.id, parentId: t.parentId, rootId: root(s, t).id, name: t.name, path: path(s, t),
              colorSlot: root(s, t).colorSlot, ownColorSlot: t.colorSlot, hidden: t.hidden,
              usage: own, totalUsage: own + children.reduce((sum, c) => sum + c.totalUsage, 0), children,
            };
          });
      return ok(build(0));
    },

    CreateTag: (input: NewTagInput) => {
      const s = store();
      const name = clean(input.name, "tag_name_empty");
      let colorSlot = 0;
      if (input.parentId) {
        tag(s, input.parentId);
        if (input.colorSlot !== 0) fail("tag_color_on_child");
      } else if (input.colorSlot !== 0) {
        if (input.colorSlot < 1 || input.colorSlot > 8) fail("tag_invalid_color_slot", { color_slot: input.colorSlot });
        colorSlot = input.colorSlot;
      } else {
        colorSlot = nextColorSlot(s.tags.filter((t) => t.parentId === 0));
      }
      if (siblingTaken(s, input.parentId, name)) fail("tag_name_taken", { name });
      const created: MockTag = { id: s.seq++, parentId: input.parentId, name, colorSlot, hidden: false };
      s.tags.push(created);
      return ok(created.id);
    },

    RenameTag: (id: number, name: string) => {
      const s = store();
      const n = clean(name, "tag_name_empty");
      const t = tag(s, id);
      if (siblingTaken(s, t.parentId, n, id)) fail("tag_name_taken", { name: n });
      t.name = n;
      return ok(undefined);
    },

    MoveTag: (id: number, parentId: number) => {
      const s = store();
      const t = tag(s, id);
      const moved = subtree(s, id);
      if (parentId) {
        tag(s, parentId);
        if (moved.includes(parentId)) fail("tag_cycle", { tag_id: id, parent_id: parentId });
      }
      if (siblingTaken(s, parentId, t.name, id)) fail("tag_name_taken", { name: t.name });
      // Into another tree: a split must not end up with a moved tag and a tag of the new tree.
      const newRoot = parentId ? root(s, tag(s, parentId)).id : id;
      if (newRoot !== root(s, t).id) {
        const target = new Set(subtree(s, newRoot).filter((x) => !moved.includes(x)));
        const splits = allSplits().filter((sp) => sp.tagIds.some((x) => moved.includes(x)) && sp.tagIds.some((x) => target.has(x))).length;
        if (splits > 0 && parentId) fail("tag_move_conflicts", { tag_id: id, parent_id: parentId, splits });
      }
      const wasTop = t.parentId === 0;
      t.parentId = parentId;
      if (parentId) t.colorSlot = 0;
      else if (!wasTop) t.colorSlot = nextColorSlot(s.tags.filter((x) => x.parentId === 0 && x.id !== id));
      return ok(undefined);
    },

    SetTagColor: (id: number, slot: number) => {
      const s = store();
      const t = tag(s, id);
      if (t.parentId) fail("tag_color_on_child", { tag_id: id });
      if (slot === 0 || (slot >= 1 && slot <= 8)) t.colorSlot = slot;
      else fail("tag_invalid_color_slot", { color_slot: slot });
      return ok(undefined);
    },

    SetTagHidden: (id: number, hidden: boolean) => {
      tag(store(), id).hidden = hidden;
      return ok(undefined);
    },

    DeleteTag: (id: number, removeFromSplits: boolean) => {
      const s = store();
      tag(s, id);
      if (s.tags.some((t) => t.parentId === id)) fail("tag_has_children", { tag_id: id });
      const sets = filterSetsUsingTag(ledgerId(), id);
      if (sets > 0) fail("tag_in_filter_set", { tag_id: id, count: sets });
      const budgets = budgetsUsingTag(ledgerId(), id);
      if (budgets > 0) fail("tag_in_budget", { tag_id: id, count: budgets });
      const n = usage(id);
      if (n > 0) {
        if (!removeFromSplits) fail("tag_in_use", { tag_id: id, splits: n });
        for (const sp of allSplits()) sp.tagIds = sp.tagIds.filter((x) => x !== id);
      }
      s.tags = s.tags.filter((t) => t.id !== id);
      return ok(undefined);
    },
  };

  return { service, checkSet, refs, descendants, ref, mergeFirstWins, all: () => store().tags, rootOf: (id: number) => root(store(), tag(store(), id)).id };
}
