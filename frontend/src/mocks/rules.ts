import { foldName } from "../lib/payees";
import { cleanDescription } from "./payeeCleaning";

/** A rejected call as Wails delivers it: an Error whose `cause` is the {code, params} payload. */
function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

const MAX_NAME = 80;
const MAX_TEXT = 200;
const PREVIEW_SIZE = 10;
const APPLY_PREVIEW_SIZE = 200;

export interface RuleConditions {
  descriptionOp: string;
  description: string;
  payeeId: number;
  amountMin: number | null;
  amountMax: number | null;
  direction: string;
  accountId: number;
}

export interface RuleActions {
  tagIds: number[] | null;
  payeeId: number;
  /** The other account of a transfer rule (0 for none); it excludes tags and payee. */
  counterpartId: number;
}

interface RuleInput {
  name: string;
  enabled: boolean;
  continue: boolean;
  conditions: RuleConditions;
  actions: RuleActions;
}

interface StoredRule extends RuleInput {
  id: number;
}

export interface TagFact {
  /** The tree the tag belongs to (the tag itself when top-level). */
  rootId: number;
}

/** A transaction the rules can run on: one Income/Expenses split, which takes the tags. */
export interface RuleCandidate {
  txId: number;
  date: string;
  time: string;
  description: string;
  payeeId: number;
  /** From the real account's perspective. */
  amount: number;
  /** The real account when there is exactly one, else 0. */
  accountId: number;
  /** The Income/Expenses split's tags (mutable: apply writes them). */
  split: { tagIds: number[] };
}

export interface RuleHost {
  tag(id: number): TagFact | undefined;
  payeeName(id: number): string | undefined;
  accountType(id: number): string | undefined;
  /** Whether a transfer can go to the account: real, open and not a placeholder. */
  canTransfer(id: number): boolean;
  /** Newest first. */
  candidates(): RuleCandidate[];
  setPayee(txId: number, payeeId: number): void;
}

export interface RuleLine {
  description: string;
  texts: string[];
  payeeId: number;
  amount: number;
  accountId: number;
}

export interface RuleResult {
  tagIds: number[];
  tagRuleIds: number[];
  payeeId: number;
  payeeRuleId: number;
  ruleIds: number[];
  /** Set by a transfer rule that wins; the result then has no tags and no payee. */
  counterpartId: number;
  counterpartRuleId: number;
}

const emptyResult = (): RuleResult => ({
  tagIds: [],
  tagRuleIds: [],
  payeeId: 0,
  payeeRuleId: 0,
  ruleIds: [],
  counterpartId: 0,
  counterpartRuleId: 0,
});

const condEmpty = (c: RuleConditions) =>
  !c.descriptionOp && !c.payeeId && c.amountMin === null && c.amountMax === null && !c.direction && !c.accountId;

function matchesText(op: string, value: string, l: RuleLine): boolean {
  const want = foldName(value);
  if (!want) return false;
  return [l.description, ...l.texts].some((t) => {
    const got = foldName(t);
    if (!got) return false;
    if (op === "equals") return got === want;
    if (op === "starts_with") return got.startsWith(want);
    return got.includes(want);
  });
}

export function matches(c: RuleConditions, l: RuleLine): boolean {
  if (condEmpty(c)) return false;
  if (c.descriptionOp && !matchesText(c.descriptionOp, c.description, l)) return false;
  if (c.payeeId && c.payeeId !== l.payeeId) return false;
  const abs = Math.abs(l.amount);
  if (c.amountMin !== null && abs < c.amountMin) return false;
  if (c.amountMax !== null && abs > c.amountMax) return false;
  if (c.direction === "in" && l.amount <= 0) return false;
  if (c.direction === "out" && l.amount >= 0) return false;
  if (c.accountId && c.accountId !== l.accountId) return false;
  return true;
}

export const textsOf = (description: string) => {
  const name = cleanDescription(description).name;
  return name ? [name] : [];
};

