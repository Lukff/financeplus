<script lang="ts">
  import Info from "@lucide/svelte/icons/info";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import type { ImportPlan } from "$bindings";
  import Amount from "$lib/components/Amount.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import { formatCount, formatDate, formatMoney } from "$lib/format";
  import { forecastLabel } from "$lib/importLabels";
  import { summaryNotes } from "$lib/importSummary";
  import type { ReviewSummary } from "$lib/importing";
  import { m } from "$lib/paraglide/messages";

  interface Props {
    plan: ImportPlan;
    summary: ReviewSummary;
    currency: string;
    missingCount: number;
    notes: Parameters<typeof summaryNotes>[1];
    /** Only what blocks the import, to leave the height to the view below. */
    compact?: boolean;
  }

  let { plan, summary, currency, missingCount, notes, compact = false }: Props = $props();

  const periodText = (from: string, to: string) =>
    from && to ? m.imp_period_range({ from: formatDate(from), to: formatDate(to) }) : "";
</script>

{#if !compact || missingCount > 0}
  <div class="fp-card summary" aria-label={m.imp_review_title()}>
    {#if !compact}
      <dl class="facts">
        <div>
          <dt class="fp-card-label">{m.imp_sum_create()}</dt>
          <dd data-testid="sum-create">{formatCount(summary.create)}</dd>
        </div>
        <div>
          <dt class="fp-card-label">{m.imp_sum_in()}</dt>
          <dd>
            <Amount tone="income" text={formatMoney(summary.inflow, currency, { sign: true })} data-testid="sum-in" />
          </dd>
        </div>
        <div>
          <dt class="fp-card-label">{m.imp_sum_out()}</dt>
          <dd><Amount value={summary.outflow} {currency} data-testid="sum-out" /></dd>
        </div>
        <div>
          <dt class="fp-card-label">{m.imp_sum_period()}</dt>
          <dd>{periodText(plan.periodStart, plan.periodEnd)}</dd>
        </div>
      </dl>
      {#each summaryNotes(summary, notes) as note (note.id)}
        <p class="fp-muted line" data-testid="sum-{note.id}">{note.text}</p>
      {/each}
      {#if plan.balance}
        {@const b = plan.balance}
        {#if b.difference === 0}
          <p class="fp-muted line" data-testid="balance-check">
            {m.imp_balance_ok({
              statement: formatMoney(b.statementBalance, currency),
              date: formatDate(b.date),
            })}
          </p>
        {:else}
          <p class="fp-muted line" data-testid="balance-check">
            {m.imp_balance_diff({
              date: formatDate(b.date),
              statement: formatMoney(b.statementBalance, currency),
              ledger: formatMoney(b.ledgerBalance, currency),
              difference: formatMoney(Math.abs(b.difference), currency),
            })}
          </p>
        {/if}
      {/if}
    {/if}
    {#if missingCount > 0}
      <div class="note note--warning" role="status" data-testid="missing-amounts-warning">
        <TriangleAlert class="fp-ico" aria-hidden="true" />
        <p>
          {missingCount === 1
            ? m.imp_main_amount_missing_summary_one()
            : m.imp_main_amount_missing_summary({ count: formatCount(missingCount) })}
        </p>
      </div>
    {/if}
    {#if !compact}
      {#if (plan.overdueForecasts ?? []).length > 0}
        <div class="note note--info" role="status" data-testid="overdue-forecasts">
          <Info class="fp-ico" aria-hidden="true" />
          <div>
            <p><strong>{m.imp_overdue_title()}</strong></p>
            <p>{m.imp_overdue_text()}</p>
            <ul>
              {#each plan.overdueForecasts ?? [] as c (c.transactionId)}
                <li data-testid="overdue-forecast">
                  {forecastLabel(c, currency)}
                  <Badge tone="negative">{m.sched_overdue()}</Badge>
                </li>
              {/each}
            </ul>
          </div>
        </div>
      {/if}
      {#if plan.sameFileBatchId > 0}
        <div class="note note--info" role="status" data-testid="same-file">
          <Info class="fp-ico" aria-hidden="true" />
          <p>{m.imp_same_file()}</p>
        </div>
      {/if}
    {/if}
  </div>
{/if}

<style>
  .summary .line {
    margin: var(--space-2) 0 0;
  }
</style>
