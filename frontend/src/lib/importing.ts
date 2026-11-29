import type {
  AccountView,
  ImportLineAmount,
  ImportLineDecision,
  ImportLinePayee,
  ImportLineTags,
  ImportPlanLine,
  ImportSource,
  TagNode,
} from "$bindings";
import { formatCount } from "./format";
import { counterpartDirection, isTransfer, mayTakeTransfer } from "./importTransfers";
import { m } from "./paraglide/messages";
import { cleanPayeeName, foldName, type PayeeSelection } from "./payees";
import { emptyForm, type RuleForm } from "./rules";
import { addToSelection, findTag, treeConflict } from "./tags";
import { parseLocale, type AppLocale } from "./locale";
import { getLocale } from "./paraglide/runtime";

export type LineStatus = "new" | "duplicate" | "possible_duplicate" | "transfer_pair";
export type LineAction = "create" | "skip" | "link";
export type StatusFilter = "all" | LineStatus;
export type AccountKind = "bank" | "credit_card";

/** The order accepted extensions are shown in; any other extension follows alphabetically. */
const EXTENSION_ORDER = ["ofx", "qfx", "csv", "pdf"];

/** Every extension the registered sources read, without repeats, in a stable display order. */
export function acceptedExtensions(sources: readonly Pick<ImportSource, "extensions">[]): string[] {
  const all = new Set<string>();
  for (const s of sources) for (const e of s.extensions ?? []) all.add(e.toLowerCase().replace(/^\./, ""));
  const rank = (e: string) => (EXTENSION_ORDER.includes(e) ? EXTENSION_ORDER.indexOf(e) : EXTENSION_ORDER.length);
  return [...all].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b));
}

/** The file name pattern of the picker dialog (`*.ofx;*.csv`), built from the sources. */
export function statementPattern(sources: readonly Pick<ImportSource, "extensions">[]): string {
  return acceptedExtensions(sources)
    .map((e) => `*.${e}`)
    .join(";");
}

const listFmt = {
  "pt-BR": new Intl.ListFormat("pt-BR", { style: "long", type: "conjunction" }),
  en: new Intl.ListFormat("en", { style: "long", type: "conjunction" }),
} satisfies Record<AppLocale, Intl.ListFormat>;

/** The accepted types as one phrase in the active locale: `OFX, QFX, CSV e PDF` / `OFX, QFX, CSV, and PDF`. */
export function extensionsLabel(extensions: readonly string[]): string {
  return listFmt[parseLocale(getLocale())].format(extensions.map((e) => e.toUpperCase()));
}

/** Wails sends a Go []byte as base64 text. */
export function bytesToBase64(bytes: Uint8Array): string {
  let binary = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  return btoa(binary);
}

export async function fileToBase64(file: Blob): Promise<string> {
  return bytesToBase64(new Uint8Array(await file.arrayBuffer()));
}

/** Whether an account takes statements of this kind: bank files go to bank or savings accounts, card files to cards. */
export function kindMatches(kind: string, account: Pick<AccountView, "type" | "subtype">): boolean {
  if (kind === "bank") return account.type === "asset" && (account.subtype === "bank" || account.subtype === "savings");
  if (kind === "credit_card") return account.type === "liability" && account.subtype === "credit_card";
  return false;
}

/**
 * The accounts a statement can go into: open, non-placeholder accounts of the user's (assets and
 * liabilities). `matching` have the right kind; `other` are listed apart and need a confirmation.
 */
export function targetAccounts(
  accounts: readonly AccountView[],
  kind: string,
): { matching: AccountView[]; other: AccountView[] } {
  const real = accounts.filter(
    (a) => !a.root && !a.placeholder && !a.closed && (a.type === "asset" || a.type === "liability"),
  );
  return { matching: real.filter((a) => kindMatches(kind, a)), other: real.filter((a) => !kindMatches(kind, a)) };
}

/** The line indexes in display order: newest date first, file order within a day. */
export function displayOrder(lines: readonly Pick<ImportPlanLine, "index" | "date">[]): number[] {
  return [...lines].sort((a, b) => b.date.localeCompare(a.date) || a.index - b.index).map((l) => l.index);
}

