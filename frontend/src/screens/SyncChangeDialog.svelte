<script lang="ts">
  import { untrack } from "svelte";
  import { SyncService } from "$bindings";
  import { errorMessage } from "$lib/errors";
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

  let current = $state("");
  let next = $state("");
  let repeat = $state("");
  let error = $state("");

  $effect(() => {
    if (!open) return;
    untrack(() => {
      current = next = repeat = error = "";
    });
  });

  async function change(): Promise<boolean> {
    if (next !== repeat) {
      error = m.sync_passphrase_mismatch();
      return false;
    }
    try {
      await SyncService.ChangePassphrase(current, next);
      toasts.push({ title: m.sync_change_toast(), tone: "success", timeout: 10000 });
      current = next = repeat = "";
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
  title={m.sync_change_title()}
  description={keyringText(syncStatus.hasVault, m.sync_change_text, m.sync_change_text_no_keyring)}
  confirmLabel={m.sync_change_confirm()}
  confirmDisabled={current === "" || next === "" || repeat === ""}
  onconfirm={change}
>
  <p class="fp-hint">{m.sync_passphrase_loss()}</p>
  <PasswordField label={m.sync_change_current()} bind:value={current} oninput={() => (error = "")} data-autofocus />
  <PasswordField
    label={m.sync_change_new()}
    hint={m.sync_passphrase_hint({ min: String(MIN_PASSWORD_LENGTH), max: String(MAX_PASSWORD_LENGTH) })}
    bind:value={next}
    oninput={() => (error = "")}
  />
  <PasswordField label={m.sync_change_repeat()} {error} bind:value={repeat} oninput={() => (error = "")} />
</Dialog>
