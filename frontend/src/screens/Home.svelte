<script lang="ts">
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import TextLink from "$lib/components/TextLink.svelte";
  import PageHead from "$lib/components/PageHead.svelte";
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import SlidersHorizontal from "@lucide/svelte/icons/sliders-horizontal";
  import Download from "@lucide/svelte/icons/download";
  import Wallet from "@lucide/svelte/icons/wallet";
  import { HomeService } from "$bindings";
  import type { HomeAccountView, HomeSummaryView } from "$bindings";
  import { accountIcon } from "$lib/accounts";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatCount, formatDate, formatMonthLong } from "$lib/format";
  import { hasNoAccounts, resultTone } from "$lib/home";
  import { cleanLayout, defaultLayout } from "$lib/homeDashboard";
  import { m } from "$lib/paraglide/messages";
  import { importPath } from "$lib/importing";
  import { reviewState } from "$lib/review.svelte";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { registerPath } from "$lib/register";
  import { reviewPath } from "$lib/review";
  import { router } from "$lib/router.svelte";
  import Button from "$lib/components/Button.svelte";
  import CardHeader from "$lib/components/CardHeader.svelte";
  import Metric from "$lib/components/Metric.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import HomeCashCard from "./home/HomeCashCard.svelte";
  import HomeCustomizeDialog from "./home/HomeCustomizeDialog.svelte";
  import HomeNetWorthCard from "./home/HomeNetWorthCard.svelte";
  import HomeSpendingCard from "./home/HomeSpendingCard.svelte";
  import HomeUpcomingCard from "./home/HomeUpcomingCard.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Amount from "$lib/components/Amount.svelte";

  let summary = $state.raw<HomeSummaryView | null>(null);
  let loadError = $state("");

  $effect(() => {
    void ledgerActivity.changes;
    HomeService.Summary().then(
      (result) => {
        summary = result;
        loadError = "";
      },
      (error) => (loadError = errorMessage(error)),
    );
  });

  let layout = $state<string[]>(defaultLayout());
  let customizeOpen = $state(false);
  $effect(() => {
    HomeService.Layout().then(
      (ids) => (layout = cleanLayout(ids ?? [])),
      () => (layout = defaultLayout()), // the cards are not worth hiding because the layout failed to load
    );
  });

  const tone = $derived(summary ? resultTone(summary.result) : "flat");
  const emptyLedger = $derived(
    !!summary &&
      !hasNoAccounts(summary) &&
      [...(summary.assets ?? []), ...(summary.liabilities ?? [])].every((a) => a.balance === 0) &&
      summary.income === 0 &&
      summary.expenses === 0 &&
      summary.untaggedCount === 0,
  );
</script>