/** The action each line takes unless the user changes it (duplicates are skipped and locked). */
export function defaultActions(lines: readonly ImportPlanLine[]): Record<number, LineAction> {
  const out: Record<number, LineAction> = {};
  for (const l of lines) out[l.index] = l.status === "duplicate" ? "skip" : (l.defaultAction as LineAction);
  return out;
}

export const canInclude = (line: ImportPlanLine) => (line.allowedActions ?? []).includes("create");

/** Sets the lines to "create" (included) or "skip", leaving alone those that cannot take it. */
export function withIncluded(
  actions: Record<number, LineAction>,
  lines: readonly ImportPlanLine[],
  indexes: Iterable<number>,
  included: boolean,
): Record<number, LineAction> {
  const next = { ...actions };
  const byIndex = new Map(lines.map((l) => [l.index, l]));
  for (const i of indexes) {
    const line = byIndex.get(i);
    if (!line || !canInclude(line)) continue;
    // A linked line is included already: including it again must not turn it back into a new entry.
    if (included && next[i] === "link") continue;
    next[i] = included ? "create" : "skip";
  }
  return next;
}

export const isIncluded = (action: LineAction | undefined) => action === "create" || action === "link";

export function matchesFilter(line: Pick<ImportPlanLine, "status">, filter: StatusFilter): boolean {
  return filter === "all" || line.status === filter;
}

/** The decisions to send: only the lines whose action differs from the plan's default. */
export function decisionsFor(
  lines: readonly ImportPlanLine[],
  actions: Record<number, LineAction>,
): ImportLineDecision[] {
  const out: ImportLineDecision[] = [];
  for (const l of lines) {
    const action = actions[l.index];
    if (l.status === "duplicate" || !action || action === l.defaultAction) continue;
    out.push({ index: l.index, action });
  }
  return out;
}

export interface ReviewSummary {
  /** Transactions that will be created (transfers between the user's accounts included). */
  create: number;
  /** Of those, the transfers between the target account and another of the user's accounts. */
  transfer: number;
  /** Lines that turn an earlier transaction into a transfer. */
  link: number;
  /** Lines left out (duplicates included). */
  skip: number;
  /** Sum of the positive and of the negative amounts of the lines that will be created (negative as is). */
  inflow: number;
  outflow: number;
}

export function summarize(
  lines: readonly ImportPlanLine[],
  actions: Record<number, LineAction>,
  counterparts: Record<number, number> = {},
): ReviewSummary {
  const s: ReviewSummary = { create: 0, transfer: 0, link: 0, skip: 0, inflow: 0, outflow: 0 };
  for (const l of lines) {
    const action = l.status === "duplicate" ? "skip" : actions[l.index];
    if (action === "create") {
      s.create++;
      if (isTransfer(counterparts, l.index)) s.transfer++;
      if (l.amount > 0) s.inflow += l.amount;
      else s.outflow += l.amount;
    } else if (action === "link") s.link++;
    else s.skip++;
  }
  return s;
}

/** Sums the amounts of the selected line indexes. */
export function selectedTotal(lines: readonly ImportPlanLine[], selected: ReadonlySet<number>): number {
  return lines.reduce((sum, l) => (selected.has(l.index) ? sum + l.amount : sum), 0);
}

/** What the review holds for the payee of one line: the chosen payee (or a new name) and whether to remember it. */
export interface PayeeChoice {
  selection: PayeeSelection;
  remember: boolean;
}

type ProposedPayee = Pick<ImportPlanLine["payee"], "source" | "payeeId" | "name" | "aliasPattern">;

/**
 * The payee each line starts with: the one proposed from an alias or from a payee with the same
 * name, or a new payee (remembered by default, as the next import should know it). Lines with
 * nothing to propose start empty.
 */
export function initialPayeeChoices(
  lines: readonly Pick<ImportPlanLine, "index" | "payee">[],
): Record<number, PayeeChoice> {
  const out: Record<number, PayeeChoice> = {};
  for (const { index, payee } of lines) {
    if (payee.source === "rule" || payee.source === "alias" || payee.source === "existing")
      out[index] = { selection: { id: payee.payeeId, name: payee.name }, remember: false };
    else if (payee.source === "new") out[index] = { selection: { id: 0, name: payee.name }, remember: true };
    else out[index] = { selection: null, remember: false };
  }
  return out;
}

