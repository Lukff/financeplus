<script lang="ts">
  import { pageSlot } from "$lib/pageHead.svelte";
  import PageHead from "$lib/components/PageHead.svelte";
  import { ScheduleService } from "$bindings";
  import PageTabs from "$lib/components/PageTabs.svelte";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { tabParam } from "$lib/routes";
  import { suggestionState } from "$lib/suggestions.svelte";
  import Agendados from "./Agendados.svelte";
  import Avulsos from "./Avulsos.svelte";
  import Budgets from "./Budgets.svelte";
  import ScheduleSuggestions from "./ScheduleSuggestions.svelte";

  type Tab = "fixed" | "oneoffs" | "budget" | "suggestions";

  // The tab lives in the URL (`#/planejar?aba=orcamento`) so links and toasts reach it directly;
  // the budget month and the other filters stay in the same query.
  const tab = $derived<Tab>(
    ((): Tab => {
      const aba = tabParam(router.path);
      return aba === "orcamento"
        ? "budget"
        : aba === "sugestoes"
          ? "suggestions"
          : aba === "avulsos"
            ? "oneoffs"
            : "fixed";
    })(),
  );

  // The count on the tab follows the ledger, whichever tab is open.
  $effect(() => {
    ScheduleService.Suggestions().then(
      (r) => suggestionState.set((r ?? []).length),
      () => {},
    );
  });

  const tabs = $derived([
    { id: "fixed", label: m.plan_tab_fixed(), path: "/planejar" },
    { id: "oneoffs", label: m.plan_tab_oneoffs(), path: "/planejar?aba=avulsos" },
    { id: "budget", label: m.plan_tab_budget(), path: "/planejar?aba=orcamento" },
    {
      id: "suggestions",
      label:
        suggestionState.count > 0
          ? m.plan_tab_suggestions_n({ count: String(suggestionState.count) })
          : m.plan_tab_suggestions(),
      path: "/planejar?aba=sugestoes",
    },
  ]);
</script>

<section class="fp-screen">
  <PageHead title={m.nav_plan()} help={pageSlot.help} primary={pageSlot.primary} />
  <PageTabs {tabs} current={tab} label={m.plan_tabs_label()} id="plan" />

  <div role="tabpanel" id="plan-panel" aria-labelledby="plan-tab-{tab}">
    {#if tab === "oneoffs"}
      <Avulsos />
    {:else if tab === "budget"}
      <Budgets />
    {:else if tab === "suggestions"}
      <ScheduleSuggestions oncount={(n) => suggestionState.set(n)} />
    {:else}
      <Agendados />
    {/if}
  </div>
</section>
