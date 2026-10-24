<script lang="ts">
  import { untrack } from "svelte";
  import { SyncService } from "$bindings";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { ledgerState } from "$lib/ledger.svelte";
  import { m } from "$lib/paraglide/messages";
  import { syncStatus } from "$lib/sync.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";

  interface Props {
    open: boolean;
    /** What the frase-senha is for. */
    mode?: "send" | "receive";
    /** The folder has no file of this livro yet (first send, or it vanished): the frase-senha is typed twice. */
    creating: boolean;
    /** The file vanished from the folder: sending creates it again, which the user confirms here. */
    missing: boolean;
  }

  let { open = $bindable(), mode = "send", creating, missing }: Props = $props();

  let passphrase = $state("");
  let repeat = $state("");
  let error = $state("");
  let incomplete = $state(false);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      passphrase = "";
      repeat = "";
      error = "";
      incomplete = false;
    });
  });

  async function receive(): Promise<boolean> {
    try {
      const result = await SyncService.Receive(passphrase);
      passphrase = "";
      if (result.outcome === "received") {
        toasts.push({ title: m.sync_received_toast(), tone: "success", timeout: 10000 });
        if (result.passwordChanged) toasts.push({ title: m.sync_received_password_notice(), tone: "neutral", timeout: 0 });
        await ledgerState.reload();
      }
      return true;
    } catch (cause) {
      error = errorMessage(cause);
      incomplete = payloadOf(cause)?.code === "sync_remote_incomplete";
      return false;
    } finally {
      await syncStatus.refresh();
    }
  }

  async function send(): Promise<boolean> {
    if (creating && passphrase !== repeat) {
      error = m.sync_passphrase_mismatch();
      return false;
    }
    try {
      const result = await SyncService.Send(passphrase, missing);
      if (result.outcome === "sent") toasts.push({ title: m.sync_sent_toast(), tone: "success" });
      passphrase = repeat = ""; // never kept longer than the call
      return true;
    } catch (cause) {
      error = errorMessage(cause);
      return false;
    } finally {
      await syncStatus.refresh();
    }
  }
</script>

<Dialog
  bind:open
  title={mode === "receive" ? m.sync_receive_title() : creating ? m.sync_send_title_first() : m.sync_send_title()}
  description={mode === "receive" ? m.sync_receive_text() : missing ? m.sync_send_missing_text() : creating ? m.sync_send_first_text() : m.sync_send_text()}
  confirmLabel={mode === "receive" ? (incomplete ? m.sync_receive_retry() : m.sync_receive()) : m.sync_send()}
  confirmDisabled={passphrase === "" || (creating && repeat === "")}
  onconfirm={mode === "receive" ? receive : send}
>
  {#if creating && mode === "send"}
    <p class="fp-hint">{m.sync_passphrase_loss()}</p>
  {/if}
  <PasswordField
    label={m.sync_passphrase_label()}
    hint={creating && mode === "send" ? m.sync_passphrase_hint({ min: "8", max: "256" }) : undefined}
    error={creating ? undefined : error}
    bind:value={passphrase}
    oninput={() => (error = "")}
    data-autofocus
  />
  {#if creating}
    <PasswordField label={m.sync_passphrase_repeat()} {error} bind:value={repeat} oninput={() => (error = "")} />
  {/if}
</Dialog>
