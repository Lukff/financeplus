<script lang="ts">
  // "Caixa" on the Home: only a warning, and only when the projected balance of the cash accounts
  // goes below zero in the next 3 months (the Caixa report, default accounts). No card otherwise.
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { ReportService } from "$bindings";
  import { CardLoader } from "$lib/cardLoader.svelte";
  import { formatBRL, formatDate } from "$lib/format";
  import { cashLink, cashWarning } from "$lib/homeDashboard";
  import type { CashFlowResult } from "$lib/cashFlow";
  import { todayISO } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import HomeCard from "./HomeCard.svelte";

  const HORIZON = 3;
  const loader = new CardLoader<CashFlowResult>();

  $effect(() => {
    void quickEntry.saved;
    const today = todayISO();
    loader.run(
      async () => (await ReportService.CashFlow({ from: today, to: today, tagIds: [], accountIds: [], includeUntagged: false }, HORIZON, [])) as unknown as CashFlowResult,
    );
  });

  const warning = $derived(cashWarning(loader.data));
</script>

{#if loader.error}
  <HomeCard title={m.home_dash_card_cashflow()} testid="home-card-cashflow" error={loader.error} />
{:else if warning}
  <HomeCard title={m.home_dash_card_cashflow()} testid="home-card-cashflow" linkHref={cashLink()} linkLabel={m.home_dash_cash_link()}>
    <p class="warning" role="status">
      <TriangleAlert class="fp-ico" aria-hidden="true" />
      <span data-testid="home-cash-warning">
        {m.home_dash_cash_warning({ date: formatDate(warning.firstNegativeDate), amount: formatBRL(warning.lowestBalance), lowest: formatDate(warning.lowestDate) })}
      </span>
    </p>
  </HomeCard>
{/if}

<style>
  .warning {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
    margin: 0;
    color: var(--negative);
    font-weight: 600;
  }
  .warning :global(.fp-ico) {
    flex: 0 0 auto;
    margin-top: 2px;
  }
</style>
