<script lang="ts">
  // The "Comparar tags" tab of Relatórios: 2 to 8 tags from any trees side by side. The chosen tags
  // live in the URL (`comparar=1,2,3`); the shared tag filter is hidden for this tab and ignored, the
  // selection here replaces it. Period and accounts of the shared bar still apply.
  import { ReportService } from "$bindings";
  import GitCompare from "@lucide/svelte/icons/git-compare";
  import ChartCard from "$lib/charts/ChartCard.svelte";
  import ColumnChart from "$lib/charts/ColumnChart.svelte";
  import type { ChartSelection } from "$lib/charts/chartData";
  import { columnsTable } from "$lib/charts/tables";
  import CardHeader from "$lib/components/CardHeader.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { registerPath } from "$lib/register";
  import {
    canCompare,
    COMPARE_MAX,
    compareChart,
    compareColors,
    compareIdOfKey,
    existingIds,
    hasOverlap,
    isAncestor,
    pairRows,
    parseCompare,
    withCompare,
    type CompareLabels,
    type TagComparisonData,
  } from "$lib/reportCompare";
  import { flattenTags } from "$lib/reportSpending";
  import { toServiceFilter, type ReportFilterState } from "$lib/reportFilter";
  import { router } from "$lib/router.svelte";
  import { tagState } from "$lib/tags.svelte";
  import { treeInfoLookup } from "$lib/tags";

  interface Props {
    filter: ReportFilterState;
  }

  let { filter }: Props = $props();

  const flat = $derived(flattenTags(tagState.tree));
  // Ids in the URL that no longer exist are dropped from the comparison (the URL is left alone).
  const ids = $derived(tagState.loaded ? existingIds(parseCompare(router.path), flat) : parseCompare(router.path));
  const ready = $derived(canCompare(ids));
  const labels: CompareLabels = { hidden: (name) => m.reports_compare_hidden({ name }) };

  let data = $state.raw<TagComparisonData | null>(null);
  let loading = $state(false);
  let failure = $state("");
  let latest = 0;

  $effect(() => {
    if (!tagState.loaded) return;
    const selection = [...ids];
    const base = toServiceFilter(filter, { tags: false });
    const call = ++latest;
    failure = "";
    if (!canCompare(selection)) {
      data = null;
      loading = false;
      return;
    }
    loading = true;
    ReportService.SpendingByTags(base, "expense", selection).then(
      (result) => {
        if (call !== latest) return;
        data = result as unknown as TagComparisonData;
        loading = false;
      },
      (error) => {
        if (call !== latest) return;
        failure = errorMessage(error);
        loading = false;
      },
    );
  });

  /** Picking replaces the history entry (like the other pickers); the order picked is the color order. */
  function setIds(next: number[]) {
    router.replace(withCompare(router.path, next));
  }

  const info = $derived(treeInfoLookup(tagState.tree));
  const dotColors = $derived(data ? compareColors(data.series.map((s) => s.tagId), info) : []);
  const chart = $derived(data ? compareChart(data, labels, info) : { categories: [], series: [] });
  const pairs = $derived(data ? pairRows(data, labels, (a, b) => isAncestor(flat, a, b)) : []);
  const sum = $derived(data ? data.series.reduce((acc, s) => acc + s.total, 0) : 0);
  const isEmpty = $derived(!data || data.count === 0);
  const periodText = $derived(m.reports_spending_period_range({ from: formatDate(filter.from), to: formatDate(filter.to) }));

  const registerAccount = $derived(
    filter.accountIds[0] ?? accountState.list.find((a) => (a.type === "asset" || a.type === "liability") && !a.root && !a.placeholder && !a.closed)?.id,
  );
  function registerHref(tagId: number): string | null {
    return registerAccount ? `#${registerPath(registerAccount, { tagId, from: filter.from, to: filter.to })}` : null;
  }
  function openTag(selection: ChartSelection) {
    const id = compareIdOfKey(selection.seriesKey ?? selection.key);
    const href = id ? registerHref(id) : null;
    if (href) router.go(href.slice(1));
  }
  const entries = (count: number) => (count === 1 ? m.reports_compare_common_entry_one() : m.reports_compare_common_entry_many({ count: String(count) }));
  const nameOf = (s: { name: string; hidden: boolean }) => (s.hidden ? labels.hidden(s.name) : s.name);
</script>

