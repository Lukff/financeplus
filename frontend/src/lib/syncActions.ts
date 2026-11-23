import { SyncService } from "$bindings";
import { ledgerState } from "$lib/ledger.svelte";
import { m } from "$lib/paraglide/messages";
import { syncStatus } from "$lib/sync.svelte";
import { toasts } from "$lib/toasts.svelte";

/**
 * Sends the open livro to its folder. An empty passphrase means the one this computer remembers.
 * Shows the toast and refreshes the status; failures are thrown for the caller to show.
 */
export async function runSend(passphrase: string, confirmMissing: boolean, remember: boolean): Promise<void> {
  try {
    const result = await SyncService.Send(passphrase, confirmMissing, remember);
    if (result.outcome === "sent") toasts.push({ title: m.sync_sent_toast(), tone: "success" });
  } finally {
    await syncStatus.refresh();
  }
}

/**
 * Receives the folder's version, shows the toasts (and the open-password notice) and reloads the
 * screens on the new data. Failures are thrown for the caller to show.
 */
export async function runReceive(passphrase: string, remember: boolean): Promise<void> {
  try {
    const result = await SyncService.Receive(passphrase, remember);
    if (result.outcome === "received") {
      toasts.push({ title: m.sync_received_toast(), tone: "success", timeout: 10000 });
      if (result.passwordChanged)
        toasts.push({ title: m.sync_received_password_notice(), tone: "neutral", timeout: 0 });
      await ledgerState.reload();
    }
  } finally {
    await syncStatus.refresh();
  }
}
