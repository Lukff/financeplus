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
  }

  let { open = $bindable() }: Props = $props();

  let current = $state("");
  let next = $state("");
  let repeat = $state("");
  let error = $state("");
  let remember = $state(false);

  const available = $derived(syncStatus.vault?.available ?? false);
  const remembered = $derived(syncStatus.vault?.remembered ?? false);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      current = next = repeat = error = "";
      remember = remembered;
    });
  });

  async function change(): Promise<boolean> {
    if (next !== repeat) {
      error = m.sync_passphrase_mismatch();
      return false;
    }
    try {
      await SyncService.ChangePassphrase(current, next, remember && available);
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
  description={m.sync_change_text()}
  confirmLabel={m.sync_change_confirm()}
  confirmDisabled={(!remembered && current === "") || next === "" || repeat === ""}
  onconfirm={change}
>
  <p class="fp-hint">{m.sync_passphrase_loss()}</p>
  {#if remembered}
    <p class="fp-hint" data-testid="sync-change-using-remembered">{m.sync_change_using_remembered()}</p>
  {:else}
    <PasswordField label={m.sync_change_current()} bind:value={current} oninput={() => (error = "")} data-autofocus />
  {/if}
  <PasswordField
    label={m.sync_change_new()}
    hint={m.sync_passphrase_hint({ min: "8", max: "256" })}
    bind:value={next}
    oninput={() => (error = "")}
  />
  <PasswordField label={m.sync_change_repeat()} {error} bind:value={repeat} oninput={() => (error = "")} />
  <label class="fp-check">
    <input type="checkbox" bind:checked={remember} disabled={!available} />
    {m.sync_remember()}
  </label>
  {#if !available}
    <p class="fp-hint">{m.sync_no_vault()}</p>
  {/if}
</Dialog>