/**
 * Changes the payee of a line. "Remember" follows the kind of choice: on for a payee that does not
 * exist yet (it keeps the user's own toggle while the name is being typed), off for an existing
 * payee and when there is none.
 */
export function withPayee(
  choices: Record<number, PayeeChoice>,
  index: number,
  selection: PayeeSelection,
): Record<number, PayeeChoice> {
  const prev = choices[index];
  const isNew = selection !== null && selection.id === 0;
  const wasNew = prev?.selection != null && prev.selection.id === 0;
  return { ...choices, [index]: { selection, remember: isNew ? (wasNew ? prev.remember : true) : false } };
}

export function withRemember(
  choices: Record<number, PayeeChoice>,
  index: number,
  remember: boolean,
): Record<number, PayeeChoice> {
  const prev = choices[index];
  return prev ? { ...choices, [index]: { ...prev, remember } } : choices;
}

/**
 * Whether the "remember" choice is offered: there is a payee, the line has a name to remember, and
 * it is not the payee an alias already gives.
 */
export function offersRemember(proposed: ProposedPayee, choice: PayeeChoice | undefined): boolean {
  if (!choice?.selection || !proposed.aliasPattern) return false;
  return !(proposed.source === "alias" && choice.selection.id === proposed.payeeId);
}

/** How the proposal is shown next to the payee name. */
export type PayeeKind = "rule" | "alias" | "existing" | "new" | "changed";

export function payeeKind(proposed: ProposedPayee, choice: PayeeChoice | undefined): PayeeKind | null {
  const sel = choice?.selection;
  if (!sel) return null;
  if (sel.id === 0) return "new";
  if (sel.id === proposed.payeeId)
    return proposed.source === "rule" ? "rule" : proposed.source === "alias" ? "alias" : "existing";
  return "changed";
}

/** The payee decisions to send: only for lines that will be created, have a payee and are not a transfer between the user's accounts. */
export function payeesFor(
  lines: readonly Pick<ImportPlanLine, "index" | "payee">[],
  actions: Record<number, LineAction>,
  choices: Record<number, PayeeChoice>,
  counterparts: Record<number, number> = {},
): ImportLinePayee[] {
  const out: ImportLinePayee[] = [];
  for (const { index, payee } of lines) {
    const choice = choices[index];
    if (actions[index] !== "create" || !choice?.selection || isTransfer(counterparts, index)) continue;
    const remember = choice.remember && offersRemember(payee, choice);
    if (choice.selection.id > 0) out.push({ index, payeeId: choice.selection.id, payeeName: "", remember });
    else out.push({ index, payeeId: 0, payeeName: cleanPayeeName(choice.selection.name), remember });
  }
  return out;
}

type ProposedRules = Pick<ImportPlanLine["rules"], "tagIds" | "rules">;
type ProposedSuggestion = Pick<ImportPlanLine["suggestion"], "tagId" | "source" | "confidence" | "support" | "total">;

/** What the rules and the history propose for a line (the plan's, or SuggestLine's after a payee change). */
export interface Categorization {
  rules: ProposedRules;
  suggestion: ProposedSuggestion;
}

/**
 * The tag a high suggestion of the history pre-fills, or 0. A rule's tag is already among the
 * rules' tags (the core suggests the rules' first tag only when a rule gave one), and a low
 * suggestion is only offered.
 */
export function prefilledSuggestion(c: Partial<Categorization> | undefined): number {
  const s = c?.suggestion;
  return s && s.confidence === "high" && s.source !== "rule" ? s.tagId : 0;
}

/** The tags a line is proposed: the rules', plus the tag of a high suggestion of the history (only when no rule gave tags). */
export function proposedTags(c: Partial<Categorization> | undefined): number[] {
  const tags = [...(c?.rules?.tagIds ?? [])];
  const suggested = prefilledSuggestion(c);
  return suggested && !tags.includes(suggested) ? [suggested, ...tags] : tags;
}

