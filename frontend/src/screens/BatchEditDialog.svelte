<script lang="ts">
  import { untrack } from "svelte";
  import { BatchService } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import { pathLabel, rootLabel } from "$lib/accounts";
  import { batchInput, emptyBatchForm, hasBatchChanges, NAMED_OFFENDERS, offendersOf, RECONCILED_CODE, type BatchForm } from "$lib/batch";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { cleanPayeeName, type PayeeSelection } from "$lib/payees";
  import { findTag, splitTagIds } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import Select from "$lib/components/Select.svelte";
  import type { SelectOption } from "$lib/components/Select.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import TextField from "$lib/components/TextField.svelte";
  import { formatCount, formatDate } from "$lib/format";

  interface Props {
    open: boolean;
    /** The register the selection is seen from (the "outra conta" is relative to it). */
    accountId: number;
    /** The selected transactions. */
    ids: readonly number[];
    /** Names a transaction for a refusal ("20/10/2026 · Almoço"); may look it up. */
    describe: (id: number) => Promise<string>;
    /** Called after the batch was applied. */
    onapplied: () => void;
    /** Called when the user takes the offending rows out of the selection. */
    onexclude: (ids: number[]) => void;
  }

  let { open = $bindable(), accountId, ids, describe, onapplied, onexclude }: Props = $props();

  let categoryIds = $state<number[]>([]);
  let clearCategory = $state(false);
  let addIds = $state<number[]>([]);
  let removeIds = $state<number[]>([]);
  /** The combined "add tags" picker hands back one list: a category to set plus other tags to add. */
  function setAdded(ids: number[]) {
    const split = splitTagIds(tagState.category, ids);
    categoryIds = split.categoryIds;
    addIds = split.otherIds;
  }
  let counterpartId = $state(0);
  let date = $state("");
  let description = $state("");
  let payee = $state.raw<PayeeSelection>(null);
  let clearPayee = $state(false);
  let confirmReconciled = $state(false);

  interface Refusal {
    code: string;
    message: string;
    names: string[];
    more: number;
    /** Set when every offender is listed, so they can be taken out of the selection. */
    excludable: number[] | null;
  }
  let refusal = $state<Refusal | null>(null);

  // A fresh form every time the dialog opens.
  $effect(() => {
    if (!open) return;
    untrack(() => {
      const blank = emptyBatchForm();
      categoryIds = [];
      clearCategory = blank.clearCategory;
      addIds = [];
      removeIds = [];
      counterpartId = blank.counterpartId;
      date = blank.date;
      description = blank.description;
      payee = blank.payee;
      clearPayee = blank.clearPayee;
      confirmReconciled = false;
      refusal = null;
      tagState.refresh().catch(() => {});
    });
  });

  const current = $derived<BatchForm>({
    categoryTagId: categoryIds[0] ?? 0,
    clearCategory,
    addTagIds: addIds,
    removeTagIds: removeIds,
    counterpartId,
    date,
    description,
    payee,
    clearPayee,
  });
  const changes = $derived(hasBatchChanges(current));

  const counterpartOptions = $derived<SelectOption[]>([
    { value: 0, label: m.batch_counterpart_keep() },
    ...accountState.list
      .filter((a) => !a.placeholder && !a.closed && a.id !== accountId && a.type !== "equity")
      .map((a) => ({ value: a.id, label: pathLabel(accountState.list, a.id), group: rootLabel(a.type) })),
  ]);

  const tagName = (id: number) => findTag(tagState.groups, id)?.tag.path ?? String(id);
  const accountName = (id: number) => pathLabel(accountState.list, id);

  /** What will change, one line per field the user filled. */
  const preview = $derived.by(() => {
    const f = current;
    const lines: string[] = [];
    if (f.clearCategory) lines.push(m.batch_preview_category_clear());
    else if (f.categoryTagId > 0) lines.push(m.batch_preview_category({ name: tagName(f.categoryTagId) }));
    if (f.addTagIds.length) lines.push(m.batch_preview_add_tags({ tags: f.addTagIds.map(tagName).join(", ") }));
    if (f.removeTagIds.length) lines.push(m.batch_preview_remove_tags({ tags: f.removeTagIds.map(tagName).join(", ") }));
    if (f.counterpartId > 0) lines.push(m.batch_preview_counterpart({ name: accountName(f.counterpartId) }));
    if (f.date) lines.push(m.batch_preview_date({ date: formatDate(f.date) }));
    if (f.description.trim()) lines.push(m.batch_preview_description({ text: cleanPayeeName(f.description) }));
    if (f.clearPayee) lines.push(m.batch_preview_payee_clear());
    else if (f.payee) {
      const name = cleanPayeeName(f.payee.name);
      lines.push(f.payee.id > 0 ? m.batch_preview_payee({ name }) : m.batch_preview_payee_new({ name }));
    }
    return lines;
  });

  async function refuse(error: unknown) {
    const payload = payloadOf(error);
    const named = offendersOf(payload?.params);
    const message = errorMessage(error);
    if (!payload || !named) {
      refusal = { code: payload?.code ?? "", message, names: [], more: 0, excludable: null };
      return;
    }
    const shown = named.ids.slice(0, NAMED_OFFENDERS);
    const names = await Promise.all(shown.map((id) => describe(id)));
    refusal = {
      code: payload.code,
      message,
      names,
      more: named.count - shown.length,
      excludable: payload.code !== RECONCILED_CODE && named.ids.length === named.count ? named.ids : null,
    };
  }

  async function apply(): Promise<boolean> {
    if (ids.length === 0 || !changes) return false;
    try {
      const result = await BatchService.Update([...ids], batchInput(current, accountId, confirmReconciled));
      toasts.push({ title: result.count === 1 ? m.batch_applied_one() : m.batch_applied({ count: formatCount(result.count) }), tone: "success" });
    } catch (error) {
      await refuse(error);
      return false;
    }
    refusal = null;
    onapplied();
    return true;
  }

  function exclude() {
    if (!refusal?.excludable) return;
    onexclude(refusal.excludable);
    refusal = null;
  }
