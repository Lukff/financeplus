<script lang="ts">
  import Select from "$lib/components/Select.svelte";
  import TextLink from "$lib/components/TextLink.svelte";
  import { BudgetService, ReportService } from "$bindings";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import ChartCard from "$lib/charts/ChartCard.svelte";
  import ColumnChart from "$lib/charts/ColumnChart.svelte";
  import { columnsTable, rankedTable } from "$lib/charts/tables";
  import { nextIndex } from "$lib/charts/chartData";
  import type { BudgetProgress } from "$lib/budgets";
  import { limitsByTag, otherLimit, singleMonth, subLimits, type TagLimit } from "$lib/spendLimits";
  import { accountNames, type BudgetRow } from "$lib/budgets";
  import { limitTagOf, limitsFor, overMonths, withLimitColumn, type MonthLimit } from "$lib/limitLine";
  import Button from "$lib/components/Button.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import SpendRow from "$lib/components/SpendRow.svelte";
  import BudgetDialog from "./BudgetDialog.svelte";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { m } from "$lib/paraglide/messages";
  import { allEntriesPath, singleAccount } from "$lib/allEntries";
  import { linkIds, withCompare } from "$lib/reportCompare";
  import { reportsPath, toServiceFilter, type ReportFilterState } from "$lib/reportFilter";
  import {
    barItems,
    barsSum,
    breadcrumb,
    chartRange,
    DIRECT_KEY,
    effectiveNode,
    flattenTags,
    parseSpendingState,
    sharedWith,
    spendingMonthOptions,
    stackedData,
    tagIdOfKey,
    treesShown,
    UNTAGGED_KEY,
    withSpendingState,
    type Labels,
    type SpendingMonths,
    type SpendingState,
    type TagBreakdownData,
    type TagMonthlyData,
  } from "$lib/reportSpending";
  import { router } from "$lib/router.svelte";
  import { tagState } from "$lib/tags.svelte";
  import { findTag, treeInfoLookup } from "$lib/tags";

  interface Props {
    filter: ReportFilterState;
  }

  let { filter }: Props = $props();

  const view = $derived(parseSpendingState(router.path));
  const tags = $derived(flattenTags(tagState.tree));
  const node = $derived(effectiveNode(view.node, tags));
  const trail = $derived(breadcrumb(node, tags));
  const nodeName = $derived(trail.length ? trail[trail.length - 1].name : "");
  // The trees picker only applies at the top, and only when the shared tag filter is not already narrowing.
  const treesApply = $derived(node === 0 && filter.tagIds.length === 0);
  const onlyRoots = $derived(treesApply ? view.trees.filter((id) => tagState.tree.some((t) => t.id === id)) : []);
  const range = $derived(chartRange(filter, view.months));

  const isLeaf = $derived(node > 0 && !findTag(tagState.tree, node)?.children?.length);
  const labels: Labels = {
    direct: (name) => (isLeaf ? name : m.reports_spending_direct({ name })),
    untagged: m.reports_spending_untagged(),
    others: m.reports_spending_others(),
    hidden: (name) => m.reports_spending_hidden({ name }),
  };

  let breakdown = $state.raw<TagBreakdownData | null>(null);
  let monthly = $state.raw<TagMonthlyData | null>(null);
  let loading = $state(true);
  let failure = $state("");
  let latest = 0;

  $effect(() => {
    void ledgerActivity.changes;
    if (!tagState.loaded) return;
    const base = { ...toServiceFilter(filter), tagIds: onlyRoots.length ? [...onlyRoots] : [...filter.tagIds] };
    const window = { ...base, from: range.from, to: range.to };
    const parent = node;
    const call = ++latest;
    loading = true;
    failure = "";
    Promise.all([
      ReportService.SpendingByTag(base, "expense", parent),
      ReportService.SpendingByTagMonthly(window, "expense", parent),
    ]).then(
      ([flat, byMonth]) => {
        if (call !== latest) return;
        breakdown = flat as unknown as TagBreakdownData;
        monthly = byMonth as unknown as TagMonthlyData;
        loading = false;
      },
      (error) => {
        if (call !== latest) return;
        failure = errorMessage(error);
        loading = false;
      },
    );
  });

  const month = $derived(singleMonth(filter.from, filter.to));
  const showLimits = $derived(view.limits && !!month);
  let limits = $state.raw<Map<number, TagLimit>>(new Map());
  let limitsLoad = $state(0);
  $effect(() => {
    void [limitsLoad, ledgerActivity.changes];
    const asked = showLimits ? month : null;
    const accounts = [...filter.accountIds]; // read here so a change of the account filter reloads
    if (!asked) {
      limits = new Map();
      return;
    }
    BudgetService.Progress(asked).then(
      (p) => {
        if (asked === month) limits = limitsByTag((p as unknown as BudgetProgress).items ?? [], accounts);
      },
      () => (limits = new Map()),
    );
  });
  const lineTag = $derived(view.limits ? limitTagOf(node, onlyRoots, filter.tagIds) : null);
  let monthLimits = $state.raw<MonthLimit[]>([]);
  $effect(() => {
    void [limitsLoad, ledgerActivity.changes];
    const tag = lineTag;
    const accounts = [...filter.accountIds];
    const first = range.from.slice(0, 7);
    const last = range.to.slice(0, 7);
    if (!tag) {
      monthLimits = [];
      return;
    }
    BudgetService.LimitsByMonth(tag, accounts, first, last).then(
      (rows) => {
        if (tag === lineTag) monthLimits = (rows ?? []) as MonthLimit[];
      },
      () => (monthLimits = []),
    );
  });
  // A limit over other accounts than the ones shown is not compared here, but it is announced, with a
  // button that narrows the report to those accounts (where it then applies).
  let defaults = $state.raw<BudgetRow[]>([]);
  $effect(() => {
    void [limitsLoad, ledgerActivity.changes];
    if (!view.limits) return;
    BudgetService.ListDefaults().then(
      (rows) => (defaults = (rows ?? []) as BudgetRow[]),
      () => (defaults = []),
    );
  });
  const elsewhere = (tagId: number) => (view.limits ? otherLimit(defaults, tagId, filter.accountIds) : null);
  const elsewhereText = (b: BudgetRow) => ({
    amount: formatBRL(b.amount),
    accounts: accountNames(b.accountIds, accountState.list),
  });
  function onlyAccounts(ids: readonly number[]) {
    router.go(withSpendingState(reportsPath("gastos", { ...filter, accountIds: [...ids] }), view));
  }
  let limitOpen = $state(false);
  let limitTag = $state(0);
  function defineLimit(tagId: number) {
    limitTag = tagId;
    limitOpen = true;
  }

  const info = $derived(treeInfoLookup(tagState.tree));
  const items = $derived(breakdown ? barItems(breakdown, labels, onlyRoots, info) : []);
  const sum = $derived(barsSum(items));
  const ranked = $derived([...items].sort((a, b) => b.value - a.value));
  const largest = $derived(Math.max(0, ...ranked.map((i) => i.value)));
  const listLabel = $derived(
    node > 0 ? m.reports_spending_bars_title_node({ name: nodeName }) : m.reports_spending_bars_title(),
  );

  function setLimits(on: boolean) {
    router.replace(pathFor({ limits: on }));
  }

  let list: HTMLUListElement | undefined = $state();
  function onListKey(event: KeyboardEvent) {
    if (!list) return;
    const rows = Array.from(list.querySelectorAll<HTMLButtonElement>("button.row"));
    const current = rows.indexOf(document.activeElement as HTMLButtonElement);
    const target = nextIndex(event.key, current < 0 ? null : current, rows.length);
    if (target == null) return;
    event.preventDefault();
    rows[target]?.focus();
  }
  const showOverlap = $derived(!!breakdown && treesShown(breakdown, onlyRoots) > 1);
  // The bar the others are compared with: the last one the pointer or the keyboard reached.
  let active = $state<string | null>(null);
  $effect(() => {
    void router.path; // a row that goes away never says it was left
    active = null;
  });
  const chosen = $derived.by(() => {
    const item = showOverlap ? items.find((i) => i.key === active) : undefined;
    const tagId = item ? tagIdOfKey(item.key) : null;
    return item && tagId ? { key: item.key, tagId } : null;
  });
  const shared = $derived(chosen && breakdown ? sharedWith(breakdown, chosen.tagId) : new Map<number, number>());
  const sharedText = $derived.by(() => {
    const list = ranked.flatMap((i) => {
      const amount = shared.get(tagIdOfKey(i.key) ?? 0);
      return amount ? [`${i.label} ${formatBRL(amount)}`] : [];
    });
    return list.length ? m.reports_spending_shared_with({ list: list.join(", ") }) : m.reports_spending_shared_none();
  });
  const filterOnly = $derived(
    node === 0 && onlyRoots.length === 0 && filter.tagIds.length === 1 ? filter.tagIds[0] : 0,
  );
  const stack = $derived.by(() => {
    if (!monthly) return { categories: [], series: [] };
    if (!filterOnly) return stackedData(monthly, labels, { onlyRoots, info });
    const root = breadcrumb(filterOnly, tags)[0]?.id;
    const one = stackedData(monthly, labels, { onlyRoots: root ? [root] : [], info });
    const name = findTag(tagState.tree, filterOnly)?.name ?? "";
    return { ...one, series: one.series.map((s) => ({ ...s, label: name })) };
  });
  const lineLimits = $derived(lineTag ? limitsFor(stack.categories, monthLimits) : []);
  const lineOver = $derived(overMonths(stack.categories, lineLimits));
  const overText = $derived(
    lineOver.months === 0
      ? ""
      : lineOver.count === 0
        ? m.reports_spending_limit_within({ months: String(lineOver.months) })
        : m.reports_spending_limit_over({
            count: String(lineOver.count),
            months: String(lineOver.months),
            list: stack.categories
              .filter((_, i) => lineOver.over[i])
              .map((c) => c.label)
              .join(", "),
          }),
  );
  const lineElsewhere = $derived(lineTag && !lineOver.months ? elsewhere(lineTag) : null);
  const overTimeTable = $derived.by(() => {
    const table = columnsTable(stack.categories, stack.series, { total: true });
    return lineOver.months ? withLimitColumn(table, lineLimits, m.chart_column_limit()) : table;
  });
  const isEmpty = $derived(!breakdown || (breakdown.count === 0 && items.length === 0));
  const monthlyEmpty = $derived(!monthly || monthly.count === 0);

  const periodText = $derived(
    m.reports_spending_period_range({ from: formatDate(filter.from), to: formatDate(filter.to) }),
  );
  const chartPeriodText = $derived(
    m.reports_spending_period_range({ from: formatDate(range.from), to: formatDate(range.to) }),
  );

  const pathFor = (next: Partial<SpendingState>) =>
    withSpendingState(reportsPath("gastos", filter), { ...view, ...next });
  /** Opening a node is a place (back returns to the level above); the pickers just replace the entry. */
  const openNode = (id: number) => router.go(pathFor({ node: id }));

  function toggleTree(id: number) {
    const trees = view.trees.includes(id) ? view.trees.filter((t) => t !== id) : [...view.trees, id];
    router.replace(pathFor({ trees }));
  }

  function setMonths(value: number | string) {
    router.replace(pathFor({ months: Number(value) as SpendingMonths }));
  }

  // The all-accounts list, so its total matches the report: the tag, the period and a single picked account travel.
  function registerHref(link: { tagId?: number; untagged?: boolean }): string {
    return `#${allEntriesPath({ ...link, accountId: singleAccount(filter.accountIds), from: filter.from, to: filter.to })}`;
  }

  function pick(key: string) {
    const id = tagIdOfKey(key);
    if (id) {
      openNode(id); // every tag opens, so its chart shows its own limit
    } else if (key === DIRECT_KEY || key === UNTAGGED_KEY) {
      const href = registerHref(key === DIRECT_KEY ? { tagId: node } : { untagged: true });
      if (href) router.go(href.slice(1));
    }
  }

  const compareHref = $derived(
    "#" +
      withCompare(
        reportsPath("comparar", { ...filter, tagIds: [], includeUntagged: false }),
        linkIds(items.map((i) => tagIdOfKey(i.key)).filter((id): id is number => id !== null)),
      ),
  );
  const nodeHref = $derived(node > 0 ? registerHref({ tagId: node }) : null);
