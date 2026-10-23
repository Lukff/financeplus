// An in-memory port of ReviewService (services/review.go, M2-S9): the same list, filters, order,
// suggestion sources and write rules, enough to run the "A revisar" list in a plain browser.

import { cleanDescription } from "./payeeCleaning";
import type { Suggestion } from "./suggestions";

/** A rejected call as Wails delivers it: an Error whose `cause` is the {code, params} payload. */
function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

export interface ReviewTransaction {
  id: number;
  date: string;
  time: string;
  description: string;
  notes: string;
  payeeId: number;
  importBatchId?: number;
  forecast?: boolean;
  splits: { id: number; accountId: number; accountType: string; raw: number; tagIds: number[] }[];
}

/** What the list needs from the mock ledger (implemented next to the accounts store). */
export interface ReviewHost {
  transactions(): ReviewTransaction[];
  accountPath(id: number): string;
  payee(id: number): { id: number; name: string } | null;
  /** The tag as a chip needs it; undefined when the tag is gone. */
  tagRef(id: number): { id: number; rootId: number; name: string; path: string; colorSlot: number } | undefined;
  /** Validates a tag set (existing tags, one per tree) like the core; throws tag_not_found / tag_same_tree. */
  checkTags(tagIds: number[]): number[];
  /** The suggestion the import recorded for the transaction. */
  recorded(txId: number): Pick<Suggestion, "tagId" | "source" | "confidence"> | undefined;
  /** The rules and the history over the transaction as it is now. */
  suggest(line: { accountId: number; description: string; amount: number; payeeId: number }): Suggestion;
  /** Puts the tags on a split. */
  setSplitTags(txId: number, splitId: number, tagIds: number[]): void;
}

interface Query {
  accountId: number | null;
  importBatchId: number | null;
  dateFrom: string;
  dateTo: string;
  limit: number;
  offset: number;
}

interface Assignment {
  transactionId: number;
  tagIds: number[];
}

const isTaggable = (type: string) => type === "income" || type === "expense";
const isReal = (type: string) => type === "asset" || type === "liability";

export function createReviewBackend(host: ReviewHost) {
  /** Posted transactions with an Income/Expenses split that has no tags at all, newest first. */
  function pending(q: Pick<Query, "accountId" | "importBatchId" | "dateFrom" | "dateTo">) {
    return host
      .transactions()
      .filter((t) => !t.forecast)
      .map((t) => ({ t, open: t.splits.filter((s) => isTaggable(s.accountType) && s.tagIds.length === 0) }))
      .filter(({ t, open }) => {
        if (open.length === 0) return false;
        if (q.accountId && !t.splits.some((s) => s.accountId === q.accountId)) return false;
        if (q.importBatchId && t.importBatchId !== q.importBatchId) return false;
        if (q.dateFrom && t.date < q.dateFrom) return false;
        if (q.dateTo && t.date > q.dateTo) return false;
        return true;
      })
      .sort((a, b) => b.t.date.localeCompare(a.t.date) || b.t.time.localeCompare(a.t.time) || b.t.id - a.t.id);
  }

  function entry({ t, open }: ReturnType<typeof pending>[number]) {
    const real = [...new Set(t.splits.filter((s) => isReal(s.accountType)).map((s) => s.accountId))];
    const accountId = real.length === 1 ? real[0] : 0;
    const amount = -open.reduce((sum, s) => sum + s.raw, 0);
    // A recorded suggestion settles it (only a low one is offered); otherwise the history decides.
    const rec = host.recorded(t.id);
    let found: Suggestion | null = null;
    let recordedFlag = false;
    if (rec && rec.tagId > 0 && safeTag(rec.tagId)) {
      if (rec.confidence === "low") {
        found = { tagId: rec.tagId, source: rec.source, confidence: "low", ruleId: 0, ruleName: "", support: 0, total: 0 };
        recordedFlag = true;
      }
    } else {
      const s = host.suggest({ accountId, description: t.description, amount, payeeId: t.payeeId });
      if (s.tagId > 0 && safeTag(s.tagId)) found = s;
    }
    const tag = found ? host.tagRef(found.tagId) : undefined;
    return {
      transactionId: t.id,
      date: t.date,
      time: t.time,
      description: t.description,
      cleanedName: cleanDescription(t.description).name,
      notes: t.notes,
      payee: host.payee(t.payeeId),
      amount,
      accountId,
      accountName: accountId ? host.accountPath(accountId) : "",
      importBatchId: t.importBatchId ?? 0,
      suggestion:
        found && tag
          ? { tag, source: found.source, confidence: found.confidence, support: found.support, total: found.total, recorded: recordedFlag }
          : null,
    };
  }

  const safeTag = (id: number): boolean => host.tagRef(id) !== undefined;

  function setTags(assignments: Assignment[]): number {
    const byTx = new Map<number, number[]>();
    for (const a of assignments ?? []) byTx.set(a.transactionId, a.tagIds ?? []);
    if (byTx.size === 0) fail("batch_empty");
    const all = new Map(host.transactions().map((t) => [t.id, t]));
    const missing = [...byTx.keys()].filter((id) => !all.has(id));
    if (missing.length) fail("batch_not_found", { transaction_ids: missing.slice(0, 50), count: missing.length });
    const notPosted = [...byTx.keys()].filter((id) => all.get(id)!.forecast);
    if (notPosted.length) fail("batch_not_posted", { transaction_ids: notPosted.slice(0, 50), count: notPosted.length });
    for (const [id, tagIds] of byTx) {
      if (tagIds.length === 0) fail("review_no_tags", { transaction_id: id });
      byTx.set(id, host.checkTags(tagIds));
    }
    let changed = 0;
    for (const [id, tagIds] of byTx) {
      const t = all.get(id)!;
      let touched = false;
      for (const s of t.splits) {
        if (!isTaggable(s.accountType) || s.tagIds.length > 0) continue;
        host.setSplitTags(id, s.id, tagIds);
        touched = true;
      }
      if (touched) changed++;
    }
    return changed;
  }

  const ReviewService = {
    List: (q: Query) => {
      if (q.limit < 1 || q.limit > 500 || q.offset < 0) fail("invalid_register_page", { limit: q.limit, offset: q.offset });
      const all = pending(q);
      return ok({ entries: all.slice(q.offset, q.offset + q.limit).map(entry), total: all.length });
    },
    SelectAll: (q: Query) => ok(pending(q).map(({ t }) => t.id)),
    Count: () => ok(pending({ accountId: null, importBatchId: null, dateFrom: "", dateTo: "" }).length),
    SetTags: (ids: number[], tagIds: number[]) => ok(setTags((ids ?? []).map((transactionId) => ({ transactionId, tagIds })))),
    SetTagsEach: (assignments: Assignment[]) => ok(setTags(assignments)),
  };

  return { ReviewService };
}
