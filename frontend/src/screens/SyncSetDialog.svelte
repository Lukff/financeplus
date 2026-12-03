<script lang="ts">
  import { untrack } from "svelte";
  import { SyncService } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { ledgerState } from "$lib/ledger.svelte";
  import { MAX_PASSWORD_LENGTH, MIN_PASSWORD_LENGTH } from "$lib/ledgerPassword";
  import { keyringText } from "$lib/keyringText";
  import { m } from "$lib/paraglide/messages";
  import { syncStatus } from "$lib/sync.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";

  interface Props {
    open: boolean;
  }

  let { open = $bindable() }: Props = $props();

  let next = $state("");
  let repeat = $state("");
  let error = $state("");

  $effect(() => {
    if (!open) return;
    untrack(() => {
      next = repeat = error = "";
    });
  });

  async function set(): Promise<boolean> {
    if (next !== repeat) {
      error = m.sync_passphrase_mismatch();
      return false;
    }
    try {
      await SyncService.SetPassphrase(next);
      next = repeat = "";
      await ledgerState.refreshCurrent();
      toasts.push({ title: m.sync_set_toast(), tone: "success", timeout: 10000 });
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
  title={m.sync_set_title()}
  description={keyringText(syncStatus.hasVault, m.sync_set_text, m.sync_set_text_no_keyring)}
  confirmLabel={m.sync_set_confirm()}
  confirmDisabled={next === "" || repeat === ""}
  onconfirm={set}
>
  <p class="fp-hint">{m.sync_passphrase_loss()}</p>
  <PasswordField
    label={m.sync_passphrase_label()}
    hint={m.sync_passphrase_hint({ min: String(MIN_PASSWORD_LENGTH), max: String(MAX_PASSWORD_LENGTH) })}
    bind:value={next}
    oninput={() => (error = "")}
    data-autofocus
  />
  <PasswordField label={m.sync_passphrase_repeat()} {error} bind:value={repeat} oninput={() => (error = "")} />
</Dialog>
