<script lang="ts">
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import ArrowLeftRight from "@lucide/svelte/icons/arrow-left-right";
  import Minus from "@lucide/svelte/icons/minus";
  import Plus from "@lucide/svelte/icons/plus";
  import SlidersHorizontal from "@lucide/svelte/icons/sliders-horizontal";
  import Download from "@lucide/svelte/icons/download";
  import Wallet from "@lucide/svelte/icons/wallet";
  import { HomeService, ScheduleService } from "$bindings";
  import type { DueView, HomeAccountView, HomeSummaryView } from "$bindings";
  import { accountIcon } from "$lib/accounts";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatCount, formatDate, formatMonthLong } from "$lib/format";
  import { hasNoAccounts, resultTone, untaggedAccount, untaggedLink } from "$lib/home";
  import { cleanLayout, defaultLayout } from "$lib/homeDashboard";
  import { m } from "$lib/paraglide/messages";
  import { importPath } from "$lib/importing";
  import { reviewState } from "$lib/review.svelte";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { registerPath } from "$lib/register";
  import { reviewPath } from "$lib/review";
  import { router } from "$lib/router.svelte";
  import Button from "$lib/components/Button.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import HomeBudgetCard from "./home/HomeBudgetCard.svelte";
  import HomeCashCard from "./home/HomeCashCard.svelte";
  import HomeCustomizeDialog from "./home/HomeCustomizeDialog.svelte";
  import HomeNetWorthCard from "./home/HomeNetWorthCard.svelte";
  import HomeSpendingCard from "./home/HomeSpendingCard.svelte";
  import HomeUpcomingCard from "./home/HomeUpcomingCard.svelte";

  let summary = $state.raw<HomeSummaryView | null>(null);
  let loadError = $state("");
  /** What is scheduled for the coming days (and what is overdue), for the card below the accounts. */
  let scheduled = $state<DueView[]>([]);

  // Loads on open and again whenever an entry is saved (quick entry or register edit).
  $effect(() => {
    void quickEntry.saved;
    ScheduleService.Due(30).then(
      (rows) => (scheduled = rows ?? []),
      () => (scheduled = []),
    );
    HomeService.Summary().then(
      (result) => {
        summary = result;
        loadError = "";
      },
      (error) => (loadError = errorMessage(error)),
    );
  });

  /** The dashboard cards the user chose, in order: stored in the ledger; the default until it loads. */
  let layout = $state<string[]>(defaultLayout());
  let customizeOpen = $state(false);
  $effect(() => {
    HomeService.Layout().then(
      (ids) => (layout = cleanLayout(ids ?? [])),
      () => (layout = defaultLayout()), // the cards are not worth hiding because the layout failed to load
    );
  });

  const tone = $derived(summary ? resultTone(summary.result) : "flat");
  // A livro that has accounts but nothing in them yet: the first thing to do is bring a statement.
  const emptyLedger = $derived(
    !!summary && !hasNoAccounts(summary) && [...(summary.assets ?? []), ...(summary.liabilities ?? [])].every((a) => a.balance === 0) &&
      summary.income === 0 && summary.expenses === 0 && summary.untaggedCount === 0,
  );
  const untaggedHref = $derived(summary ? untaggedLink(summary) : null);
  const untaggedAcc = $derived(summary ? untaggedAccount(summary) : undefined);
</script>

