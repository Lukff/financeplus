<script lang="ts">
  import { untrack } from "svelte";
  import { PayeeService } from "$bindings";
  import type { PayeeItem } from "$bindings";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { MAX_PAYEE_NAME } from "$lib/payees";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import TextField from "$lib/components/TextField.svelte";

  interface Props {
    open: boolean;
    /** Set to rename this payee; otherwise a payee is created. */
    payee?: PayeeItem | null;
    /** Called after a successful save, so the screen reloads its list. */
    onsaved?: () => void;
  }

  let { open = $bindable(), payee = null, onsaved }: Props = $props();

  let name = $state("");
  let nameError = $state("");
  let formError = $state("");

  $effect(() => {
    if (!open) return;
    untrack(() => {
      name = payee?.name ?? "";
      nameError = formError = "";
    });
  });

  async function save(): Promise<boolean> {
    nameError = formError = "";
    const clean = name.trim();
    if (!clean) {
      nameError = errorMessage({ code: "payee_name_empty" });
      return false;
    }
    try {
      if (payee) {
        if (clean !== payee.name) await PayeeService.Rename(payee.id, clean);
        toasts.push({ title: m.payees_renamed({ name: clean }), tone: "success" });
      } else {
        await PayeeService.Create(clean);
        toasts.push({ title: m.payees_created({ name: clean }), tone: "success" });
      }
      onsaved?.();
      return true;
    } catch (error) {
      const code = payloadOf(error)?.code ?? "";
      if (code === "payee_name_empty" || code === "payee_name_taken" || code === "payee_name_too_long") nameError = errorMessage(error);
      else formError = errorMessage(error);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={payee ? m.payees_dialog_edit_title() : m.payees_dialog_new_title()}
  confirmLabel={payee ? m.payees_save() : m.payees_create()}
  onconfirm={save}
>
  <div class="form">
    <TextField label={m.payees_name()} bind:value={name} error={nameError} autocomplete="off" data-autofocus maxlength={MAX_PAYEE_NAME} />
    {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}
  </div>
</Dialog>

<style>
  .form {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
</style>
