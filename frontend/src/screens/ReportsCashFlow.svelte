<script module lang="ts">
  // Which account pays each card that never had a payment, remembered while the app stays open
  // (the card has no field for it; the answer is asked once per card).
  const rememberedPayers: Record<number, number> = {};
</script>

<script lang="ts">
  import TextLink from "$lib/components/TextLink.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Banknote from "@lucide/svelte/icons/banknote";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import Info from "@lucide/svelte/icons/info";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { ReportService } from "$bindings";
  import ChartCard from "$lib/charts/ChartCard.svelte";
  import LineChart from "$lib/charts/LineChart.svelte";
  import { tagColor } from "$lib/charts/chartColors";
  import type { ChartSeries } from "$lib/charts/chartData";
  import { columnsTable } from "$lib/charts/tables";
  import Card from "$lib/components/Card.svelte";
  import CardHeader from "$lib/components/CardHeader.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import Metric from "$lib/components/Metric.svelte";
  import {
    cardsNeedingPayer,
    cashFlowCategories,
    cashFlowPath,
    defaultHorizon,
    eventLink,
    groupPending,
    horizonOptions,
    parseHorizon,
    payersList,
    pendingLink,
    toggleAccount,
    type CashFlowResult,
    type Horizon,
    type PendingGroup,
  } from "$lib/cashFlow";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { m } from "$lib/paraglide/messages";
  import type { ReportFilterState } from "$lib/reportFilter";
  import { router } from "$lib/router.svelte";

  interface Props {
    filter: ReportFilterState;
  }

  let { filter }: Props = $props();

  const horizon = $derived<Horizon>(parseHorizon(router.path) ?? defaultHorizon);
  const accountIds = $derived(filter.accountIds);
  let payers = $state<Record<number, number>>({ ...rememberedPayers });

  let result = $state.raw<CashFlowResult | null>(null);
  let loading = $state(true);
  let loadError = $state("");
  let request = 0;

  $effect(() => {
    void ledgerActivity.changes;
    const wanted = { from: "", to: "", tagIds: [], accountIds: [...accountIds], includeUntagged: false };
    const months = horizon;
    const chosen = payersList(payers);
    const mine = ++request;
    loading = true;
    ReportService.CashFlow(wanted, months, chosen).then(
      (value) => {
        if (mine !== request) return;
        result = value as unknown as CashFlowResult;
        loadError = "";
        loading = false;
      },
      (error: unknown) => {
        if (mine !== request) return;
        loadError = errorMessage(error);
        loading = false;
      },
    );
  });

  const horizonLabel = (h: Horizon) =>
    h === 3
      ? m.reports_cashflow_horizon_3()
      : h === 6
        ? m.reports_cashflow_horizon_6()
        : m.reports_cashflow_horizon_12();

  const allIds = $derived((result?.accounts ?? []).map((a) => a.id));
  const selectedCount = $derived((result?.accounts ?? []).filter((a) => a.selected).length);
  const chooseHorizon = (h: Horizon) => router.replace(cashFlowPath(accountIds, h));
  const toggle = (id: number) => router.replace(cashFlowPath(toggleAccount(accountIds, allIds, id), horizon));
  const accountsSummary = $derived(
    accountIds.length === 0
      ? m.reports_cashflow_accounts_all()
      : m.reports_cashflow_accounts_some({ count: selectedCount, total: allIds.length }),
  );

  function choosePayer(cardId: number, accountId: number) {
    if (!accountId) return;
    rememberedPayers[cardId] = accountId;
    payers = { ...payers, [cardId]: accountId };
  }

  const series: ChartSeries[] = [{ key: "balance", label: m.reports_cashflow_series(), color: tagColor(1) }];
  const categories = $derived(
    result ? cashFlowCategories(result.points, result.today, m.reports_cashflow_today()) : [],
  );
  const lowestMark = $derived.by(() => {
    if (!result) return undefined;
    const { date, balance } = result.lowest;
    const index = result.points.findIndex((p) => p.date === date && p.balance === balance);
    return index < 0 ? undefined : { key: categories[index]?.key ?? "", label: m.reports_cashflow_lowest() };
  });
  const table = $derived(columnsTable(categories, series, { categoryLabel: m.reports_cashflow_col_date() }));
  const empty = $derived(!!result && result.events.length === 0 && result.pending.length === 0);
  const needPayer = $derived(result ? cardsNeedingPayer(result.cards, payers) : []);
  const endBalance = $derived(result && result.points.length ? result.points[result.points.length - 1].balance : 0);
  const replaced = $derived((result?.statements ?? []).filter((s) => s.replacedByScheduled));
  const otherPayer = $derived(
    (result?.cards ?? []).filter((c) => c.payerAccountId && !c.payerSelected && !c.cycleMissing),
  );
  const noCycle = $derived((result?.cards ?? []).filter((c) => c.cycleMissing));

  const groups = $derived(groupPending(result?.pending ?? []));
  const groupName = (g: PendingGroup) =>
    g.kind === "statement_overdue" ? m.reports_cashflow_statement({ card: g.name }) : g.name;
  function groupText(g: PendingGroup): string {
    const p = g.first;
    if (g.count > 1) {
      const range = { count: g.count, from: formatDate(g.from), to: formatDate(g.to) };
      return g.kind === "overdue"
        ? m.reports_cashflow_pending_overdue_many(range)
        : m.reports_cashflow_pending_no_amount_many(range);
    }
    if (g.kind === "no_amount") return m.reports_cashflow_pending_no_amount();
    if (g.kind === "overdue") return m.reports_cashflow_pending_overdue({ date: formatDate(p.date) });
    return m.reports_cashflow_pending_statement({ date: formatDate(p.date), amount: formatBRL(p.amount ?? 0) });
  }