<div class="compare" data-testid="compare">
  <div class="controls">
    <TagPicker
      label={m.reports_compare_picker_label()}
      multiple
      allowSameTree
      max={COMPARE_MAX}
      maxText={m.reports_compare_picker_max()}
      selected={ids}
      placeholder={m.reports_compare_picker_placeholder()}
      hint={m.reports_compare_picker_hint()}
      onchange={setIds}
    />
  </div>

  {#if failure}
    <p class="fp-hint fp-hint--error" role="alert">{failure}</p>
  {/if}

  {#if !ready}
    <div class="fp-card pick">
      <EmptyState
        icon={GitCompare}
        tone="neutral"
        title={m.reports_compare_pick_title()}
        text={ids.length === 1 ? m.reports_compare_pick_one() : m.reports_compare_pick_text()}
      />
    </div>
  {:else}
    <div class="grid">
      <ChartCard
        title={m.reports_compare_chart_title()}
        period={periodText}
        table={columnsTable(chart.categories, chart.series)}
        legend={chart.series}
        {loading}
        empty={isEmpty && !loading}
        emptyTitle={m.reports_compare_empty_title()}
        emptyText={m.reports_compare_empty_text()}
      >
        <ColumnChart categories={chart.categories} series={chart.series} layout="grouped" ariaLabel={m.reports_compare_chart_title()} onselect={openTag} />
      </ChartCard>

      <section class="fp-card side" aria-labelledby="compare-totals-title" aria-busy={loading}>
        <CardHeader level={3} titleId="compare-totals-title" title={m.reports_compare_totals_title()} />
        {#if data && !loading}
          <table aria-label={m.reports_compare_totals_label()} data-testid="compare-table">
            <thead>
              <tr>
                <th scope="col">{m.reports_compare_col_tag()}</th>
                <th scope="col" class="num">{m.reports_compare_col_total()}</th>
                <th scope="col" class="num">{m.reports_compare_col_entries()}</th>
              </tr>
            </thead>
            <tbody>
              {#each data.series as s, i (s.tagId)}
                {@const href = registerHref(s.tagId)}
                <tr data-testid="compare-row">
                  <th scope="row">
                    <span class="dot" style:background={dotColors[i]} aria-hidden="true"></span>
                    {#if href}
                      <a {href} title={m.reports_compare_open_register({ name: s.name })}>{nameOf(s)}</a>
                    {:else}
                      {nameOf(s)}
                    {/if}
                  </th>
                  <td class="num">{formatBRL(s.total)}</td>
                  <td class="num">{s.count}</td>
                </tr>
              {/each}
            </tbody>
          </table>

          <dl class="totals">
            <div>
              <dt>{m.reports_compare_sum()}</dt>
              <dd data-testid="compare-sum">{formatBRL(sum)}</dd>
            </div>
          </dl>
          <p class="distinct" data-testid="compare-distinct">{m.reports_compare_distinct({ amount: formatBRL(data.total) })}</p>
          <p class="fp-muted note" role="note" data-testid="compare-overlap-notice">{m.reports_compare_overlap_notice()}</p>

          <h4 class="fp-label common-title">{m.reports_compare_common_title()}</h4>
          {#if pairs.length === 0 && !hasOverlap(data)}
            <p class="fp-muted note" data-testid="compare-common-none">{m.reports_compare_common_none()}</p>
          {:else}
            <ul class="pairs" data-testid="compare-pairs">
              {#each pairs as p (p.key)}
                <li data-testid="compare-pair">
                  <span class="pair-names">{m.reports_compare_common_row({ a: p.a, b: p.b })}</span>
                  <span class="pair-figure">
                    <strong>{m.reports_compare_common_amount({ amount: formatBRL(p.both) })}</strong>
                    <span class="fp-muted">({entries(p.bothCount)})</span>
                  </span>
                  {#if p.nested}
                    <span class="fp-muted nested" data-testid="compare-nested">{m.reports_compare_nested({ outer: p.container ?? "", inner: p.contained ?? "" })}</span>
                  {/if}
                </li>
              {/each}
            </ul>
          {/if}
        {:else}
          <p class="fp-muted" role="status">…</p>
        {/if}
      </section>
    </div>
  {/if}
</div>

<style>
  .compare {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    width: 100%;
  }
  .controls {
    max-width: 520px;
  }
  .pick {
    display: flex;
    justify-content: center;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(340px, 1fr));
    gap: var(--space-4);
    align-items: start;
  }
  .side {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 13px;
  }
  th,
  td {
    padding: 8px 10px;
    text-align: left;
    border-bottom: 1px solid var(--line);
  }
  thead th {
    color: var(--ink-muted);
    font-size: 12px;
    font-weight: 700;
  }
  tbody th {
    font-weight: 600;
  }
  .num {
    text-align: right !important;
    font-variant-numeric: tabular-nums;
  }
  .dot {
    display: inline-block;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    margin-right: var(--space-2);
  }
  a {
    color: var(--accent-ink);
    text-underline-offset: 2px;
  }
  .totals {
    margin: 0;
  }
  .totals dt {
    font-size: 12px;
    font-weight: 600;
    color: var(--ink-muted);
  }
  .totals dd {
    margin: 0;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
  .distinct {
    margin: 0;
    font-weight: 700;
  }
  .note {
    margin: 0;
    font-size: 12px;
  }
  .common-title {
    margin: var(--space-2) 0 0;
  }
  .pairs {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .pairs li {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-3);
    justify-content: space-between;
  }
  .pair-names {
    font-weight: 600;
  }
  .nested {
    flex: 1 1 100%;
    font-size: 12px;
  }
</style>
