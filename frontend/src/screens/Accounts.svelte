<script lang="ts">
  import Scale from "@lucide/svelte/icons/scale";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Download from "@lucide/svelte/icons/download";
  import Plus from "@lucide/svelte/icons/plus";
  import Wallet from "@lucide/svelte/icons/wallet";
  import type { AccountView } from "$bindings";
  import { accountIcon, displayName, rootLabel, rootTerm, type AccountType } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { formatBRL } from "$lib/format";
  import { canAdjustOpening } from "$lib/opening";
  import { importPath } from "$lib/importing";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { registerPath } from "$lib/register";
  import { reviewPath } from "$lib/review";
  import { reviewState } from "$lib/review.svelte";
  import { router } from "$lib/router.svelte";
  import { m } from "$lib/paraglide/messages";
  import Button from "$lib/components/Button.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import AccountEditDialog from "./AccountEditDialog.svelte";
  import NewAccountDialog from "./NewAccountDialog.svelte";
  import OpeningBalanceDialog from "./OpeningBalanceDialog.svelte";

  let advanced = $state(false);
  let showHidden = $state(false);
  let loadError = $state("");

  let newOpen = $state(false);
  let editOpen = $state(false);
  let editTarget = $state<AccountView | null>(null);
  let openingOpen = $state(false);
  let openingTarget = $state<AccountView | null>(null);

  $effect(() => {
    accountState.refresh().catch((error) => (loadError = errorMessage(error)));
  });

  // Plain view: what I have and what I owe. The advanced view adds the accounting roots.
  const types = $derived<AccountType[]>(advanced ? ["asset", "liability", "income", "expense", "equity"] : ["asset", "liability"]);

  /** An account shows unless it (or an ancestor) is hidden or closed and "show hidden" is off. */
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

  const sections = $derived(
    types.map((type) => {
      const all = accountState.list;
      const root = all.find((a) => a.root && a.type === type);
      const items = all.filter((a) => !a.root && a.type === type && visibleIds.has(a.id));
      return { type, root, items };
    }),
  );

  // The queue of each account row (the same list the "A revisar" tab shows, filtered by account).
  $effect(() => {
    void quickEntry.saved;
    const ids = accountState.list.filter((a) => !a.root && !a.placeholder && (a.type === "asset" || a.type === "liability")).map((a) => a.id);
    reviewState.refreshAccounts(ids).catch(() => {});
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

<section class="screen">
  <header class="fp-page-head">
    <h1 class="text-title-2 fp-page-title">{m.accounts_title()}</h1>
    <div class="fp-row tools">
      <label class="fp-check"><input type="checkbox" bind:checked={showHidden} />{m.accounts_show_hidden()}</label>
      <label class="fp-check"><input type="checkbox" bind:checked={advanced} />{m.accounts_advanced()}</label>
      <Button variant="secondary" icon={Download} shortcut="I" onclick={() => router.go(importPath())}>{m.imp_action()}</Button>
      <Button variant="primary" icon={Plus} onclick={() => (newOpen = true)}>{m.accounts_new()}</Button>
    </div>
  </header>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if accountState.loaded && !hasAccounts}
    <div class="fp-card center">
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
          <section class="fp-card" aria-labelledby={`sec-${section.type}`}>
            <div class="fp-acc-group head">
              <span id={`sec-${section.type}`} class="text-title-3">
                {rootLabel(section.type)}
                {#if advanced}<small class="fp-muted term">{rootTerm(section.type)}</small>{/if}
              </span>
              <span class="fp-amount">{formatBRL(section.root.total)}</span>
            </div>

            {#if section.type === "income" || section.type === "expense"}
              <p class="fp-hint hint">{m.accounts_categories_hint()}</p>
            {/if}

            {#if section.items.length === 0}
              <p class="fp-muted empty">{m.accounts_empty_group()}</p>
            {:else}
              <ul class="list">
                {#each section.items as account (account.id)}
                  {@const Icon = accountIcon(account)}
                  <li class="fp-acc" style:padding-left={`${6 + (account.depth - 1) * 20}px`}>
                    <span class="fp-tile"><Icon class="fp-ico fp-ico--sm" aria-hidden="true" /></span>
                    <span class="fp-acc-name">
                      {#if account.placeholder}
                        <span class="name group">{displayName(account)}</span>
                      {:else}
                        <a class="name link" href={`#${registerPath(account.id)}`} aria-label={m.accounts_open_register({ name: account.name })}>{displayName(account)}</a>
                      {/if}
                    </span>
                    {#if account.hidden}<span class="fp-badge">{m.accounts_badge_hidden()}</span>{/if}
                    {#if account.closed}<span class="fp-badge">{m.accounts_badge_closed()}</span>{/if}
                    {#if reviewState.byAccount[account.id]}
                      <a
                        class="fp-badge fp-badge--warning queue"
                        href={`#${reviewPath({ accountId: account.id })}`}
                        aria-label={m.accounts_to_review_aria({ count: String(reviewState.byAccount[account.id]), name: account.name })}
                        data-testid="account-queue-{account.id}"
                      >{m.accounts_to_review({ count: String(reviewState.byAccount[account.id]) })}</a>
                    {/if}
                    <span class="end">
                      {#if canAdjustOpening(account)}
                        <Button
                          variant="ghost"
                          size="sm"
                          class="adjust"
                          icon={Scale}
                          aria-label={m.opening_adjust_aria({ name: account.name })}
                          onclick={() => startOpening(account)}
                        >
                          {m.opening_adjust()}
                        </Button>
                      {/if}
                      {#if note(account)}<small class="fp-muted note">{note(account)}</small>{/if}
                      <span class={["fp-amount", "amount", account.placeholder && "fp-muted"]}>
                        {formatBRL(account.placeholder ? account.total : account.balance)}
                      </span>
                      <IconButton
                        icon={Pencil}
                        size="sm"
                        label={m.accounts_edit_aria({ name: account.name })}
                        onclick={() => startEdit(account)}
                      />
                    </span>
                  </li>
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
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  h1 {
    margin: 0;
  }
  .tools {
    flex-wrap: wrap;
    gap: var(--space-3) var(--space-4);
  }
  .cards {
    display: grid;
    gap: var(--space-4);
    grid-template-columns: repeat(auto-fit, minmax(min(540px, 100%), 1fr));
    align-items: start;
  }
  .head {
    flex-wrap: wrap;
    gap: 0 var(--space-3);
    font-size: 13px;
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
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  /* The rare "Ajustar saldo inicial" is quiet until the row is hovered or holds the keyboard focus (Pomar:
     actions per row appear on hover and focus, never only on hover); it stays in the Tab order. */
  .list :global(.fp-acc .adjust) {
    opacity: 0;
  }
  .list :global(.fp-acc:hover .adjust),
  .list :global(.fp-acc:focus-within .adjust) {
    opacity: 1;
  }
  @media (hover: none) {
    .list :global(.fp-acc .adjust) {
      opacity: 1;
    }
  }
  .list :global(.fp-acc) {
    /* In a narrow window the row may still wrap (the amount and the edit button wrap together, they are one block). */
    flex-wrap: wrap;
  }
  /* Caption + amount stay together at the right edge, the caption right next to the amount (Pomar:
     liabilities show the owed amount without sign and a muted word that gives the sense). */
  .end {
    flex: 0 1 auto;
    min-width: 0;
    margin-left: auto;
    display: inline-flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    align-items: center;
    gap: var(--space-1) var(--space-2);
  }
  .amount {
    min-width: 6.5rem;
    text-align: right;
  }
  .list :global(.fp-acc-name) {
    /* The name gives way first (it truncates), so the actions stay on the row. */
    flex: 1 1 0;
    min-width: 6rem;
  }
  .link {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: inherit;
    text-decoration: none;
  }
  .link:hover {
    text-decoration: underline;
  }
  .queue {
    text-decoration: none;
  }
  .name.group {
    font-weight: 800;
  }
  .center {
    display: flex;
    justify-content: center;
  }
</style>
