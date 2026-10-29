<script lang="ts">
  import type { LucideIcon } from "@lucide/svelte";
  import Banknote from "@lucide/svelte/icons/banknote";
  import ChartColumn from "@lucide/svelte/icons/chart-column";
  import Landmark from "@lucide/svelte/icons/landmark";
  import Scale from "@lucide/svelte/icons/scale";
  import { untrack } from "svelte";
  import { ReportFilterService } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import ReportFilterBar from "$lib/components/ReportFilterBar.svelte";
  import { carrySpendingState } from "$lib/reportSpending";
  import { carryCompare } from "$lib/reportCompare";
  import ReportsCompare from "./ReportsCompare.svelte";
  import ReportsSpending from "./ReportsSpending.svelte";
  import { m } from "$lib/paraglide/messages";
  import { todayISO } from "$lib/opening";
  import { parseReportPath, reportsPath, tabUsesTags, type ReportFilterState, type ReportTab } from "$lib/reportFilter";
  import { applySet, defaultSet, urlHasFilters, type SavedReportSet } from "$lib/reportSets";
  import { reportSetState } from "$lib/reportSets.svelte";
  import { router } from "$lib/router.svelte";
  import { tagState } from "$lib/tags.svelte";
  import { parseMonths, withMeses } from "$lib/netWorth";
  import ReportsNetWorth from "./ReportsNetWorth.svelte";
  import ReportsCashFlow from "./ReportsCashFlow.svelte";
  import { parseHorizon } from "$lib/cashFlow";

  const today = todayISO();

  // The URL is the state: tab and filters are read from it, and every change writes it back, so a
  // reload or a link from another screen keeps them.
  const current = $derived(parseReportPath(router.path, today));
  const tab = $derived(current.tab);
  const filter = $derived(current.filter);

  const tabs: { id: ReportTab; label: () => string; icon: LucideIcon }[] = [
    { id: "gastos", label: () => m.reports_tab_spending(), icon: ChartColumn },
    { id: "comparar", label: () => m.reports_tab_compare(), icon: Scale },
    { id: "patrimonio", label: () => m.reports_tab_net_worth(), icon: Landmark },
    { id: "caixa", label: () => m.reports_tab_cash(), icon: Banknote },
  ];
  const active = $derived(tabs.find((t) => t.id === tab) ?? tabs[0]);

  $effect(() => {
    tagState.refresh().catch(() => {});
    accountState.refresh().catch(() => {});
  });

  // The default saved filter of a tab is applied when the tab opens, unless the address already
  // carries filters (a link, a reload, or filters carried over from another tab).
  let defaultChecked: ReportTab | null = null;
  $effect(() => {
    const opened = tab;
    if (defaultChecked === opened) return;
    defaultChecked = opened;
    untrack(() => openDefault(opened));
  });

  async function openDefault(opened: ReportTab) {
    if (urlHasFilters(router.path)) return;
    try {
      const fallback = defaultSet(await reportSetState.load(opened));
      // The user may have moved on while the sets were loading.
      if (!fallback || tab !== opened || urlHasFilters(router.path)) return;
      const set = (await ReportFilterService.Apply(fallback.id)) as SavedReportSet;
      if (tab !== opened || urlHasFilters(router.path)) return;
      reportSetState.appliedId = set.id;
      changeFilter(applySet(filter, set, today));
    } catch {
      // The menu shows the load error; opening the tab without the default is fine.
    }
  }

  // Filters change often (every date typed), so they replace the history entry; a tab is a place.
  // The net worth tab keeps its own range choice (`meses`) until the period itself is changed;
  // the spending tab keeps its node and trees.
  const changeFilter = (next: ReportFilterState) => {
    const path = reportsPath(tab, next);
    if (tab === "gastos") {
      router.replace(carrySpendingState(router.path, path));
      return;
    }
    if (tab === "comparar") {
      router.replace(carryCompare(router.path, path));
      return;
    }
    if (tab === "caixa") {
      const horizonte = parseHorizon(router.path); // the cash tab keeps its own horizon
      router.replace(horizonte ? `${path}${path.includes("?") ? "&" : "?"}horizonte=${horizonte}` : path);
      return;
    }
    const samePeriod = next.period === filter.period && next.from === filter.from && next.to === filter.to;
    router.replace(tab === "patrimonio" && samePeriod ? withMeses(path, parseMonths(router.path)) : path);
  };
  const openTab = (id: ReportTab) => router.go(reportsPath(id, filter));

  function onTabKeydown(event: KeyboardEvent, index: number) {
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const next = tabs[(index + step + tabs.length) % tabs.length];
    openTab(next.id);
    queueMicrotask(() => document.getElementById(`reports-tab-${next.id}`)?.focus());
  }
</script>

<section class="screen">
  <h1 class="text-title-1">{m.reports_title()}</h1>

  <div class="fp-tabs" role="tablist" aria-label={m.reports_tabs_label()}>
    {#each tabs as t, i (t.id)}
      <button
        type="button"
        class="fp-tab"
        role="tab"
        id="reports-tab-{t.id}"
        aria-selected={t.id === tab}
        aria-controls="reports-panel"
        tabindex={t.id === tab ? 0 : -1}
        onclick={() => openTab(t.id)}
        onkeydown={(e) => onTabKeydown(e, i)}
      >
        {t.label()}
      </button>
    {/each}
  </div>

  <div class="fp-card filters">
    <ReportFilterBar {filter} {tab} {today} showTags={tabUsesTags(tab) && tab !== "comparar" && tab !== "caixa"} onchange={changeFilter} />
  </div>

  {#if tab === "caixa"}
    <div id="reports-panel" role="tabpanel" aria-labelledby="reports-tab-{tab}" data-testid="report-panel">
      <ReportsCashFlow {filter} />
    </div>
  {:else if tab === "patrimonio"}
    <div id="reports-panel" role="tabpanel" aria-labelledby="reports-tab-{tab}" data-testid="report-panel">
      <ReportsNetWorth {filter} {today} />
    </div>
  {:else}
    <div id="reports-panel" class={["body", tab !== "gastos" && tab !== "comparar" && "fp-card"]} role="tabpanel" aria-labelledby="reports-tab-{tab}" data-testid="report-panel">
      {#if tab === "gastos"}
        <ReportsSpending {filter} />
      {:else if tab === "comparar"}
        <ReportsCompare {filter} />
      {:else}
        <EmptyState icon={active.icon} title={m.reports_soon_title()} text={m.reports_soon_text()} />
      {/if}
    </div>
  {/if}
</section>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  h1 {
    margin: 0;
  }
  .body {
    display: flex;
    justify-content: center;
  }
</style>