/** The tags each line starts with: what the rules and a high suggestion propose, or none. */
export function initialTagChoices(
  lines: readonly (Pick<ImportPlanLine, "index"> & Partial<Categorization>)[],
): Record<number, number[]> {
  const out: Record<number, number[]> = {};
  for (const l of lines) out[l.index] = proposedTags(l);
  return out;
}

export const sameSet = (a: readonly number[], b: readonly number[]) =>
  a.length === b.length && a.every((x) => b.includes(x));

/**
 * Where the tags of a line come from, for the marks next to them: "rule" while they are exactly the
 * proposal and a rule gave some of them, "suggested" when only the history did, "changed" once the
 * user edited them, null when there are none.
 */
export function tagsKind(
  c: Partial<Categorization> | undefined,
  chosen: readonly number[] | undefined,
): "rule" | "suggested" | "changed" | null {
  const tags = chosen ?? [];
  const proposed = proposedTags(c);
  if (tags.length === 0) return proposed.length > 0 ? "changed" : null;
  if (!sameSet(tags, proposed)) return "changed";
  return (c?.rules?.tagIds ?? []).length > 0 ? "rule" : "suggested";
}

/** The names of the rules that proposed something for a line, in evaluation order. */
export function ruleNames(proposed: ProposedRules | undefined): string[] {
  return (proposed?.rules ?? []).map((r) => r.name);
}

/**
 * The low suggestion offered next to a line's tags, or 0: while the suggested tag still exists, is
 * not chosen yet and no chosen tag is in its tree (accepting never makes a second tag of a tree).
 */
export function offeredSuggestion(
  c: Partial<Categorization> | undefined,
  chosen: readonly number[] | undefined,
  tree: readonly TagNode[],
): number {
  const s = c?.suggestion;
  if (!s || s.confidence !== "low" || !findTag(tree, s.tagId)) return 0;
  const picked = chosen ?? [];
  return picked.includes(s.tagId) || treeConflict(tree, picked, s.tagId) ? 0 : s.tagId;
}

/** The tags after accepting a suggested tag: it joins the chosen ones (never two of a tree). */
export function withSuggested(
  chosen: readonly number[] | undefined,
  tagId: number,
  tree: readonly TagNode[],
): number[] {
  return addToSelection(tree, chosen ?? [], tagId);
}

/**
 * Whether an edit of a line's tags corrects what was proposed, which offers a rule: the line ends
 * up with a tag that it did not have before the edit and that was not proposed for it.
 */
export function correctsTags(
  c: Partial<Categorization> | undefined,
  before: readonly number[] | undefined,
  after: readonly number[],
): boolean {
  const proposed = proposedTags(c);
  return after.some((id) => !(before ?? []).includes(id) && !proposed.includes(id));
}

/** The text a rule made from a line matches: the cleaned name, or the raw description when there is none. */
export const ruleText = (line: Pick<ImportPlanLine, "cleanedName" | "description">) =>
  (line.cleanedName || line.description).trim().replace(/\s+/g, " ");

/** The key "do not ask again" remembers in one review: the same description, ignoring case and accents. */
export const offerKey = (line: Pick<ImportPlanLine, "cleanedName" | "description">) => foldName(ruleText(line));

/**
 * The rule editor prefilled from a corrected line: the text contains the cleaned name, the action
 * adds the chosen tags and, when the line has an existing payee, that payee.
 */
export function ruleFormFromLine(
  line: Pick<ImportPlanLine, "cleanedName" | "description">,
  tagIds: readonly number[],
  payee: PayeeSelection | null | undefined,
): RuleForm {
  const text = ruleText(line);
  return {
    ...emptyForm(),
    name: [...text].slice(0, 80).join(""),
    descriptionOp: "contains",
    description: [...text].slice(0, 200).join(""),
    tagIds: [...tagIds],
    setPayee: payee && payee.id > 0 ? { id: payee.id, name: payee.name } : null,
  };
}

/** The key "do not ask again" remembers for a transfer rule offer: the same description in the same direction. */
export const transferOfferKey = (line: Pick<ImportPlanLine, "amount" | "cleanedName" | "description">) =>
  `transfer:${counterpartDirection(line.amount)}:${offerKey(line)}`;

/**
 * Whether choosing the other account offers a rule: not when one already fills the line (a new rule
 * would come after it and never win), nor after the offer was turned down.
 */
