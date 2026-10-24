import { AccountService } from "$bindings";
import type { AccountView } from "$bindings";
import { syncStatus } from "$lib/sync.svelte";

/** The account tree of the open ledger, in tree order, mirrored from Go after each change. */
class AccountState {
  list = $state.raw<AccountView[]>([]);
  loaded = $state(false);

  /** Forgets everything: called when the open ledger changes so nothing of the old one shows. */
  reset() {
    this.list = [];
    this.loaded = false;
  }

  async refresh() {
    this.list = (await AccountService.List()) ?? [];
    this.loaded = true;
    // Most writes refresh the accounts afterwards, so this is where "changed since the last sync" is noticed.
    void syncStatus.refresh();
  }
}

export const accountState = new AccountState();
