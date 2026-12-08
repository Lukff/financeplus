<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { shortcuts } from "$lib/shortcuts.svelte";
  import Eye from "@lucide/svelte/icons/eye";
  import Popover from "$lib/components/Popover.svelte";
  import PageHead from "$lib/components/PageHead.svelte";
  import List from "@lucide/svelte/icons/list";
  import { allEntriesPath } from "$lib/allEntries";
  import Download from "@lucide/svelte/icons/download";
  import Plus from "@lucide/svelte/icons/plus";
  import Wallet from "@lucide/svelte/icons/wallet";
  import type { AccountView } from "$bindings";
  import { rootLabel, rootTerm, type AccountType } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { importPath } from "$lib/importing";
  import { createRequest } from "$lib/createRequest.svelte";
  import { reviewState } from "$lib/review.svelte";
  import { router } from "$lib/router.svelte";
  import { m } from "$lib/paraglide/messages";
  import Amount from "$lib/components/Amount.svelte";
  import Button from "$lib/components/Button.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import AccountRow from "./accounts/AccountRow.svelte";
  import AccountEditDialog from "./AccountEditDialog.svelte";
  import NewAccountDialog from "./NewAccountDialog.svelte";
  import OpeningBalanceDialog from "./OpeningBalanceDialog.svelte";

  let advanced = $state(false);
  let showHidden = $state(false);
  let loadError = $state("");

  let newOpen = $state(false);
  $effect(() => {
    if (createRequest.take("account")) newOpen = true;
  });
  let editOpen = $state(false);
  let editTarget = $state<AccountView | null>(null);
  let openingOpen = $state(false);
  let openingTarget = $state<AccountView | null>(null);

  $effect(() => {
    void ledgerActivity.changes;
    accountState.refresh().catch((error) => (loadError = errorMessage(error)));
  });

  const types = $derived<AccountType[]>(
    advanced ? ["asset", "liability", "income", "expense", "equity"] : ["asset", "liability"],
  );

  const visibleIds = $derived.by(() => {
    const out = new Set<number>();
    const off = new Set<number>();
    for (const a of accountState.list) {
      const parentOff = off.has(a.parentId);
      if (parentOff || (!showHidden && (a.hidden || a.closed))) off.add(a.id);
      else out.add(a.id);
    }
    return out;
  });

  // Groups the user closed, kept on this machine (like the sidebar): a UI convenience, not a ledger preference.
  const COLLAPSED_KEY = "fp.accounts.collapsed";
  function readCollapsed(): Set<number> {
    try {
      const raw = JSON.parse(localStorage.getItem(COLLAPSED_KEY) ?? "[]");
      return new Set(Array.isArray(raw) ? raw.filter((n) => Number.isInteger(n)) : []);
    } catch {
      return new Set();
    }
  }
  let collapsed = $state<Set<number>>(readCollapsed());
  function toggleGroup(account: AccountView) {
    const next = new Set(collapsed);
    if (next.has(account.id)) next.delete(account.id);
    else next.add(account.id);
    collapsed = next;
    try {
      localStorage.setItem(COLLAPSED_KEY, JSON.stringify([...next]));
    } catch {
      /* the list still works without storage */
    }
  }
  // Assumes accountState.list is in tree order (parents before children).
  const folded = $derived.by(() => {
    const out = new Set<number>();
    for (const a of accountState.list) if (out.has(a.parentId) || collapsed.has(a.parentId)) out.add(a.id);
    return out;
  });

  const sections = $derived(
    types.map((type) => {
      const all = accountState.list;
      const root = all.find((a) => a.root && a.type === type);
      const items = all.filter((a) => !a.root && a.type === type && visibleIds.has(a.id) && !folded.has(a.id));
      return { type, root, items };
    }),
  );

  $effect(() => {
    void ledgerActivity.changes;
    const ids = accountState.list
      .filter((a) => !a.root && !a.placeholder && (a.type === "asset" || a.type === "liability"))
      .map((a) => a.id);
    reviewState.refreshAccounts(ids).catch(logFailure);
  });

  const hasAccounts = $derived(accountState.list.some((a) => !a.root));

  function startEdit(account: AccountView) {
    editTarget = account;
    editOpen = true;
  }

  function startOpening(account: AccountView) {
    openingTarget = account;
    openingOpen = true;
  }

  function note(account: AccountView): string {
    if (account.type === "liability" && !account.placeholder && account.balance > 0) return m.accounts_owed();
    if (account.type === "asset" && !account.placeholder && account.balance < 0) return m.accounts_overdrawn();
    return "";
  }
