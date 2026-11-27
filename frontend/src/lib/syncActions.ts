import { SyncService } from "$bindings";
import { payloadOf } from "$lib/errors";
import { ledgerState } from "$lib/ledger.svelte";
import { m } from "$lib/paraglide/messages";
import { syncStatus } from "$lib/sync.svelte";
import { toasts } from "$lib/toasts.svelte";

/**
 * Sends the open livro to its folder. An empty password means the ledger password this computer keeps.
 * Shows the toast and refreshes the status; failures are thrown for the caller to show.
 */
export async function runSend(passphrase: string, confirmMissing: boolean): Promise<void> {
  try {
    const result = await SyncService.Send(passphrase, confirmMissing);
    if (result.outcome === "sent") {
      toasts.push({ title: m.sync_sent_toast(), tone: "success" });
      await ledgerState.refreshCurrent(); // a first send may have given the livro its password
    }
  } finally {
    await syncStatus.refresh();
  }
}

/**
 * Sends the open livro to its folder without encryption (the explicit choice of a livro without a
 * password). Same toast and refresh as `runSend`.
 */
export async function runSendUnencrypted(confirmMissing: boolean): Promise<void> {
  try {
    const result = await SyncService.SendUnencrypted(confirmMissing);
    if (result.outcome === "sent") {
      toasts.push({ title: m.sync_sent_toast(), tone: "success" });
      await ledgerState.refreshCurrent(); // a first send may have given the livro its password
    }
  } finally {
    await syncStatus.refresh();
  }
}

/** Whether a failed call says the folder copy lost its encryption while this livro has a password here. */
export const isPasswordRemoved = (cause: unknown): boolean => payloadOf(cause)?.code === "sync_password_removed";

/**
 * Receives the folder's version, shows the toast and reloads the screens on the new data.
 * `acceptRemoved` confirms that the password was removed on the other computer (the livro here
 * then loses it too). Failures are thrown for the caller to show.
 */
export async function runReceive(passphrase: string, acceptRemoved = false): Promise<void> {
  try {
    const result = await SyncService.Receive(passphrase, acceptRemoved);
    if (result.outcome === "received") {
      toasts.push({ title: m.sync_received_toast(), tone: "success", timeout: 10000 });
      await ledgerState.reload();
    }
  } finally {
    await syncStatus.refresh();
  }
}
