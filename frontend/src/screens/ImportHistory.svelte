<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import BackLink from "$lib/components/BackLink.svelte";
  import TextLink from "$lib/components/TextLink.svelte";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import FileQuestion from "@lucide/svelte/icons/file-question";
  import History from "@lucide/svelte/icons/history";
  import Undo2 from "@lucide/svelte/icons/undo-2";
  import { ImportService } from "$bindings";
  import type { ImportBatchDetail, ImportBatchLine, ImportBatchSummary } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatCount, formatDate, formatTimestampDate } from "$lib/format";
  import { historyPath, lineRegisterPath, lineResult, resultBadgeTone } from "$lib/importing";
  import { m } from "$lib/paraglide/messages";
  import { registerPath } from "$lib/register";
  import { router } from "$lib/router.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import ImportUndoDialog from "./ImportUndoDialog.svelte";

  interface Props {
    /** The batch to show (`?lote=`), 0 for the list. */
    batchId: number;
  }

  let { batchId }: Props = $props();

  let batches = $state<ImportBatchSummary[] | null>(null);
  let detail = $state<ImportBatchDetail | null>(null);
  let notFound = $state(false);
  let loadError = $state("");
  let undoOpen = $state(false);

  async function load(id: number) {
    loadError = "";
    notFound = false;
    try {
      if (id > 0) {
        detail = null;
        const d = await ImportService.Batch(id);
        if (id === batchId) detail = d;
      } else {
        batches = (await ImportService.History()) ?? [];
      }
    } catch (error) {
      if (payloadOf(error)?.code === "import_batch_not_found") notFound = true;
      else loadError = errorMessage(error);
    }
  }

  $effect(() => {
    load(batchId);
  });

  const plural = (n: number, one: () => string, many: (p: { count: string }) => string) =>
    n === 1 ? one() : many({ count: formatCount(n) });
  const periodText = (from: string, to: string) =>
    from && to ? m.imp_period_range({ from: formatDate(from), to: formatDate(to) }) : "";

  function counts(b: ImportBatchSummary): string {
    return [
      (b.created > 0 || b.linked + b.matched === 0) && plural(b.created, m.imp_hist_created_one, m.imp_hist_created),
      b.linked > 0 && plural(b.linked, m.imp_hist_linked_one, m.imp_hist_linked),
      b.matched > 0 && plural(b.matched, m.imp_hist_matched_one, m.imp_hist_matched),
      b.duplicate > 0 && plural(b.duplicate, m.imp_hist_duplicate_one, m.imp_hist_duplicate),
      b.skipped > 0 && plural(b.skipped, m.imp_hist_skipped_one, m.imp_hist_skipped),
    ]
      .filter(Boolean)
      .join(" · ");
  }

  const resultLabel: Record<ReturnType<typeof lineResult>, () => string> = {
    created: m.imp_outcome_created,
    linked: m.imp_outcome_linked,
    matched: m.imp_outcome_matched,
    duplicate: m.imp_outcome_duplicate,
    skipped: m.imp_outcome_skipped,
  };

  const lines = $derived(
    detail ? [...(detail.lines ?? [])].sort((a, b) => b.date.localeCompare(a.date) || a.lineNo - b.lineNo) : [],
  );

  function amountTone(b: ImportBatchSummary, line: ImportBatchLine): "income" | "transfer" | undefined {
    const result = lineResult(line);
    if (b.undone || result === "duplicate" || result === "skipped" || result === "linked" || result === "matched")
      return "transfer";
    return line.amount > 0 ? "income" : undefined;
  }

  function undone() {
    accountState.refresh().catch(logFailure);
    load(batchId);
  }
</script>

