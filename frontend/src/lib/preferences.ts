// Personal preferences stored in the open ledger (Go: bookkeeping.Preferences / SetPreference).
// This file holds the pure parts: keys, the validation the mock backend ports from Go, and the
// planning of the one-time copy of older per-machine values.

export const PREF_THEME = "theme";
export const PREF_CONTENT_WIDTH = "content_width";
export const PREF_LAST_ACCOUNTS = "quick_entry.last_accounts";
export const PREF_PAY_FROM = "pay_from.";

export type EntryKindKey = "expense" | "income" | "transfer";
export const ENTRY_KINDS: readonly EntryKindKey[] = ["expense", "income", "transfer"];

export interface LastAccounts {
  from?: number;
  to?: number;
}
export type LastAccountsByKind = Partial<Record<EntryKindKey, LastAccounts>>;

const PAY_FROM_KEY = /^pay_from\.[1-9][0-9]{0,15}$/;

export const payFromKey = (cardId: number) => `${PREF_PAY_FROM}${cardId}`;

const validId = (n: unknown): n is number => typeof n === "number" && Number.isInteger(n) && n >= 0 && n <= Number.MAX_SAFE_INTEGER;

type RawEntry = { from?: unknown; to?: unknown } | null;

/** Stored text -> the remembered accounts per kind; anything unreadable is "nothing remembered". */
export function parseLastAccounts(raw: string | undefined): LastAccountsByKind {
  if (!raw) return {};
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    const out: LastAccountsByKind = {};
    for (const kind of ENTRY_KINDS) {
      const entry = (parsed as Record<string, RawEntry>)[kind];
      if (!entry || typeof entry !== "object") continue;
      out[kind] = {
        ...(validId(entry.from) && entry.from ? { from: entry.from } : {}),
        ...(validId(entry.to) && entry.to ? { to: entry.to } : {}),
      };
    }
    return out;
  } catch {
    return {};
  }
}

/** The text to store after one kind changed: the other kinds are kept, empty ids are left out. */
export function mergeLastAccounts(raw: string | undefined, kind: EntryKindKey, accounts: LastAccounts): string {
  const all = parseLastAccounts(raw);
  all[kind] = { ...(accounts.from ? { from: accounts.from } : {}), ...(accounts.to ? { to: accounts.to } : {}) };
  return JSON.stringify(all);
}

export type Normalized = { value: string } | { code: "preference_unknown" | "preference_invalid" };

/** Same rules as bookkeeping.normalizePreference: the canonical text, or the code of the refusal. */
export function normalizePreference(key: string, value: string): Normalized {
  const bad = { code: "preference_invalid" } as const;
  if (value.length > 2048) return bad;
  if (key === PREF_THEME) return ["system", "light", "dark"].includes(value) ? { value } : bad;
  if (key === PREF_CONTENT_WIDTH) return ["centered", "full"].includes(value) ? { value } : bad;
  if (key === PREF_LAST_ACCOUNTS) {
    let parsed: unknown;
    try {
      parsed = JSON.parse(value);
    } catch {
      return bad;
    }
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return bad;
    const out: Record<string, { from?: number; to?: number }> = {};
    for (const kind of Object.keys(parsed).sort()) {
      const entry = (parsed as Record<string, RawEntry>)[kind];
      if (!(ENTRY_KINDS as readonly string[]).includes(kind) || !entry || typeof entry !== "object") return bad;
      if ((entry.from !== undefined && !validId(entry.from)) || (entry.to !== undefined && !validId(entry.to))) return bad;
      out[kind] = { ...(entry.from ? { from: entry.from as number } : {}), ...(entry.to ? { to: entry.to as number } : {}) };
    }
    return { value: JSON.stringify(out) };
  }
  if (PAY_FROM_KEY.test(key)) {
    const id = Number(value);
    return /^[0-9]+$/.test(value) && Number.isSafeInteger(id) && id >= 1 ? { value: String(id) } : bad;
  }
  return { code: "preference_unknown" };
}

/**
 * The one-time copy: the older per-machine values (keyed like the ledger keys) that the ledger has
 * no value for yet and that are valid. Nothing is copied over a value the ledger already has.
 */
export function planMigration(stored: Record<string, string>, legacy: Record<string, string>): Record<string, string> {
  const plan: Record<string, string> = {};
  for (const [key, value] of Object.entries(legacy)) {
    if (key in stored) continue;
    const result = normalizePreference(key, value);
    if ("value" in result) plan[key] = result.value;
  }
  return plan;
}
