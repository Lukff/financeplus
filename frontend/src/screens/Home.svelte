<script lang="ts">
  import ArrowLeftRight from "@lucide/svelte/icons/arrow-left-right";
  import Minus from "@lucide/svelte/icons/minus";
  import Plus from "@lucide/svelte/icons/plus";
  import Wallet from "@lucide/svelte/icons/wallet";
  import { HomeService } from "$bindings";
  import type { HomeAccountView, HomeSummaryView } from "$bindings";
  import { accountIcon } from "$lib/accounts";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatCount, formatMonthLong } from "$lib/format";
  import { hasNoAccounts, resultTone, uncategorizedAccount, uncategorizedLink } from "$lib/home";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { registerPath } from "$lib/register";
  import { router } from "$lib/router.svelte";
  import Button from "$lib/components/Button.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";

  let summary = $state.raw<HomeSummaryView | null>(null);
  let loadError = $state("");

  // Loads on open and again whenever an entry is saved (quick entry or register edit).
  $effect(() => {
    void quickEntry.saved;
    HomeService.Summary().then(
      (result) => {
        summary = result;
        loadError = "";
      },
      (error) => (loadError = errorMessage(error)),
    );
  });

  const tone = $derived(summary ? resultTone(summary.result) : "flat");
  const uncatLink = $derived(summary ? uncategorizedLink(summary) : null);
  const uncatAccount = $derived(summary ? uncategorizedAccount(summary) : undefined);
</script>