export const offersTransferRule = (
  line: Pick<ImportPlanLine, "amount" | "cleanedName" | "description" | "transfer">,
  declined: ReadonlySet<string>,
) => line.transfer?.source !== "rule" && !declined.has(transferOfferKey(line));

/**
 * The rule editor prefilled after the user chose the other account of a line: its text, direction
 * and imported account as conditions, the chosen account as the action.
 */
export function transferRuleForm(
  line: Pick<ImportPlanLine, "amount" | "cleanedName" | "description">,
  targetId: number,
  counterpartId: number,
): RuleForm {
  return {
    ...ruleFormFromLine(line, [], null),
    direction: line.amount > 0 ? "in" : "out",
    accountId: targetId,
    action: "transfer",
    counterpartId,
  };
}

/** The tag decisions to send: only for lines that will be created, have tags and are not a transfer between the user's accounts. */
export function tagsFor(
  lines: readonly Pick<ImportPlanLine, "index">[],
  actions: Record<number, LineAction>,
  choices: Record<number, number[]>,
  counterparts: Record<number, number> = {},
): ImportLineTags[] {
  const out: ImportLineTags[] = [];
  for (const { index } of lines) {
    const tags = choices[index] ?? [];
    if (actions[index] === "create" && tags.length > 0 && !isTransfer(counterparts, index))
      out.push({ index, tagIds: [...tags] });
  }
  return out;
}

/** What SuggestLines answers for one line: the rules, the history and the payee a rule sets. */
export interface LineAnswer extends Categorization {
  index: number;
  payee: Pick<ImportPlanLine["payee"], "source" | "payeeId" | "name" | "ruleId" | "ruleName">;
  transfer: ImportPlanLine["transfer"];
}

/** The state of the review that decides which lines a new rule may reach. */
export interface ReviewState {
  lines: readonly ImportPlanLine[];
  actions: Record<number, LineAction>;
  counterparts: Record<number, number>;
  tagChoices: Record<number, number[]>;
  payeeChoices: Record<number, PayeeChoice>;
  /** What SuggestLine / SuggestLines answered since the plan, by line index (the plan's own proposal otherwise). */
  categories: Record<number, Categorization>;
  /** The lines the user said are no transfer: a rule never fills them in again. */
  declinedTransfers: ReadonlySet<number>;
}

const proposalOf = (state: ReviewState, line: ImportPlanLine): Categorization => state.categories[line.index] ?? line;

/** Whether the line is one the new rule may reach at all: it will be created, as an ordinary (non-transfer) entry. */
function reachable(state: ReviewState, line: ImportPlanLine, exceptIndex: number): boolean {
  return (
    line.index !== exceptIndex &&
    line.status !== "duplicate" &&
    state.actions[line.index] === "create" &&
    !isTransfer(state.counterparts, line.index)
  );
}

/** The tags are still exactly the automatic proposal (rules, or a high suggestion): the user has not edited them. */
const tagsAreAutomatic = (state: ReviewState, line: ImportPlanLine) =>
  sameSet(state.tagChoices[line.index] ?? [], proposedTags(proposalOf(state, line)));

/** The payee is still the one the plan proposed (or a rule gave): the user has not changed it. */
function payeeIsAutomatic(state: ReviewState, line: ImportPlanLine): boolean {
  const start = initialPayeeChoices([line])[line.index].selection;
  const now = state.payeeChoices[line.index]?.selection ?? null;
  return (start?.id ?? -1) === (now?.id ?? -1) && (start?.name ?? "") === (now?.name ?? "");
}

/**
 * The lines to send to SuggestLines after a rule was created from the review: those that will be
 * created as ordinary entries (not duplicates, left out, linked or transfers), are not the line the
 * rule came from, and still carry an automatic tag proposal or an automatic payee. A line the user
 * edited in both is left out, since nothing could change in it.
 */
export function linesToReevaluate(
  state: ReviewState,
  exceptIndex: number,
): { line: ImportPlanLine; payeeId: number }[] {
  const out: { line: ImportPlanLine; payeeId: number }[] = [];
  for (const line of state.lines) {
    if (!reachable(state, line, exceptIndex)) continue;
    if (!tagsAreAutomatic(state, line) && !payeeIsAutomatic(state, line)) continue;
    out.push({ line, payeeId: Math.max(0, state.payeeChoices[line.index]?.selection?.id ?? 0) });
  }
  return out;
}

