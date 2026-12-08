// Posted transactions only (forecasts excluded). Spending uses Expenses splits in natural sign
// (refunds reduce total); income flips Income signs. Tags match descendants; splits count once per
// figure; account filtering checks the real-account split (transfers excluded).

import type { MockAccount, MockSplit, MockTx } from "./accounts";
import type { MockTag } from "./tags";

interface ReportFilter {
  from: string;
  to: string;
  tagIds?: number[] | null;
  accountIds?: number[] | null;
  includeUntagged?: boolean;
}

interface Deps {
  accounts: () => MockAccount[];
  posted: () => MockTx[];
  tags: () => MockTag[];
  /** The machine's local date (YYYY-MM-DD); defaults to the real clock. Net worth is capped by it. */
  today?: () => string;
}

/** A rejected call as Wails delivers it: an Error whose `cause` is the {code, params} payload. */
function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

function validDate(s: string): boolean {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
  if (!match) return false;
  const [y, m, d] = [Number(match[1]), Number(match[2]), Number(match[3])];
  return y >= 1 && m >= 1 && m <= 12 && d >= 1 && d <= new Date(Date.UTC(y, m, 0)).getUTCDate();
}

const zeroRow = { tagId: 0, name: "", hidden: false, hasChildren: false, amount: 0, count: 0 };

