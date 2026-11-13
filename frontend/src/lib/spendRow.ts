// Pure logic of the spending row (UX3-S1): one tag's spending with or without a limit. Without a
// limit the bar is proportional to the largest amount of the list; with a limit it is progress to
// the limit, and the state follows the budget rule of the Go core (internal/budget: near from
// NearPercent up to and including 100%, over above). Money is int64 centavos.

/** Same threshold as budget.NearPercent in Go. */
export const NEAR_PERCENT = 80;

/** "plain" is a row without a limit. */
export type SpendState = "plain" | "within" | "near" | "over";

export interface SpendStatus {
  state: SpendState;
  /** Spent over limit, rounded down, never below 0; 0 without a limit. */
  percent: number;
  /** Width of the filled part of the bar, 0 to 100. */
  bar: number;
  /** What is left of the limit (0 when over or without a limit). */
  remaining: number;
  /** How much the limit was passed by (0 when not over). */
  over: number;
}

/** The status of a row. `largest` is the largest amount of the list (for rows without a limit). */
export function spendStatus(spent: number, limit: number | null | undefined, largest: number): SpendStatus {
  const value = Math.max(0, spent);
  if (limit == null || limit <= 0) {
    const bar = largest > 0 && value > 0 ? Math.max(2, Math.min(100, (value / largest) * 100)) : 0;
    return { state: "plain", percent: 0, bar, remaining: 0, over: 0 };
  }
  const percent = Math.floor((value * 100) / limit);
  const over = value > limit;
  const state: SpendState = over ? "over" : percent >= NEAR_PERCENT ? "near" : "within";
  return {
    state,
    percent,
    bar: Math.min(100, (value / limit) * 100),
    remaining: over ? 0 : limit - value,
    over: over ? value - limit : 0,
  };
}

/** Rows with a limit that need attention first (over, near, within), then rows without a limit by amount. */
const RANK: Record<SpendState, number> = { over: 0, near: 1, within: 2, plain: 3 };
export function sortByAttention<T extends { status: SpendStatus; value: number }>(rows: readonly T[]): T[] {
  return [...rows].sort((a, b) => RANK[a.status.state] - RANK[b.status.state] || b.value - a.value);
}

/** "1 limite estourado · 1 perto": how many rows are over and near. */
export function attentionCounts(rows: readonly { status: SpendStatus }[]): { over: number; near: number } {
  let over = 0;
  let near = 0;
  for (const r of rows) {
    if (r.status.state === "over") over++;
    else if (r.status.state === "near") near++;
  }
  return { over, near };
}