</script>

<Dialog
  bind:open
  wide
  title={ids.length === 1 ? m.batch_edit_title_one() : m.batch_edit_title({ count: formatCount(ids.length) })}
  description={m.batch_edit_text()}
  confirmLabel={m.batch_apply({ count: formatCount(ids.length) })}
  confirmDisabled={!changes || ids.length === 0 || (refusal?.code === RECONCILED_CODE && !confirmReconciled)}
  onconfirm={apply}
>
  <div class="form">
    <div class="cols">
      <TagPicker
        label={m.batch_add_tags()}
        groups={tagState.groups}
        selected={[...categoryIds, ...addIds]}
        onchange={setAdded}
        multiple
        groupHeads={false}
        placeholder={m.batch_add_tags_placeholder()}
        allowCreate
        fallbackGroupName={m.tag_picker_default_group()}
      />
      <div class="pair">
        <TagPicker label={m.batch_remove_tags()} groups={tagState.others} bind:selected={removeIds} multiple placeholder={m.batch_tags_placeholder()} />
        <label class="fp-check"><input type="checkbox" bind:checked={clearCategory} onchange={() => clearCategory && (categoryIds = [])} />{m.batch_clear_category()}</label>
      </div>
    </div>
    <Select label={m.batch_counterpart()} options={counterpartOptions} bind:value={counterpartId} hint={m.batch_counterpart_hint()} />
    <div class="cols">
      <div class="fp-field">
        <label class="fp-label" for="batch-date">{m.batch_date()}</label>
        <div class="fp-control"><input id="batch-date" class="fp-input" type="date" bind:value={date} /></div>
        <span class="fp-hint">{m.batch_date_hint()}</span>
      </div>
      <TextField label={m.batch_description()} bind:value={description} hint={m.batch_description_hint()} autocomplete="off" />
    </div>
    <div class="pair">
      <PayeeField
        label={m.batch_payee()}
        bind:value={payee}
        allowCreate
        placeholder={m.batch_payee_placeholder()}
        disabled={clearPayee}
      />
      <label class="fp-check"><input type="checkbox" bind:checked={clearPayee} />{m.batch_clear_payee()}</label>
    </div>

    <section class="preview" aria-label={m.batch_preview_title()}>
      <h3 class="text-label">{m.batch_preview_title()}</h3>
      {#if preview.length}
        <ul>
          {#each preview as line (line)}<li>{line}</li>{/each}
        </ul>
      {:else}
        <p class="fp-muted">{m.batch_preview_empty()}</p>
      {/if}
    </section>

    {#if refusal}
      <div class="refusal" role="alert">
        <strong>{m.batch_refused_title()}</strong>
        <p>{refusal.message}</p>
        {#if refusal.names.length}
          <p class="fp-muted">{m.batch_refused_rows()}</p>
          <ul>
            {#each refusal.names as name, i (i)}<li>{name}</li>{/each}
            {#if refusal.more > 0}<li class="fp-muted">{m.batch_refused_more({ count: formatCount(refusal.more) })}</li>{/if}
          </ul>
        {/if}
        {#if refusal.code === RECONCILED_CODE}
          <label class="fp-check"><input type="checkbox" bind:checked={confirmReconciled} />{m.batch_confirm_reconciled()}</label>
        {/if}
        {#if refusal.excludable}
          <Button variant="secondary" size="sm" onclick={exclude}>{m.batch_exclude()}</Button>
        {/if}
      </div>
    {/if}
  </div>
</Dialog>

<style>
  .form {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    margin-top: var(--space-3);
  }
  .cols {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-3);
    align-items: start;
  }
  .pair {
    display: flex;
    align-items: flex-end;
    gap: var(--space-4);
    flex-wrap: wrap;
  }
  .pair > :first-child {
    flex: 1;
    min-width: 220px;
  }
  .pair .fp-check {
    min-height: var(--size-control);
  }
  .preview {
    background: var(--surface-sunken);
    border-radius: var(--radius-lg);
    padding: var(--space-3);
  }
  .preview h3 {
    margin: 0 0 var(--space-2);
  }
  .preview p {
    margin: 0;
  }
  ul {
    margin: 0;
    padding-left: 18px;
    font-size: 13px;
  }
  .refusal {
    background: var(--negative-soft);
    color: var(--ink);
    border-radius: var(--radius-lg);
    padding: var(--space-3);
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--space-2);
  }
  .refusal strong {
    color: var(--negative);
  }
  .refusal p {
    margin: 0;
    font-size: 13px;
  }
  @media (max-width: 640px) {
    .cols {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
