// Pure helpers of reconciliation: the cleared toggle and the live difference of a session. They
// mirror bookkeeping.ReconcileDifference; the backend revalidates everything when finishing.

export type ReconcileState = "none" | "cleared" | "reconciled";

export function asState(value: string): ReconcileState {
  return value === "cleared" || value === "reconciled" ? value : "none";
}

/** What the cleared toggle does to a line in this state: true marks it cleared, false unmarks it. */
export function nextCleared(state: ReconcileState): boolean {
  return state === "none";
}

/** Whether the toggle needs the user to confirm (a reconciled line goes back to not reconciled). */
export function toggleNeedsConfirmation(state: ReconcileState): boolean {
  return state === "reconciled";
}

export interface Candidate {
  splitId: number;
  /** Natural sign for the account, like the statement balance. */
  amount: number;
  cleared: boolean;
}

/** The splits a session starts with marked: the ones already cleared in the register. */
export function initialMarked(candidates: readonly Candidate[]): Set<number> {
  return new Set(candidates.filter((c) => c.cleared).map((c) => c.splitId));
}

export function markedTotal(candidates: readonly Candidate[], marked: ReadonlySet<number>): number {
  let total = 0;
  for (const c of candidates) if (marked.has(c.splitId)) total += c.amount;
  return total;
}

/** Statement balance minus (reconciled balance + marked splits); zero means it matches. */
export function difference(statementBalance: number, reconciledBalance: number, marked: number): number {
  return statementBalance - (reconciledBalance + marked);
}

export type DifferenceKind = "zero" | "missing" | "excess";

/**
 * "missing": the statement has more than the marked lines explain (mark more lines or add what
 * is missing); "excess": the marked lines add up to more than the statement.
 */
export function differenceKind(diff: number): DifferenceKind {
  return diff === 0 ? "zero" : diff > 0 ? "missing" : "excess";
}

export function toggleMark(marked: ReadonlySet<number>, splitId: number): Set<number> {
  const next = new Set(marked);
  if (!next.delete(splitId)) next.add(splitId);
  return next;
}

/** Whether the session can be finished: the difference is zero. */
export function canFinish(diff: number): boolean {
  return diff === 0;
}

/** The signed statement balance the form builds from the digits and the "negative" checkbox. */
export function signedBalance(centavos: number | null, negative: boolean): number | null {
  if (centavos === null) return null;
  return negative && centavos !== 0 ? -centavos : centavos;
}
