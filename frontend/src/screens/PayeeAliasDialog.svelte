<script lang="ts">
  import { untrack } from "svelte";
  import { PayeeService } from "$bindings";
  import type { PayeeAlias } from "$bindings";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import type { PayeeSelection } from "$lib/payees";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import Select from "$lib/components/Select.svelte";
  import TextField from "$lib/components/TextField.svelte";

  interface Props {
    open: boolean;
    /** Set to edit this alias; otherwise one is created. */
    alias?: PayeeAlias | null;
    /** Called after a successful save, so the screen reloads its list. */
    onsaved?: () => void;
  }

  let { open = $bindable(), alias = null, onsaved }: Props = $props();

  let pattern = $state("");
  let matchType = $state<number | string>("equals");
  let payee = $state<PayeeSelection>(null);
  let patternError = $state("");
  let payeeError = $state("");
  let formError = $state("");

  const matchOptions = $derived([
    { value: "equals", label: m.payees_alias_match_equals() },
    { value: "starts_with", label: m.payees_alias_match_starts_with() },
    { value: "contains", label: m.payees_alias_match_contains() },
  ]);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      pattern = alias?.pattern ?? "";
      matchType = alias?.matchType ?? "equals";
      payee = alias ? { id: alias.payeeId, name: alias.payeeName } : null;
      patternError = payeeError = formError = "";
    });
  });

  const PATTERN_CODES = ["payee_alias_pattern_empty", "payee_alias_pattern_too_long", "payee_alias_exists", "payee_alias_match_invalid"];

  async function save(): Promise<boolean> {
    patternError = payeeError = formError = "";
    if (!payee || payee.id <= 0) {
      payeeError = m.payees_alias_payee_missing();
      return false;
    }
    const input = { pattern, matchType: String(matchType), payeeId: payee.id };
    try {
      if (alias) await PayeeService.UpdateAlias(alias.id, input);
      else await PayeeService.CreateAlias(input);
      toasts.push({ title: alias ? m.payees_alias_updated() : m.payees_alias_created(), tone: "success" });
      onsaved?.();
      return true;
    } catch (error) {
      const code = payloadOf(error)?.code ?? "";
      if (PATTERN_CODES.includes(code)) patternError = errorMessage(error);
      else if (code === "payee_not_found") payeeError = errorMessage(error);
      else formError = errorMessage(error);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={alias ? m.payees_alias_dialog_edit_title() : m.payees_alias_dialog_new_title()}
  confirmLabel={alias ? m.payees_alias_save() : m.payees_alias_create()}
  onconfirm={save}
>
  <div class="form">
    <TextField label={m.payees_alias_text()} bind:value={pattern} hint={m.payees_alias_text_hint()} error={patternError} autocomplete="off" data-autofocus />
    <Select label={m.payees_alias_match()} options={matchOptions} bind:value={matchType} />
    <div>
      <PayeeField label={m.payees_alias_payee()} bind:value={payee} placeholder={m.payees_alias_payee_placeholder()} />
      {#if payeeError}<p class="fp-hint fp-hint--error" role="alert">{payeeError}</p>{/if}
    </div>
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