export interface Reevaluation {
  categories: Record<number, Categorization>;
  tagChoices: Record<number, number[]>;
  payeeChoices: Record<number, PayeeChoice>;
  /** The payee proposal of the lines a rule gave a payee, to replace the plan's in the lines shown. */
  payees: Record<number, ImportPlanLine["payee"]>;
  counterparts: Record<number, number>;
  /** The transfer proposal of the lines that may take one, to replace the plan's in the lines shown. */
  transfers: Record<number, ImportPlanLine["transfer"]>;
  /** The lines whose tags, payee or other account changed. */
  updated: number[];
}

/**
 * Applies the answers of SuggestLines to the review without touching the user's work. The
 * eligibility is checked again against the state as it is now (the user may have kept editing while
 * the call was running). Per line: automatic tags become the new proposal (a rule replaces a
 * history suggestion or an older rule's tag, so there is still at most one tag per tree), tags the
 * user chose stay; an unchanged payee takes the payee a rule sets, a payee the user chose stays.
 */
export function applyReevaluation(
  state: ReviewState,
  answers: readonly LineAnswer[],
  exceptIndex: number,
): Reevaluation {
  const out: Reevaluation = {
    categories: { ...state.categories },
    tagChoices: { ...state.tagChoices },
    payeeChoices: { ...state.payeeChoices },
    payees: {},
    counterparts: { ...state.counterparts },
    transfers: {},
    updated: [],
  };
  const byIndex = new Map(state.lines.map((l) => [l.index, l]));
  for (const a of answers) {
    const line = byIndex.get(a.index);
    if (!line || !reachable(state, line, exceptIndex)) continue;
    let changed = false;
    const untouched = tagsAreAutomatic(state, line) && payeeIsAutomatic(state, line);
    if (tagsAreAutomatic(state, line)) {
      const before = state.tagChoices[line.index] ?? [];
      const next = proposedTags(a);
      const rulesChanged =
        (a.rules.rules ?? []).map((r) => r.id).join() !==
        (proposalOf(state, line).rules.rules ?? []).map((r) => r.id).join();
      if (!sameSet(before, next) || rulesChanged)
        out.categories[line.index] = { rules: a.rules, suggestion: a.suggestion };
      if (!sameSet(before, next)) {
        out.tagChoices[line.index] = next;
        changed = true;
      }
    }
    const rulePayee = a.payee;
    if (rulePayee.source === "rule" && rulePayee.payeeId > 0 && payeeIsAutomatic(state, line)) {
      const current = state.payeeChoices[line.index]?.selection;
      if (current?.id !== rulePayee.payeeId) {
        out.payeeChoices[line.index] = { selection: { id: rulePayee.payeeId, name: rulePayee.name }, remember: false };
        out.payees[line.index] = {
          ...line.payee,
          source: "rule",
          payeeId: rulePayee.payeeId,
          name: rulePayee.name,
          aliasId: 0,
          ruleId: rulePayee.ruleId,
          ruleName: rulePayee.ruleName,
        };
        changed = true;
      }
    }
    if (mayTakeTransfer(line)) {
      out.transfers[line.index] = a.transfer;
      if (a.transfer?.source === "rule" && untouched && !state.declinedTransfers.has(line.index)) {
        out.counterparts[line.index] = a.transfer.accountId;
        changed = true;
      }
    }
    if (changed) out.updated.push(line.index);
  }
  return out;
}

/** The lines shown, with the payee and transfer proposals a re-evaluation answered. */
export function withProposals(
  lines: readonly ImportPlanLine[],
  { payees, transfers }: Pick<Reevaluation, "payees" | "transfers">,
): ImportPlanLine[] {
  return lines.map((l) => ({
    ...l,
    payee: payees[l.index] ?? l.payee,
    transfer: l.index in transfers ? transfers[l.index] : l.transfer,
  }));
}

export type LineOutcome = "created" | "duplicate" | "skipped";

