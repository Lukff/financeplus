import { callNoting } from "./unchanged";
import { MOCK_LEDGER_CHANGED_EVENT } from "../lib/ledgerActivity.svelte";
import { createAccountBackend } from "./accounts";
import { createBackupBackend } from "./backups";
import { createBudgetBackend } from "./budgets";
import { createPreferenceBackend } from "./preferences";
import { createReportSetBackend } from "./reportSets";
import { applySeed } from "./seed";
import { createSyncBackend, hasSynced } from "./sync";

// In-memory mock services selected via VITE_MOCK_BINDINGS=1 (see vite.config.ts).

interface LedgerSummary {
  id: string;
  name: string;
  currency: string;
  color: string;
  icon: string;
  lastOpened: string;
  locked: boolean;
  hasPassword: boolean;
  passwordLost: boolean;
}

const MIN_PASSWORD = 8;
const MAX_PASSWORD = 256;

const MAX_NAME = 80;

const unlocked = { color: "", icon: "", locked: false, hasPassword: false, passwordLost: false };

let ledgers: LedgerSummary[] = [
  { id: "mock-1", name: "Pessoal", currency: "BRL", lastOpened: "2026-10-20T21:10:00Z", ...unlocked },
  { id: "mock-2", name: "Família", currency: "BRL", lastOpened: "2026-10-12T09:30:00Z", ...unlocked },
];
// Extra ledgers a test can ask for before the page loads (globalThis.__mockExtraLedgers = names).
for (const [i, name] of (
  ((globalThis as { __mockExtraLedgers?: string[] }).__mockExtraLedgers ?? []) as string[]
).entries()) {
  ledgers.push({ id: `mock-x${i}`, name, currency: "BRL", lastOpened: "2026-09-01T10:00:00Z", ...unlocked });
}
let current: LedgerSummary | null = null;
let nextId = 3;
// Ledger passwords by id, kept apart from the summaries like the Go side keeps them in the OS
// keyring; `asked` holds the ledgers this machine asks the password for. The failure delay of the
// backend is instant here.
const passwords = new Map<string, string>();
const asked = new Set<string>();

function withLock(ledger: LedgerSummary): LedgerSummary {
  ledger.locked = ledger.hasPassword && asked.has(ledger.id);
  return ledger;
}

function checkCurrent(id: string, current: string) {
  if (passwords.get(id) !== current) fail("ledger_password_invalid");
}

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

function checkNewPassword(password: string) {
  const length = [...password].length;
  if (length < MIN_PASSWORD) fail("ledger_password_too_short", { min: MIN_PASSWORD });
  if (length > MAX_PASSWORD) fail("ledger_password_too_long", { max: MAX_PASSWORD });
}