<section class="screen">
  <h1 class="text-title-2 fp-page-title">{m.nav_home()}</h1>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{m.home_load_failed()} {loadError}</p>
  {:else if summary && hasNoAccounts(summary)}
    <div class="fp-card center">
      <EmptyState
        icon={Wallet}
        title={m.home_empty_title()}
        text={m.home_empty_text()}
        actions={[{ label: m.home_empty_action(), variant: "primary", onclick: () => router.go("/contas") }]}
      />
    </div>
  {:else if summary}
    {#if reviewState.count > 0}
      <div class="fp-strip fp-strip--warning" role="note" data-testid="home-queue-strip">
        <span class="fp-badge fp-badge--warning">{m.home_queue_badge()}</span>
        <span class="grow">{reviewState.count === 1 ? m.home_queue_one() : m.home_queue_many({ count: formatCount(reviewState.count) })}</span>
        <a class="fp-btn fp-btn--secondary fp-btn--sm" href={`#${reviewPath()}`}>{m.home_queue_action()}</a>
      </div>
    {/if}
    {#if emptyLedger}
      <div class="fp-card start" data-testid="home-start">
        <h2 class="fp-card-title">{m.home_start_title()}</h2>
        <p class="fp-muted">{m.home_start_text()}</p>
        <div class="fp-row">
          <Button variant="primary" size="sm" icon={Download} onclick={() => router.go(importPath())}>{m.home_start_import()}</Button>
          <Button variant="ghost" size="sm" onclick={() => quickEntry.show()}>{m.home_start_manual()}</Button>
        </div>
      </div>
    {/if}
    {#snippet accountList(title: string, items: HomeAccountView[], total: number, emptyText: string)}
      <div class="fp-card list-card">
        <h2 class="fp-card-title">{title}</h2>
        {#if items.length === 0}
          <p class="fp-muted">{emptyText}</p>
        {:else}
          <ul class="list">
            {#each items as account (account.id)}
              {@const Icon = accountIcon({ subtype: account.subtype, placeholder: false })}
              <li class="fp-acc">
                <span class="fp-tile"><Icon class="fp-ico fp-ico--sm" aria-hidden="true" /></span>
                <span class="fp-acc-name">
                  <a class="link" href={`#${registerPath(account.id)}`} aria-label={m.home_open_register({ name: account.name })}>{account.name}</a>
                  {#if account.group}<small>{account.group}</small>{/if}
                  {#if account.statement}
                    <small data-testid="home-statement-{account.id}">{m.cards_home_open_statement({ amount: formatBRL(account.statement.total), date: formatDate(account.statement.due) })}</small>
                  {/if}
                </span>
                <span class="fp-amount">{formatBRL(account.balance)}</span>
              </li>
            {/each}
          </ul>
          <div class="fp-listfoot total">
            <span>{m.home_list_total()}</span>
            <span class="fp-amount fp-amount--md">{formatBRL(total)}</span>
          </div>
        {/if}
      </div>
    {/snippet}

    <div class="top">
      <div class="fp-card fp-metric networth" aria-label={m.home_net_worth()}>
        <span class="fp-card-label">{m.home_net_worth()}</span>
        <span class="fp-metric-value fp-tnum" data-testid="net-worth">{formatBRL(summary.netWorth)}</span>
        <span class="fp-metric-sub">
          <span>{m.home_have_total({ amount: formatBRL(summary.assetsTotal) })}</span>
          <span aria-hidden="true">·</span>
          <span>{m.home_owe_total({ amount: formatBRL(summary.liabilitiesTotal) })}</span>
        </span>
        <span class="fp-metric-sub">{m.home_net_worth_sub()}</span>
      </div>

      <div class="fp-card month" aria-label={m.home_month_title()}>
        <h2 class="fp-card-title">{m.home_month_title()}</h2>
        <span class="fp-card-label">{m.home_month_until({ month: formatMonthLong(summary.monthStart) })}</span>
        <dl class="stats" data-testid="month-stats">
          <div class="fp-metric">
            <dt class="fp-card-label">{m.home_month_income()}</dt>
            <dd class="fp-amount metric-amount fp-amount--income" data-testid="month-income">{formatBRL(summary.income)}</dd>
          </div>
          <div class="fp-metric">
            <dt class="fp-card-label">{m.home_month_expenses()}</dt>
            <dd class="fp-amount metric-amount" data-testid="month-expenses">{formatBRL(summary.expenses)}</dd>
          </div>
          <div class="fp-metric">
            <dt class="fp-card-label">
              {tone === "negative" ? m.home_month_result_negative() : m.home_month_result()}
              {#if tone !== "flat"}
                <span class={["fp-delta", tone === "positive" && "fp-delta--up-good", tone === "negative" && "fp-delta--bad"]} aria-hidden="true">
                  {#if tone === "positive"}<ArrowUp class="fp-ico fp-ico--sm" />{:else}<ArrowDown class="fp-ico fp-ico--sm" />{/if}
                </span>
              {/if}
            </dt>
            <dd class={["fp-amount metric-amount", tone === "positive" && "fp-amount--income", tone === "negative" && "neg"]} data-testid="month-result">
              {formatBRL(Math.abs(summary.result))}
            </dd>
          </div>
        </dl>
      </div>
    </div>

    <section class="dash" aria-label={m.home_dash_section()} data-testid="home-dashboard">
      <div class="dash-head">
        <Button variant="secondary" size="sm" icon={SlidersHorizontal} onclick={() => (customizeOpen = true)}>{m.home_dash_customize()}</Button>
      </div>
      {#if layout.length > 0}
        <div class="dash-grid">
          {#each layout as id (id)}
            {#if id === "budget"}<HomeBudgetCard />
            {:else if id === "spending"}<HomeSpendingCard />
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

    <div class="fp-card scheduled" data-testid="home-scheduled">
      <h2 class="fp-card-title">{m.sched_home_title()}</h2>
      {#if scheduled.length === 0}
        <p class="fp-muted">{m.sched_home_empty()}</p>
      {:else}
        {@const overdue = scheduled.filter((d) => d.overdue).length}
        {#if overdue > 0}<p class="count" data-testid="home-overdue">{m.sched_home_overdue({ count: String(overdue) })}</p>{/if}
        <ul class="next">
          {#each scheduled.slice(0, 5) as d (d.transactionId)}
            <li data-testid="home-due-row">
              <span class="fp-tnum">{formatDate(d.date)}</span>
              <span>{d.payee || d.description}{#if d.overdue} <span class="fp-badge fp-badge--negative">{m.sched_overdue()}</span>{/if}</span>
              <span class="fp-num fp-amount">{d.unknown ? m.sched_amount_unknown() : formatBRL(d.amount)}</span>
            </li>
          {/each}
        </ul>
      {/if}
      <div><a class="fp-btn fp-btn--soft" href="#/agendados">{m.sched_home_all()}</a></div>
    </div>

    <div class="fp-card untagged" data-testid="untagged-card">
      <h2 class="fp-card-title">{m.home_untagged_title()}</h2>
      {#if summary.untaggedCount > 0}
        <p class="count">
          {summary.untaggedCount === 1 ? m.home_untagged_one() : m.home_untagged_many({ count: formatCount(summary.untaggedCount) })}
        </p>
        <p class="fp-muted">{m.home_untagged_text()}</p>
        <div class="links">
          <a class="fp-btn fp-btn--primary" href={`#${reviewPath()}`} data-testid="review-link">{m.home_untagged_review()}</a>
          {#if untaggedHref && untaggedAcc}
            <a class="fp-btn fp-btn--soft" href={`#${untaggedHref}`}>
              {m.home_untagged_link({ count: formatCount(summary.untaggedInAccount), name: untaggedAcc.name })}
            </a>
          {/if}
        </div>
      {:else}
        <p class="count">{m.home_untagged_none()}</p>
        <p class="fp-muted">{m.home_untagged_none_text()}</p>
      {/if}
    </div>

    <div class="fp-card quick">
      <h2 class="fp-card-title">{m.home_quick_title()}</h2>
      <div class="fp-row">
        <Button variant="secondary" icon={Minus} shortcut="G" onclick={() => quickEntry.show({ kind: "expense" })}>
          {m.entry_expense()}
        </Button>
        <Button variant="secondary" icon={Plus} shortcut="R" onclick={() => quickEntry.show({ kind: "income" })}>
          {m.entry_income()}
        </Button>
        <Button variant="secondary" icon={ArrowLeftRight} shortcut="T" onclick={() => quickEntry.show({ kind: "transfer" })}>
          {m.entry_transfer()}
        </Button>
      </div>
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
  .next {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .next li {
    display: grid;
    grid-template-columns: 90px 1fr auto;
    gap: var(--space-3);
    padding: 4px 0;
  }
  .center {
    display: flex;
    justify-content: center;
  }
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
  }
  h1 {
    margin: 0;
  }
  .dash {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .dash-head {
    display: flex;
    justify-content: flex-end;
  }
  .dash-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(320px, 100%), 1fr));
    gap: var(--space-4);
    align-items: stretch;
  }
  .top,
  .lists {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(300px, 100%), 1fr));
    gap: var(--space-4);
  }
  .networth,
  .month,
  .list-card,
  .untagged,
  .quick {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .month {
    container-type: inline-size;
  }
  .stats {
    /* Three metrics of the same size side by side; when the card is narrow they stack as a group. */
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
  /* Pomar MetricCard: the net worth is the one display number; the other card figures are 18–24 px. */
  .stats :global(.metric-amount) {
    font-size: 22px;
    line-height: 28px;
    letter-spacing: -0.01em;
  }
  .stats .fp-metric {
    min-width: 0;
    gap: 4px;
  }
  .stats dt {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .stats dd {
    margin: 0;
  }
  .stats .neg {
    color: var(--negative);
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .link {
    color: inherit;
    text-decoration: none;
  }
  .link:hover {
    text-decoration: underline;
  }
  .total {
    justify-content: space-between;
  }
  .count {
    margin: 0;
    font-weight: 700;
  }
  .links {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }
  .untagged a {
    text-decoration: none;
  }
  p {
    margin: 0;
  }
</style>