</script>

<div class="spending" data-testid="spending">
  <div class="controls">
    {#if trail.length}
      <nav class="crumbs" aria-label={m.reports_spending_breadcrumb_label()}>
        <ol>
          <li>
            <button type="button" class="crumb" onclick={() => openNode(0)}
              >{m.reports_spending_breadcrumb_root()}</button
            >
          </li>
          {#each trail as t, i (t.id)}
            <li>
              <ChevronRight class="fp-ico fp-ico--sm sep" aria-hidden="true" />
              {#if i === trail.length - 1}
                <span class="here" aria-current="page">{t.name}</span>
              {:else}
                <button type="button" class="crumb" onclick={() => openNode(t.id)}>{t.name}</button>
              {/if}
            </li>
          {/each}
        </ol>
      </nav>
    {/if}

    {#if treesApply && tagState.tree.length > 1}
      <div class="trees" role="group" aria-label={m.reports_spending_trees_label()}>
        <span class="fp-label" title={m.reports_spending_trees_hint()}>{m.reports_spending_trees_label()}</span>
        {#each tagState.tree as t (t.id)}
          <button
            type="button"
            class="fp-chip tree"
            aria-pressed={view.trees.includes(t.id)}
            onclick={() => toggleTree(t.id)}>{t.name}</button
          >
        {/each}
      </div>
    {/if}

    <Switch
      label={m.reports_spending_limits()}
      note={month ? undefined : `(${m.reports_spending_limits_one_month()})`}
      checked={view.limits}
      onchange={setLimits}
      testid="spending-limits-switch"
    />

    <Select
      label={m.reports_spending_months_label()}
      class="months"
      size="sm"
      options={spendingMonthOptions.map((n) => ({
        value: n,
        label: n === 0 ? m.reports_spending_months_period() : m.reports_spending_months_n({ count: String(n) }),
      }))}
      bind:value={() => view.months, setMonths}
    />
  </div>

  {#if failure}
    <p class="fp-hint fp-hint--error" role="alert">{failure}</p>
  {/if}

  <div class="grid">
    <ChartCard
      title={node > 0 ? m.reports_spending_bars_title_node({ name: nodeName }) : m.reports_spending_bars_title()}
      period={periodText}
      table={rankedTable(items)}
      {loading}
      empty={isEmpty}
      emptyTitle={m.reports_spending_empty_title()}
      emptyText={m.reports_spending_empty_text()}
      onselect={pick}
    >
      <!-- The arrow keys only move focus between the row buttons inside. -->
      <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
      <ul class="spend-list" bind:this={list} aria-label={listLabel} onkeydown={onListKey}>
        {#each ranked as item (item.key)}
          {@const tagId = tagIdOfKey(item.key)}
          {@const limit = showLimits && tagId ? limits.get(tagId) : undefined}
          {@const subs = showLimits && tagId ? subLimits(tagId, tagState.tree, limits) : []}
          {@const other = showLimits && tagId && !limit ? elsewhere(tagId) : null}
          <li>
            <SpendRow
              label={item.label}
              value={item.value}
              limit={limit?.planned ?? null}
              {largest}
              color={item.color}
              shared={chosen && chosen.key !== item.key ? (shared.get(tagId ?? 0) ?? 0) : null}
              description={chosen?.key === item.key ? sharedText : ""}
              onactive={(on) => (active = on ? item.key : null)}
              onselect={() => pick(item.key)}
              leads={tagId ? "drill" : item.key === DIRECT_KEY || item.key === UNTAGGED_KEY ? "register" : undefined}
              action={showLimits && tagId && !limit && !other ? setLimitAction : undefined}
              children={subs.length ? subRows : undefined}
            />
            {#if other}
              <p class="fp-muted elsewhere" data-testid="spending-limit-elsewhere">
                {m.spend_limit_elsewhere(elsewhereText(other))}
                <TextLink onclick={() => onlyAccounts(other.accountIds)}>{m.spend_limit_elsewhere_action()}</TextLink>
              </p>
            {/if}
            {#snippet setLimitAction()}
              <Button
                variant="ghost"
                size="sm"
                aria-label={m.spend_row_set_limit_label({ tag: item.label })}
                onclick={() => defineLimit(tagId!)}>{m.spend_row_set_limit()}</Button
              >
            {/snippet}
            {#snippet subRows()}
              {#each subs as s (s.tag.id)}
                <SpendRow sub label={s.tag.name} value={s.limit.realized} limit={s.limit.planned} {largest} />
              {/each}
            {/snippet}
          </li>
        {/each}
      </ul>
      <footer class="foot">
        <p class="fp-muted hint">{m.reports_spending_hint()}</p>
        <dl class="totals" data-testid="spending-totals">
          <div>
            <dt>{m.reports_spending_total()}</dt>
            <dd data-testid="spending-total">{formatBRL(breakdown?.total ?? 0)}</dd>
          </div>
          {#if showOverlap}
            <div>
              <dt>{m.reports_spending_bars_sum()}</dt>
              <dd data-testid="spending-sum">{formatBRL(sum)}</dd>
            </div>
          {/if}
        </dl>
        {#if showOverlap}
          <p class="fp-muted overlap" role="note" data-testid="spending-overlap">
            {m.reports_spending_overlap()}
            <TextLink href={compareHref} data-testid="spending-compare-link"
              >{m.reports_spending_compare_link()}</TextLink
            >
          </p>
        {/if}
        {#if nodeHref}
          <a class="fp-btn fp-btn--quiet fp-btn--sm open" href={nodeHref}
            ><ExternalLink class="fp-ico fp-ico--sm" aria-hidden="true" />{m.reports_spending_open_register({
              name: nodeName,
            })}</a
          >
        {/if}
      </footer>
    </ChartCard>

    <ChartCard
      title={node > 0
        ? m.reports_spending_over_time_title_node({ name: nodeName })
        : m.reports_spending_over_time_title()}
      period={chartPeriodText}
      table={overTimeTable}
      legend={stack.series}
      {loading}
      empty={monthlyEmpty && !loading}
      emptyTitle={m.reports_spending_empty_title()}
      emptyText={m.reports_spending_empty_text()}
    >
      <ColumnChart
        categories={stack.categories}
        series={stack.series}
        layout="stacked"
        ariaLabel={m.reports_spending_over_time_title()}
        limits={lineOver.months ? lineLimits : undefined}
        over={lineOver.over}
      />
      {#if overText}<p class="fp-muted limit-note" data-testid="spending-limit-note">{overText}</p>{/if}
      {#if lineElsewhere && lineTag}
        <p class="fp-muted limit-note" data-testid="spending-line-elsewhere">
          {m.spend_limit_elsewhere_tag({
            tag: findTag(tagState.tree, lineTag)?.name ?? "",
            ...elsewhereText(lineElsewhere),
          })}
          <TextLink onclick={() => onlyAccounts(lineElsewhere.accountIds)}>{m.spend_limit_elsewhere_action()}</TextLink>
        </p>
      {/if}
    </ChartCard>
  </div>
</div>

{#if month}
  <BudgetDialog bind:open={limitOpen} {month} tagId={limitTag} onsaved={() => limitsLoad++} />
{/if}

<style>
  .spend-list {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .elsewhere {
    margin: 0 0 var(--space-1);
    padding: 0 10px 0 26px;
    font-size: 0.75rem;
  }
  .limit-note {
    margin: var(--space-2) 0 0;
    font-size: 0.75rem;
  }
  .spending {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    width: 100%;
  }
  .controls {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--space-3) var(--space-5);
  }
  .crumbs {
    flex: 1 1 100%;
  }
  .crumbs ol {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-1);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .crumbs li {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
  }
  .crumb {
    border: 0;
    background: none;
    padding: 2px 4px;
    border-radius: var(--radius-xs);
    color: var(--ink-link, var(--ink-muted));
    font: inherit;
    font-weight: 600;
    cursor: pointer;
  }
  .crumb:hover {
    text-decoration: underline;
  }
  .here {
    font-weight: 700;
    padding: 2px 4px;
  }
  /* Label over the chips, like every other field: the chips sit on the controls' line. */
  .trees {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px var(--space-2);
  }
  .trees > .fp-label {
    flex: 1 1 100%;
  }
  .tree {
    cursor: pointer;
  }
  .tree[aria-pressed="true"] {
    outline: 2px solid var(--focus-ring, currentColor);
    font-weight: 700;
  }
  .controls :global(.months) {
    margin-left: auto;
    min-width: 180px;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(340px, 1fr));
    gap: var(--space-4);
    align-items: start;
  }
  .foot {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding-top: var(--space-3);
    border-top: 1px solid var(--border-subtle, var(--surface-sunken));
  }
  .hint,
  .overlap {
    margin: 0;
    font-size: 0.75rem;
  }
  .totals {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-5);
    margin: 0;
  }
  .totals dt {
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--ink-muted);
  }
  .totals dd {
    margin: 0;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
  .open {
    align-self: flex-start;
  }
</style>
