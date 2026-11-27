<script lang="ts">
  import { untrack } from "svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { MAX_PASSWORD_LENGTH, MIN_PASSWORD_LENGTH } from "$lib/ledgerPassword";
  import { m } from "$lib/paraglide/messages";
  import { runReceive, runSend } from "$lib/syncActions";
  import { syncStatus } from "$lib/sync.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";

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

  const remembered = $derived(syncStatus.vault?.remembered ?? false);
  // Without a kept password the one typed becomes the ledger password: on a first send, typed twice.
  const ask = $derived(!remembered || reask);
  const twice = $derived(mode === "send" && creating && ask && !reask);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      passphrase = "";
      repeat = "";
      error = "";
      incomplete = false;
    });
  });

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
        ? m.sync_send_first_text()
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
  {/if}
</Dialog>