export function createReportBackend(deps: Deps) {
  /** Kind check runs before filter validation. */
  function check(f: ReportFilter, kind: string) {
    if (kind !== "expense" && kind !== "income") fail("report_kind_unknown", { kind });
    if (!validDate(f.from) || !validDate(f.to) || f.from > f.to)
      fail("report_range_invalid", { from: f.from, to: f.to });
    const tags = deps.tags();
    for (const id of f.tagIds ?? [])
      if (!tags.some((t) => t.id === id)) fail("report_filter_unknown_tag", { tag_id: id });
    const accounts = deps.accounts();
    for (const id of f.accountIds ?? []) {
      const type = accounts.find((a) => a.id === id)?.type;
      if (type !== "asset" && type !== "liability") fail("report_filter_unknown_account", { account_id: id });
    }
  }

  /** The tag and all its descendants. */
  function subtree(id: number): Set<number> {
    const out = new Set([id]);
    // tags may come in any order: repeat until nothing new joins
    for (let grown = true; grown;) {
      grown = false;
      for (const t of deps.tags()) if (out.has(t.parentId) && !out.has(t.id)) (out.add(t.id), (grown = true));
    }
    return out;
  }

  const union = (ids: readonly number[]) => new Set(ids.flatMap((id) => [...subtree(id)]));

  function accountSubtree(ids: readonly number[]): Set<number> {
    const list = deps.accounts();
    const out = new Set(ids);
    for (let grown = true; grown;) {
      grown = false;
      for (const a of list) if (out.has(a.parentId) && !out.has(a.id)) (out.add(a.id), (grown = true));
    }
    return out;
  }

  /** The counted splits of the filter: one entry per split, with the transaction date. */
  function scoped(f: ReportFilter, kind: string): { date: string; split: MockSplit }[] {
    const type = kind === "income" ? "income" : "expense";
    const accounts = deps.accounts();
    const tagSet = (f.tagIds ?? []).length ? union(f.tagIds!) : null;
    const accountSet = (f.accountIds ?? []).length ? accountSubtree(f.accountIds!) : null;
    const out: { date: string; split: MockSplit }[] = [];
    for (const tx of deps.posted()) {
      if (tx.forecast || tx.date < f.from || tx.date > f.to) continue;
      if (accountSet && !tx.splits.some((s) => accountSet.has(s.accountId))) continue;
      for (const split of tx.splits) {
        if (accounts.find((a) => a.id === split.accountId)?.type !== type) continue;
        if (tagSet || f.includeUntagged) {
          const byTag = !!tagSet && split.tagIds.some((id) => tagSet.has(id));
          const byUntagged = !!f.includeUntagged && split.tagIds.length === 0;
          if (!byTag && !byUntagged) continue;
        }
        out.push({ date: tx.date, split });
      }
    }
    return out;
  }

  function sharedByRoots(splits: readonly { split: MockSplit }[], sign: number) {
    const tags = deps.tags();
    const rootOf = (id: number): number => {
      const parent = tags.find((t) => t.id === id)?.parentId;
      return parent ? rootOf(parent) : id;
    };
    const out = new Map<string, { tagA: number; tagB: number; amount: number }>();
    for (const { split } of splits) {
      const roots = split.tagIds.map(rootOf).sort((a, b) => a - b);
      roots.forEach((tagA, i) => {
        for (const tagB of roots.slice(i + 1)) {
          const row = out.get(`${tagA}:${tagB}`) ?? { tagA, tagB, amount: 0 };
          row.amount += sign * split.raw;
          out.set(`${tagA}:${tagB}`, row);
        }
      });
    }
    return [...out.values()].sort((a, b) => a.tagA - b.tagA || a.tagB - b.tagB);
  }

  const signOf = (kind: string) => (kind === "income" ? -1 : 1);

  function monthsBetween(from: string, to: string): string[] {
    const out: string[] = [];
    let y = Number(from.slice(0, 4));
    let m = Number(from.slice(5, 7));
    const endY = Number(to.slice(0, 4));
    const endM = Number(to.slice(5, 7));
    while (y < endY || (y === endY && m <= endM)) {
      out.push(`${String(y).padStart(4, "0")}-${String(m).padStart(2, "0")}`);
      if (++m > 12) ((m = 1), y++);
    }
    return out;
  }

  const service = {
    SpendingByMonth: (f: ReportFilter, kind: string) => {
      check(f, kind);
      const sign = signOf(kind);
      const byMonth = new Map<string, { amount: number; count: number }>();
      for (const { date, split } of scoped(f, kind)) {
        const row = byMonth.get(date.slice(0, 7)) ?? { amount: 0, count: 0 };
        row.amount += sign * split.raw;
        row.count++;
        byMonth.set(date.slice(0, 7), row);
      }
      const months = monthsBetween(f.from, f.to).map((month) => ({
        month,
        amount: byMonth.get(month)?.amount ?? 0,
        count: byMonth.get(month)?.count ?? 0,
      }));
      return ok({
        months,
        total: months.reduce((sum, r) => sum + r.amount, 0),
        count: months.reduce((sum, r) => sum + r.count, 0),
      });
    },

    SpendingByTag: (f: ReportFilter, kind: string, parentId: number) => {
      check(f, kind);
      const tags = deps.tags();
      if (parentId !== 0 && !tags.some((t) => t.id === parentId))
        fail("report_filter_unknown_tag", { tag_id: parentId });
      const sign = signOf(kind);
      const splits = scoped(f, kind);
      // The splits carrying exactly this tag (one entry per split and tag).
      const own = new Map<number, { amount: number; count: number }>();
      for (const { split } of splits) {
        for (const id of split.tagIds) {
          const row = own.get(id) ?? { amount: 0, count: 0 };
          row.amount += sign * split.raw;
          row.count++;
          own.set(id, row);
        }
      }
      const children = (id: number) => tags.filter((t) => t.parentId === id);
      const rolled = (id: number): { amount: number; count: number } => {
        const r = own.get(id) ?? { amount: 0, count: 0 };
        return children(id).reduce(
          (sum, c) => {
            const k = rolled(c.id);
            return { amount: sum.amount + k.amount, count: sum.count + k.count };
          },
          { ...r },
        );
      };
      const rows = children(parentId)
        .map((t) => ({ t, ...rolled(t.id) }))
        .filter((r) => r.count > 0)
        .map((r) => ({
          tagId: r.t.id,
          name: r.t.name,
          hidden: r.t.hidden,
          hasChildren: children(r.t.id).length > 0,
          amount: r.amount,
          count: r.count,
        }))
        .sort(
          (a, b) =>
            b.amount - a.amount || a.name.toLowerCase().localeCompare(b.name.toLowerCase()) || a.tagId - b.tagId,
        );

      if (parentId === 0) {
        const untagged = splits.filter((x) => x.split.tagIds.length === 0);
        return ok({
          parentId,
          rows,
          direct: zeroRow,
          untagged: {
            ...zeroRow,
            amount: untagged.reduce((s, x) => s + sign * x.split.raw, 0),
            count: untagged.length,
          },
          total: splits.reduce((s, x) => s + sign * x.split.raw, 0),
          count: splits.length,
          shared: sharedByRoots(splits, sign),
        });
      }
      const p = tags.find((t) => t.id === parentId)!;
      const total = rolled(parentId);
      const d = own.get(parentId) ?? { amount: 0, count: 0 };
      return ok({
        parentId,
        rows,
        direct: {
          tagId: p.id,
          name: p.name,
          hidden: p.hidden,
          hasChildren: children(p.id).length > 0,
          amount: d.amount,
          count: d.count,
        },
        untagged: zeroRow,
        total: total.amount,
        count: total.count,
        shared: [],
      });
    },

    // Net worth folds full history, caps current month at today, omits future months,
    // starts at first movement when `from` is empty, and ignores tags.
    NetWorth: (f: ReportFilter) => {
      const open = !f.from;
      check({ ...f, from: open ? f.to : f.from, tagIds: [] }, "expense");
      const now = new Date();
      const today =
        deps.today?.() ??
        `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
      const end = f.to < today ? f.to : today;
      if (!open && f.from > end) return ok({ points: [] });
      const accounts = deps.accounts();
      const accountSet = (f.accountIds ?? []).length ? accountSubtree(f.accountIds!) : null;
      const moved = new Map<string, { asset: number; liability: number }>(); // by month
      for (const tx of deps.posted()) {
        if (tx.forecast || tx.date > end) continue;
        for (const split of tx.splits) {
          const type = accounts.find((a) => a.id === split.accountId)?.type;
          if ((type !== "asset" && type !== "liability") || (accountSet && !accountSet.has(split.accountId))) continue;
          const row = moved.get(tx.date.slice(0, 7)) ?? { asset: 0, liability: 0 };
          row[type] += split.raw;
          moved.set(tx.date.slice(0, 7), row);
        }
      }
      const firstMonth = [...moved.keys()].sort()[0];
      let from = f.from;
      if (open) {
        if (!firstMonth) return ok({ points: [] });
        from = `${firstMonth}-01`;
      }
      let assets = 0;
      let raw = 0;
      const sorted = [...moved.keys()].sort();
      let next = 0;
      const points = monthsBetween(from, end).map((month) => {
        for (; next < sorted.length && sorted[next] <= month; next++) {
          assets += moved.get(sorted[next])!.asset;
          raw += moved.get(sorted[next])!.liability;
        }
        const last = new Date(Date.UTC(Number(month.slice(0, 4)), Number(month.slice(5, 7)), 0)).getUTCDate();
        const monthEnd = `${month}-${String(last).padStart(2, "0")}`;
        return { month, date: monthEnd < end ? monthEnd : end, assets, liabilities: -raw, net: assets + raw };
      });
      return ok({ points });
    },

    SpendingByTagMonthly: (f: ReportFilter, kind: string, parentId: number) => {
      check(f, kind);
      const tags = deps.tags();
      if (parentId !== 0 && !tags.some((t) => t.id === parentId))
        fail("report_filter_unknown_tag", { tag_id: parentId });
      const sign = signOf(kind);
      const months = monthsBetween(f.from, f.to);
      const pos = new Map(months.map((m, i) => [m, i]));
      const splits = scoped(f, kind);
      type Cell = { amounts: number[]; count: number };
      const fresh = (): Cell => ({ amounts: months.map(() => 0), count: 0 });
      // Per tag (0 = no tag), the splits carrying exactly that tag, month by month.
      const own = new Map<number, Cell>();
      const add = (id: number, i: number, amount: number) => {
        const c = own.get(id) ?? fresh();
        c.amounts[i] += amount;
        c.count++;
        own.set(id, c);
      };
      for (const { date, split } of splits) {
        const i = pos.get(date.slice(0, 7))!;
        const amount = sign * split.raw;
        if (split.tagIds.length === 0) add(0, i, amount);
        for (const id of split.tagIds) add(id, i, amount);
      }
      const children = (id: number) => tags.filter((t) => t.parentId === id);
      const rolled = (id: number): Cell => {
        const out = fresh();
        const r = own.get(id);
        if (r) (r.amounts.forEach((a, i) => (out.amounts[i] += a)), (out.count = r.count));
        for (const c of children(id)) {
          const k = rolled(c.id);
          k.amounts.forEach((a, i) => (out.amounts[i] += a));
          out.count += k.count;
        }
        return out;
      };
      const series = (id: number, c: Cell) => {
        const t = tags.find((x) => x.id === id);
        return {
          tagId: id,
          name: t?.name ?? "",
          hidden: t?.hidden ?? false,
          hasChildren: t ? children(id).length > 0 : false,
          amounts: c.amounts,
          total: c.amounts.reduce((s, a) => s + a, 0),
          count: c.count,
        };
      };
      const list = children(parentId)
        .map((t) => series(t.id, rolled(t.id)))
        .filter((s) => s.count > 0)
        .sort(
          (a, b) => b.total - a.total || a.name.toLowerCase().localeCompare(b.name.toLowerCase()) || a.tagId - b.tagId,
        );
      if (parentId === 0) {
        const totals = months.map(() => 0);
        for (const { date, split } of splits) totals[pos.get(date.slice(0, 7))!] += sign * split.raw;
        return ok({
          parentId,
          months,
          series: list,
          direct: series(0, fresh()),
          untagged: series(0, own.get(0) ?? fresh()),
          totals,
          total: totals.reduce((s, a) => s + a, 0),
          count: splits.length,
        });
      }
      const all = rolled(parentId);
      return ok({
        parentId,
        months,
        series: list,
        direct: series(parentId, own.get(parentId) ?? fresh()),
        untagged: series(0, fresh()),
        totals: all.amounts,
        total: all.amounts.reduce((s, a) => s + a, 0),
        count: all.count,
      });
    },

    // Compares 2-8 tags (with descendants), pairs, and distinct total; ignores filter tags.
    SpendingByTags: (f: ReportFilter, kind: string, tagIds: number[]) => {
      if (kind !== "expense" && kind !== "income") fail("report_kind_unknown", { kind });
      const ids = [...new Set(tagIds ?? [])];
      if (ids.length < 2 || ids.length > 8) fail("report_compare_tags_count", { min: 2, max: 8, count: ids.length });
      const base = { ...f, tagIds: [], includeUntagged: false };
      check(base, kind);
      const tags = deps.tags();
      for (const id of ids) if (!tags.some((t) => t.id === id)) fail("report_filter_unknown_tag", { tag_id: id });
      const sign = signOf(kind);
      const months = monthsBetween(f.from, f.to);
      const pos = new Map(months.map((m, i) => [m, i]));
      const subs = ids.map((id) => subtree(id));
      const series = ids.map((id) => {
        const t = tags.find((x) => x.id === id)!;
        return { tagId: id, name: t.name, hidden: t.hidden, amounts: months.map(() => 0), total: 0, count: 0 };
      });
      const pairs: { tagA: number; tagB: number; both: number; bothCount: number; nested: boolean }[] = [];
      const pairAt = new Map<string, (typeof pairs)[number]>();
      const ancestor = (anc: number, id: number) => {
        let t = tags.find((x) => x.id === id);
        for (let hops = 0; t && t.parentId && hops <= tags.length; hops++) {
          if (t.parentId === anc) return true;
          const up: number = t.parentId;
          t = tags.find((x) => x.id === up);
        }
        return false;
      };
      ids.forEach((a, i) =>
        ids.slice(i + 1).forEach((b) => {
          const pair = { tagA: a, tagB: b, both: 0, bothCount: 0, nested: ancestor(a, b) || ancestor(b, a) };
          pairs.push(pair);
          pairAt.set(`${a}-${b}`, pair);
        }),
      );
      let total = 0;
      let count = 0;
      for (const { date, split } of scoped(base, kind)) {
        const amount = sign * split.raw;
        const inside = subs.map((s) => split.tagIds.some((id) => s.has(id)));
        if (!inside.some(Boolean)) continue;
        total += amount;
        count++;
        inside.forEach((yes, i) => {
          if (!yes) return;
          const s = series[i];
          s.amounts[pos.get(date.slice(0, 7))!] += amount;
          s.total += amount;
          s.count++;
          for (let j = i + 1; j < ids.length; j++) {
            if (!inside[j]) continue;
            const pair = pairAt.get(`${ids[i]}-${ids[j]}`)!;
            pair.both += amount;
            pair.bothCount++;
          }
        });
      }
      return ok({ months, series, pairs, total, count });
    },

    TagOverlap: (f: ReportFilter, kind: string, tagA: number, tagB: number) => {
      check(f, kind);
      for (const id of [tagA, tagB])
        if (!deps.tags().some((t) => t.id === id)) fail("report_filter_unknown_tag", { tag_id: id });
      const sign = signOf(kind);
      const a = subtree(tagA);
      const b = subtree(tagB);
      const out = { tagA, tagB, a: 0, aCount: 0, b: 0, bCount: 0, both: 0, bothCount: 0 };
      for (const { split } of scoped(f, kind)) {
        const inA = split.tagIds.some((id) => a.has(id));
        const inB = split.tagIds.some((id) => b.has(id));
        const amount = sign * split.raw;
        if (inA) ((out.a += amount), out.aCount++);
        if (inB) ((out.b += amount), out.bCount++);
        if (inA && inB) ((out.both += amount), out.bothCount++);
      }
      return ok(out);
    },
  };

  return { service };
}
