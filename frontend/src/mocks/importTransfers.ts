// The mock side of importers' transfer pairs, links and proposals (internal/importers/pipeline.go
// and transfer_proposals.go).

import { foldName } from "../lib/payees";
import { cleanDescription } from "./payeeCleaning";

export const POSSIBLE_DUPLICATE_DAYS = 3;

export function daysBetween(a: string, b: string): number {
  return Math.abs(Math.round((Date.parse(`${a}T00:00:00Z`) - Date.parse(`${b}T00:00:00Z`)) / 86_400_000));
}

export interface TransferSide {
  transactionId: number;
  accountId: number;
  date: string;
  description: string;
}

/** What the matching reads and writes of a planned line. */
interface Line {
  index: number;
  date: string;
  amount: number;
  description: string;
  externalId: string;
  status: string;
  matchTransactionId: number;
  matchAccountId: number;
  transferSides: TransferSide[];
}

/** A line imported into another account that still points to a transaction. */
interface OtherLine {
  accountId: number;
  date: string;
  amount: number;
  description: string;
  externalId: string;
  transactionId: number;
}

interface Match {
  line: number;
  days: number;
  /** Position among the imported lines: lower is older. */
  age: number;
  other: OtherLine;
}

interface Host {
  /** The real account on the other side when the transaction can become a transfer to `accountId`, else 0. */
  transferSide(txId: number, accountId: number, amount: number): number;
  transaction(txId: number): { date: string; description: string } | undefined;
}

/** Whether a description can be one side of a transfer between the user's own accounts. */
function readsAsMovement(description: string, amount: number): boolean {
  const kind = cleanDescription(description).kind;
  return kind === "internal" || (kind === "pix_out" && amount < 0) || (kind === "pix_in" && amount > 0);
}

/** Assigns the transactions of other accounts to the lines; `elsewhere` is ordered oldest first. */
export function transferMatcher(out: Line[], elsewhere: OtherLine[], accountId: number, host: Host) {
  const claimed = new Set<number>();
  const matchesOf = (l: Line, fits: (c: OtherLine) => boolean): Match[] =>
    elsewhere.flatMap((other, age) =>
      other.amount === -l.amount && fits(other)
        ? [{ line: l.index, days: daysBetween(l.date, other.date), age, other }]
        : [],
    );
  // The closest date wins, then the oldest imported line, then file order.
  const rank = (matches: Match[]) => matches.sort((a, b) => a.days - b.days || a.age - b.age || a.line - b.line);
  const sideOf = (m: Match): TransferSide | null => {
    const id = m.other.transactionId;
    if (claimed.has(id) || host.transferSide(id, accountId, out[m.line].amount) !== m.other.accountId) return null;
    const t = host.transaction(id)!;
    return { transactionId: id, accountId: m.other.accountId, date: t.date, description: t.description };
  };
  const pair = (matches: Match[]) => {
    for (const m of rank(matches)) {
      const l = out[m.line];
      const side = l.status === "new" ? sideOf(m) : null;
      if (!side) continue;
      claimed.add(side.transactionId);
      [l.status, l.matchTransactionId, l.matchAccountId] = ["transfer_pair", side.transactionId, side.accountId];
      l.transferSides = [side];
    }
  };
  return {
    /** Transactions already assigned to a line (possible duplicates included, added by the caller). */
    claimed,
    pairBySharedId: () =>
      pair(
        out.flatMap((l) =>
          l.status === "new" && l.externalId && l.amount !== 0
            ? matchesOf(l, (c) => c.externalId === l.externalId)
            : [],
        ),
      ),
    /**
     * Within three days: the pairs by date (both descriptions read as a movement), then what the
     * user may pick by account, whatever the descriptions.
     */
    pairByDateAndOffer() {
      const nearby = out.flatMap((l) =>
        l.status !== "duplicate" && l.amount !== 0
          ? matchesOf(l, (c) => daysBetween(c.date, l.date) <= POSSIBLE_DUPLICATE_DAYS)
          : [],
      );
      pair(
        nearby.filter(
          (m) =>
            readsAsMovement(out[m.line].description, out[m.line].amount) &&
            readsAsMovement(m.other.description, m.other.amount),
        ),
      );
      for (const m of rank(nearby)) {
        const l = out[m.line];
        if (l.transferSides.some((s) => s.accountId === m.other.accountId)) continue;
        const side = sideOf(m);
        if (!side) continue;
        claimed.add(side.transactionId);
        l.transferSides.push(side);
      }
    },
  };
}

