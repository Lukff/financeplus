<script lang="ts">
  import Pencil from "@lucide/svelte/icons/pencil";
  import Scale from "@lucide/svelte/icons/scale";
  import type { AccountView } from "$bindings";
  import { accountIcon, displayName } from "$lib/accounts";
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
    /** Transactions waiting for review in this account. */
    queue?: number;
    /** Caption next to the amount ("a pagar"); empty for none. */
    note?: string;
    onedit: (account: AccountView) => void;
    onadjust: (account: AccountView) => void;
  }

  let { account, queue = 0, note = "", onedit, onadjust }: Props = $props();

  const Icon = $derived(accountIcon(account));
  const items = $derived<MenuItem[]>(
    canAdjustOpening(account)
      ? [{ label: m.opening_adjust(), icon: Scale, onselect: () => onadjust(account) }]
      : [],
  );
</script>

<ListRow style={`padding-left: ${6 + (account.depth - 1) * 20}px`}>
  {#snippet start()}
    <span class="fp-tile"><Icon class="fp-ico fp-ico--sm" aria-hidden="true" /></span>
    <span class="fp-acc-name">
      {#if account.placeholder}
        <span class="name group">{displayName(account)}</span>
      {:else}
        <a class="name link" href={`#${registerPath(account.id)}`} aria-label={m.accounts_open_register({ name: account.name })}>{displayName(account)}</a>
      {/if}
    </span>
  {/snippet}
  {#snippet middle()}
    {#if account.hidden}<Badge>{m.accounts_badge_hidden()}</Badge>{/if}
    {#if account.closed}<Badge>{m.accounts_badge_closed()}</Badge>{/if}
    {#if queue}
      <Badge
        tone="warning"
        class="queue"
        href={`#${reviewPath({ accountId: account.id })}`}
        aria-label={m.accounts_to_review_aria({ count: String(queue), name: account.name })}
        data-testid="account-queue-{account.id}"
      >{m.accounts_to_review({ count: String(queue) })}</Badge>
    {/if}
  {/snippet}
  {#snippet end()}
    {#if note}<small class="fp-muted note">{note}</small>{/if}
    <Amount class="amount" value={account.placeholder ? account.total : account.balance} muted={account.placeholder} />
    <RowActions label={m.row_menu_aria({ name: account.name })} {items}>
      {#snippet primary()}
        <IconButton icon={Pencil} size="sm" label={m.accounts_edit_aria({ name: account.name })} onclick={() => onedit(account)} />
      {/snippet}
    </RowActions>
    <!-- Rows without a menu keep its slot, so amounts line up in one column. -->
    {#if items.length === 0}<span class="menu-slot" aria-hidden="true"></span>{/if}
  {/snippet}
</ListRow>

<style>
  .menu-slot {
    flex: 0 0 var(--size-control-sm);
  }
  :global(.fp-acc .amount) {
    min-width: 6.5rem;
    text-align: right;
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
  .name.group {
    font-weight: 800;
  }
</style>