function find(id: string): LedgerSummary {
  return ledgers.find((l) => l.id === id) ?? fail("ledger_not_found", { id });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

/** A test chooses what a check finds with globalThis.__mockUpdate; without it the app is up to date. */
const mockUpdate = () => (globalThis as { __mockUpdate?: "newer" | "offline" }).__mockUpdate;
// Kept in the session storage so it survives a reload, as the file of this computer does.
const UPDATE_OFF = "mock.updateOnOpenOff";
const onOpen = () => sessionStorage.getItem(UPDATE_OFF) === null;
function checkLatest() {
  if (mockUpdate() === "offline") fail("update_unavailable");
  const newer = mockUpdate() === "newer";
  return { newer, version: newer ? "9.9.0" : "0.0.0" };
}

const COMPUTER_LOCALE = "mock.computerLocale";
export const ComputerService = {
  TextSize: () => ok(sessionStorage.getItem("mock.textSize") ?? ""),
  SetTextSize: (size: string) => {
    sessionStorage.setItem("mock.textSize", size);
    return ok(undefined);
  },
  Locale: () => ok(sessionStorage.getItem(COMPUTER_LOCALE) ?? ""),
  SetLocale: (locale: string) => {
    sessionStorage.setItem(COMPUTER_LOCALE, locale);
    return ok(undefined);
  },
};

export const UpdateService = {
  Check: async () => checkLatest(),
  CheckOnOpen: async () => (onOpen() && mockUpdate() === "newer" ? checkLatest() : null),
  OnOpen: () => ok(onOpen()),
  SetOnOpen: (on: boolean) => {
    if (on) sessionStorage.removeItem(UPDATE_OFF);
    else sessionStorage.setItem(UPDATE_OFF, "1");
    return ok(undefined);
  },
  /** The addresses a test expects the system browser to get. */
  OpenRelease: (version: string) => {
    const g = globalThis as { __mockOpenedReleases?: string[] };
    (g.__mockOpenedReleases ??= []).push(version);
    return ok(undefined);
  },
};

export const LedgerService = {
  List: () => ok([...ledgers].sort((a, b) => b.lastOpened.localeCompare(a.lastOpened) || a.name.localeCompare(b.name))),
  Create: (name: string, currency = "", color = "", icon = "") => {
    const clean = cleanName(name);
    if (taken(clean)) fail("ledger_name_taken", { name: clean });
    const created = {
      id: `mock-${nextId++}`,
      name: clean,
      currency: currency || "BRL",
      lastOpened: "",
      ...unlocked,
      color,
      icon,
    };
    ledgers.push(created);
    return ok(created);
  },
  SetLook: (id: string, color: string, icon: string) => {
    const ledger = find(id);
    Object.assign(ledger, { color, icon });
    return ok({ ...ledger });
  },
  Open: async (id: string, password = "") => {
    const ledger = find(id);
    // E2E: names in globalThis.__mockKeyringCleared lost their keyring entry (never synced here).
    const cleared = ((globalThis as { __mockKeyringCleared?: string[] }).__mockKeyringCleared ?? []).includes(
      ledger.name,
    );
    const lost = ledger.hasPassword && cleared;
    if (lost) {
      passwords.delete(id);
      asked.delete(id);
      ledger.hasPassword = false;
      withLock(ledger);
    } else if (ledger.locked) checkCurrent(id, password);
    ledger.lastOpened = new Date().toISOString();
    current = ledger;
    await applySeed(seedServices()); // E2E only: what a test left in window.__mockSeed
    // Like Go, only the summary Open returns carries passwordLost.
    return ok({ ...ledger, passwordLost: lost });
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
  SetPassword: (id: string, password: string) => {
    const ledger = find(id);
    if (ledger.hasPassword) fail("ledger_password_already_set");
    if (hasSynced(id)) fail("ledger_password_synced");
    checkNewPassword(password);
    passwords.set(id, password);
    asked.add(id);
    ledger.hasPassword = true;
    return ok(withLock(ledger));
  },
  ChangePassword: (id: string, current: string, password: string) => {
    const ledger = find(id);
    if (!ledger.hasPassword) fail("ledger_password_not_set");
    if (hasSynced(id)) fail("ledger_password_synced");
    checkCurrent(id, current);
    checkNewPassword(password);
    passwords.set(id, password);
    return ok(ledger);
  },
  RemovePassword: (id: string, current: string) => {
    const ledger = find(id);
    if (!ledger.hasPassword) fail("ledger_password_not_set");
    if (hasSynced(id)) fail("ledger_password_synced");
    checkCurrent(id, current);
    passwords.delete(id);
    asked.delete(id);
    ledger.hasPassword = false;
    return ok(withLock(ledger));
  },
  SetAskPassword: (id: string, ask: boolean, current: string) => {
    const ledger = find(id);
    if (!ledger.hasPassword) fail("ledger_password_not_set");
    if (!ask) checkCurrent(id, current);
    if (ask) asked.add(id);
    else asked.delete(id);
    return ok(withLock(ledger));
  },
  InspectLedgerFile: (path: string) => {
    if (path.endsWith("newer.db")) fail("schema_too_new", { found: 3, supported: 1 });
    if (!path.endsWith(".db")) fail("not_a_ledger", { path });
    return ok({ ledgerId: "mock-file", name: "Arquivo de exemplo", currency: "BRL", schemaVersion: 1 });
  },
};

const backend = createAccountBackend(
  () => current?.id ?? null,
  () => current?.currency || "BRL",
);
const seedServices = () => ({
  accounts: () => backend.budgetFeed.accounts(),
  tags: () => backend.budgetFeed.tags(),
  createAccount: (input: unknown) => backend.AccountService.Create(input as never),
  createTag: (input: { parentId: number; name: string; colorSlot: number }) => backend.TagService.CreateTag(input),
  createEntry: (input: unknown) => backend.EntryService.Create(input as never),
});
export const PreferenceService = createPreferenceBackend(() => current?.id ?? null);
export const { BackupService } = createBackupBackend((name) => {
  if (current) current.name = name; // the restored ledger carries the name it had
});
export const { SyncService } = createSyncBackend(
  () => current?.id ?? null,
  (name) => {
    if (current) current.name = name; // the received ledger carries the other computer's name
  },
  (name) => {
    // A perfil added from a folder: same name rule as the real registry (unique ignoring case).
    let final = name;
    for (let n = 2; taken(final); n++) final = `${name} (${n})`;
    const added = { id: `mock-${nextId++}`, name: final, currency: "BRL", lastOpened: "", ...unlocked };
    ledgers.push(added);
    return added;
  },
  {
    get: (id) => passwords.get(id) ?? "",
    set: (id, password) => {
      // The sync password is the ledger password: a first send gives the ledger one, locked like Go does.
      const ledger = find(id);
      passwords.set(id, password);
      if (!ledger.hasPassword) asked.add(id);
      ledger.hasPassword = true;
      withLock(ledger);
    },
    clear: (id) => {
      const ledger = find(id);
      passwords.delete(id);
      asked.delete(id);
      ledger.hasPassword = false;
      withLock(ledger);
    },
  },
);
export const { service: ReportFilterService } = createReportSetBackend({
  ledgerId: () => current?.id ?? null,
  tagIds: async () => {
    const ids: number[] = [];
    const walk = (nodes: { id: number; children?: unknown[] }[]) =>
      nodes.forEach((n) => (ids.push(n.id), walk((n.children ?? []) as typeof nodes)));
    walk((await backend.TagService.List()) as { id: number; children?: unknown[] }[]);
    return ids;
  },
  accountIds: async () =>
    ((await backend.AccountService.List()) as { id: number; type: string; root: boolean }[])
      .filter((a) => (a.type === "asset" || a.type === "liability") && !a.root)
      .map((a) => a.id),
});
export const { service: BudgetService } = createBudgetBackend({
  ledgerId: () => current?.id ?? null,
  ...backend.budgetFeed,
  spendingByMonth: (f) =>
    backend.ReportService.SpendingByMonth(f, "expense") as Promise<{ months: { month: string; amount: number }[] }>,
  tagIds: async () => {
    const ids: number[] = [];
    const walk = (nodes: { id: number; children?: unknown[] }[]) =>
      nodes.forEach((n) => (ids.push(n.id), walk((n.children ?? []) as typeof nodes)));
    walk((await backend.TagService.List()) as { id: number; children?: unknown[] }[]);
    return ids;
  },
  accountIds: async () =>
    ((await backend.AccountService.List()) as { id: number; type: string; root: boolean }[])
      .filter((a) => (a.type === "asset" || a.type === "liability") && !a.root)
      .map((a) => a.id),
});
// Tests add a forecast expense (a "previsto") of a tag with this hook: the UI has no short way to
// make one dated inside the current month.
(globalThis as { __mockAddForecast?: unknown }).__mockAddForecast = (
  date: string,
  amount: number,
  tagName: string,
  fromAccountName: string,
) => {
  const expenses = backend.budgetFeed.accounts().find((a) => a.type === "expense" && a.parentId === 0);
  const tagId = backend.budgetFeed.tags().find((t) => t.name === tagName)?.id;
  const fromAccountId = backend.budgetFeed.accounts().find((a) => a.name === fromAccountName)?.id;
  if (!expenses || !tagId || !fromAccountId) return;
  const split = (accountId: number, raw: number, tagIds: number[]) => ({
    id: 900000 + Math.floor(Math.random() * 1e6),
    accountId,
    raw,
    tagIds,
    memo: "",
    reconcile: "none",
  });
  backend.budgetFeed.forecasts().push({
    id: 900000 + Math.floor(Math.random() * 1e6),
    date,
    time: "",
    description: "Previsto",
    notes: "",
    payeeId: 0,
    forecast: true,
    splits: [split(expenses.id, amount, [tagId]), split(fromAccountId, -amount, [])],
  });
};
export const {
  AccountService,
  BatchService,
  CardService,
  EntryService,
  HomeService,
  ImportService,
  InstallmentService,
  ScheduleService,
  PayeeService,
  RateService,
  ReconcileService,
  RegisterService,
  ReportService,
  ReviewService,
  RuleService,
  TagService,
  TransactionService,
} = backend;

// Hook for E2E specs (the built mock app has no /src/ modules to import): same instances the app uses.
(globalThis as { __mocks?: unknown }).__mocks = { AccountService, EntryService };

export const AppService = {
  Build: () => ok({ version: "0.0.0-mock", date: "2026-12-02T15:04:05Z" }),
  /** Counts the quits so a test can tell the app was asked to end. */
  Quit: () => {
    const g = globalThis as { __mockQuits?: number };
    g.__mockQuits = (g.__mockQuits ?? 0) + 1;
    return ok(undefined);
  },
};

interface PickedFile {
  chosen: boolean;
  name: string;
  data: string | null;
}

/**
 * The native "open file" dialog has no browser counterpart: tests (or a developer in the console)
 * set `window.__mockPickedFile` to what the dialog should return; unset means the user cancelled.
 */
export const FileService = {
  PickStatement: (_title: string, _button: string, _filterName: string, _filterPattern: string) => {
    const picked = (globalThis as { __mockPickedFile?: PickedFile }).__mockPickedFile;
    return ok<PickedFile>(picked ?? { chosen: false, name: "", data: "" });
  },
  /** Like PickStatement: tests set `window.__mockPickedFolder`; unset means the user cancelled. */
  PickFolder: (_title: string, _button: string) =>
    ok((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder ?? ""),
};

// The Go shell tells the screens after every committed write (`db.OnWrite`); the mocks do the same
// after each call that writes to the open ledger. Ledger file operations, sync and backups do not
// go through that write path in Go, and preferences and the ledger's name and open password write
// quietly (db.WriteQuietly), so they announce nothing here either.
const LEDGER_WRITE =
  /^(Create\w*|Delete\w*|Update\w*|Set\w*|Move\w*|Rename\w*|Merge|Link\w*|Unlink\w*|Pay|Commit|Undo|Anticipate|CancelRemaining|Detach|Edit|Group|Resize|Finish|ApplyToUntagged|Duplicate|Save|ClearDefault|Realize|Dismiss|Skip|Restore|TopUp)$/;

function announceWrites(service: object, writes: RegExp) {
  const s = service as Record<string, unknown>;
  for (const [name, fn] of Object.entries(s)) {
    if (typeof fn !== "function" || !writes.test(name)) continue;
    s[name] = (...args: unknown[]) => {
      const { result, changed } = callNoting(() => fn.apply(s, args));
      return result instanceof Promise
        ? result.then((r) => {
            if (changed()) window.dispatchEvent(new Event(MOCK_LEDGER_CHANGED_EVENT));
            return r;
          })
        : result;
    };
  }
}

for (const service of [
  AccountService,
  BatchService,
  BudgetService,
  CardService,
  EntryService,
  HomeService,
  ImportService,
  InstallmentService,
  PayeeService,
  RateService,
  ReconcileService,
  RegisterService,
  ReportFilterService,
  ReviewService,
  RuleService,
  ScheduleService,
  TagService,
  TransactionService,
]) {
  announceWrites(service, LEDGER_WRITE);
}
