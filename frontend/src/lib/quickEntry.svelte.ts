import type { EntryForm } from "./register";

export type EntryKind = "expense" | "income" | "transfer";

export interface QuickEntryRequest {
  /** Which form to open; defaults to the one used last (an expense the first time). */
  kind?: EntryKind;
  /** Accounts to prefill, e.g. the account whose register the user is looking at. */
  fromId?: number;
  toId?: number;
  /**
   * The account the user is looking at (its register): it fills "Saiu de" for Gastei and
   * Transferi and "Foi para" for Recebi, whichever form is shown.
   */
  accountId?: number;
  /** Edit mode: the form starts from this transaction and saving rewrites it. */
  edit?: { transactionId: number; form: EntryForm };
}

/**
 * Opens the quick entry dialog from anywhere: the N, G, R and T shortcuts, the sidebar button, the
 * Home buttons and, later, an account's register (which prefills its account).
 */
class QuickEntryState {
  open = $state(false);
  request = $state.raw<QuickEntryRequest>({});
  /** Bumped after every saved create/edit so open screens (the register) can reload. */
  saved = $state(0);
  #lastKind: EntryKind = "expense";

  show(request: QuickEntryRequest = {}) {
    if (this.open && this.request.edit) return; // never replace an edit in progress with a shortcut
    this.request = { ...request, kind: request.edit?.form.kind ?? request.kind ?? this.#lastKind };
    this.open = true;
  }

  /** Remembers the form the user chose, so N opens the same one next time. */
  remember(kind: EntryKind) {
    this.#lastKind = kind;
  }
}

export const quickEntry = new QuickEntryState();

// Last accounts used per ledger, so the next entry starts where the user usually is. Per-viewer
// convenience only: storage can be unavailable and the dialog works without it.
const key = (ledgerId: string) => `financeplus.ledger.${ledgerId}.lastAccounts`;

export interface LastAccounts {
  from?: number;
  to?: number;
}

export function loadLastAccounts(ledgerId: string, kind: EntryKind): LastAccounts {
  try {
    const all = JSON.parse(localStorage.getItem(key(ledgerId)) ?? "{}");
    return all[kind] ?? {};
  } catch {
    return {};
  }
}

export function saveLastAccounts(ledgerId: string, kind: EntryKind, accounts: LastAccounts) {
  try {
    const all = JSON.parse(localStorage.getItem(key(ledgerId)) ?? "{}");
    all[kind] = accounts;
    localStorage.setItem(key(ledgerId), JSON.stringify(all));
  } catch {
    // ignore
  }
}
