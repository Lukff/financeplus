<script lang="ts">
  import { untrack } from "svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { runReceive, runSend } from "$lib/syncActions";
  import { syncStatus } from "$lib/sync.svelte";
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
    /** The remembered frase-senha did not work: it may have been changed on the other computer. */
    reask?: boolean;
  }

  let { open = $bindable(), mode = "send", creating, missing, reask = false }: Props = $props();

  let passphrase = $state("");
  let repeat = $state("");
  let error = $state("");
  let incomplete = $state(false);
  let remember = $state(false);

  const available = $derived(syncStatus.vault?.available ?? false);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      passphrase = "";
      repeat = "";
      error = "";
      incomplete = false;
      remember = reask && available; // a replaced frase-senha is the one to keep
    });
  });

  async function confirm(): Promise<boolean> {
    if (mode === "send" && creating && passphrase !== repeat) {
      error = m.sync_passphrase_mismatch();
      return false;
    }
    try {
      if (mode === "receive") await runReceive(passphrase, remember && available);
      else await runSend(passphrase, missing, remember && available);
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
  title={mode === "receive" ? m.sync_receive_title() : creating ? m.sync_send_title_first() : m.sync_send_title()}
  description={mode === "receive" ? m.sync_receive_text() : missing ? m.sync_send_missing_text() : creating ? m.sync_send_first_text() : m.sync_send_text()}
  confirmLabel={mode === "receive" ? (incomplete ? m.sync_receive_retry() : m.sync_receive()) : m.sync_send()}
  confirmDisabled={passphrase === "" || (creating && mode === "send" && repeat === "")}
  onconfirm={confirm}
>
  {#if reask}
    <p class="fp-hint" data-testid="sync-reask">{m.sync_passphrase_reask()}</p>
  {/if}
  {#if creating && mode === "send"}
    <p class="fp-hint">{m.sync_passphrase_loss()}</p>
  {/if}
  <PasswordField
    label={m.sync_passphrase_label()}
    hint={creating && mode === "send" ? m.sync_passphrase_hint({ min: "8", max: "256" }) : undefined}
    error={creating && mode === "send" ? undefined : error}
    bind:value={passphrase}
    oninput={() => (error = "")}
    data-autofocus
  />
  {#if creating && mode === "send"}
    <PasswordField label={m.sync_passphrase_repeat()} {error} bind:value={repeat} oninput={() => (error = "")} />
  {/if}
  <label class="fp-check">
    <input type="checkbox" bind:checked={remember} disabled={!available} />
    {m.sync_remember()}
  </label>
  {#if !available}
    <p class="fp-hint" data-testid="sync-no-vault">{m.sync_no_vault()}</p>
  {/if}
</Dialog>