/** What the notice after an import says: the new entries, and apart the lines that became transfers. */
export function importedNotice(result: { created: number; linked: number }): { title: string; detail?: string } {
  const { created, linked } = result;
  const title =
    created === 1
      ? m.imp_done_one()
      : created === 0 && linked > 0
        ? m.imp_done_none()
        : m.imp_done({ count: formatCount(created) });
  if (linked === 0) return { title };
  return { title, detail: linked === 1 ? m.imp_done_detail_one() : m.imp_done_detail({ linked: formatCount(linked) }) };
}

/** The hash path of the history tab, or of one batch in it. */
export function historyPath(batchId = 0): string {
  return batchId > 0 ? `/importar?aba=historico&lote=${batchId}` : "/importar?aba=historico";
}

/** The batch id a history path opens (`lote`), or 0 for the list. */
export function batchIdFromPath(path: string): number {
  const value = new URLSearchParams(path.split("?")[1] ?? "").get("lote");
  return value !== null && /^[0-9]+$/.test(value) ? Number(value) : 0;
}

/** What a past line turned into, for its badge: a linked line is a transfer rather than a new entry. */
export function lineResult(line: { outcome: string; linked: boolean }): "created" | "linked" | "duplicate" | "skipped" {
  if (line.outcome === "created") return line.linked ? "linked" : "created";
  return line.outcome === "duplicate" ? "duplicate" : "skipped";
}

/** Existing badge variants only: created = accent, linked = info, duplicate and skipped = default. */
export function resultBadgeTone(result: ReturnType<typeof lineResult>): "accent" | "info" | undefined {
  if (result === "created") return "accent";
  if (result === "linked") return "info";
  return undefined;
}

/** The register a past line opens, or "" when it has nothing to open (the undo removed it, or it was left out). */
export function lineRegisterPath(
  batch: { id: number; accountId: number; undone: boolean },
  line: { outcome: string; linked: boolean; transactionId: number },
  registerPath: (accountId: number, link?: { batchId?: number }) => string,
): string {
  if (batch.undone || line.outcome !== "created" || !line.transactionId) return "";
  return line.linked ? registerPath(batch.accountId) : registerPath(batch.accountId, { batchId: batch.id });
}

/** Whether an undo preview lets the user go ahead, and whether the extra confirmation is required. */
export function undoState(
  p: { blocked: boolean; needsConfirmation: boolean },
  acknowledged: boolean,
): { allowed: boolean; confirm: boolean } {
  if (p.blocked) return { allowed: false, confirm: false };
  return { allowed: !p.needsConfirmation || acknowledged, confirm: p.needsConfirmation && acknowledged };
}

/**
 * Which forecast each line replaces: a line that seems to be one gets it by default only when the
 * match is sure (high confidence, no equal alternatives); anything else starts as "create new" (0),
 * which the user can change. Nothing merges unless it is sent.
 */
export function initialForecastChoices(
  lines: readonly {
    index: number;
    forecast?: { best: { transactionId: number }; alternatives?: unknown[] | null; confidence: string } | null;
  }[],
): Record<number, number> {
  const out: Record<number, number> = {};
  for (const l of lines) {
    const f = l.forecast;
    if (f && f.confidence === "high" && !(f.alternatives?.length ?? 0)) out[l.index] = f.best.transactionId;
  }
  return out;
}

/** The forecast decisions to send: only for lines that will be created, not turned into a transfer. */
export function forecastsFor(
  lines: readonly Pick<ImportPlanLine, "index">[],
  actions: Record<number, LineAction>,
  choices: Record<number, number>,
  counterparts: Record<number, number>,
): { index: number; transactionId: number }[] {
  const out: { index: number; transactionId: number }[] = [];
  for (const { index } of lines) {
    if (actions[index] === "create" && !isTransfer(counterparts, index) && choices[index]) {
      out.push({ index, transactionId: choices[index] });
    }
  }
  return out;
}

/** The plan a discount line joins by default: the only one proposed. With several the user chooses. */
export function initialDiscountChoices(
  lines: readonly { index: number; discount?: { plans: { planId: number }[] | null } | null }[],
): Record<number, number> {
  const out: Record<number, number> = {};
  for (const l of lines) {
    const plans = l.discount?.plans ?? [];
    if (plans.length === 1) out[l.index] = plans[0].planId;
  }
  return out;
}

