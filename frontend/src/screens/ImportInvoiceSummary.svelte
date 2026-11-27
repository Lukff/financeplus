<script lang="ts">
  import Info from "@lucide/svelte/icons/info";
  import Amount from "$lib/components/Amount.svelte";
  import type { ImportCardInvoice } from "$bindings";
  import { formatCount, formatDate, formatMoney } from "$lib/format";
  import { m } from "$lib/paraglide/messages";

  interface Props {
    invoice: ImportCardInvoice;
    currency: string;
  }

  let { invoice: inv, currency }: Props = $props();

  function chargeLabel(chargeKind: string): string {
    if (chargeKind === "interest") return m.imp_invoice_only_interest();
    if (chargeKind === "late_fees") return m.imp_invoice_only_late_fees();
    return m.imp_invoice_only_fees();
  }
</script>

<div class="fp-card summary invoice" data-testid="invoice-summary">
  <h2 class="fp-card-title">{m.imp_invoice_title()}</h2>
  <dl class="facts">
    {#if inv.closingDate}<div>
        <dt class="fp-card-label">{m.imp_invoice_closing()}</dt>
        <dd data-testid="invoice-closing">{formatDate(inv.closingDate)}</dd>
      </div>{/if}
    {#if inv.dueDate}<div>
        <dt class="fp-card-label">{m.imp_invoice_due()}</dt>
        <dd data-testid="invoice-due">{formatDate(inv.dueDate)}</dd>
      </div>{/if}
    <div>
      <dt class="fp-card-label">{m.imp_invoice_total()}</dt>
      <dd><Amount value={inv.total} {currency} data-testid="invoice-total" /></dd>
    </div>
    <div>
      <dt class="fp-card-label">{m.imp_invoice_previous()}</dt>
      <dd><Amount value={inv.previousTotal} {currency} data-testid="invoice-previous" /></dd>
    </div>
  </dl>
  {#if inv.cards?.length}
    <ul class="invoice-cards" aria-label={m.imp_invoice_cards()} data-testid="invoice-cards">
      {#each inv.cards as card (card.last4)}
        <li class="fp-muted">
          {m.imp_invoice_card({ last4: card.last4 })}: {card.lineCount === 1
            ? m.imp_invoice_card_lines_one()
            : m.imp_invoice_card_lines({ count: formatCount(card.lineCount) })}{#if card.total !== null}, {formatMoney(
              card.total,
              currency,
            )}{/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if inv.summaryOnlyCharges?.length}
    <div class="note note--info" role="status" data-testid="invoice-summary-only">
      <Info class="fp-ico" aria-hidden="true" />
      <div>
        <p><strong>{m.imp_invoice_only_title()}</strong></p>
        <p>{m.imp_invoice_only_text()}</p>
        <ul class="invoice-charges">
          {#each inv.summaryOnlyCharges as charge (charge.kind)}
            <li data-testid="invoice-charge-{charge.kind}">
              {chargeLabel(charge.kind)}: {formatMoney(charge.amount, currency)}
            </li>
          {/each}
        </ul>
      </div>
    </div>
  {/if}
</div>
