<script lang="ts">
  import TextLink from "$lib/components/TextLink.svelte";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Scale from "@lucide/svelte/icons/scale";
  import type { AccountView } from "$bindings";
  import { accountIcon, displayName } from "$lib/accounts";
  import { formatBRL } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { canAdjustOpening } from "$lib/opening";
  import { registerPath } from "$lib/register";
  import { reviewPath } from "$lib/review";
  import { m } from "$lib/paraglide/messages";
  import Amount from "$lib/components/Amount.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import ListRow from "$lib/components/ListRow.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import type { MenuItem } from "$lib/components/Menu.svelte";

  interface Props {
    account: AccountView;
    /** Review queue count; 0 hides the badge. */
    queue?: number;
    note?: string;
    onedit: (account: AccountView) => void;
    onadjust: (account: AccountView) => void;
    collapsed?: boolean;
    /** Opens or closes a group; when omitted, group name renders as plain text. */
    ontoggle?: (account: AccountView) => void;
  }

  let { account, queue = 0, note = "", onedit, onadjust, collapsed = false, ontoggle }: Props = $props();

  const Icon = $derived(accountIcon(account));
  const items = $derived<MenuItem[]>(
    canAdjustOpening(account) ? [{ label: m.opening_adjust(), icon: Scale, onselect: () => onadjust(account) }] : [],
  );
</script>

<ListRow style={`padding-left: ${6 + (account.depth - 1) * 20}px`}>
  {#snippet start()}
    <span class="fp-tile"><Icon class="fp-ico fp-ico--sm" aria-hidden="true" /></span>
    <span class="fp-acc-name">
      {#if account.placeholder && ontoggle}
        <button
          type="button"
          class="name group toggle"
          aria-expanded={!collapsed}
          aria-label={collapsed
            ? m.accounts_group_open({ name: displayName(account) })
            : m.accounts_group_close({ name: displayName(account) })}
          onclick={() => ontoggle(account)}
        >
          <ChevronRight class={["fp-ico", "fp-ico--sm", "chev", !collapsed && "chev--open"]} aria-hidden="true" />
          {displayName(account)}
        </button>
      {:else if account.placeholder}
        <span class="name group">{displayName(account)}</span>
      {:else}
        <TextLink
          tone="name"
          truncate
          class="name"
          href={`#${registerPath(account.id)}`}
          aria-label={m.accounts_open_register({ name: account.name })}>{displayName(account)}</TextLink
        >
      {/if}
    </span>
  {/snippet}
  {#snippet middle()}
    {#if account.hidden}<Badge>{m.accounts_badge_hidden()}</Badge>{/if}
    {#if account.closed}<Badge>{m.accounts_badge_closed()}</Badge>{/if}
    {#if account.currency !== ledgerState.currency && !account.root && !account.placeholder}
      <Badge>{account.currency}</Badge>
    {/if}
    {#if queue}
      <Badge
        tone="warning"
        class="queue"
        href={`#${reviewPath({ accountId: account.id })}`}
        aria-label={m.accounts_to_review_aria({ count: String(queue), name: account.name })}
        data-testid="account-queue-{account.id}">{m.accounts_to_review({ count: String(queue) })}</Badge
      >
    {/if}
  {/snippet}
  {#snippet end()}
    {#if note}<small class="fp-muted note">{note}</small>{/if}
    {#if account.currency !== ledgerState.currency && !account.root && !account.placeholder}
      {#if account.mainBalance !== null}
        <small class="fp-muted fp-num">≈ {formatBRL(account.mainBalance)}</small>
      {:else if account.missingRate}
        <small class="fp-muted">{m.accounts_no_rate()}</small>
      {/if}
    {/if}
    <Amount
      class="amount"
      value={account.placeholder ? account.total : account.balance}
      currency={account.currency}
      muted={account.placeholder}
    />
    <RowActions label={m.row_menu_aria({ name: account.name })} {items}>
      {#snippet primary()}
        <IconButton
          icon={Pencil}
          size="sm"
          label={m.accounts_edit_aria({ name: account.name })}
          onclick={() => onedit(account)}
        />
      {/snippet}
    </RowActions>
  {/snippet}
</ListRow>

<style>
  :global(.fp-acc .amount) {
    min-width: 6.5rem;
    text-align: right;
  }
  .name.group {
    font-weight: 800;
  }
  .toggle {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    margin-left: -4px;
    padding: 2px 4px;
    border: 0;
    border-radius: var(--radius-sm, 6px);
    background: transparent;
    color: inherit;
    font: inherit;
    font-weight: 800;
    cursor: pointer;
  }
  .toggle:hover {
    background: var(--surface-hover);
  }
  .toggle:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }
  .toggle :global(.chev) {
    color: var(--ink-muted);
    transition: transform 0.12s;
  }
  .toggle :global(.chev--open) {
    transform: rotate(90deg);
  }
</style>