{#if batchId > 0}
  <div class="history">
    <BackLink to={m.imp_tab_history()} label={m.imp_hist_back()} onclick={() => router.go(historyPath())} />
    {#if notFound}
      <div class="fp-card fp-card--center">
        <EmptyState
          icon={FileQuestion}
          tone="neutral"
          title={m.imp_hist_not_found_title()}
          text={m.imp_hist_not_found_text()}
        />
      </div>
    {:else if loadError}
      <div class="fp-hint fp-hint--error" role="alert">{loadError}</div>
    {:else if !detail}
      <p class="fp-muted">{m.imp_history_loading()}</p>
    {:else}
      {@const b = detail.batch}
      <div class="fp-card head" data-testid="batch-head">
        <div class="titlerow">
          <div class="title">
            <h2 class="fp-card-title">{b.fileName}</h2>
            <span class="fp-muted"
              >{m.imp_hist_meta({ source: b.sourceName, date: formatTimestampDate(b.createdAt) })}</span
            >
          </div>
          {#if b.undone}
            <Badge data-testid="batch-undone">{m.imp_hist_undone()}</Badge>
          {:else}
            <span class="fp-row">
              {#if b.created > 0}
                <a class="fp-btn fp-btn--secondary" href={`#${registerPath(b.accountId, { batchId: b.id })}`}
                  >{m.imp_hist_view_register()}</a
                >
              {/if}
              <Button variant="danger" icon={Undo2} onclick={() => (undoOpen = true)}>{m.imp_hist_undo()}</Button>
            </span>
          {/if}
        </div>
        <dl class="facts">
          <div>
            <dt class="fp-card-label">{m.imp_hist_col_account()}</dt>
            <dd>{b.accountName}</dd>
          </div>
          <div>
            <dt class="fp-card-label">{m.imp_hist_col_period()}</dt>
            <dd>{periodText(b.periodStart, b.periodEnd)}</dd>
          </div>
          <div>
            <dt class="fp-card-label">{m.imp_hist_col_result()}</dt>
            <dd data-testid="batch-counts">{counts(b)}</dd>
          </div>
        </dl>
        {#if b.undone}
          <p class="fp-muted undone-note">{m.imp_hist_undone_on({ date: formatTimestampDate(b.undoneAt) })}</p>
        {/if}
      </div>

      <div class="fp-card fp-table-card list lines" role="region" aria-label={m.imp_hist_lines_label()}>
        <div class="fp-table" role="table">
          <div class="fp-tr fp-tr--head row-head" role="row">
            <span role="columnheader">{m.imp_col_date()}</span>
            <span role="columnheader">{m.imp_col_description()}</span>
            <span role="columnheader" class="fp-num">{m.imp_col_amount()}</span>
            <span role="columnheader">{m.imp_hist_col_outcome()}</span>
            <span role="columnheader"><span class="fp-sr">{m.imp_hist_view_register()}</span></span>
          </div>
          {#each lines as line (line.lineNo)}
            {@const result = lineResult(line)}
            {@const href = lineRegisterPath(b, line, registerPath)}
            <div class="fp-tr fp-tr--body row" role="row" data-result={result}>
              <span role="cell" class="fp-tnum">{formatDate(line.date)}</span>
              <span role="cell" class="desc">
                <span class="dtext" title={line.description}>{line.description}</span>
                {#if !b.undone && result === "created" && !line.transactionId}
                  <span class="fp-muted hint">{m.imp_hist_line_gone()}</span>
                {/if}
              </span>
              <Amount
                role="cell"
                class="fp-num"
                tone={amountTone(b, line)}
                text={formatBRL(line.amount, { symbol: false, sign: true })}
              />
              <span role="cell"><Badge tone={resultBadgeTone(result)}>{resultLabel[result]()}</Badge></span>
              <span role="cell" class="open">
                {#if href}
                  <a
                    class="fp-btn fp-btn--ghost fp-btn--sm iconlink"
                    href={`#${href}`}
                    aria-label={m.imp_hist_line_open({ description: line.description })}
                    title={m.imp_hist_view_register()}
                  >
                    <ExternalLink class="fp-ico" aria-hidden="true" />
                  </a>
                {/if}
              </span>
            </div>
          {/each}
        </div>
      </div>
      <ImportUndoDialog bind:open={undoOpen} batch={b} ondone={undone} />
    {/if}
  </div>
{:else if loadError}
  <div class="fp-hint fp-hint--error" role="alert">{loadError}</div>
{:else if batches === null}
  <p class="fp-muted">{m.imp_history_loading()}</p>
{:else if batches.length === 0}
  <div class="fp-card fp-card--center">
    <EmptyState
      icon={History}
      title={m.imp_history_empty_title()}
      text={m.imp_history_empty_text()}
      actions={[{ label: m.imp_history_empty_action(), variant: "primary", onclick: () => router.go("/importar") }]}
    />
  </div>
{:else}
  <div class="history">
    <div class="fp-card fp-table-card list batches" role="region" aria-label={m.imp_history_list_label()}>
      <div class="fp-table" role="table">
        <div class="fp-tr fp-tr--head row-head" role="row">
          <span role="columnheader">{m.imp_hist_col_date()}</span>
          <span role="columnheader">{m.imp_hist_col_file()}</span>
          <span role="columnheader">{m.imp_hist_col_account()}</span>
          <span role="columnheader">{m.imp_hist_col_period()}</span>
          <span role="columnheader">{m.imp_hist_col_result()}</span>
        </div>
        {#each batches as b (b.id)}
          <!-- The file name is the link; a click anywhere on the row does the same. -->
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_interactive_supports_focus -->
          <div
            class={["fp-tr fp-tr--body row", b.undone && "is-undone"]}
            role="row"
            data-batch={b.id}
            onclick={() => router.go(historyPath(b.id))}
          >
            <span role="cell" class="fp-tnum">{formatTimestampDate(b.createdAt)}</span>
            <span role="cell" class="file">
              <TextLink
                tone="name"
                truncate
                href={`#${historyPath(b.id)}`}
                aria-label={m.imp_hist_open_aria({ file: b.fileName })}
                onclick={(e) => e.stopPropagation()}>{b.fileName}</TextLink
              >
              <span class="fp-muted hint">{b.sourceName}</span>
            </span>
            <span role="cell" class="account" title={b.accountName}>{b.accountName}</span>
            <span role="cell" class="fp-tnum period">{periodText(b.periodStart, b.periodEnd)}</span>
            <span role="cell" class="result">
              <span>{counts(b)}</span>
              {#if b.undone}<Badge>{m.imp_hist_undone()}</Badge>{/if}
            </span>
          </div>
        {/each}
      </div>
    </div>
  </div>
{/if}

<style>
  .history {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    container: imphist / inline-size;
  }
  .head {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .titlerow {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--space-2) var(--space-4);
  }
  .title {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .title h2 {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-8);
    margin: 0;
  }
  .facts > div {
    min-width: 0;
  }
  .facts dd {
    margin: 0;
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  .undone-note {
    margin: 0;
    font-size: 0.8125rem;
  }
  .batches {
    --cols: 96px minmax(0, 1.3fr) minmax(0, 1fr) 176px minmax(0, 1.2fr);
  }
  .lines {
    --cols: 84px minmax(0, 1fr) 112px 150px 36px;
  }
  .row {
    height: auto;
    min-height: var(--size-row);
    padding-top: var(--space-1);
    padding-bottom: var(--space-1);
    align-items: start;
    line-height: 1.5rem;
  }
  .batches .row {
    cursor: pointer;
  }
  .row > * {
    white-space: normal;
    overflow: visible;
  }
  .is-undone .file :global(.link),
  .is-undone .account,
  .is-undone .period {
    color: var(--ink-muted);
  }
  .file,
  .desc,
  .result {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
  }
  .account {
    overflow-wrap: anywhere;
  }
  .dtext {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .hint {
    font-size: 0.75rem;
    line-height: 1rem;
    font-weight: 600;
  }
  .open {
    display: flex;
    justify-content: flex-end;
  }
  .iconlink {
    padding: 0 6px;
  }
  @container imphist (max-width: 719px) {
    .batches {
      --cols: minmax(0, 1fr) auto;
    }
    .batches .row-head,
    .lines .row-head {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
      padding: 0;
    }
    .batches .row {
      grid-template-areas:
        "file date"
        "account account"
        "period period"
        "result result";
      row-gap: 2px;
      padding-top: var(--space-2);
      padding-bottom: var(--space-2);
    }
    .batches .row > :nth-child(1) {
      grid-area: date;
    }
    .batches .row > :nth-child(2) {
      grid-area: file;
    }
    .batches .row > :nth-child(3) {
      grid-area: account;
    }
    .batches .row > :nth-child(4) {
      grid-area: period;
    }
    .batches .row > :nth-child(5) {
      grid-area: result;
    }
    .lines {
      --cols: minmax(0, 1fr) auto 36px;
    }
    .lines .row {
      grid-template-areas:
        "date amount open"
        "desc desc open"
        "result result open";
      row-gap: 2px;
      padding-top: var(--space-2);
      padding-bottom: var(--space-2);
    }
    .lines .row > :nth-child(1) {
      grid-area: date;
    }
    .lines .row > :nth-child(2) {
      grid-area: desc;
    }
    .lines .row > :nth-child(3) {
      grid-area: amount;
    }
    .lines .row > :nth-child(4) {
      grid-area: result;
    }
    .lines .row > :nth-child(5) {
      grid-area: open;
    }
  }
</style>
