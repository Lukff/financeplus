// The mock side of importers' transfer pairs and links (internal/importers/pipeline.go).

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
