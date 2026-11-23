// The keys the user chose for the shortcuts (the livro preference `shortcuts`): only the changed ones,
// by shortcut id; "" means the shortcut has no key. This file holds the pure rules; the registry
// (shortcuts.svelte.ts) applies them.

import { PREF_SHORTCUTS } from "./preferences";

export { PREF_SHORTCUTS };

export type KeyOverrides = Readonly<Record<string, string>>;

/** Stored text -> the overrides; anything unreadable is "nothing changed". */
export function parseOverrides(raw: string | undefined): KeyOverrides {
  if (!raw) return {};
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    return Object.fromEntries(Object.entries(parsed).filter((e): e is [string, string] => typeof e[1] === "string"));
  } catch {
    return {};
  }
}

/** The key in force for a shortcut: the user's choice, else its default. */
export function keysFor(id: string, defaultKeys: string, overrides: KeyOverrides): string {
  return id in overrides ? overrides[id] : defaultKeys;
}

export interface KeyedShortcut {
  id: string;
  /** The default key spec. */
  keys: string;
}

/** The other shortcut that already answers to `spec`, if any. */
export function conflictOf(
  list: readonly KeyedShortcut[],
  overrides: KeyOverrides,
  id: string,
  spec: string,
): string | null {
  if (!spec) return null;
  return list.find((s) => s.id !== id && keysFor(s.id, s.keys, overrides) === spec)?.id ?? null;
}

/**
 * The text to store after giving `spec` to `id` (taking it from `takeFrom`, which is left without a
 * key). A key equal to the default is not stored.
 */
export function withKey(
  list: readonly KeyedShortcut[],
  overrides: KeyOverrides,
  id: string,
  spec: string,
  takeFrom?: string | null,
): string {
  const next: Record<string, string> = { ...overrides };
  const set = (sid: string, value: string) => {
    const def = list.find((s) => s.id === sid)?.keys ?? "";
    if (value === def) delete next[sid];
    else next[sid] = value;
  };
  if (takeFrom) set(takeFrom, "");
  set(id, spec);
  return JSON.stringify(next);
}

/** The text to store after putting `id` back to its default key. */
export function withoutOverride(overrides: KeyOverrides, id: string): string {
  const next: Record<string, string> = { ...overrides };
  delete next[id];
  return JSON.stringify(next);
}
