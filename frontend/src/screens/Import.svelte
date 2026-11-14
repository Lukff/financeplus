<script lang="ts">
  import { pageSlot } from "$lib/pageHead.svelte";
  import PageHead from "$lib/components/PageHead.svelte";
  import ArrowLeft from "@lucide/svelte/icons/arrow-left";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { REVIEW_QUERY } from "$lib/review";
  import { reviewState } from "$lib/review.svelte";
  import { router } from "$lib/router.svelte";
  import { batchIdFromPath, importAccountFromPath } from "$lib/importing";
  import { routeForPath } from "$lib/routes";
  import IconButton from "$lib/components/IconButton.svelte";
  import ImportFlow from "./ImportFlow.svelte";
  import ImportHistory from "./ImportHistory.svelte";
  import Review from "./Review.svelte";

  type Tab = "import" | "review" | "history";

  const tabs: { id: Tab; query: string; label: () => string }[] = [
    { id: "import", query: "", label: () => m.imp_tab_import() },
    { id: "review", query: REVIEW_QUERY, label: () => (reviewState.count > 0 ? m.imp_tab_review_n({ count: String(reviewState.count) }) : m.imp_tab_review()) },
    { id: "history", query: "historico", label: () => m.imp_tab_history() },
  ];

  // The tab lives in the URL (`#/importar?aba=historico`) so a toast can link straight to it.
  const tab = $derived<Tab>(
    tabs.find((t) => t.query && new URLSearchParams(router.path.split("?")[1] ?? "").get("aba") === t.query)?.id ?? "import",
  );

  // The count on the tab follows the ledger: on open, after any saved entry and whenever the list reloads.
  $effect(() => {
    void quickEntry.saved;
    reviewState.refresh().catch(() => {});
  });

  const batchId = $derived(batchIdFromPath(router.path));
  // The account chosen by the door the user came through (an account's register, a dropped file).
  const preferredAccountId = $derived(tab === "import" ? importAccountFromPath(router.path) : 0);
  // Back goes to the screen the importer was opened from (Contas when it was a link or a typed address).
  const origin = $derived(router.origin.split("?")[0] === "/importar" ? "/contas" : router.origin);
  const originName = $derived(routeForPath(origin)?.label() ?? m.nav_accounts());

  function open(next: (typeof tabs)[number]) {
    router.go(next.query ? `/importar?aba=${next.query}` : "/importar");
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.key !== "ArrowRight" && event.key !== "ArrowLeft") return;
    event.preventDefault();
    const at = tabs.findIndex((t) => t.id === tab);
    const next = tabs[(at + (event.key === "ArrowRight" ? 1 : tabs.length - 1)) % tabs.length];
    open(next);
    queueMicrotask(() => document.getElementById(`imp-tab-${next.id}`)?.focus());
  }
</script>

<section class="screen">
  <PageHead title={m.imp_title()} help={pageSlot.help} primary={pageSlot.primary} back={{ to: originName, label: m.imp_back({ screen: originName }), onclick: () => router.go(origin) }} />

  <div class="fp-tabs" role="tablist" aria-label={m.imp_tabs_label()}>
    {#each tabs as t (t.id)}
      <button
        type="button"
        class="fp-tab"
        role="tab"
        id="imp-tab-{t.id}"
        aria-selected={tab === t.id}
        aria-controls="imp-panel-{t.id}"
        tabindex={tab === t.id ? 0 : -1}
        onclick={() => open(t)}
        {onkeydown}>{t.label()}</button
      >
    {/each}
  </div>

  <!-- The import flow stays mounted while another tab is open, so a review in progress is not lost. -->
  <div role="tabpanel" id="imp-panel-import" aria-labelledby="imp-tab-import" hidden={tab !== "import"}>
    <ImportFlow {preferredAccountId} />
  </div>
  {#if tab === "review"}
    <div role="tabpanel" id="imp-panel-review" aria-labelledby="imp-tab-review">
      <!-- Rules moved to Organizar (UX1-S14); the review is where one wants to reach them. -->
      <p class="rules-link fp-muted">
        {m.imp_rules_hint()} <a href="#/organizar?aba=regras">{m.imp_rules_link()}</a>
      </p>
      <!-- A new link (other filters) opens a fresh list. -->
      {#key router.path}
        <Review />
      {/key}
    </div>
  {:else if tab === "history"}
    <div role="tabpanel" id="imp-panel-history" aria-labelledby="imp-tab-history">
      <ImportHistory {batchId} />
    </div>
  {/if}
</section>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  .rules-link {
    margin: 0 0 var(--space-3);
  }
</style>
