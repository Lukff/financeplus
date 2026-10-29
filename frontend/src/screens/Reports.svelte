<script lang="ts">
  import type { LucideIcon } from "@lucide/svelte";
  import Banknote from "@lucide/svelte/icons/banknote";
  import ChartColumn from "@lucide/svelte/icons/chart-column";
  import Landmark from "@lucide/svelte/icons/landmark";
  import Scale from "@lucide/svelte/icons/scale";
  import { accountState } from "$lib/accounts.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import ReportFilterBar from "$lib/components/ReportFilterBar.svelte";
  import { m } from "$lib/paraglide/messages";
  import { todayISO } from "$lib/opening";
  import { parseReportPath, reportsPath, tabUsesTags, type ReportFilterState, type ReportTab } from "$lib/reportFilter";
  import { router } from "$lib/router.svelte";
  import { tagState } from "$lib/tags.svelte";
  import { parseMonths, withMeses } from "$lib/netWorth";
  import ReportsNetWorth from "./ReportsNetWorth.svelte";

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

  // Filters change often (every date typed), so they replace the history entry; a tab is a place.
  // The net worth tab keeps its own range choice (`meses`) until the period itself is changed.
  const changeFilter = (next: ReportFilterState) => {
    const path = reportsPath(tab, next);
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
    <ReportFilterBar {filter} {today} showTags={tabUsesTags(tab)} onchange={changeFilter} />
  </div>

  {#if tab === "patrimonio"}
    <div id="reports-panel" role="tabpanel" aria-labelledby="reports-tab-{tab}" data-testid="report-panel">
      <ReportsNetWorth {filter} {today} />
    </div>
  {:else}
    <div id="reports-panel" class="fp-card body" role="tabpanel" aria-labelledby="reports-tab-{tab}" data-testid="report-panel">
      <EmptyState icon={active.icon} title={m.reports_soon_title()} text={m.reports_soon_text()} />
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
