<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { tick, untrack } from "svelte";
  import { RuleService } from "$bindings";
  import type { Rule, RulePreview } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { counterpartOptions } from "$lib/importTransfers";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import {
    emptyForm,
    formFromRule,
    hasCondition,
    inputFromForm,
    mayContinue,
    type RuleAction,
    type RuleForm,
  } from "$lib/rules";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import Segment from "$lib/components/Segment.svelte";
  import Select from "$lib/components/Select.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import TextField from "$lib/components/TextField.svelte";

  interface Props {
    open: boolean;
    rule?: Rule | null;
    /** Prefilled form when creating from an offered correction. */
    initial?: RuleForm | null;
    onsaved?: () => void;
  }

  let { open = $bindable(), rule = null, initial = null, onsaved }: Props = $props();

  let form = $state<RuleForm>(emptyForm());
  // The native selects hold strings or numbers; the typed form is built from them.
  let op = $state<string | number>("contains");
  let direction = $state<string | number>("");
  let account = $state<string | number>(0);
  let counterpart = $state<string | number>(0);
  let nameError = $state("");
  let textError = $state("");
  let amountError = $state("");
  let counterpartError = $state("");
  let formError = $state("");
  let preview = $state.raw<RulePreview | null>(null);
  let previewing = $state(false);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      form = rule ? formFromRule(rule) : initial ? ($state.snapshot(initial) as RuleForm) : emptyForm();
      op = form.descriptionOp;
      direction = form.direction;
      account = form.accountId;
      counterpart = form.counterpartId;
      nameError = textError = amountError = counterpartError = formError = "";
      preview = null;
      accountState.refresh().catch(logFailure);
      tagState.refresh().catch(logFailure);
    });
  });

  const opOptions = $derived([
    { value: "", label: m.rules_op_none() },
    { value: "contains", label: m.rules_op_contains() },
    { value: "starts_with", label: m.rules_op_starts_with() },
    { value: "equals", label: m.rules_op_equals() },
  ]);
  const directionOptions = $derived([
    { value: "", label: m.rules_direction_any() },
    { value: "out", label: m.rules_direction_out() },
    { value: "in", label: m.rules_direction_in() },
  ]);
  const accountOptions = $derived([
    { value: 0, label: m.rules_account_any() },
    ...accountState.list
      .filter(
        (a) =>
          (a.type === "asset" || a.type === "liability") && !a.placeholder && (!a.closed || a.id === form.accountId),
      )
      .map((a) => ({ value: a.id, label: displayName(a) })),
  ]);
  const current = $derived<RuleForm>({
    ...form,
    descriptionOp: String(op) as RuleForm["descriptionOp"],
    direction: String(direction) as RuleForm["direction"],
    accountId: Number(account),
    counterpartId: Number(counterpart),
  });
  const continueAllowed = $derived(mayContinue(current));

  const actionOptions = $derived([
    { value: "classify", label: m.rules_action_classify() },
    { value: "transfer", label: m.rules_action_transfer() },
  ]);
  const counterpartLabel = $derived(
    current.direction === "in"
      ? m.entry_from_income()
      : current.direction === "out"
        ? m.entry_to()
        : m.rules_counterpart_any(),
  );
  const counterpartChoices = $derived(counterpartOptions(accountState.list, current.accountId, current.counterpartId));

  const conditions = $derived(open ? inputFromForm(current).conditions : null);
  const conditionsKey = $derived(JSON.stringify(conditions));
  $effect(() => {
    void conditionsKey;
    const c = untrack(() => conditions);
    if (!c || !hasCondition(untrack(() => current))) {
      preview = null;
      previewing = false;
      return;
    }
    previewing = true;
    const timer = setTimeout(async () => {
      try {
        const result = await RuleService.Preview(c);
        if (JSON.stringify(c) === untrack(() => conditionsKey)) preview = result;
      } catch {
        preview = null;
      } finally {
        previewing = false;
      }
    }, 200);
    return () => clearTimeout(timer);
  });

  const accountName = (id: number) => {
    const a = accountState.list.find((x) => x.id === id);
    return a ? displayName(a) : "";
  };

  const NAME_CODES = ["rule_name_empty", "rule_name_too_long"];
  const TEXT_CODES = ["rule_description_empty", "rule_description_too_long", "rule_description_op_invalid"];
  const COUNTERPART_CODES = ["rule_counterpart_invalid", "rule_counterpart_same_account"];

  let body = $state<HTMLElement>();

  // The dialog body scrolls, so the message of a refused save may be out of view.
  async function revealError() {
    await tick();
    const field = body?.querySelector<HTMLElement>('[aria-invalid="true"]');
    if (field) field.focus();
    else body?.querySelector('[role="alert"]')?.scrollIntoView({ block: "nearest" });
  }

  async function save(): Promise<boolean> {
    nameError = textError = amountError = counterpartError = formError = "";
    const input = inputFromForm(current);
    try {
      if (rule) await RuleService.Update(rule.id, input);
      else await RuleService.Create(input);
      toasts.push({ title: rule ? m.rules_updated() : m.rules_created(), tone: "success" });
      onsaved?.();
      return true;
    } catch (error) {
      const code = payloadOf(error)?.code ?? "";
      if (NAME_CODES.includes(code)) nameError = errorMessage(error);
      else if (TEXT_CODES.includes(code)) textError = errorMessage(error);
      else if (code === "rule_amount_range_invalid") amountError = errorMessage(error);
      else if (COUNTERPART_CODES.includes(code)) counterpartError = errorMessage(error);
      else if (code === "rule_no_actions" && current.action === "transfer")
        counterpartError = m.rules_counterpart_missing();
      else formError = errorMessage(error);
      void revealError();
      return false;
    }
  }
