<script lang="ts">
  import { AccountService } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import CardDaysFields from "$lib/components/CardDaysFields.svelte";
  import Dialog from "$lib/components/Dialog.svelte";

  interface Props {
    open: boolean;
    accountId: number;
    closingDay: number;
    dueDay: number;
    /** Called after the days were saved. */
    onsaved?: () => void;
  }

  let { open = $bindable(), accountId, closingDay: closingStart, dueDay: dueStart, onsaved }: Props = $props();

  let closingDay = $state(0);
  let dueDay = $state(0);
  let error = $state("");

  $effect(() => {
    if (!open) return;
    closingDay = closingStart;
    dueDay = dueStart;
    error = "";
  });

  async function save() {
    error = "";
    try {
      await AccountService.SetCardSettings(accountId, closingDay, dueDay);
      await accountState.refresh();
      toasts.push({ title: m.toast_account_saved(), tone: "success" });
      onsaved?.();
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }
</script>

<Dialog bind:open title={m.cards_edit_days_title()} confirmLabel={m.cards_edit_days_save()} confirmDisabled={!closingDay || !dueDay} onconfirm={save}>
  <CardDaysFields bind:closingDay bind:dueDay />
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>
