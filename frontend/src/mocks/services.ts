import { createAccountBackend } from "./accounts";

// In-memory stand-ins for the generated Wails bindings (frontend/bindings), selected with
// VITE_MOCK_BINDINGS=1 (see vite.config.ts). They follow the Go services' behavior closely
// enough to run the UI in a plain browser: same method names, same {code, params} errors.

interface LedgerSummary {
  id: string;
  name: string;
  lastOpened: string;
}

const MAX_NAME = 80;

let ledgers: LedgerSummary[] = [
  { id: "mock-1", name: "Pessoal", lastOpened: "2026-10-20T21:10:00Z" },
  { id: "mock-2", name: "Família", lastOpened: "2026-10-12T09:30:00Z" },
];
let current: LedgerSummary | null = null;
let nextId = 3;

/** A rejected call as Wails delivers it: an Error whose `cause` is the {code, params} payload. */
function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

function cleanName(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) fail("ledger_name_empty");
  if ([...trimmed].length > MAX_NAME) fail("ledger_name_too_long", { max: MAX_NAME });
  return trimmed;
}

function taken(name: string, exceptId = ""): boolean {
  return ledgers.some((l) => l.id !== exceptId && l.name.toLowerCase() === name.toLowerCase());
}

function find(id: string): LedgerSummary {
  return ledgers.find((l) => l.id === id) ?? fail("ledger_not_found", { id });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

export const LedgerService = {
  List: () => ok([...ledgers].sort((a, b) => b.lastOpened.localeCompare(a.lastOpened) || a.name.localeCompare(b.name))),
  Create: (name: string) => {
    const clean = cleanName(name);
    if (taken(clean)) fail("ledger_name_taken", { name: clean });
    const created = { id: `mock-${nextId++}`, name: clean, lastOpened: "" };
    ledgers.push(created);
    return ok(created);
  },
  Open: (id: string) => {
    const ledger = find(id);
    ledger.lastOpened = new Date().toISOString();
    current = ledger;
    return ok(ledger);
  },
  Current: () => ok(current),
  Close: () => {
    current = null;
    return ok(undefined);
  },
  Rename: (id: string, name: string) => {
    const ledger = find(id);
    const clean = cleanName(name);
    if (taken(clean, id)) fail("ledger_name_taken", { name: clean });
    ledger.name = clean;
    return ok(ledger);
  },
  Delete: (id: string, confirmName: string) => {
    const ledger = find(id);
    if (current?.id === id) fail("ledger_in_use", { id });
    if (confirmName !== ledger.name) fail("confirmation_mismatch", { name: ledger.name });
    ledgers = ledgers.filter((l) => l.id !== id);
    return ok(undefined);
  },
  InspectLedgerFile: (path: string) => {
    if (path.endsWith("newer.db")) fail("schema_too_new", { found: 3, supported: 1 });
    if (!path.endsWith(".db")) fail("not_a_ledger", { path });
    return ok({ ledgerId: "mock-file", name: "Arquivo de exemplo", schemaVersion: 1 });
  },
};

const backend = createAccountBackend(() => current?.id ?? null);
export const { AccountService, BatchService, EntryService, PayeeService, RegisterService, TagService, TransactionService } = backend;

// E2E-only hook: lets a test mark a transaction's splits as reconciled (there is no reconcile
// screen yet) to exercise the confirmation flow of the details panel.
(globalThis as { __mockReconcile?: (transactionId: number) => void }).__mockReconcile = backend.markReconciled;

export const AppService = {
  Version: () => ok("mock"),
};