<section class="screen">
  <h1 class="text-title-1">{m.nav_home()}</h1>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{m.home_load_failed()} {loadError}</p>
  {:else if summary && hasNoAccounts(summary)}
    <div class="fp-card">
      <EmptyState
        icon={Wallet}
        title={m.home_empty_title()}
        text={m.home_empty_text()}
        actions={[{ label: m.home_empty_action(), variant: "primary", onclick: () => router.go("/contas") }]}
      />
    </div>
  {:else if summary}
    {#snippet accountList(title: string, items: HomeAccountView[], total: number, emptyText: string)}
      <div class="fp-card list-card">
        <h2 class="fp-card-title">{title}</h2>
        {#if items.length === 0}
          <p class="fp-muted">{emptyText}</p>
        {:else}
          <ul class="list">
            {#each items as account (account.id)}
              {@const Icon = accountIcon({ subtype: account.subtype, placeholder: false })}
              <li class="fp-acc">
                <span class="fp-tile"><Icon class="fp-ico fp-ico--sm" aria-hidden="true" /></span>
                <span class="fp-acc-name">
                  <a class="link" href={`#${registerPath(account.id)}`} aria-label={m.home_open_register({ name: account.name })}>{account.name}</a>
                  {#if account.group}<small>{account.group}</small>{/if}
                </span>
                <span class="fp-amount">{formatBRL(account.balance)}</span>
              </li>
            {/each}
          </ul>
          <div class="fp-listfoot total">
            <span>{m.home_list_total()}</span>
            <span class="fp-amount fp-amount--md">{formatBRL(total)}</span>
          </div>
        {/if}
      </div>
    {/snippet}

    <div class="top">
      <div class="fp-card fp-metric networth" aria-label={m.home_net_worth()}>
        <span class="fp-card-label">{m.home_net_worth()}</span>
        <span class="fp-metric-value fp-tnum" data-testid="net-worth">{formatBRL(summary.netWorth)}</span>
        <span class="fp-metric-sub">
          <span>{m.home_have_total({ amount: formatBRL(summary.assetsTotal) })}</span>
          <span aria-hidden="true">·</span>
          <span>{m.home_owe_total({ amount: formatBRL(summary.liabilitiesTotal) })}</span>
        </span>
        <span class="fp-metric-sub">{m.home_net_worth_sub()}</span>
      </div>

      <div class="fp-card month" aria-label={m.home_month_title()}>
        <h2 class="fp-card-title">{m.home_month_title()}</h2>
        <span class="fp-card-label">{m.home_month_until({ month: formatMonthLong(summary.monthStart) })}</span>
        <dl class="stats">
          <div>
            <dt class="fp-card-label">{m.home_month_income()}</dt>
            <dd class="fp-amount fp-amount--lg fp-amount--income" data-testid="month-income">{formatBRL(summary.income)}</dd>
          </div>
          <div>
            <dt class="fp-card-label">{m.home_month_expenses()}</dt>
            <dd class="fp-amount fp-amount--lg" data-testid="month-expenses">{formatBRL(summary.expenses)}</dd>
          </div>
          <div>
            <dt class="fp-card-label">{tone === "negative" ? m.home_month_result_negative() : m.home_month_result()}</dt>
            <dd>
              <span
                class={["fp-delta", tone === "positive" && "fp-delta--up-good", tone === "negative" && "fp-delta--bad"]}
                data-testid="month-result"
              >
                {formatBRL(Math.abs(summary.result))}
              </span>
            </dd>
          </div>
        </dl>
      </div>
    </div>

    <div class="lists">
      {@render accountList(m.home_have_title(), summary.assets ?? [], summary.assetsTotal, m.home_have_empty())}
      {@render accountList(m.home_owe_title(), summary.liabilities ?? [], summary.liabilitiesTotal, m.home_owe_empty())}
    </div>

    <div class="fp-card uncat" data-testid="uncategorized-card">
      <h2 class="fp-card-title">{m.home_uncat_title()}</h2>
      {#if summary.uncategorizedCount > 0}
        <p class="count">
          {summary.uncategorizedCount === 1 ? m.home_uncat_one() : m.home_uncat_many({ count: formatCount(summary.uncategorizedCount) })}
        </p>
        <p class="fp-muted">{m.home_uncat_text()}</p>
        {#if uncatLink && uncatAccount}
          <a class="fp-btn fp-btn--soft" href={`#${uncatLink}`}>
            {m.home_uncat_link({ count: formatCount(summary.uncategorizedInAccount), name: uncatAccount.name })}
          </a>
        {/if}
      {:else}
        <p class="count">{m.home_uncat_none()}</p>
        <p class="fp-muted">{m.home_uncat_none_text()}</p>
      {/if}
    </div>

    <div class="fp-card quick">
      <h2 class="fp-card-title">{m.home_quick_title()}</h2>
      <div class="fp-row">
        <Button variant="secondary" icon={Minus} shortcut="G" onclick={() => quickEntry.show({ kind: "expense" })}>
          {m.entry_expense()}
        </Button>
        <Button variant="secondary" icon={Plus} shortcut="R" onclick={() => quickEntry.show({ kind: "income" })}>
          {m.entry_income()}
        </Button>
        <Button variant="secondary" icon={ArrowLeftRight} shortcut="T" onclick={() => quickEntry.show({ kind: "transfer" })}>
          {m.entry_transfer()}
        </Button>
      </div>
    </div>
  {/if}
</section>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
  }
  h1 {
    margin: 0;
  }
  .top,
  .lists {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(300px, 100%), 1fr));
    gap: var(--space-4);
  }
  .networth,
  .month,
  .list-card,
  .uncat,
  .quick {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .stats {
    /* Figures wrap as whole blocks, so big amounts (R$ 1.234.567,89) never spill out of the card. */
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-3) var(--space-6);
    margin: 0;
  }
  .stats dd {
    margin: 4px 0 0;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .link {
    color: inherit;
    text-decoration: none;
  }
  .link:hover {
    text-decoration: underline;
  }
  .total {
    justify-content: space-between;
  }
  .count {
    margin: 0;
    font-weight: 700;
  }
  .uncat a {
    align-self: flex-start;
    text-decoration: none;
  }
  p {
    margin: 0;
  }
</style>
