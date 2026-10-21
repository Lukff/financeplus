// A small in-memory port of the Go payee rules (internal/bookkeeping/payees.go): names unique
// ignoring case and accents, delete only when unused, merge, search. One set of payees per ledger.
// The account backend (./accounts.ts) owns the transactions; it hands this module the ones that
// carry a payee so it can count usage and re-point them.

import { MAX_PAYEE_NAME, cleanPayeeName, foldName } from "../lib/payees";

interface MockPayee {
  id: number;
  name: string;
}

/** What the payee rules need of a transaction: its payee (0 = none), mutable. */
export interface PayeeCarrier {
  payeeId: number;
}

interface Store {
  payees: MockPayee[];
  seq: number;
}

/** The payee fields of a service input. */
export interface PayeeInput {
  payeeId?: number | null;
  payeeName?: string;
}

/** A rejected call as Wails delivers it: an Error whose `cause` is the {code, params} payload. */
function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

export function createPayeeBackend(ledgerId: () => string | null, carriers: () => PayeeCarrier[]) {
  const stores = new Map<string, Store>();

  function store(): Store {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    let s = stores.get(id);
    if (!s) stores.set(id, (s = { payees: [], seq: 1 }));
    return s;
  }

  const uses = (id: number) => carriers().filter((t) => t.payeeId === id).length;
  const find = (id: number) => store().payees.find((p) => p.id === id) ?? fail("payee_not_found", { payee_id: id });
  const item = (p: MockPayee) => ({ id: p.id, name: p.name, uses: uses(p.id) });
  const byName = (a: MockPayee, b: MockPayee) => a.name.toLowerCase().localeCompare(b.name.toLowerCase()) || a.id - b.id;

  function checkName(name: string) {
    if (!name) fail("payee_name_empty");
    if ([...name].length > MAX_PAYEE_NAME) fail("payee_name_too_long", { max: MAX_PAYEE_NAME });
  }

  const duplicate = (name: string, exceptId = 0) =>
    store().payees.find((p) => p.id !== exceptId && foldName(p.name) === foldName(name));

  /**
   * Resolves the payee fields of an entry like bookkeeping.resolvePayee: undefined leaves the payee
   * alone (nothing sent), 0 clears it, an id is validated, and a name reuses or creates a payee.
   */
  function resolve(input: PayeeInput): number | undefined {
    const id = input.payeeId ?? null;
    const name = cleanPayeeName(input.payeeName ?? "");
    if (id === null && !name) return undefined;
    if (id) return find(id).id;
    if (!name) return 0;
    checkName(name);
    const existing = duplicate(name);
    if (existing) return existing.id;
    const created = { id: store().seq++, name };
    store().payees.push(created);
    return created.id;
  }

  const service = {
    List: () => ok([...store().payees].sort(byName).map(item)),

    Search: (query: string, limit: number) => {
      const key = foldName(query);
      const max = limit < 1 || limit > 50 ? 8 : limit;
      const hits = store()
        .payees.filter((p) => foldName(p.name).includes(key))
        .map((p) => ({ payee: item(p), fold: foldName(p.name), prefix: foldName(p.name).startsWith(key) }))
        .sort((a, b) => Number(b.prefix) - Number(a.prefix) || b.payee.uses - a.payee.uses || a.fold.localeCompare(b.fold));
      return ok(hits.slice(0, max).map((h) => h.payee));
    },

    Create: (name: string) => {
      const clean = cleanPayeeName(name);
      checkName(clean);
      const existing = duplicate(clean);
      if (existing) fail("payee_name_taken", { name: clean, payee_id: existing.id });
      const created = { id: store().seq++, name: clean };
      store().payees.push(created);
      return ok(item(created));
    },

    Rename: (id: number, name: string) => {
      const clean = cleanPayeeName(name);
      checkName(clean);
      const payee = find(id);
      const existing = duplicate(clean, id);
      if (existing) fail("payee_name_taken", { name: clean, payee_id: existing.id });
      payee.name = clean;
      return ok(undefined);
    },

    Delete: (id: number) => {
      find(id);
      const n = uses(id);
      if (n > 0) fail("payee_in_use", { payee_id: id, uses: n });
      const s = store();
      s.payees = s.payees.filter((p) => p.id !== id);
      return ok(undefined);
    },

    Merge: (fromId: number, intoId: number) => {
      if (fromId === intoId) fail("payee_merge_same", { payee_id: fromId });
      find(fromId);
      find(intoId);
      let moved = 0;
      for (const t of carriers()) {
        if (t.payeeId === fromId) {
          t.payeeId = intoId;
          moved++;
        }
      }
      const s = store();
      s.payees = s.payees.filter((p) => p.id !== fromId);
      return ok({ moved });
    },
  };

  /** The payee as a register line or the details panel shows it, or null for none. */
  const ref = (id: number) => (id ? { id, name: find(id).name } : null);

  return { service, resolve, ref };
}
