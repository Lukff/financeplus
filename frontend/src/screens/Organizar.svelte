<script lang="ts">
  import { pageSlot } from "$lib/pageHead.svelte";
  import PageHead from "$lib/components/PageHead.svelte";
  import PageTabs from "$lib/components/PageTabs.svelte";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { tabParam } from "$lib/routes";
  import Payees from "./Payees.svelte";
  import Rules from "./Rules.svelte";
  import Tags from "./Tags.svelte";

  type Tab = "tags" | "payees" | "rules";

  // The tab lives in the URL (`#/organizar?aba=regras`): deep links and the browser back work.
  const tab = $derived<Tab>(((): Tab => {
    const aba = tabParam(router.path);
    return aba === "favorecidos" ? "payees" : aba === "regras" ? "rules" : "tags";
  })());

  const tabs = $derived([
    { id: "tags", label: m.org_tab_tags(), path: "/organizar" },
    { id: "payees", label: m.org_tab_payees(), path: "/organizar?aba=favorecidos" },
    { id: "rules", label: m.org_tab_rules(), path: "/organizar?aba=regras" },
  ]);
</script>

<section class="screen">
  <PageHead title={m.nav_organize()} help={pageSlot.help} primary={pageSlot.primary} />
  <PageTabs {tabs} current={tab} label={m.org_tabs_label()} id="org" />

  <div role="tabpanel" id="org-panel" aria-labelledby="org-tab-{tab}">
    {#if tab === "payees"}
      <Payees />
    {:else if tab === "rules"}
      <Rules />
    {:else}
      <Tags />
    {/if}
  </div>
</section>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
</style>
