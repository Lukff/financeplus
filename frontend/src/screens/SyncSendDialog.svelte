<script lang="ts">
  import { untrack } from "svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { MAX_PASSWORD_LENGTH, MIN_PASSWORD_LENGTH } from "$lib/ledgerPassword";
  import { keyringText } from "$lib/keyringText";
  import { m } from "$lib/paraglide/messages";
  import { isPasswordRemoved, runReceive, runSend, runSendUnencrypted } from "$lib/syncActions";
  import { syncStatus } from "$lib/sync.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";
  import SyncRemovedDialog from "./SyncRemovedDialog.svelte";

  interface Props {
    open: boolean;
    mode?: "send" | "receive";
    /** The folder has no file of this livro yet (first send, or it vanished). */
    creating: boolean;
    /** The file vanished from the folder: sending creates it again, which the user confirms here. */
    missing: boolean;
    /** The kept password did not work: it may have been changed on the other computer. */
    reask?: boolean;
  }

  let { open = $bindable(), mode = "send", creating, missing, reask = false }: Props = $props();

  let passphrase = $state("");
  let repeat = $state("");
  let error = $state("");
  let incomplete = $state(false);
  // "Enviar sem senha…": its own confirmation, which can go back to this dialog to set a password.
  let plainOpen = $state(false);
  let plainError = $state("");
  // The folder copy lost its encryption elsewhere: the typed password is kept until the user decides.
  let removedOpen = $state(false);
  let pending = "";

  const remembered = $derived(syncStatus.vault?.remembered ?? false);
  // Without a kept password the one typed becomes the ledger password: on a first send, typed twice.
  // An unencrypted copy in the folder needs no password to send to or receive from.
  const plainCopy = $derived(syncStatus.status?.plain ?? false);
  const ask = $derived((!remembered && !plainCopy) || reask);
  const twice = $derived(mode === "send" && creating && ask && !reask);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      passphrase = "";
      repeat = "";
      error = "";
      incomplete = false;
      pending = "";
    });
  });

  function askPlain() {
    plainError = "";
    open = false;
    plainOpen = true;
  }

  function backToPassword() {
    plainOpen = false;
    open = true;
  }

  async function sendPlain() {
    try {
      await runSendUnencrypted(missing);
      plainOpen = false;
    } catch (cause) {
      plainError = errorMessage(cause);
    }
  }

  async function confirm(): Promise<boolean> {
    if (twice && passphrase !== repeat) {
      error = m.sync_passphrase_mismatch();
      return false;
    }
    try {
      if (mode === "receive") await runReceive(ask ? passphrase : "");
      else await runSend(ask ? passphrase : "", missing);
      passphrase = repeat = ""; // never kept longer than the call
      return true;
    } catch (cause) {
      if (mode === "receive" && isPasswordRemoved(cause)) {
        pending = ask ? passphrase : "";
        passphrase = "";
        removedOpen = true;
        return true; // this dialog closes; the removal question takes over
      }
      error = errorMessage(cause);
      incomplete = payloadOf(cause)?.code === "sync_remote_incomplete";
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={mode === "receive" ? m.sync_receive_title() : twice ? m.sync_send_title_first() : m.sync_send_title()}
  description={mode === "receive"
    ? m.sync_receive_text()
    : missing
      ? m.sync_send_missing_text()
      : twice
        ? keyringText(syncStatus.hasVault, m.sync_send_first_text, m.sync_send_first_text_no_keyring)
        : m.sync_send_text()}
  confirmLabel={mode === "receive" ? (incomplete ? m.sync_receive_retry() : m.sync_receive()) : m.sync_send()}
  confirmDisabled={(ask && passphrase === "") || (twice && repeat === "")}
  onconfirm={confirm}
>
  {#if reask}
    <p class="fp-hint" data-testid="sync-reask">{m.sync_passphrase_reask()}</p>
  {/if}
  {#if twice}
    <p class="fp-hint">{m.sync_passphrase_loss()}</p>
  {/if}
  {#if ask}
    <PasswordField
      label={m.sync_passphrase_label()}
      hint={twice
        ? m.sync_passphrase_hint({ min: String(MIN_PASSWORD_LENGTH), max: String(MAX_PASSWORD_LENGTH) })
        : undefined}
      error={twice ? undefined : error}
      bind:value={passphrase}
      oninput={() => (error = "")}
      data-autofocus
    />
  {:else if error}
    <p class="fp-hint fp-hint--error" role="alert">{error}</p>
  {/if}
  {#if twice}
    <PasswordField label={m.sync_passphrase_repeat()} {error} bind:value={repeat} oninput={() => (error = "")} />
    <div>
      <Button variant="ghost" size="sm" onclick={askPlain} data-testid="sync-send-plain"
        >{m.sync_send_unencrypted()}</Button
      >
    </div>
  {/if}
</Dialog>

<SyncRemovedDialog
  bind:open={removedOpen}
  onaccept={async () => {
    await runReceive(pending, true);
    pending = "";
  }}
/>

<Dialog
  bind:open={plainOpen}
  tone="danger"
  title={m.sync_unencrypted_title()}
  description={m.sync_unencrypted_text()}
  hideActions
>
  {#if plainError}
    <p class="fp-hint fp-hint--error" role="alert">{plainError}</p>
  {/if}
  <div class="fp-dialog-actions">
    <Button variant="primary" data-autofocus onclick={backToPassword}>{m.sync_unencrypted_set_password()}</Button>
    <Button variant="danger" onclick={sendPlain}>{m.sync_unencrypted_confirm()}</Button>
  </div>
</Dialog>