<section class="fp-screen">
  <PageHead title={m.nav_home()}>
    {#snippet secondary()}
      {#if summary && !hasNoAccounts(summary)}
        <Button variant="secondary" icon={SlidersHorizontal} onclick={() => (customizeOpen = true)}
          >{m.home_dash_customize()}</Button
        >
      {/if}
    {/snippet}
  </PageHead>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{m.home_load_failed()} {loadError}</p>
  {:else if summary && hasNoAccounts(summary)}
    <div class="fp-card fp-card--center">
      <EmptyState
        icon={Wallet}
        title={m.home_empty_title()}
        text={m.home_empty_text()}
        actions={[{ label: m.home_empty_action(), variant: "primary", onclick: () => router.go("/contas") }]}
      />
    </div>
  {:else if summary}
    {@const have = formatBRL(summary.assetsTotal)}
    {@const owe = formatBRL(summary.liabilitiesTotal)}
    {#if reviewState.count > 0}
      <div class="fp-strip fp-strip--warning" role="note" data-testid="home-queue-strip">
        <Badge tone="warning">{m.home_queue_badge()}</Badge>
        <span class="grow"
          >{reviewState.count === 1
            ? m.home_queue_one()
            : m.home_queue_many({ count: formatCount(reviewState.count) })}</span
        >
        <a class="fp-btn fp-btn--secondary fp-btn--sm" href={`#${reviewPath()}`}>{m.home_queue_action()}</a>
      </div>
    {/if}
    {#if emptyLedger}
      <div class="fp-card start" data-testid="home-start">
        <CardHeader title={m.home_start_title()} />
        <p class="fp-muted">{m.home_start_text()}</p>
        <div class="fp-row">
          <Button variant="primary" size="sm" icon={Download} onclick={() => router.go(importPath())}
            >{m.home_start_import()}</Button
          >
          <Button variant="ghost" size="sm" onclick={() => quickEntry.show()}>{m.home_start_manual()}</Button>
        </div>
      </div>
    {/if}
    {#snippet accountList(title: string, items: HomeAccountView[], total: number, emptyText: string)}
      <div class="fp-card list-card">
        <CardHeader {title} />
        {#if items.length === 0}
          <p class="fp-muted">{emptyText}</p>
        {:else}
          <ul class="rows">
            {#each items as account (account.id)}
              {@const Icon = accountIcon({ subtype: account.subtype, placeholder: false })}
              <li class="fp-acc">
                <span class="fp-tile"><Icon class="fp-ico fp-ico--sm" aria-hidden="true" /></span>
                <span class="fp-acc-name">
                  <TextLink
                    tone="name"
                    href={`#${registerPath(account.id)}`}
                    aria-label={m.home_open_register({ name: account.name })}>{account.name}</TextLink
                  >
                  {#if account.group}<small>{account.group}</small>{/if}
                  {#if account.statement}
                    <small data-testid="home-statement-{account.id}"
                      >{m.cards_home_open_statement({
                        amount: formatBRL(account.statement.total),
                        date: formatDate(account.statement.due),
                      })}</small
                    >
                  {/if}
                </span>
                <Amount value={account.balance} currency={account.currency} />
                {#if account.mainBalance !== null}
                  <small class="fp-muted fp-num">≈ {formatBRL(account.mainBalance)}</small>
                {:else if account.missingRate}
                  <small class="fp-muted">{m.accounts_no_rate()}</small>
                {/if}
              </li>
            {/each}
          </ul>
          <div class="fp-listfoot total">
            <span>{m.home_list_total()}</span>
            <Amount value={total} size="md" />
          </div>
        {/if}
      </div>
    {/snippet}

    <div class="top">
      <div class="fp-card networth" aria-label={m.home_net_worth()}>
        <Metric label={m.home_net_worth()} value={summary.netWorth} size="display" valueTestid="net-worth">
          {#snippet caption()}
            <span class="fp-metric-sub">
              <span>{m.home_have_total({ amount: have })}</span>
              <span aria-hidden="true">·</span>
              <span>{m.home_owe_total({ amount: owe })}</span>
            </span>
            <span class="fp-metric-sub">{m.home_net_worth_sub()}</span>
            {#if summary?.missingRateCurrencies?.length}
              <span class="fp-metric-sub"
                >{m.reports_missing_rate_note({ currencies: summary.missingRateCurrencies.join(", ") })}</span
              >
            {/if}
          {/snippet}
        </Metric>
      </div>

      <div class="fp-card month" aria-label={m.home_month_title()}>
        <CardHeader
          title={m.home_month_title()}
          subtitle={m.home_month_until({ month: formatMonthLong(summary.monthStart) })}
        />
        <dl class="stats" data-testid="month-stats">
          <Metric
            as="dl"
            label={m.home_month_income()}
            value={summary.income}
            tone="positive"
            valueTestid="month-income"
          />
          <Metric as="dl" label={m.home_month_expenses()} value={summary.expenses} valueTestid="month-expenses" />
          <Metric
            as="dl"
            label={tone === "negative" ? m.home_month_result_negative() : m.home_month_result()}
            value={Math.abs(summary.result)}
            tone={tone === "positive" ? "positive" : tone === "negative" ? "negative" : undefined}
            valueTestid="month-result"
          >
            {#snippet labelExtra()}
              {#if tone !== "flat"}
                <span
                  class={[
                    "fp-delta",
                    tone === "positive" && "fp-delta--up-good",
                    tone === "negative" && "fp-delta--bad",
                  ]}
                  aria-hidden="true"
                >
                  {#if tone === "positive"}<ArrowUp class="fp-ico fp-ico--sm" />{:else}<ArrowDown
                      class="fp-ico fp-ico--sm"
                    />{/if}
                </span>
              {/if}
            {/snippet}
          </Metric>
        </dl>
      </div>
    </div>

    <section class="dash" aria-label={m.home_dash_section()} data-testid="home-dashboard">
      {#if layout.length > 0}
        <div class="dash-grid">
          {#each layout as id (id)}
            {#if id === "spending"}<HomeSpendingCard />
            {:else if id === "networth"}<HomeNetWorthCard />
            {:else if id === "upcoming"}<HomeUpcomingCard />
            {:else if id === "cashflow"}<HomeCashCard />
            {/if}
          {/each}
        </div>
      {/if}
    </section>

    <div class="lists">
      {@render accountList(m.home_have_title(), summary.assets ?? [], summary.assetsTotal, m.home_have_empty())}
      {@render accountList(m.home_owe_title(), summary.liabilities ?? [], summary.liabilitiesTotal, m.home_owe_empty())}
    </div>
  {/if}
</section>

<HomeCustomizeDialog bind:open={customizeOpen} {layout} onsaved={(ids) => (layout = cleanLayout(ids))} />

<style>
  .grow {
    flex: 1;
  }
  .start {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    align-items: flex-start;
  }
  .start p {
    margin: 0;
  }
  .dash {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .dash-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(320px, 100%), 1fr));
    gap: var(--space-4);
    /* Every card has the same height: a longer content scrolls inside its card. */
    --home-card-height: 420px;
    align-items: start;
  }
  .top,
  .lists {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(300px, 100%), 1fr));
    gap: var(--space-4);
  }
  .networth,
  .month,
  .list-card {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .month {
    container-type: inline-size;
  }
  .stats {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--space-3) var(--space-6);
    margin: 0;
  }
  @container (max-width: 440px) {
    .stats {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .rows {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .total {
    justify-content: space-between;
  }
  p {
    margin: 0;
  }
</style>