/** The discount decisions to send: only lines that will be created, not turned into a transfer. */
export function discountsFor(
  lines: readonly Pick<ImportPlanLine, "index">[],
  actions: Record<number, LineAction>,
  choices: Record<number, number>,
  counterparts: Record<number, number>,
): { index: number; planId: number }[] {
  const out: { index: number; planId: number }[] = [];
  for (const { index } of lines) {
    if (actions[index] === "create" && !isTransfer(counterparts, index) && choices[index])
      out.push({ index, planId: choices[index] });
  }
  return out;
}

/** The lines that also start a plan from their marker: created, not a transfer, not replacing a forecast. */
export function newPlansFor(
  lines: readonly Pick<ImportPlanLine, "index">[],
  actions: Record<number, LineAction>,
  choices: Record<number, boolean>,
  forecasts: Record<number, number>,
  counterparts: Record<number, number>,
): number[] {
  return lines
    .filter(
      ({ index }) =>
        actions[index] === "create" && !isTransfer(counterparts, index) && !forecasts[index] && choices[index],
    )
    .map(({ index }) => index);
}

/** The importer's address, optionally with the account that is already chosen (`?conta=3`). */
export function importPath(accountId = 0): string {
  return accountId > 0 ? `/importar?conta=${accountId}` : "/importar";
}

/** The account the importer was opened for (0: none). Only meaningful on the "Importar" tab. */
export function importAccountFromPath(path: string): number {
  const value = new URLSearchParams(path.split("?")[1] ?? "").get("conta");
  return value !== null && /^[0-9]+$/.test(value) ? Number(value) : 0;
}

/** Absolute main-currency amounts (minor units) to prefill the review for foreign-currency lines. */
export function initialMainAmounts(
  lines: readonly Pick<ImportPlanLine, "index" | "mainAmount">[],
): Record<number, number | null> {
  const out: Record<number, number | null> = {};
  for (const l of lines) out[l.index] = l.mainAmount === null ? null : Math.abs(l.mainAmount);
  return out;
}

/** Signed main-currency amounts to send on Commit for included foreign-currency lines. */
export function mainAmountsFor(
  lines: readonly Pick<ImportPlanLine, "index" | "amount">[],
  actions: Record<number, LineAction>,
  values: Record<number, number | null>,
  isForeign: boolean,
): ImportLineAmount[] {
  if (!isForeign) return [];
  const out: ImportLineAmount[] = [];
  for (const l of lines) {
    if (actions[l.index] !== "create") continue;
    const raw = values[l.index];
    if (raw === null || raw === undefined || (l.amount !== 0 && raw <= 0)) continue;
    out.push({ index: l.index, amount: l.amount < 0 ? -Math.abs(raw) : Math.abs(raw) });
  }
  return out;
}

/** Number of created lines still missing a required main-currency or counterpart-currency amount. */
export function missingAmountCount(
  lines: readonly Pick<ImportPlanLine, "index" | "amount">[],
  actions: Record<number, LineAction>,
  mainValues: Record<number, number | null>,
  counterparts: Record<number, number>,
  cpValues: Record<number, number | null>,
  accounts: readonly Pick<AccountView, "id" | "currency">[],
  targetCurrency: string,
  mainCurrency: string,
): number {
  const isForeign = targetCurrency !== mainCurrency;
  const byId = new Map(accounts.map((a) => [a.id, a.currency]));
  let missing = 0;
  for (const l of lines) {
    if (actions[l.index] !== "create" || l.amount === 0) continue;
    const cpId = counterparts[l.index] ?? 0;
    const cpCur = cpId ? byId.get(cpId) : undefined;
    if (cpId && cpCur && cpCur !== targetCurrency) {
      if (isForeign && cpCur === mainCurrency) {
        if ((cpValues[l.index] ?? mainValues[l.index] ?? 0) <= 0) missing++;
      } else {
        if ((isForeign && (mainValues[l.index] ?? 0) <= 0) || (cpValues[l.index] ?? 0) <= 0) missing++;
      }
      continue;
    }
    if (isForeign && (mainValues[l.index] ?? 0) <= 0) missing++;
  }
  return missing;
}
