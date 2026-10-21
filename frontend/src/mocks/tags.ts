// A small in-memory port of the Go tag rules (internal/bookkeeping/tags.go), enough to run the
// Tags screen, the pickers and the register filters in a plain browser. One set of groups and
// tags per ledger, like the real thing. The account backend (./accounts.ts) owns the
// transactions; it hands this module the splits it needs to count usage and detach tags.

export interface MockGroup {
  id: number;
  name: string;
  kind: "category" | "custom";
  exclusive: boolean;
}

export interface MockTag {
  id: number;
  groupId: number;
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
  groupId: number;
  name: string;
  path: string;
  colorSlot: number;
}

interface NewTagInput {
  groupId: number;
  parentId: number;
  name: string;
  colorSlot: number;
}

interface Store {
  groups: MockGroup[];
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
      s = { groups: [{ id: 1, name: "Category", kind: "category", exclusive: true }], tags: [], seq: 2 };
      stores.set(id, s);
    }
    return s;
  }

  const group = (s: Store, id: number) => s.groups.find((g) => g.id === id) ?? fail("tag_group_not_found", { group_id: id });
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
    return { id: t.id, groupId: t.groupId, name: t.name, path: path(s, t), colorSlot: root(s, t).colorSlot };
  }

  const siblingTaken = (s: Store, groupId: number, parentId: number, name: string, exceptId = 0) =>
    s.tags.some((t) => t.id !== exceptId && t.groupId === groupId && t.parentId === parentId && same(t.name, name));

  const clean = (name: string, code: string) => name.trim() || fail(code);

  function autoColor(s: Store, g: MockGroup, exceptId = 0): number {
    if (g.kind !== "category") return 0;
    return nextColorSlot(s.tags.filter((t) => t.groupId === g.id && t.parentId === 0 && t.id !== exceptId));
  }

  /** Validates the tags of a simple entry like entryTagRows does and returns the ids to store. */
  function entryTagIds(kind: string, categoryTagId: number | null, otherTagIds: number[] | null): number[] {
    const category = categoryTagId ?? 0;
    const others = otherTagIds ?? [];
    if (!category && others.length === 0) return [];
    if (kind === "transfer") fail("entry_tags_not_allowed", { kind });
    const s = store();
    const ids: number[] = [];
    if (category) {
      const t = tag(s, category);
      if (group(s, t.groupId).kind !== "category") fail("tag_not_category", { tag_id: t.id });
      ids.push(t.id);
    }
    for (const id of others) {
      const t = tag(s, id);
      if (group(s, t.groupId).kind === "category") fail("tag_is_category", { tag_id: t.id });
      ids.push(id);
    }
    const seen = new Set<number>();
    const perGroup = new Map<number, number>();
    const out: number[] = [];
    for (const id of ids) {
      if (seen.has(id)) continue;
      seen.add(id);
      const g = group(s, tag(s, id).groupId);
      perGroup.set(g.id, (perGroup.get(g.id) ?? 0) + 1);
      if (g.exclusive && perGroup.get(g.id)! > 1) fail("tag_exclusive_violation", { group_id: g.id, tag_id: id });
      out.push(id);
    }
    return out.sort((a, b) => a - b);
  }

  /** Splits a set of tag ids into the Category ones and the others, as TagRefs ordered by path. */
  function describe(tagIds: number[]): { category: TagRef[]; others: TagRef[] } {
    const s = store();
    const category: TagRef[] = [];
    const others: TagRef[] = [];
    for (const id of tagIds) {
      (group(s, tag(s, id).groupId).kind === "category" ? category : others).push(ref(id));
    }
    others.sort((a, b) => a.path.localeCompare(b.path));
    return { category, others };
  }

  /** The tag and its descendants, for the register's tag filter. */
  const descendants = (id: number): number[] => subtree(store(), tag(store(), id).id);

  const service = {
    List: () => {
      const s = store();
      const build = (parentId: number, groupId: number): unknown[] =>
        s.tags
          .filter((t) => t.parentId === parentId && t.groupId === groupId)
          .sort(byName)
          .map((t) => {
            const children = build(t.id, groupId) as { totalUsage: number }[];
            const own = usage(t.id);
            return {
              id: t.id, groupId: t.groupId, parentId: t.parentId, name: t.name, path: path(s, t),
              colorSlot: root(s, t).colorSlot, ownColorSlot: t.colorSlot, hidden: t.hidden,
              usage: own, totalUsage: own + children.reduce((sum, c) => sum + c.totalUsage, 0), children,
            };
          });
      const sorted = [...s.groups].sort((a, b) => (a.kind === "category" ? -1 : b.kind === "category" ? 1 : a.id - b.id));
      return ok(sorted.map((g) => ({ id: g.id, name: g.name, kind: g.kind, exclusive: g.exclusive, tags: build(0, g.id) })));
    },

    CreateGroup: (name: string, exclusive: boolean) => {
      const s = store();
      const n = clean(name, "tag_group_name_empty");
      if (s.groups.some((g) => same(g.name, n))) fail("tag_group_name_taken", { name: n });
      const created: MockGroup = { id: s.seq++, name: n, kind: "custom", exclusive };
      s.groups.push(created);
      return ok(created.id);
    },

    RenameGroup: (id: number, name: string) => {
      const s = store();
      const n = clean(name, "tag_group_name_empty");
      const g = group(s, id);
      if (s.groups.some((x) => x.id !== id && same(x.name, n))) fail("tag_group_name_taken", { name: n });
      g.name = n;
      return ok(undefined);
    },

    SetGroupExclusive: (id: number, exclusive: boolean) => {
      const s = store();
      const g = group(s, id);
      if (g.kind === "category" && !exclusive) fail("tag_group_is_category", { group_id: id });
      if (g.exclusive === exclusive) return ok(undefined);
      if (exclusive) {
        const mine = new Set(s.tags.filter((t) => t.groupId === id).map((t) => t.id));
        const conflicts = allSplits().filter((sp) => sp.tagIds.filter((t) => mine.has(t)).length > 1).length;
        if (conflicts > 0) fail("tag_group_conflicts", { group_id: id, splits: conflicts });
      }
      g.exclusive = exclusive;
      return ok(undefined);
    },

    DeleteGroup: (id: number) => {
      const s = store();
      const g = group(s, id);
      if (g.kind === "category") fail("tag_group_is_category", { group_id: id });
      if (s.tags.some((t) => t.groupId === id)) fail("tag_group_not_empty", { group_id: id });
      s.groups = s.groups.filter((x) => x.id !== id);
      return ok(undefined);
    },

    CreateTag: (input: NewTagInput) => {
      const s = store();
      const name = clean(input.name, "tag_name_empty");
      const g = group(s, input.groupId);
      let colorSlot = 0;
      if (input.parentId) {
        const p = tag(s, input.parentId);
        if (p.groupId !== g.id) fail("tag_wrong_group", { tag_id: p.id, group_id: g.id });
        if (input.colorSlot !== 0) fail("tag_color_on_child");
      } else if (input.colorSlot !== 0) {
        if (input.colorSlot < 1 || input.colorSlot > 8) fail("tag_invalid_color_slot", { color_slot: input.colorSlot });
        colorSlot = input.colorSlot;
      } else {
        colorSlot = autoColor(s, g);
      }
      if (siblingTaken(s, g.id, input.parentId, name)) fail("tag_name_taken", { name });
      const created: MockTag = { id: s.seq++, groupId: g.id, parentId: input.parentId, name, colorSlot, hidden: false };
      s.tags.push(created);
      return ok(created.id);
    },

    RenameTag: (id: number, name: string) => {
      const s = store();
      const n = clean(name, "tag_name_empty");
      const t = tag(s, id);
      if (siblingTaken(s, t.groupId, t.parentId, n, id)) fail("tag_name_taken", { name: n });
      t.name = n;
      return ok(undefined);
    },

    MoveTag: (id: number, parentId: number) => {
      const s = store();
      const t = tag(s, id);
      if (parentId) {
        const p = tag(s, parentId);
        if (p.groupId !== t.groupId) fail("tag_wrong_group", { tag_id: p.id, group_id: t.groupId });
        if (subtree(s, id).includes(parentId)) fail("tag_cycle", { tag_id: id, parent_id: parentId });
      }
      if (siblingTaken(s, t.groupId, parentId, t.name, id)) fail("tag_name_taken", { name: t.name });
      const wasTop = t.parentId === 0;
      t.parentId = parentId;
      if (parentId) t.colorSlot = 0;
      else if (!wasTop) t.colorSlot = autoColor(s, group(s, t.groupId), id);
      return ok(undefined);
    },

    SetTagColor: (id: number, slot: number) => {
      const s = store();
      const t = tag(s, id);
      if (t.parentId) fail("tag_color_on_child", { tag_id: id });
      const g = group(s, t.groupId);
      if (slot === 0 && g.kind !== "category") t.colorSlot = 0;
      else if (slot >= 1 && slot <= 8) t.colorSlot = slot;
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
      const n = usage(id);
      if (n > 0) {
        if (!removeFromSplits) fail("tag_in_use", { tag_id: id, splits: n });
        for (const sp of allSplits()) sp.tagIds = sp.tagIds.filter((t) => t !== id);
      }
      s.tags = s.tags.filter((t) => t.id !== id);
      return ok(undefined);
    },
  };

  return {
    service,
    entryTagIds,
    describe,
    descendants,
    ref,
    isCategory: (id: number) => group(store(), tag(store(), id).groupId).kind === "category",
    /** The group facts the batch rules need; fails with tag_not_found like the core. */
    meta: (id: number) => {
      const t = tag(store(), id);
      const g = group(store(), t.groupId);
      return { groupId: g.id, exclusive: g.exclusive, category: g.kind === "category" };
    },
  };
}
