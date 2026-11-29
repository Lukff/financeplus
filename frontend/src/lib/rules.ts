import type { Rule, RuleInput, TagNode } from "$bindings";
import { firstTreeClash } from "./tags";

export type DescriptionOp = "" | "contains" | "starts_with" | "equals";
export type Direction = "" | "in" | "out";

/** What the rule does with a line: give it tags and a payee, or make it a transfer. */
export type RuleAction = "classify" | "transfer";

/** The rule editor's state. Amounts are centavos or null (open); ids are 0 for none. */
export interface RuleForm {
  name: string;
  enabled: boolean;
  continue: boolean;
  descriptionOp: DescriptionOp;
  description: string;
  payee: { id: number; name: string } | null;
  amountMin: number | null;
  amountMax: number | null;
  direction: Direction;
  accountId: number;
  /** Which actions apply; the other ones are kept so switching back loses nothing. */
  action: RuleAction;
  /** The other account of a transfer rule, 0 while none is chosen. */
  counterpartId: number;
  /** The tags to add, in one field like everywhere else in the app (at most one per tree). */
  tagIds: number[];
  setPayee: { id: number; name: string } | null;
}

export function emptyForm(): RuleForm {
  return {
    name: "",
    enabled: true,
    continue: false,
    descriptionOp: "contains",
    description: "",
    payee: null,
    amountMin: null,
    amountMax: null,
    direction: "",
    accountId: 0,
    action: "classify",
    counterpartId: 0,
    tagIds: [],
    setPayee: null,
  };
}

export function formFromRule(r: Rule): RuleForm {
  const c = r.conditions;
  const a = r.actions;
  return {
    name: r.name,
    enabled: r.enabled,
    continue: r.continue,
    descriptionOp: (c.descriptionOp || "") as DescriptionOp,
    description: c.description,
    payee: c.payeeId ? { id: c.payeeId, name: r.payeeName } : null,
    amountMin: c.amountMin ?? null,
    amountMax: c.amountMax ?? null,
    direction: (c.direction || "") as Direction,
    accountId: c.accountId,
    action: a.counterpartId ? "transfer" : "classify",
    counterpartId: a.counterpartId,
    tagIds: [...(a.tagIds ?? [])],
    setPayee: a.payeeId ? { id: a.payeeId, name: r.setPayeeName } : null,
  };
}

/** The service input of a form. A description condition without text is no condition. */
export function inputFromForm(f: RuleForm): RuleInput {
  const text = f.description.trim();
  const transfer = f.action === "transfer";
  return {
    name: f.name,
    enabled: f.enabled,
    continue: f.continue && mayContinue(f),
    conditions: {
      descriptionOp: f.descriptionOp && text ? f.descriptionOp : "",
      description: f.descriptionOp && text ? text : "",
      payeeId: f.payee?.id ?? 0,
      amountMin: f.amountMin,
      amountMax: f.amountMax,
      direction: f.direction,
      accountId: f.accountId,
    },
    actions: {
      tagIds: transfer ? [] : [...f.tagIds],
      payeeId: !transfer && f.setPayee && f.setPayee.id > 0 ? f.setPayee.id : 0,
      counterpartId: transfer ? f.counterpartId : 0,
    },
  };
}

/** Whether the rule may let later rules add more ("continue"): it only adds tags and sets no payee. Same rule as the Go core. */
export function mayContinue(f: Pick<RuleForm, "action" | "tagIds" | "setPayee">): boolean {
  return f.action === "classify" && !f.setPayee && f.tagIds.length > 0;
}

/** Two tags of one tree among the rule's tags (the pickers block it; this guards a stale form). */
export function ruleTreeClash(f: Pick<RuleForm, "tagIds">, tree: readonly TagNode[]) {
  return firstTreeClash(tree, f.tagIds);
}

export function hasCondition(f: RuleForm): boolean {
  return (
    (!!f.descriptionOp && f.description.trim() !== "") ||
    !!f.payee ||
    f.amountMin !== null ||
    f.amountMax !== null ||
    f.direction !== "" ||
    f.accountId > 0
  );
}

/** Null when moving by `delta` is out of bounds. */
export function moveTarget(position: number, delta: -1 | 1, count: number): number | null {
  const next = position + delta;
  return next < 0 || next >= count ? null : next;
}

export function reorder<T>(list: readonly T[], from: number, to: number): T[] {
  const out = [...list];
  const [item] = out.splice(from, 1);
  out.splice(to, 0, item);
  return out;
}

export const isBroken = (r: Pick<Rule, "problems">) => (r.problems ?? []).length > 0;
