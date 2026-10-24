import { SyncService } from "$bindings";
import type { SyncStatus } from "$bindings";

/**
 * The sync status of the open ledger, mirrored from Go. It is read, never pushed: on open, after
 * every sync action and every write that refreshes the accounts, on route change and on window
 * focus (the cloud program may have delivered a file meanwhile).
 */
class SyncStatusStore {
  status = $state.raw<SyncStatus | null>(null);
  #seq = 0;

  /** Forgets the status: called when the open ledger changes. */
  reset() {
    this.#seq++;
    this.status = null;
  }

  /** Reads the status again. A failure (no ledger open, a closing race) just clears it. */
  async refresh() {
    const seq = ++this.#seq;
    let next: SyncStatus | null = null;
    try {
      next = await SyncService.Status();
    } catch {
      next = null;
    }
    if (seq === this.#seq) this.status = next; // a newer refresh or a reset wins
  }
}

export const syncStatus = new SyncStatusStore();
