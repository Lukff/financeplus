import type {
  AccountView,
  ImportLineAmount,
  ImportLineCounterpart,
  ImportLineLink,
  ImportPlanLine,
  ImportTransferSide,
} from "$bindings";
import type { LineAction } from "./importing";
import { m } from "./paraglide/messages";

// The transfers of an import review: the other account chosen for a line, and linking the line to
// the side another account already has.

/**
 * The accounts a line can be a transfer with: the user's own accounts as the transfer form lists
 * them (open, visible, non-placeholder assets and liabilities), never the target account itself.
 */
export function counterpartAccounts(accounts: readonly AccountView[], targetId: number): AccountView[] {
  return accounts.filter(
    (a) =>
      !a.root &&
      !a.placeholder &&
      !a.closed &&
      !a.hidden &&
      (a.type === "asset" || a.type === "liability") &&
      a.id !== targetId,
  );
}

/**
 * The options of an "other account" picker: those accounts grouped by what the user has and owes,
 * after the "choose one" entry. `keepId` stays listed even when it would not be offered (a hidden
 * or closed account a rule already names), so the field shows what it holds.
 */
export function counterpartOptions(accounts: readonly AccountView[], targetId: number, keepId = 0) {
  const offered = counterpartAccounts(accounts, targetId);
  const kept = offered.some((a) => a.id === keepId) ? undefined : accounts.find((a) => a.id === keepId);
  return [
    { value: 0, label: m.imp_counterpart_choose() },
    ...(kept ? [...offered, kept] : offered).map((a) => ({
      value: a.id,
      label: a.name,
      group: a.type === "asset" ? m.accounts_have() : m.accounts_owe(),
    })),
  ];
}

/** Which way the money went: a positive line came from the other account ("Veio de"), any other went to it ("Foi para"). */
export const counterpartDirection = (amount: number): "from" | "to" => (amount > 0 ? "from" : "to");

export const isTransfer = (counterparts: Record<number, number>, index: number) => (counterparts[index] ?? 0) > 0;

/**
 * Sets the other account of a line (0 clears it). The line's payee and tags choices are left as
 * they were: they are hidden and not sent while the line is a transfer, and come back when it is not.
 */
export function withCounterpart(
  counterparts: Record<number, number>,
  index: number,
  accountId: number,
): Record<number, number> {
  const next = { ...counterparts };
  if (accountId > 0) next[index] = accountId;
  else delete next[index];
  return next;
}

/** Only a new line that matches no forecast takes a proposed transfer (the others have something to reconcile with). */
export const mayTakeTransfer = (line: Pick<ImportPlanLine, "status" | "forecast">) =>
  line.status === "new" && !line.forecast;

type ProposedLine = Pick<ImportPlanLine, "index" | "transfer">;

/** The other account each line starts with: the ones a rule sets; a history proposal is only offered. */
export function initialCounterparts(lines: readonly ProposedLine[]): Record<number, number> {
  const out: Record<number, number> = {};
  for (const l of lines) if (l.transfer?.source === "rule") out[l.index] = l.transfer.accountId;
  return out;
}

/** The rule to name next to the line's other account: while it is the one the rule filled in. */
export function filledByRule(line: ProposedLine, counterparts: Record<number, number>): string {
  const p = line.transfer;
  return p?.source === "rule" && counterparts[line.index] === p.accountId ? p.ruleName : "";
}

/** The account the history offers a line, 0 for none or once the line is a transfer. */
export function offeredAccount(line: ProposedLine, counterparts: Record<number, number>): number {
  return line.transfer?.source === "history" && !isTransfer(counterparts, line.index) ? line.transfer.accountId : 0;
}

/**
 * The counterpart-currency amounts to start with: a foreign-currency line going to a main-currency
 * account starts with the line's converted amount.
 */
