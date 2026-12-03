import { SyncService } from "$bindings";
import type { SyncPassphrase, SyncStatus } from "$bindings";

/**
 * The sync status of the open ledger, mirrored from Go, and whether this computer can keep
 * (and does keep) the ledger password that also protects the sync file. It is read, never pushed: on open, after every sync action,
 * after every write (the ledger-changed event, or the preference store for quiet writes), on route
 * change and on window focus (the cloud program may have delivered a file meanwhile).
 */
class SyncStatusStore {
  status = $state.raw<SyncStatus | null>(null);
  vault = $state.raw<SyncPassphrase | null>(null);
  /**
   * "Enviar agora" of the ledger menu, or Enviar / Receber of the command bar: the sync screen picks it
   * up on open and starts the action like its own button.
   */
  requested = $state<"send" | "receive" | null>(null);
  #seq = 0;

  /** False only once this computer is known to have no password vault. */
  get hasVault(): boolean {
    return this.vault?.available ?? true;
  }

  /** Forgets everything: called when the open ledger changes. */
  reset() {
    this.#seq++;
    this.status = null;
    this.vault = null;
    this.requested = null;
  }

  /** Reads the status again. A failure (no ledger open, a closing race) just clears it. */
  async refresh() {
    const seq = ++this.#seq;
    let next: SyncStatus | null;
    let vault: SyncPassphrase | null = null;
    try {
      next = await SyncService.Status();
      vault = await SyncService.Passphrase();
    } catch {
      next = null;
    }
    if (seq === this.#seq) {
      this.status = next;
      this.vault = vault;
    }
  }
}

export const syncStatus = new SyncStatusStore();