</script>

<section class="fp-screen">
  <PageHead title={m.accounts_title()}>
    {#snippet secondary()}
      <Popover label={m.view_menu_panel()} triggerClass="fp-btn fp-btn--secondary" testid="accounts-view">
        {#snippet trigger()}<Eye class="fp-ico" aria-hidden="true" />{m.view_menu()}{/snippet}
        <Switch label={m.accounts_show_hidden()} bind:checked={showHidden} />
        <Switch label={m.accounts_advanced()} bind:checked={advanced} />
      </Popover>
      {#if hasAccounts}
        <Button variant="secondary" icon={List} onclick={() => router.go(allEntriesPath())}>{m.entries_open()}</Button>
      {/if}
      <Button
        variant="secondary"
        icon={Download}
        shortcut={shortcuts.hint("import")}
        onclick={() => router.go(importPath())}>{m.imp_action()}</Button
      >
    {/snippet}
    {#snippet primary()}
      {#if !accountState.loaded || hasAccounts}
        <Button variant="primary" icon={Plus} onclick={() => (newOpen = true)}>{m.accounts_new()}</Button>
      {/if}
    {/snippet}
  </PageHead>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if accountState.loaded && !hasAccounts}
    <div class="fp-card fp-card--center">
      <EmptyState
        icon={Wallet}
        title={m.accounts_empty_title()}
        text={m.accounts_empty_text()}
        actions={[{ label: m.accounts_new(), variant: "primary", onclick: () => (newOpen = true) }]}
      />
    </div>
  {:else if accountState.loaded}
    <div class="cards">
      {#each sections as section (section.type)}
        {#if section.root}
          <section class="fp-card fp-card--work" aria-labelledby={`sec-${section.type}`}>
            <div class="fp-acc-group head">
              <span id={`sec-${section.type}`} class="text-title-3">
                {rootLabel(section.type)}
                {#if advanced}<small class="fp-muted term">{rootTerm(section.type)}</small>{/if}
              </span>
              <Amount value={section.root.total} />
            </div>

            {#if section.type === "income" || section.type === "expense"}
              <p class="fp-hint hint">{m.accounts_categories_hint()}</p>
            {/if}

            {#if section.items.length === 0}
              <p class="fp-muted empty">{m.accounts_empty_group()}</p>
            {:else}
              <ul class="rows">
                {#each section.items as account (account.id)}
                  <AccountRow
                    {account}
                    queue={reviewState.byAccount[account.id] ?? 0}
                    note={note(account)}
                    onedit={startEdit}
                    onadjust={startOpening}
                    collapsed={collapsed.has(account.id)}
                    ontoggle={toggleGroup}
                  />
                {/each}
              </ul>
            {/if}
          </section>
        {/if}
      {/each}
    </div>
  {/if}
</section>

<NewAccountDialog bind:open={newOpen} />
<AccountEditDialog bind:open={editOpen} account={editTarget} />
<OpeningBalanceDialog bind:open={openingOpen} account={openingTarget} />

<style>
  .cards {
    display: grid;
    gap: var(--space-4);
    grid-template-columns: repeat(auto-fit, minmax(min(540px, 100%), 1fr));
    align-items: start;
  }
  .head {
    flex-wrap: wrap;
    gap: 0 var(--space-3);
    font-size: 0.8125rem;
    padding: 0 6px var(--space-2);
    align-items: baseline;
  }
  .term {
    margin-left: var(--space-2);
    font-weight: 600;
  }
  .hint {
    margin: 0 6px var(--space-2);
  }
  .empty {
    margin: var(--space-2) 6px;
  }
  .rows {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
</style>