export function createRuleBackend(ledgerId: () => string | null, host: RuleHost) {
  const stores = new Map<string, StoredRule[]>();
  let seq = 1;

  function store(): StoredRule[] {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    let s = stores.get(id);
    if (!s) stores.set(id, (s = []));
    return s;
  }

  const find = (id: number) => store().find((r) => r.id === id) ?? fail("rule_not_found", { rule_id: id });

  function problems(r: StoredRule): string[] {
    const out: string[] = [];
    const a = r.actions;
    const c = r.conditions;
    if ((a.tagIds ?? []).some((id) => !host.tag(id))) out.push("tag_missing");
    if (c.payeeId && host.payeeName(c.payeeId) === undefined) out.push("payee_missing");
    if (a.payeeId && host.payeeName(a.payeeId) === undefined) out.push("set_payee_missing");
    if (c.accountId && !host.accountType(c.accountId)) out.push("account_missing");
    if (a.counterpartId && !host.canTransfer(a.counterpartId)) out.push("counterpart_unavailable");
    return out;
  }

  function mayContinue(a: RuleActions): boolean {
    if (a.payeeId || a.counterpartId || (a.tagIds ?? []).length === 0) return false;
    return (a.tagIds ?? []).every((id) => !!host.tag(id));
  }

  function check(input: RuleInput): RuleInput {
    const name = input.name.trim().replace(/\s+/g, " ");
    if (!name) fail("rule_name_empty");
    if ([...name].length > MAX_NAME) fail("rule_name_too_long", { max: MAX_NAME });
    const c = { ...input.conditions };
    if (c.descriptionOp) {
      if (!["contains", "starts_with", "equals"].includes(c.descriptionOp))
        fail("rule_description_op_invalid", { op: c.descriptionOp });
      c.description = c.description.trim().replace(/\s+/g, " ");
      if (!c.description) fail("rule_description_empty");
      if ([...c.description].length > MAX_TEXT) fail("rule_description_too_long", { max: MAX_TEXT });
    } else c.description = "";
    const bad = (v: number | null) => v !== null && v < 0;
    if (
      bad(c.amountMin) ||
      bad(c.amountMax) ||
      (c.amountMin !== null && c.amountMax !== null && c.amountMin > c.amountMax)
    ) {
      fail("rule_amount_range_invalid", { min: c.amountMin, max: c.amountMax });
    }
    if (c.direction && c.direction !== "in" && c.direction !== "out")
      fail("rule_direction_invalid", { direction: c.direction });
    if (condEmpty(c)) fail("rule_no_conditions");
    const a = { ...input.actions, tagIds: [...new Set(input.actions.tagIds ?? [])] };
    if (a.tagIds.length === 0 && !a.payeeId && !a.counterpartId) fail("rule_no_actions");
    if (a.counterpartId) {
      if (a.tagIds.length > 0 || a.payeeId) fail("rule_counterpart_with_payee_or_tags");
      if (a.counterpartId === c.accountId) fail("rule_counterpart_same_account", { account_id: a.counterpartId });
    }
    if (c.accountId) {
      const type = host.accountType(c.accountId);
      if (type !== "asset" && type !== "liability") fail("rule_account_invalid", { account_id: c.accountId });
    }
    for (const p of [c.payeeId, a.payeeId])
      if (p && host.payeeName(p) === undefined) fail("rule_payee_invalid", { payee_id: p });
    if (a.counterpartId && !host.canTransfer(a.counterpartId))
      fail("rule_counterpart_invalid", { account_id: a.counterpartId });
    const byRoot = new Map<number, number>();
    for (const id of a.tagIds) {
      const f = host.tag(id);
      if (!f) fail("rule_tag_invalid", { tag_id: id });
      const other = byRoot.get(f.rootId);
      if (other !== undefined) fail("rule_tag_same_tree", { tag_id: id, other_tag_id: other, root_tag_id: f.rootId });
      byRoot.set(f.rootId, id);
    }
    if (input.continue && !mayContinue(a)) fail("rule_continue_not_allowed");
    return { name, enabled: input.enabled, continue: input.continue, conditions: c, actions: a };
  }

  const dto = (r: StoredRule, position: number) => ({
    id: r.id,
    position,
    name: r.name,
    enabled: r.enabled,
    continue: r.continue,
    conditions: { ...r.conditions },
    actions: { ...r.actions, tagIds: [...(r.actions.tagIds ?? [])] },
    payeeName: host.payeeName(r.conditions.payeeId) ?? "",
    setPayeeName: host.payeeName(r.actions.payeeId) ?? "",
    problems: problems(r),
  });

  /** The same evaluation as categorize.Evaluate: the earlier tag of a tree wins. */
  function run(rules: StoredRule[], l: RuleLine): RuleResult {
    const res = emptyResult();
    const treeTaken = new Set<number>();
    for (const r of rules) {
      if (!r.enabled || problems(r).length > 0 || !matches(r.conditions, l)) continue;
      const a = r.actions;
      if (a.counterpartId) {
        if (a.counterpartId === l.accountId) continue;
        return { ...emptyResult(), counterpartId: a.counterpartId, counterpartRuleId: r.id, ruleIds: [r.id] };
      }
      res.ruleIds.push(r.id);
      for (const id of a.tagIds ?? []) {
        const f = host.tag(id)!;
        if (treeTaken.has(f.rootId)) continue;
        treeTaken.add(f.rootId);
        res.tagIds.push(id);
        res.tagRuleIds.push(r.id);
      }
      if (a.payeeId && !res.payeeId) [res.payeeId, res.payeeRuleId] = [a.payeeId, r.id];
      if (!r.continue) break;
    }
    return res;
  }

  /** Tags and payee only (bookkeeping.RuleBook.Evaluate): transfer rules are left out. */
  const evaluate = (l: RuleLine) =>
    run(
      store().filter((r) => !r.actions.counterpartId),
      l,
    );
  /** Every rule (RuleBook.Match): carries the other account when a transfer rule wins. */
  const match = (l: RuleLine) => run(store(), l);

  const candidateLine = (c: RuleCandidate): RuleLine => ({
    description: c.description,
    texts: textsOf(c.description),
    payeeId: c.payeeId,
    amount: c.amount,
    accountId: c.accountId,
  });

  function planApply(ids: number[] | null) {
    const wanted = ids ? new Set(ids) : null;
    const untagged = host.candidates().filter((c) => (!wanted || wanted.has(c.txId)) && c.split.tagIds.length === 0);
    const out: { c: RuleCandidate; tagIds: number[]; payeeId: number; ruleIds: number[] }[] = [];
    for (const c of untagged) {
      const res = evaluate(candidateLine(c));
      const app = { c, tagIds: res.tagIds, payeeId: res.payeeId && !c.payeeId ? res.payeeId : 0, ruleIds: res.ruleIds };
      if (app.tagIds.length || app.payeeId) out.push(app);
    }
    return { apps: out, looked: untagged.length };
  }

  const ruleName = (id: number) => store().find((r) => r.id === id)?.name ?? "";

  const RuleService = {
    List: () => ok(store().map(dto)),
    Create: (input: RuleInput) => {
      const clean = check(input);
      const r = { id: seq++, ...clean };
      store().push(r);
      return ok(dto(r, store().length - 1));
    },
    Update: (id: number, input: RuleInput) => {
      const r = find(id);
      Object.assign(r, check(input));
      return ok(dto(r, store().indexOf(r)));
    },
    Duplicate: (id: number, name: string) => {
      const r = find(id);
      const clean = name.trim().replace(/\s+/g, " ");
      if (!clean) fail("rule_name_empty");
      if ([...clean].length > MAX_NAME) fail("rule_name_too_long", { max: MAX_NAME });
      const copy: StoredRule = structuredClone({ ...r, id: seq++, name: clean });
      const list = store();
      list.splice(list.indexOf(r) + 1, 0, copy);
      return ok(dto(copy, list.indexOf(copy)));
    },
    Delete: (id: number) => {
      const r = find(id);
      const list = store();
      list.splice(list.indexOf(r), 1);
      return ok(undefined);
    },
    SetEnabled: (id: number, enabled: boolean) => {
      find(id).enabled = enabled;
      return ok(undefined);
    },
    Move: (id: number, position: number) => {
      const r = find(id);
      const list = store();
      if (position < 0 || position >= list.length) fail("rule_move_invalid", { position, count: list.length });
      list.splice(list.indexOf(r), 1);
      list.splice(position, 0, r);
      return ok(undefined);
    },
    Preview: (c: RuleConditions) => {
      if (condEmpty(c)) return ok({ count: 0, recent: [] });
      const hits = host.candidates().filter((x) => matches(c, candidateLine(x)));
      return ok({
        count: hits.length,
        recent: hits.slice(0, PREVIEW_SIZE).map((x) => ({
          transactionId: x.txId,
          date: x.date,
          description: x.description,
          amount: x.amount,
          accountId: x.accountId,
        })),
      });
    },
    PreviewApply: () => {
      const { apps, looked } = planApply(null);
      return ok({
        total: apps.length,
        untagged: looked,
        transactionIds: apps.map((a) => a.c.txId),
        items: apps.slice(0, APPLY_PREVIEW_SIZE).map((a) => ({
          transactionId: a.c.txId,
          date: a.c.date,
          description: a.c.description,
          amount: a.c.amount,
          accountId: a.c.accountId,
          tagIds: a.tagIds,
          payeeId: a.payeeId,
          payeeName: host.payeeName(a.payeeId) ?? "",
          ruleNames: a.ruleIds.map(ruleName),
        })),
      });
    },
    ApplyToUntagged: (ids: number[] | null) => {
      const list = [...new Set(ids ?? [])];
      if (list.length === 0) fail("batch_empty");
      const { apps } = planApply(list);
      for (const a of apps) {
        a.c.split.tagIds = [...a.tagIds];
        if (a.payeeId) host.setPayee(a.c.txId, a.payeeId);
      }
      return ok(apps.length);
    },
  };

  return { RuleService, evaluate, match, ruleName };
}
