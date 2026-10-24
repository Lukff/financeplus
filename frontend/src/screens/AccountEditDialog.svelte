<script lang="ts">
  import type { AccountView } from "$bindings";
  import { AccountService } from "$bindings";
  import { pathLabel, subtreeIds } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import CardDaysFields from "$lib/components/CardDaysFields.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import Select from "$lib/components/Select.svelte";
  import TextField from "$lib/components/TextField.svelte";

  let { open = $bindable(), account }: { open: boolean; account: AccountView | null } = $props();

  let name = $state("");
  let parentId = $state(0);
  let hidden = $state(false);
  let placeholder = $state(false);
  let closed = $state(false);
  let closingDay = $state(0);
  let dueDay = $state(0);
  let nameError = $state("");
  let formError = $state("");
  let deleteOpen = $state(false);

  // The form starts from the account being edited each time the dialog opens.
  $effect(() => {
    if (!open || !account) return;
    name = account.name;
    parentId = account.parentId;
    hidden = account.hidden;
    placeholder = account.placeholder;
    closed = account.closed;
    closingDay = account.closingDay;
    dueDay = account.dueDay;
    nameError = "";
    formError = "";
  });

  // Any account of the same type, except itself and what lies below it (that would be a loop).
  const parentOptions = $derived.by(() => {
    if (!account) return [];
    const list = accountState.list;
    const banned = subtreeIds(list, account.id);
    return list
      .filter((a) => a.type === account.type && !banned.has(a.id))
      .map((a) => ({ value: a.id, label: pathLabel(list, a.id) }));
  });

  const isCard = $derived(account?.subtype === "credit_card");

  async function save() {
    if (!account) return;
    nameError = "";
    formError = "";
    try {
      // Each change goes through the core's own checks, one at a time; the first refusal stops here
      // and is shown, and whatever already went through stays saved.
      if (name.trim() !== account.name) await AccountService.Rename(account.id, name);
      if (parentId !== account.parentId) await AccountService.Move(account.id, parentId);
      if (hidden !== account.hidden) await AccountService.SetHidden(account.id, hidden);
      if (placeholder !== account.placeholder) await AccountService.SetPlaceholder(account.id, placeholder);
      if (isCard && (closingDay !== account.closingDay || dueDay !== account.dueDay)) {
        await AccountService.SetCardSettings(account.id, closingDay, dueDay);
      }
      if (closed !== account.closed) await AccountService.SetClosed(account.id, closed);
      await accountState.refresh();
      toasts.push({ title: m.toast_account_saved(), tone: "success" });
    } catch (error) {
      const message = errorMessage(error);
      if (payloadOf(error)?.code.startsWith("account_name_")) nameError = message;
      else formError = message;
      accountState.refresh().catch(() => {});
      return false;
    }
  }

  function startDelete() {
    open = false;
    deleteError = "";
    deleteOpen = true;
  }

  let deleteError = $state("");

  async function remove() {
    if (!account) return;
    deleteError = "";
    const { id, name: accountName } = account;
    try {
      await AccountService.Delete(id);
      await accountState.refresh();
      toasts.push({ title: m.toast_account_deleted({ name: accountName }), tone: "success" });
    } catch (error) {
      deleteError = errorMessage(error);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={m.account_edit_title({ name: account?.name ?? "" })}
  confirmLabel={m.account_edit_save()}
  confirmDisabled={!name.trim()}
  onconfirm={save}
>
  <TextField
    label={m.account_edit_name_label()}
    error={nameError}
    bind:value={name}
    oninput={() => (nameError = "")}
    data-autofocus
    autocomplete="off"
  />
  <Select label={m.account_edit_where_label()} options={parentOptions} bind:value={parentId} />

  {#if isCard}
    <CardDaysFields bind:closingDay bind:dueDay />
  {/if}

  <div class="checks">
    <label class="fp-check"><input type="checkbox" bind:checked={hidden} />{m.account_edit_hidden()}</label>
    <label class="fp-check"><input type="checkbox" bind:checked={placeholder} />{m.account_edit_placeholder()}</label>
    <label class="fp-check"><input type="checkbox" bind:checked={closed} />{m.account_edit_closed()}</label>
  </div>

  {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}

  <div>
    <Button variant="ghost" onclick={startDelete}>{m.account_edit_delete()}</Button>
  </div>
</Dialog>

<Dialog
  bind:open={deleteOpen}
  tone="danger"
  title={m.account_delete_title({ name: account?.name ?? "" })}
  description={m.account_delete_text()}
  confirmLabel={m.account_delete_confirm()}
  onconfirm={remove}
>
  {#if deleteError}<p class="fp-hint fp-hint--error" role="alert">{deleteError}</p>{/if}
</Dialog>

<style>
  .checks {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
</style>
