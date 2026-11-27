<script lang="ts">
  import { untrack } from "svelte";
  import { SyncService } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { ledgerState } from "$lib/ledger.svelte";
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
  let error = $state("");

  $effect(() => {
    if (!open) return;
    untrack(() => {
      current = error = "";
    });
  });

  async function remove(): Promise<boolean> {
    try {
      await SyncService.RemovePassphrase(current);
      current = "";
      await ledgerState.refreshCurrent();
      toasts.push({ title: m.sync_remove_toast(), tone: "success", timeout: 10000 });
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
  tone="danger"
  title={m.sync_remove_title()}
  description={m.sync_remove_text()}
  confirmLabel={m.sync_remove_confirm()}
  confirmDisabled={current === ""}
  onconfirm={remove}
>
  <PasswordField
    label={m.sync_change_current()}
    {error}
    bind:value={current}
    oninput={() => (error = "")}
    data-autofocus
  />
</Dialog>