</script>

<Dialog
  bind:open
  wide
  title={rule ? m.rules_dialog_edit_title() : m.rules_dialog_new_title()}
  confirmLabel={rule ? m.rules_save() : m.rules_create()}
  onconfirm={save}
>
  <div class="fp-stack" bind:this={body}>
    <TextField
      label={m.rules_name()}
      bind:value={form.name}
      hint={m.rules_name_hint()}
      error={nameError}
      autocomplete="off"
      data-autofocus
    />

    <fieldset>
      <legend class="fp-card-label">{m.rules_conditions()}</legend>
      <p class="fp-hint">{m.rules_conditions_hint()}</p>
      <div class="grid">
        <Select label={m.rules_text_op()} options={opOptions} bind:value={op} />
        {#if current.descriptionOp}
          <TextField
            label={m.rules_text()}
            bind:value={form.description}
            hint={m.rules_text_hint()}
            error={textError}
            autocomplete="off"
          />
        {/if}
      </div>
      <div class="grid">
        <PayeeField
          label={m.rules_payee_cond()}
          bind:value={form.payee}
          placeholder={m.rules_payee_cond_placeholder()}
        />
        <Select label={m.rules_account()} options={accountOptions} bind:value={account} />
      </div>
      <div class="grid three">
        <Select label={m.rules_direction()} options={directionOptions} bind:value={direction} />
        <MoneyInput label={m.rules_amount_min()} bind:value={form.amountMin} error={amountError} />
        <MoneyInput label={m.rules_amount_max()} bind:value={form.amountMax} hint={m.rules_amount_hint()} />
      </div>
    </fieldset>

    <fieldset>
      <legend class="fp-card-label">{m.rules_actions()}</legend>
      <Segment
        label={m.rules_action_label()}
        options={actionOptions}
        bind:value={() => form.action, (value) => (form.action = value as RuleAction)}
      />
      {#if form.action === "transfer"}
        <div class="grid">
          <Select
            label={counterpartLabel}
            options={counterpartChoices}
            bind:value={() => counterpart, (value) => ((counterpart = value), (counterpartError = ""))}
            error={counterpartError}
          />
        </div>
        <span class="fp-hint">{m.rules_counterpart_hint()}</span>
      {:else}
        <div class="grid">
          <TagPicker
            label={m.rules_tags()}
            bind:selected={form.tagIds}
            multiple
            placeholder={m.rules_tags_placeholder()}
            emptyText={m.imp_tags_empty()}
            allowCreate
          />
          <PayeeField
            label={m.rules_set_payee()}
            bind:value={form.setPayee}
            placeholder={m.rules_set_payee_placeholder()}
          />
        </div>
        <label class="fp-check">
          <input type="checkbox" bind:checked={form.continue} disabled={!continueAllowed} />{m.rules_continue()}
        </label>
        <span class="fp-hint">{m.rules_continue_hint()}</span>
      {/if}
      <label class="fp-check"><input type="checkbox" bind:checked={form.enabled} />{m.rules_enabled()}</label>
    </fieldset>

    <section class="preview" aria-live="polite" data-testid="rule-preview">
      <h3 class="fp-card-label">{m.rules_preview_title()}</h3>
      {#if !hasCondition(current)}
        <p class="fp-muted">{m.rules_preview_need_condition()}</p>
      {:else if previewing && !preview}
        <p class="fp-muted">{m.rules_preview_loading()}</p>
      {:else if preview}
        <p data-testid="rule-preview-count">
          {#if preview.count === 0}
            {m.rules_preview_zero()}
          {:else if preview.count === 1}
            {m.rules_preview_one()}
          {:else if preview.count > (preview.recent?.length ?? 0)}
            {m.rules_preview_many({ count: String(preview.count) })}
          {:else}
            {m.rules_preview_some({ count: String(preview.count) })}
          {/if}
        </p>
        {#if (preview.recent?.length ?? 0) > 0}
          <ul class="matches">
            {#each preview.recent ?? [] as hit (hit.transactionId)}
              <li>
                <span class="fp-tnum fp-muted">{formatDate(hit.date)}</span>
                <span class="mdesc" title={hit.description}>{hit.description}</span>
                {#if hit.accountId}<span class="fp-muted macc">{accountName(hit.accountId)}</span>{/if}
                <span class={["fp-num fp-amount", hit.amount > 0 && "fp-amount--income"]}
                  >{formatBRL(hit.amount, { symbol: false, sign: true })}</span
                >
              </li>
            {/each}
          </ul>
        {/if}
      {/if}
    </section>

    {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}
  </div>
</Dialog>

<style>
  fieldset {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0;
    margin-bottom: var(--space-1);
  }
  fieldset > .fp-hint {
    margin: 0;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-3);
    align-items: start;
  }
  .grid.three {
    grid-template-columns: auto repeat(2, minmax(0, 1fr));
  }
  .preview {
    padding: var(--space-3);
    border-radius: var(--radius-md);
    background: var(--surface-sunken);
    font-size: 0.8125rem;
  }
  .preview h3 {
    margin: 0 0 var(--space-1);
  }
  .preview p {
    margin: 0;
  }
  .matches {
    list-style: none;
    margin: var(--space-2) 0 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .matches li {
    display: grid;
    grid-template-columns: 76px minmax(0, 1fr) auto auto;
    gap: var(--space-2);
    align-items: baseline;
  }
  .mdesc,
  .macc {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .macc {
    max-width: 140px;
  }
</style>