export interface TransferProposal {
  accountId: number;
  source: "rule" | "history";
  ruleId: number;
  ruleName: string;
}

/** A line imported into the account with outcome "created" by a batch not undone. */
interface CreatedLine {
  batchId: number;
  lineNo: number;
  date: string;
  amount: number;
  description: string;
  transactionId: number;
}

interface ProposalHost {
  /** What the rules give a line, transfer rules included. */
  rules: {
    match(line: { description: string; texts: string[]; payeeId: number; amount: number; accountId: number }): {
      counterpartId: number;
      counterpartRuleId: number;
      ruleIds: number[];
    };
    ruleName(id: number): string;
  };
  account(id: number): { type: string; placeholder: boolean; closed: boolean; hidden: boolean } | undefined;
  transaction(txId: number): { splits: { accountId: number; accountType: string }[] } | undefined;
}

const isReal = (type: string | undefined) => type === "asset" || type === "liability";

/** The other account proposed for a line: a rule's, else how its description was last imported here. */
export function storedTransferProposer(created: CreatedLine[], accountId: number, host: ProposalHost) {
  const key = (description: string, amount: number) => `${amount > 0}|${foldName(description)}`;
  // The other account of each description's last import, 0 when it was no transfer then.
  const last = new Map<string, number>();
  for (const l of [...created].sort(
    (a, b) => a.batchId - b.batchId || a.date.localeCompare(b.date) || a.lineNo - b.lineNo,
  )) {
    const splits = host.transaction(l.transactionId)?.splits;
    if (!splits) continue;
    const mine = splits.findIndex((x) => x.accountId === accountId);
    const other = splits.length === 2 && mine >= 0 ? splits[1 - mine] : undefined;
    last.set(key(l.description, l.amount), other && isReal(other.accountType) ? other.accountId : 0);
  }
  // A hidden account is not listed by the review's picker, so it is not offered either.
  const offers = (id: number) => {
    const a = host.account(id);
    return !!a && isReal(a.type) && !a.placeholder && !a.closed && !a.hidden;
  };
  return (description: string, amount: number, payeeId: number): TransferProposal | null => {
    if (amount === 0) return null;
    const cleaned = cleanDescription(description).name;
    const texts = cleaned ? [cleaned] : [];
    const res = host.rules.match({ description, texts, payeeId, amount, accountId });
    if (res.counterpartId) {
      const ruleId = res.counterpartRuleId;
      return { accountId: res.counterpartId, source: "rule", ruleId, ruleName: host.rules.ruleName(ruleId) };
    }
    if (res.ruleIds.length > 0) return null;
    const other = last.get(key(description, amount)) ?? 0;
    if (!other || other === accountId || !offers(other)) return null;
    return { accountId: other, source: "history", ruleId: 0, ruleName: "" };
  };
}

/** The transaction each linked line turns into a transfer, refusing what the line does not offer. */
export function chosenLinks(
  planned: Line[],
  actions: string[],
  choices: Map<number, number>,
  fail: (code: string, params: Record<string, unknown>) => never,
): Map<number, number> {
  const out = new Map<number, number>();
  planned.forEach((l, i) => {
    if (actions[i] !== "link") return;
    let target = choices.get(i) ?? 0;
    if (!target) {
      if (l.status !== "transfer_pair")
        fail("import_invalid_decision", { line: i + 1, status: l.status, action: "link" });
      target = l.matchTransactionId;
    }
    if (!l.transferSides.some((x) => x.transactionId === target))
      fail("import_transfer_not_eligible", { line: i + 1, transaction_id: target });
    out.set(i, target);
  });
  return out;
}