</script>

<div class="wrap" data-testid="cashflow">
  <div class="bar">
    <div class="fp-segment" role="group" aria-label={m.reports_cashflow_horizon_label()} data-testid="cashflow-horizon">
      {#each horizonOptions as option (option)}
        <button type="button" aria-pressed={horizon === option} onclick={() => chooseHorizon(option)}
          >{horizonLabel(option)}</button
        >
      {/each}
    </div>
    {#if result && result.accounts.length}
      <details class="accounts" data-testid="cashflow-accounts">
        <summary class="fp-input fp-control--sm summary" data-testid="cashflow-accounts-button">
          <span class="value">{m.reports_cashflow_accounts()}: {accountsSummary}</span>
          <ChevronDown class="fp-ico fp-ico--sm" aria-hidden="true" />
        </summary>
        <div class="fp-card list" role="group" aria-label={m.reports_cashflow_accounts_label()}>
          {#each result.accounts as account (account.id)}
            <label class="fp-check">
              <input type="checkbox" checked={account.selected} onchange={() => toggle(account.id)} />
              <span>{account.name}</span>
              <span class="fp-muted">{formatBRL(account.balance)}</span>
            </label>
          {/each}
        </div>
      </details>
    {/if}
  </div>
  <div class="fp-strip fp-strip--info" role="note" data-testid="cashflow-strip">
    <Badge tone="info"><Info class="fp-ico fp-ico--sm" aria-hidden="true" />{m.reports_cashflow_projection()}</Badge>
    <span>{m.reports_cashflow_note()}</span>
  </div>
  {#if result?.missingRateCurrencies?.length}
    <p class="fp-hint">{m.reports_missing_rate_note({ currencies: result.missingRateCurrencies.join(", ") })}</p>
  {/if}

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{m.reports_cashflow_load_failed()} {loadError}</p>
  {:else if result && result.accounts.length === 0 && !loading}
    <Card center>
      <EmptyState
        icon={Banknote}
        title={m.reports_cashflow_no_accounts_title()}
        text={m.reports_cashflow_no_accounts_text()}
      />
    </Card>
  {:else}
    {#if result && !loading && result.firstNegativeDate}
      <div class="warning" role="alert" data-testid="cashflow-warning">
        <TriangleAlert class="fp-ico" aria-hidden="true" />
        <span>
          {m.reports_cashflow_warning({
            date: formatDate(result.firstNegativeDate),
            amount: formatBRL(result.lowest.balance),
            lowest: formatDate(result.lowest.date),
          })}
        </span>
      </div>
    {/if}

    {#if result && !loading}
      <div class="summary" data-testid="cashflow-summary">
        <Metric
          label={m.reports_cashflow_balance_today()}
          value={result.startBalance}
          size="lg"
          valueTestid="cashflow-start"
        />
        <Metric
          label={`${m.reports_cashflow_lowest()} · ${m.reports_cashflow_lowest_on({ date: formatDate(result.lowest.date) })}`}
          value={result.lowest.balance}
          size="lg"
          tone={result.lowest.balance < 0 ? "negative" : undefined}
          valueTestid="cashflow-lowest"
        />
        <Metric
          label={m.reports_cashflow_end({ date: formatDate(result.end) })}
          value={endBalance}
          size="lg"
          tone={endBalance < 0 ? "negative" : undefined}
          valueTestid="cashflow-end"
        />
      </div>
    {/if}

    {#if result && !loading && (groups.length || needPayer.length)}
      <section class="fp-card pending" aria-labelledby="cashflow-pending-title" data-testid="cashflow-pending">
        <CardHeader
          level={3}
          titleId="cashflow-pending-title"
          title={m.reports_cashflow_pending_title({ count: groups.length + needPayer.length })}
        />
        <p class="fp-muted">{m.reports_cashflow_pending_text()}</p>
        <ul>
          {#each groups as g (g.key)}
            <li data-testid="cashflow-pending-item">
              <Badge tone="warning" class={g.kind === "no_amount" ? "fp-badge--dashed" : undefined}>
                {g.kind === "no_amount"
                  ? m.reports_cashflow_pending_badge_no_amount()
                  : m.reports_cashflow_pending_badge_late()}
              </Badge>
              <span class="what">{groupName(g)}</span>
              <span class="fp-muted grow">{groupText(g)}</span>
              <a
                class="fp-btn fp-btn--secondary fp-btn--sm"
                href={`#${pendingLink(g.first)}`}
                aria-label={g.kind === "no_amount"
                  ? m.reports_cashflow_pending_define_label({ name: groupName(g) })
                  : m.reports_cashflow_pending_fix_label({ name: groupName(g) })}
              >
                {g.kind === "no_amount" ? m.reports_cashflow_pending_define() : m.reports_cashflow_pending_fix()}
              </a>
            </li>
          {/each}
          {#each needPayer as card (card.accountId)}
            <li data-testid="cashflow-payer-{card.accountId}">
              <Badge tone="info">{m.reports_cashflow_pending_badge_question()}</Badge>
              <span class="what">{card.name}</span>
              <span class="fp-muted grow">{m.reports_cashflow_payer_text()}</span>
              <select
                class="fp-input fp-control--sm payer-select"
                aria-label={m.reports_cashflow_payer_label({ card: card.name })}
                onchange={(e) => choosePayer(card.accountId, Number(e.currentTarget.value))}
              >
                <option value="0">{m.reports_cashflow_payer_choose()}</option>
                {#each result?.accounts ?? [] as account (account.id)}
                  <option value={account.id}>{account.name}</option>
                {/each}
              </select>
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    <ChartCard
      title={m.reports_cashflow_card_title()}
      period={result ? m.reports_cashflow_period({ date: formatDate(result.end) }) : undefined}
      {table}
      legend={series}
      loading={loading && !result}
      {empty}
      emptyTitle={m.reports_cashflow_empty_title()}
      emptyText={m.reports_cashflow_empty_text()}
    >
      <LineChart
        {categories}
        {series}
        step
        threshold={{ value: 0, label: m.reports_cashflow_zero() }}
        mark={lowestMark}
        ariaLabel={m.reports_cashflow_card_title()}
      />
    </ChartCard>

    {#each replaced as s (`${s.cardAccountId}-${s.month}`)}
      <p class="fp-muted note" data-testid="cashflow-replaced">
        {m.reports_cashflow_replaced({ card: s.cardName, month: s.month })}
      </p>
    {/each}
    {#each otherPayer as c (c.accountId)}
      <p class="fp-muted note">{m.reports_cashflow_other_payer({ card: c.name, account: c.payerAccountName })}</p>
    {/each}
    {#each noCycle as c (c.accountId)}
      <p class="fp-muted note">{m.reports_cashflow_no_cycle({ card: c.name })}</p>
    {/each}

    {#if result && !loading && result.events.length}
      <section class="fp-card" aria-labelledby="cashflow-events-title">
        <CardHeader level={3} titleId="cashflow-events-title" title={m.reports_cashflow_events_title()} />
        <div class="scroll">
          <table class="fp-htable" data-testid="cashflow-events" aria-label={m.reports_cashflow_events_label()}>
            <thead>
              <tr>
                <th scope="col">{m.reports_cashflow_col_date()}</th>
                <th scope="col">{m.reports_cashflow_col_what()}</th>
                <th scope="col">{m.reports_cashflow_col_account()}</th>
                <th scope="col" class="num">{m.reports_cashflow_col_amount()}</th>
                <th scope="col" class="num">{m.reports_cashflow_col_balance()}</th>
              </tr>
            </thead>
            <tbody>
              {#each result.events as e, i (i)}
                <tr data-testid="cashflow-event">
                  <td>{formatDate(e.date)}</td>
                  <td>
                    <TextLink href={`#${eventLink(e)}`}
                      >{e.kind === "statement"
                        ? m.reports_cashflow_statement({ card: e.description })
                        : e.description}</TextLink
                    >
                    {#if e.date === result.lowest.date && e.balance === result.lowest.balance}
                      <Badge tone="warning">{m.reports_cashflow_lowest()}</Badge>
                    {/if}
                  </td>
                  <td>{e.accountName}</td>
                  <td class="num">
                    {#if e.estimated}<span aria-hidden="true">~</span><span class="fp-sr"
                        >{m.reports_cashflow_estimated()}</span
                      >{/if}
                    <span class={["fp-amount", e.amount > 0 && "fp-amount--income"]}
                      >{formatBRL(e.amount, { sign: true })}</span
                    >
                  </td>
                  <td class={["num", e.balance < 0 && "neg"]}>{formatBRL(e.balance)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <p class="fp-muted note">{m.reports_cashflow_estimated_legend()}</p>
      </section>
    {/if}
  {/if}
</div>

<style>
  .wrap {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    width: 100%;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }
  .accounts {
    position: relative;
  }
  .accounts summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
    min-width: 220px;
    cursor: pointer;
    list-style: none;
  }
  .accounts summary::-webkit-details-marker {
    display: none;
  }
  .accounts summary:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .value {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .list {
    position: absolute;
    right: 0;
    z-index: 5;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    min-width: 260px;
    white-space: nowrap;
    margin-top: var(--space-1);
  }
  .list label .fp-muted {
    margin-left: auto;
  }
  .warning {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
    padding: var(--space-3) var(--space-4);
    border-radius: var(--radius-md);
    background: var(--warning-soft);
    color: var(--warning);
    font-weight: 700;
  }
  .pending ul {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin: var(--space-2) 0 0;
    padding: 0;
    list-style: none;
  }
  .pending li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-1) var(--space-3);
  }
  .grow {
    flex: 1 1 240px;
  }
  .payer-select {
    min-width: 190px;
  }
  .pending a.fp-btn {
    text-decoration: none;
  }
  .what {
    font-weight: 700;
  }
  .summary {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-6);
  }
  .neg {
    color: var(--negative);
  }
  .scroll {
    overflow-x: auto;
  }
  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
</style>
