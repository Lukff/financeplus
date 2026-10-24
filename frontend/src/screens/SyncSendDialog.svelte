<script lang="ts">
  import { untrack } from "svelte";
  import { SyncService } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { syncStatus } from "$lib/sync.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";

  interface Props {
    open: boolean;
    /** The folder has no file of this livro yet (first send, or it vanished): the frase-senha is typed twice. */
    creating: boolean;
    /** The file vanished from the folder: sending creates it again, which the user confirms here. */
    missing: boolean;
  }

  let { open = $bindable(), creating, missing }: Props = $props();

  let passphrase = $state("");
  let repeat = $state("");
  let error = $state("");

  $effect(() => {
    if (!open) return;
    untrack(() => {
      passphrase = "";
      repeat = "";
      error = "";
    });
  });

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
  title={creating ? m.sync_send_title_first() : m.sync_send_title()}
  description={missing ? m.sync_send_missing_text() : creating ? m.sync_send_first_text() : m.sync_send_text()}
  confirmLabel={m.sync_send()}
  confirmDisabled={passphrase === "" || (creating && repeat === "")}
  onconfirm={send}
>
  {#if creating}
    <p class="fp-hint">{m.sync_passphrase_loss()}</p>
  {/if}
  <PasswordField
    label={m.sync_passphrase_label()}
    hint={creating ? m.sync_passphrase_hint({ min: "8", max: "256" }) : undefined}
    error={creating ? undefined : error}
    bind:value={passphrase}
    oninput={() => (error = "")}
    data-autofocus
  />
  {#if creating}
    <PasswordField label={m.sync_passphrase_repeat()} {error} bind:value={repeat} oninput={() => (error = "")} />
  {/if}
</Dialog>
