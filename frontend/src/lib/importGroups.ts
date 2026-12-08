import type { ImportPlanLine, TagNode } from "$bindings";
import { offerKey, ruleText, type LineAction, type PayeeChoice } from "./importing";
import type { PayeeSelection } from "./payees";
import { swapInSelection } from "./tags";

export type GroupKind = "payee" | "transfer" | "possible_duplicate" | "transfer_pair" | "loose";

export interface ImportGroup {
  key: string;
  kind: GroupKind;
  /** The payee or cleaned bank description of a "payee" group, empty otherwise. */
  name: string;
  /** The other account of a "transfer" group, 0 otherwise. */
  accountId: number;
  indices: number[];
}

export interface GroupingState {
  lines: readonly ImportPlanLine[];
  /** Line indices in the order the review lists them. */
  order: readonly number[];
  counterparts: Record<number, number>;
  payeeChoices: Record<number, PayeeChoice>;
}

const rank: Record<GroupKind, number> = {
  payee: 0,
  transfer: 1,
  possible_duplicate: 2,
  transfer_pair: 3,
  loose: 4,
};

function place(line: ImportPlanLine, state: GroupingState): Omit<ImportGroup, "indices"> {
  const group = (kind: GroupKind, key: string, name = "", accountId = 0) => ({ kind, key, name, accountId });
  if (line.status === "possible_duplicate" || line.status === "transfer_pair") return group(line.status, line.status);
  const accountId = state.counterparts[line.index] ?? 0;
  if (accountId > 0) return group("transfer", `transfer:${accountId}`, "", accountId);
  const payee = state.payeeChoices[line.index]?.selection?.name;
  const name = payee || ruleText(line);
  return group("payee", `payee:${offerKey({ cleanedName: name, description: name })}`, name);
}

/**
 * The groups of the review, biggest payees first; payees with a single line share the last group.
 * Lines already imported ask nothing and are left out.
 */
export function importGroups(state: GroupingState): ImportGroup[] {
  const byIndex = new Map(state.lines.map((l) => [l.index, l]));
  const found = new Map<string, ImportGroup>();
  for (const index of state.order) {
    const line = byIndex.get(index);
    if (!line || line.status === "duplicate") continue;
    const at = place(line, state);
    const group = found.get(at.key);
    if (group) group.indices.push(index);
    else found.set(at.key, { ...at, indices: [index] });
  }
  const groups = [...found.values()];
  const alone = groups.filter((g) => g.kind === "payee" && g.indices.length === 1).flatMap((g) => g.indices);
  const kept = groups.filter((g) => g.kind !== "payee" || g.indices.length > 1);
  if (alone.length > 0) {
    const position = new Map(state.order.map((index, i) => [index, i]));
    alone.sort((a, b) => position.get(a)! - position.get(b)!);
    kept.push({ key: "loose", kind: "loose", name: "", accountId: 0, indices: alone });
  }
  return kept.sort((a, b) => rank[a.kind] - rank[b.kind] || b.indices.length - a.indices.length);
}

/** What a line becomes if it is accepted now. */
export interface LineOutcome {
  action: LineAction;
  counterpartId: number;
  tagIds: readonly number[];
}

export type LineFlag = "different" | "empty";

/** What the user chose for a group; a field left out keeps each line's own. */
export interface GroupChoice {
  tagIds: readonly number[];
  payee?: PayeeSelection;
  /** The other account of a transfer, or 0 for an ordinary entry. */
  counterpartId?: number;
  skip: boolean;
}

export const noChoice: GroupChoice = { tagIds: [], skip: false };

export const hasChoice = (c: GroupChoice) =>
  c.skip || c.tagIds.length > 0 || c.payee !== undefined || c.counterpartId !== undefined;

/**
 * What a line becomes with the group's choice: a chosen tag replaces only the line's tag of the same
 * tree. Lines that are not being created only answer to "do not import".
 */
export function withChoice(outcome: LineOutcome, choice: GroupChoice, tree: readonly TagNode[]): LineOutcome {
  if (choice.skip) return { action: "skip", counterpartId: 0, tagIds: [] };
  if (outcome.action !== "create") return outcome;
  const counterpartId = choice.counterpartId ?? outcome.counterpartId;
  if (counterpartId > 0) return { action: "create", counterpartId, tagIds: [] };
  const tagIds = choice.tagIds.reduce<number[]>((ids, id) => swapInSelection(tree, ids, id), [...outcome.tagIds]);
  return { action: "create", counterpartId, tagIds };
}

/** The group's tags, the most frequent first, for the number keys. */
export function likelyTags(outcomes: Iterable<LineOutcome>, limit = 5): number[] {
  const counts = new Map<number, number>();
  for (const o of outcomes) for (const id of o.tagIds) counts.set(id, (counts.get(id) ?? 0) + 1);
  return [...counts]
    .sort((a, b) => b[1] - a[1])
    .slice(0, limit)
    .map(([id]) => id);
}

/** Equal for two lines that become the same thing. */
export const outcomeKey = (o: LineOutcome) =>
  `${o.action}|${o.counterpartId}|${[...o.tagIds].sort((a, b) => a - b).join(",")}`;

/**
 * Which lines to point out before accepting: those with nothing proposed and, in a payee or transfer
 * group (the others mix payees), those that differ from what most lines become.
 */
export function flagsFor(kind: GroupKind, outcomes: ReadonlyMap<number, LineOutcome>): Map<number, LineFlag> {
  const counts = new Map<string, number>();
  for (const o of outcomes.values()) counts.set(outcomeKey(o), (counts.get(outcomeKey(o)) ?? 0) + 1);
  const most = Math.max(0, ...counts.values());
  // With a tie there is no majority: the first of the tied outcomes stands for it.
  const common = [...counts].find(([, n]) => n === most)?.[0];
  const flags = new Map<number, LineFlag>();
  for (const [index, o] of outcomes) {
    if (o.action === "create" && o.counterpartId === 0 && o.tagIds.length === 0) flags.set(index, "empty");
    else if ((kind === "payee" || kind === "transfer") && outcomeKey(o) !== common) flags.set(index, "different");
  }
  return flags;
}
