// Kept per ledger and mirrored in sessionStorage so values survive page reloads.

import { normalizePreference } from "../lib/preferences";

const STORAGE_KEY = "mock-preferences";

function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

export function createPreferenceBackend(ledgerId: () => string | null) {
  const byLedger = new Map<string, Record<string, string>>();
  const ledger = () => ledgerId() ?? fail("no_ledger_open");

  function read(id: string): Record<string, string> {
    const known = byLedger.get(id);
    if (known) return known;
    let values: Record<string, string> = {};
    try {
      const raw = sessionStorage.getItem(`${STORAGE_KEY}:${id}`);
      if (raw) values = JSON.parse(raw);
    } catch {
      /* no storage: nothing stored */
    }
    byLedger.set(id, values);
    return values;
  }

  return {
    All: () => Promise.resolve({ ...read(ledger()) }),

    Set: (key: string, value: string) => {
      const id = ledger();
      const result = normalizePreference(key, value);
      if ("code" in result) fail(result.code, { key });
      const values = read(id);
      // Unchanged means no write.
      if (values[key] !== result.value) {
        values[key] = result.value;
        try {
          sessionStorage.setItem(`${STORAGE_KEY}:${id}`, JSON.stringify(values));
        } catch {
          /* ignore */
        }
      }
      return Promise.resolve(result.value);
    },
  };
}
