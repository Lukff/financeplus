import { PREF_LAST_ACCOUNTS, mergeLastAccounts, parseLastAccounts, type LastAccounts } from "./preferences";
import { preferences } from "./preferences.svelte";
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

// Last accounts used per kind of entry, so the next entry starts where the user usually is. They
// are a personal preference, stored in the ledger (the key is the ledger's, not the machine's).
export type { LastAccounts };

export function loadLastAccounts(kind: EntryKind): LastAccounts {
  return parseLastAccounts(preferences.get(PREF_LAST_ACCOUNTS))[kind] ?? {};
}

export function saveLastAccounts(kind: EntryKind, accounts: LastAccounts) {
  void preferences.set(PREF_LAST_ACCOUNTS, mergeLastAccounts(preferences.get(PREF_LAST_ACCOUNTS), kind, accounts));
}
