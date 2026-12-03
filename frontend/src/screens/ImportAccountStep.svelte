<script lang="ts">
  import Landmark from "@lucide/svelte/icons/landmark";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import type { ImportFile } from "$bindings";
  import Button from "$lib/components/Button.svelte";
  import Card from "$lib/components/Card.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import Select from "$lib/components/Select.svelte";
  import { formatCount, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import NewAccountDialog from "./NewAccountDialog.svelte";

  interface Props {
    fileName: string;
    info: ImportFile["statement"];
    dragging: boolean;
    kind: string;
    kindLabel: string;
    noAccount: boolean;
    accountOptions: { value: number; label: string; group?: string }[];
    accountId: number | string;
    suggested: boolean;
    mismatch: boolean;
    confirmKind: boolean;
    readError: { file: string; message: string } | null;
    planning: boolean;
    oncancel: () => void;
    onstart: () => void;
  }

  let {
    fileName,
    info,
    dragging,
    kind,
    kindLabel,
    noAccount,
    accountOptions,
    accountId = $bindable(),
    suggested,
    mismatch,
    confirmKind = $bindable(),
    readError,
    planning,
    oncancel,
    onstart,
  }: Props = $props();

  let creating = $state(false);

  /** A new account that cannot take a statement (an income source) is not selected. */
  function choose(id: number) {
    if (accountOptions.some((o) => o.value === id)) accountId = id;
  }

  const periodText = (from: string, to: string) =>
    from && to ? m.imp_period_range({ from: formatDate(from), to: formatDate(to) }) : "";
</script>

<div class={["fp-card file", dragging && "dragging"]}>
  <h2 class="fp-card-title">{m.imp_file_title()}</h2>
  <dl class="facts">
    <div>
      <dt class="fp-card-label">{m.imp_file_name()}</dt>
      <dd data-testid="file-name">{fileName}</dd>
    </div>
    <div>
      <dt class="fp-card-label">{m.imp_file_source()}</dt>
      <dd data-testid="file-source">{info.sourceName}</dd>
    </div>
    <div>
      <dt class="fp-card-label">{m.imp_file_kind()}</dt>
      <dd>{kindLabel}</dd>
    </div>
    <div>
      <dt class="fp-card-label">{m.imp_file_period()}</dt>
      <dd>{periodText(info.periodStart, info.periodEnd)}</dd>
    </div>
    <div>
      <dt class="fp-card-label">{m.imp_file_lines()}</dt>
      <dd>{formatCount(info.lineCount)}</dd>
    </div>
  </dl>
</div>

{#if noAccount}
  <Card center>
    <EmptyState
      icon={Landmark}
      title={kind === "credit_card" ? m.imp_no_account_card() : m.imp_no_account_bank()}
      actions={[{ label: m.imp_create_account(), variant: "primary", onclick: () => (creating = true) }]}
    />
  </Card>
{:else}
  <div class="fp-card pickaccount">
    <Select
      label={m.imp_account_label()}
      options={accountOptions}
      bind:value={accountId}
      hint={suggested ? m.imp_account_suggested() : m.imp_account_hint()}
    />
    {#if mismatch}
      <div class="note note--warning" role="alert">
        <TriangleAlert class="fp-ico" aria-hidden="true" />
        <div>
          <p>{m.imp_kind_warning({ kind: kindLabel })}</p>
          <label class="fp-check"><input type="checkbox" bind:checked={confirmKind} />{m.imp_kind_confirm()}</label>
        </div>
      </div>
    {/if}
  </div>
{/if}
{#if readError}
  <div class="fp-hint fp-hint--error problem" role="alert" data-testid="read-error">
    <TriangleAlert class="fp-ico" aria-hidden="true" />
    <div><strong>{m.imp_read_error_title({ file: readError.file })}</strong><br />{readError.message}</div>
  </div>
{/if}
<NewAccountDialog
  bind:open={creating}
  initialKind={kind === "credit_card" ? "credit_card" : "checking"}
  initialCurrency={info.currency}
  oncreated={choose}
/>
<div class="fp-actions">
  <Button variant="ghost" onclick={oncancel}>{m.imp_cancel()}</Button>
  <Button variant="primary" disabled={!Number(accountId) || (mismatch && !confirmKind) || planning} onclick={onstart}>
    {planning ? m.imp_checking() : m.imp_review()}
  </Button>
</div>