export function prefilledCounterpartAmounts(
  counterparts: Record<number, number>,
  mainAmounts: Record<number, number | null>,
  values: Record<number, number | null>,
  accounts: readonly Pick<AccountView, "id" | "currency">[],
  targetCurrency: string,
  mainCurrency: string,
): Record<number, number | null> {
  if (targetCurrency === mainCurrency) return values;
  const out = { ...values };
  const main = new Set(accounts.filter((a) => a.currency === mainCurrency).map((a) => a.id));
  for (const [index, accountId] of Object.entries(counterparts)) {
    const i = Number(index);
    if (main.has(accountId) && out[i] == null && mainAmounts[i] != null) out[i] = mainAmounts[i];
  }
  return out;
}

/** The transfer decisions to send: only for lines that will be created. */
export function counterpartsFor(
  lines: readonly Pick<ImportPlanLine, "index">[],
  actions: Record<number, LineAction>,
  counterparts: Record<number, number>,
): ImportLineCounterpart[] {
  const out: ImportLineCounterpart[] = [];
  for (const { index } of lines) {
    if (actions[index] === "create" && isTransfer(counterparts, index))
      out.push({ index, accountId: counterparts[index] });
  }
  return out;
}

/** Signed counterpart-currency amounts to send on Commit for cross-currency transfers. */
export function counterpartAmountsFor(
  lines: readonly Pick<ImportPlanLine, "index" | "amount">[],
  actions: Record<number, LineAction>,
  counterparts: Record<number, number>,
  values: Record<number, number | null>,
  accounts: readonly Pick<AccountView, "id" | "currency">[],
  targetCurrency: string,
): ImportLineAmount[] {
  const byId = new Map(accounts.map((a) => [a.id, a.currency]));
  const out: ImportLineAmount[] = [];
  for (const l of lines) {
    if (actions[l.index] !== "create") continue;
    const cpId = counterparts[l.index] ?? 0;
    const cpCur = byId.get(cpId);
    if (!cpId || !cpCur || cpCur === targetCurrency) continue;
    const raw = values[l.index];
    if (raw === null || raw === undefined || (l.amount !== 0 && raw <= 0)) continue;
    out.push({ index: l.index, amount: l.amount < 0 ? Math.abs(raw) : -Math.abs(raw) });
  }
  return out;
}

/** The transaction each linked line turns into a transfer, to send with the commit. */
export function linksFor(
  lines: readonly Pick<ImportPlanLine, "index">[],
  actions: Record<number, LineAction>,
  choices: Record<number, number>,
): ImportLineLink[] {
  return lines
    .filter(({ index }) => actions[index] === "link" && choices[index])
    .map(({ index }) => ({ index, transactionId: choices[index] }));
}

/** How a line's transfer side is shown: a suggested pair, one offered for the chosen account, or linked. */
export type SideState = "suggested" | "offered" | "linked";

type SidedLine = Pick<ImportPlanLine, "index" | "status" | "matchTransactionId" | "transferSides">;

/**
 * The transfer side a line shows, or null: the linked one; else, once an account is chosen for the
 * line, that account's; else the match of a transfer pair. Nothing while the account is being picked.
 */
export function shownSide(
  line: SidedLine,
  action: LineAction | undefined,
  counterparts: Record<number, number>,
  links: Record<number, number>,
  picking: boolean,
): { state: SideState; side: ImportTransferSide } | null {
  const sides = line.transferSides ?? [];
  const of = (state: SideState, side: ImportTransferSide | undefined) => (side ? { state, side } : null);
  const match = (id: number) => sides.find((s) => s.transactionId === id);
  if (action === "link") return of("linked", match(links[line.index] ?? line.matchTransactionId));
  if (picking) return null;
  if (action === "create" && isTransfer(counterparts, line.index))
    return of(
      "offered",
      sides.find((s) => s.accountId === counterparts[line.index]),
    );
  return line.status === "transfer_pair" ? of("suggested", match(line.matchTransactionId)) : null;
}
